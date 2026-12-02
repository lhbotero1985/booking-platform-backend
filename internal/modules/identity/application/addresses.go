package application

// Addresses of an account (ADR-0030): up to 10, one HOME, one WORK, one default. Only their
// owner sees them; changes are audited without their content.

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
)

// Audited actions of the addresses (no address content in the entry).
const (
	AuditAddressCreated        = "address.created"
	AuditAddressUpdated        = "address.updated"
	AuditAddressDeleted        = "address.deleted"
	AuditAddressDefaultChanged = "address.default_changed"
)

// Address field codes.
const (
	CodeInvalidKind        = "INVALID_KIND"
	CodeInvalidLabel       = "INVALID_LABEL"
	CodeInvalidAddressLine = "INVALID_ADDRESS"
	CodeInvalidDetails     = "INVALID_DETAILS"
	CodeInvalidCoordinates = "INVALID_COORDINATES"
	CodeInvalidPlaceID     = "INVALID_PLACE_ID"
)

// Address errors.
var (
	// ErrAddressLimit: the account already has domain.MaxAddresses addresses.
	ErrAddressLimit = errors.New("identity: address limit reached")
	// ErrAddressKindTaken: the account already has a HOME (or WORK) address.
	ErrAddressKindTaken = errors.New("identity: address kind taken")
	// ErrAddressesUnavailable: the service was built without an address store.
	ErrAddressesUnavailable = errors.New("identity: addresses unavailable")
)

// AddressStore runs a unit of work over the addresses.
type AddressStore interface {
	WithinAddressTx(ctx context.Context, fn func(tx AddressTx) error) error
}

// AddressTx is the persistence of the addresses inside a transaction. Every operation is
// scoped to its owner.
type AddressTx interface {
	// LockUser locks the account row until the end of the transaction (serializes the count
	// against the limit and the default); ErrNotFound if absent.
	LockUser(ctx context.Context, userID uuid.UUID) error
	// Addresses lists the account's addresses: the default first, then by creation.
	Addresses(ctx context.Context, userID uuid.UUID) ([]domain.Address, error)
	// AddressByID returns one of the account's addresses, or ErrNotFound.
	AddressByID(ctx context.Context, userID, id uuid.UUID) (domain.Address, error)
	// InsertAddress and UpdateAddress return ErrAddressKindTaken when the account already has
	// an address of that unique kind.
	InsertAddress(ctx context.Context, a domain.Address) error
	UpdateAddress(ctx context.Context, a domain.Address) error
	// DeleteAddress returns ErrNotFound when the account has no such address.
	DeleteAddress(ctx context.Context, userID, id uuid.UUID) error
	// SetDefaultAddress makes id the only default of the account (ErrNotFound if absent).
	SetDefaultAddress(ctx context.Context, userID, id uuid.UUID, now time.Time) error
	AppendAudit(ctx context.Context, e AuditEntry) error
}

// AddressInput is a new address, or the changes to one (nil = unchanged).
type AddressInput struct {
	Kind      *string
	Label     *string
	Line      *string
	Details   *string
	Latitude  *float64
	Longitude *float64
	PlaceID   *string
}

// SetAddresses gives the service its address store. Call once, before serving.
func (s *Service) SetAddresses(st AddressStore) { s.addresses = st }

// Addresses lists the caller's addresses.
func (s *Service) Addresses(ctx context.Context, p contract.Principal) ([]domain.Address, error) {
	var out []domain.Address
	err := s.withinAddresses(ctx, func(tx AddressTx) (err error) {
		out, err = tx.Addresses(ctx, p.UserID)
		return err
	})
	return out, err
}

// CreateAddress adds an address to the caller's account; the first one is the default.
func (s *Service) CreateAddress(ctx context.Context, p contract.Principal, in AddressInput) (domain.Address, error) {
	now := s.clock.Now()
	a := domain.Address{ID: uuid.Must(uuid.NewV7()), UserID: p.UserID, CreatedAt: now, UpdatedAt: now}
	var verr ValidationError
	if in.Kind == nil {
		verr.add("kind", CodeRequired)
	}
	if in.Line == nil {
		verr.add("addressLine", CodeRequired)
	}
	if in.Latitude == nil || in.Longitude == nil {
		verr.add("coordinates", CodeRequired)
	}
	if err := applyAddress(&a, in); err != nil {
		// Every invalid field at once (P-23); a missing one stays REQUIRED.
		var more *ValidationError
		if !errors.As(err, &more) {
			return domain.Address{}, err
		}
		for _, f := range more.Fields {
			if !slices.ContainsFunc(verr.Fields, func(g FieldError) bool { return g.Field == f.Field }) {
				verr.Fields = append(verr.Fields, f)
			}
		}
	}
	if err := verr.orNil(); err != nil {
		return domain.Address{}, err
	}
	err := s.withinAddresses(ctx, func(tx AddressTx) error {
		if err := tx.LockUser(ctx, p.UserID); err != nil {
			return err
		}
		existing, err := tx.Addresses(ctx, p.UserID)
		if err != nil {
			return err
		}
		if len(existing) >= domain.MaxAddresses {
			return ErrAddressLimit
		}
		a.IsDefault = len(existing) == 0
		if err := tx.InsertAddress(ctx, a); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, *s.newAudit(ctx, AuditAddressCreated, OutcomeSuccess).actor(p.UserID).
			resource("address", a.ID).meta("kind", string(a.Kind)))
	})
	if err != nil {
		return domain.Address{}, err
	}
	s.logger.InfoContext(ctx, "address created", slog.String("user_id", p.UserID.String()))
	return a, nil
}

// UpdateAddress changes the given fields of one of the caller's addresses.
func (s *Service) UpdateAddress(ctx context.Context, p contract.Principal, id uuid.UUID, in AddressInput) (domain.Address, error) {
	var a domain.Address
	err := s.withinAddresses(ctx, func(tx AddressTx) (err error) {
		if a, err = tx.AddressByID(ctx, p.UserID, id); err != nil {
			return err
		}
		if err := applyAddress(&a, in); err != nil {
			return err
		}
		a.UpdatedAt = s.clock.Now()
		if err := tx.UpdateAddress(ctx, a); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, *s.newAudit(ctx, AuditAddressUpdated, OutcomeSuccess).actor(p.UserID).
			resource("address", a.ID).meta("kind", string(a.Kind)))
	})
	return a, err
}

// DeleteAddress removes one of the caller's addresses. When it was the default, the oldest one
// left becomes the default.
func (s *Service) DeleteAddress(ctx context.Context, p contract.Principal, id uuid.UUID) error {
	return s.withinAddresses(ctx, func(tx AddressTx) error {
		if err := tx.LockUser(ctx, p.UserID); err != nil {
			return err
		}
		a, err := tx.AddressByID(ctx, p.UserID, id)
		if err != nil {
			return err
		}
		if err := tx.DeleteAddress(ctx, p.UserID, id); err != nil {
			return err
		}
		if a.IsDefault {
			left, err := tx.Addresses(ctx, p.UserID)
			if err != nil {
				return err
			}
			if oldest := oldestAddress(left); oldest != uuid.Nil {
				if err := tx.SetDefaultAddress(ctx, p.UserID, oldest, s.clock.Now()); err != nil {
					return err
				}
			}
		}
		return tx.AppendAudit(ctx, *s.newAudit(ctx, AuditAddressDeleted, OutcomeSuccess).actor(p.UserID).resource("address", id))
	})
}

// SetDefaultAddress makes one of the caller's addresses the default and returns it.
func (s *Service) SetDefaultAddress(ctx context.Context, p contract.Principal, id uuid.UUID) (domain.Address, error) {
	var a domain.Address
	err := s.withinAddresses(ctx, func(tx AddressTx) (err error) {
		if err := tx.LockUser(ctx, p.UserID); err != nil {
			return err
		}
		if a, err = tx.AddressByID(ctx, p.UserID, id); err != nil {
			return err
		}
		if a.IsDefault {
			return nil
		}
		now := s.clock.Now()
		if err := tx.SetDefaultAddress(ctx, p.UserID, id, now); err != nil {
			return err
		}
		a.IsDefault, a.UpdatedAt = true, now
		return tx.AppendAudit(ctx, *s.newAudit(ctx, AuditAddressDefaultChanged, OutcomeSuccess).actor(p.UserID).resource("address", id))
	})
	return a, err
}

func (s *Service) withinAddresses(ctx context.Context, fn func(tx AddressTx) error) error {
	if s.addresses == nil {
		return ErrAddressesUnavailable
	}
	return s.addresses.WithinAddressTx(ctx, fn)
}

// applyAddress copies the given fields into a and validates the result.
func applyAddress(a *domain.Address, in AddressInput) error {
	var verr ValidationError
	if in.Kind != nil {
		k, err := domain.ParseAddressKind(*in.Kind)
		if err != nil {
			verr.add("kind", CodeInvalidKind)
		}
		a.Kind = k
	}
	if in.Label != nil {
		a.Label = *in.Label
	}
	if in.Line != nil {
		a.Line = *in.Line
	}
	if in.Details != nil {
		a.Details = *in.Details
	}
	if in.Latitude != nil {
		a.Latitude = *in.Latitude
	}
	if in.Longitude != nil {
		a.Longitude = *in.Longitude
	}
	if in.PlaceID != nil {
		a.PlaceID = *in.PlaceID
	}
	// The domain rules run even after an invalid kind, so the response lists every invalid field
	// (P-23); the kind is not reported twice.
	badKind := len(verr.Fields) > 0
	for _, err := range a.Validate() {
		switch {
		case errors.Is(err, domain.ErrInvalidAddressKind):
			if !badKind {
				verr.add("kind", CodeInvalidKind)
			}
		case errors.Is(err, domain.ErrInvalidAddressLabel):
			verr.add("label", CodeInvalidLabel)
		case errors.Is(err, domain.ErrInvalidAddressLine):
			verr.add("addressLine", CodeInvalidAddressLine)
		case errors.Is(err, domain.ErrInvalidAddressDetails):
			verr.add("details", CodeInvalidDetails)
		case errors.Is(err, domain.ErrInvalidCoordinates):
			verr.add("coordinates", CodeInvalidCoordinates)
		case errors.Is(err, domain.ErrInvalidPlaceID):
			verr.add("placeId", CodeInvalidPlaceID)
		}
	}
	return verr.orNil()
}

// oldestAddress returns the id of the oldest address (uuid.Nil when there is none).
func oldestAddress(list []domain.Address) uuid.UUID {
	var oldest *domain.Address
	for i := range list {
		if oldest == nil || list[i].CreatedAt.Before(oldest.CreatedAt) ||
			(list[i].CreatedAt.Equal(oldest.CreatedAt) && list[i].ID.String() < oldest.ID.String()) {
			oldest = &list[i]
		}
	}
	if oldest == nil {
		return uuid.Nil
	}
	return oldest.ID
}
