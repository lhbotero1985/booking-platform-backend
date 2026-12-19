package application

// What each one sees of the cards (FID-4, ADR-0043): the customer its cards in every business,
// the staff the card in the customer's file, the OWNER fixes a stamp added or missed by mistake,
// and anyone reads the program of a public business.

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	businesses "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/contract"
	catalog "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/contract"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/domain"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// AuditStampsAdjusted is the audited action of a manual adjustment.
const AuditStampsAdjusted = "loyalty.stamps_adjusted"

// Field error codes of an adjustment.
const (
	CodeInvalidDelta  = "INVALID_DELTA"
	CodeInvalidReason = "INVALID_REASON"
)

// HistoryLimit is how many movements the customer's card shows to the staff.
const HistoryLimit = 20

// Errors of the cards.
var (
	// ErrCustomerNotFound: the customer is not a customer of the business (404).
	ErrCustomerNotFound = errors.New("loyalty: customer not found")
	// ErrNoProgram: the business has no loyalty program (adjustments need one).
	ErrNoProgram = errors.New("loyalty: the business has no loyalty program")
	// ErrBusinessNotFound: no public business with that slug.
	ErrBusinessNotFound = errors.New("loyalty: business not found")
	// ErrNoStamps: the card in progress has no stamp to remove.
	ErrNoStamps = domain.ErrNoStamps
)

// Businesses is what this module reads of the businesses.
type Businesses interface {
	BusinessSummaries(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]businesses.BusinessSummary, error)
	PublicBusinessID(ctx context.Context, slug string) (uuid.UUID, error)
}

// CardsTx is the persistence of what the cards show.
type CardsTx interface {
	// CardSummaries returns the cards of these customer records (missing ones are absent).
	CardSummaries(ctx context.Context, customerIDs []uuid.UUID) ([]CardSummary, error)
	// StampHistory returns the latest movements of a card, newest first.
	StampHistory(ctx context.Context, businessID, customerID uuid.UUID, limit int) ([]Movement, error)
	// InsertManualStamp records an adjustment (delta ±1) with its reason and author.
	InsertManualStamp(ctx context.Context, businessID, customerID uuid.UUID, delta int, reason string, by uuid.UUID, now time.Time) error
}

// CardSummary is a card and its rewards by status.
type CardSummary struct {
	BusinessID, CustomerID        uuid.UUID
	Stamps, TotalStamps           int
	Available, Reserved, Redeemed int
}

// Movement is a stamp added or removed: by an appointment (AppointmentID) or by hand (Reason, By).
type Movement struct {
	ID                uuid.UUID
	Delta             int
	Reason            string
	AppointmentID, By uuid.UUID
	At                time.Time
}

// MyCard is a card of the customer: the business, its program and the services it gives free.
type MyCard struct {
	Business       businesses.BusinessSummary
	Program        domain.Program
	Card           CardSummary
	RewardServices []catalog.ServiceName
}

// MyCards returns the customer's cards in the businesses where it is a customer and that have a
// program: active, or paused while the card still has stamps or rewards. By business name.
func (s *Service) MyCards(ctx context.Context, p identity.Principal) ([]MyCard, error) {
	records, err := s.customers.CustomersOfAccount(ctx, p.UserID)
	if err != nil || len(records) == 0 {
		return []MyCard{}, err
	}
	ids := make([]uuid.UUID, len(records))
	for i, r := range records {
		ids[i] = r.CustomerID
	}
	programs := map[uuid.UUID]domain.Program{}
	cards := map[uuid.UUID]CardSummary{}
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		for _, r := range records {
			prog, ok, err := tx.ProgramByBusiness(ctx, r.BusinessID)
			if err != nil {
				return err
			}
			if ok {
				programs[r.BusinessID] = prog
			}
		}
		if len(programs) == 0 {
			return nil
		}
		sums, err := tx.CardSummaries(ctx, ids)
		for _, c := range sums {
			cards[c.CustomerID] = c
		}
		return err
	})
	if err != nil || len(programs) == 0 {
		return []MyCard{}, err
	}
	var bizIDs []uuid.UUID
	var keep []scheduling.CustomerRecord
	for _, r := range records {
		prog, ok := programs[r.BusinessID]
		c := cards[r.CustomerID]
		if ok && (prog.Active || c.Stamps > 0 || c.Available > 0 || c.Reserved > 0) {
			keep = append(keep, r)
			bizIDs = append(bizIDs, r.BusinessID)
		}
	}
	if len(keep) == 0 {
		return []MyCard{}, nil
	}
	summaries, err := s.businesses.BusinessSummaries(ctx, bizIDs)
	if err != nil {
		return nil, err
	}
	out := []MyCard{}
	for _, r := range keep {
		b, ok := summaries[r.BusinessID]
		if !ok {
			continue
		}
		prog := programs[r.BusinessID]
		names, err := s.services.ActiveServiceNames(ctx, r.BusinessID, prog.RewardServiceIDs)
		if err != nil {
			return nil, err
		}
		c := cards[r.CustomerID]
		c.BusinessID, c.CustomerID = r.BusinessID, r.CustomerID
		out = append(out, MyCard{Business: b, Program: prog, Card: c, RewardServices: names})
	}
	slicesSortByName(out)
	return out, nil
}

// CustomerCard is the card of a customer as the staff sees it; Program nil without one.
type CustomerCard struct {
	Program *domain.Program
	Card    CardSummary
	History []Movement
}

// CustomerCard returns the card of a customer of the business to its staff. Errors:
// authorization, ErrCustomerNotFound.
func (s *Service) CustomerCard(ctx context.Context, p identity.Principal, businessID, customerID uuid.UUID) (CustomerCard, error) {
	if _, err := s.identity.RequireBusinessRole(ctx, p, businessID, identity.RolesStaff...); err != nil {
		return CustomerCard{}, err
	}
	if err := s.requireCustomer(ctx, businessID, customerID); err != nil {
		return CustomerCard{}, err
	}
	var out CustomerCard
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		out, err = readCard(ctx, tx, businessID, customerID)
		return err
	})
	return out, err
}

// Adjustment adds (+1) or removes (-1) a stamp by hand, with a reason.
type Adjustment struct {
	Delta  *int
	Reason string
}

// AdjustStamps fixes a card by hand (OWNER): +1 may complete a reward; -1 only takes a stamp of
// the card in progress. Audited. Errors: authorization, ValidationError, ErrCustomerNotFound,
// ErrNoProgram, ErrNoStamps.
func (s *Service) AdjustStamps(ctx context.Context, p identity.Principal, businessID, customerID uuid.UUID, in Adjustment) (CustomerCard, error) {
	if _, err := s.identity.RequireBusinessRole(ctx, p, businessID, identity.RolesOwner...); err != nil {
		return CustomerCard{}, err
	}
	reason := strings.Join(strings.Fields(in.Reason), " ")
	var verr ValidationError
	if in.Delta == nil || (*in.Delta != 1 && *in.Delta != -1) {
		verr.add("delta", CodeInvalidDelta)
	}
	if n := utf8.RuneCountInString(reason); n < domain.MinReason || n > domain.MaxReason {
		verr.add("reason", CodeInvalidReason)
	}
	if err := verr.orNil(); err != nil {
		return CustomerCard{}, err
	}
	if err := s.requireCustomer(ctx, businessID, customerID); err != nil {
		return CustomerCard{}, err
	}
	var out CustomerCard
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		prog, ok, err := tx.ProgramByBusiness(ctx, businessID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNoProgram
		}
		now := s.clock.Now()
		card, err := tx.LockCard(ctx, businessID, customerID, now)
		if err != nil {
			return err
		}
		rewards := 0
		if *in.Delta > 0 {
			rewards = card.AddStamp(prog.StampsRequired, now)
		} else if err := card.RemoveStamp(now); err != nil {
			return err
		}
		if err := tx.SaveCard(ctx, card); err != nil {
			return err
		}
		if err := tx.InsertManualStamp(ctx, businessID, customerID, *in.Delta, reason, p.UserID, now); err != nil {
			return err
		}
		if rewards > 0 {
			if err := tx.InsertRewards(ctx, businessID, customerID, rewards, now); err != nil {
				return err
			}
		}
		e := audit.New(ctx, now, AuditStampsAdjusted, audit.Success).Actor(p.UserID).Business(businessID).
			Resource("loyalty_card", customerID.String()).Meta("delta", strconv.Itoa(*in.Delta))
		if err := tx.AppendAudit(ctx, e); err != nil {
			return err
		}
		out, err = readCard(ctx, tx, businessID, customerID)
		return err
	})
	return out, err
}

// PublicProgram is the active program of a public business, with the names of its services.
type PublicProgram struct {
	StampsRequired               int
	EarnServices, RewardServices []catalog.ServiceName
}

// PublicProgram returns the program a public business shows on its page; false when it has none
// active. ErrBusinessNotFound when no public business has that slug.
func (s *Service) PublicProgram(ctx context.Context, slug string) (PublicProgram, bool, error) {
	businessID, err := s.businesses.PublicBusinessID(ctx, slug)
	if errors.Is(err, businesses.ErrBusinessNotFound) {
		return PublicProgram{}, false, ErrBusinessNotFound
	}
	if err != nil {
		return PublicProgram{}, false, err
	}
	var (
		prog domain.Program
		ok   bool
	)
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		prog, ok, err = tx.ProgramByBusiness(ctx, businessID)
		return err
	})
	if err != nil || !ok || !prog.Active {
		return PublicProgram{}, false, err
	}
	out := PublicProgram{StampsRequired: prog.StampsRequired}
	if out.EarnServices, err = s.services.ActiveServiceNames(ctx, businessID, prog.EarnServiceIDs); err != nil {
		return PublicProgram{}, false, err
	}
	if out.RewardServices, err = s.services.ActiveServiceNames(ctx, businessID, prog.RewardServiceIDs); err != nil {
		return PublicProgram{}, false, err
	}
	return out, true, nil
}

func (s *Service) requireCustomer(ctx context.Context, businessID, customerID uuid.UUID) error {
	ok, err := s.customers.CustomerExists(ctx, businessID, customerID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrCustomerNotFound
	}
	return nil
}

// readCard reads the program, the card (empty when the customer has none) and its history.
func readCard(ctx context.Context, tx Tx, businessID, customerID uuid.UUID) (CustomerCard, error) {
	var out CustomerCard
	prog, ok, err := tx.ProgramByBusiness(ctx, businessID)
	if err != nil {
		return out, err
	}
	if ok {
		out.Program = &prog
	}
	out.Card = CardSummary{BusinessID: businessID, CustomerID: customerID}
	sums, err := tx.CardSummaries(ctx, []uuid.UUID{customerID})
	if err != nil {
		return out, err
	}
	if len(sums) == 1 {
		out.Card = sums[0]
	}
	out.History, err = tx.StampHistory(ctx, businessID, customerID, HistoryLimit)
	return out, err
}

func slicesSortByName(cards []MyCard) {
	slices.SortFunc(cards, func(a, b MyCard) int {
		if c := strings.Compare(strings.ToLower(a.Business.Name), strings.ToLower(b.Business.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.Business.ID.String(), b.Business.ID.String())
	})
}

// ProgramOf returns the business's program, active or paused; false without one. Internal: no
// principal (FID-6: the WhatsApp assistant explains the business's rule).
func (s *Service) ProgramOf(ctx context.Context, businessID uuid.UUID) (domain.Program, bool, error) {
	var (
		prog domain.Program
		ok   bool
	)
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		prog, ok, err = tx.ProgramByBusiness(ctx, businessID)
		return err
	})
	return prog, ok, err
}

// CardOf returns the card of a customer record of the business (empty when it has no stamps).
// Internal: no principal (FID-6: the WhatsApp assistant, for the customer of the number that
// writes; the caller found the record in that business).
func (s *Service) CardOf(ctx context.Context, businessID, customerID uuid.UUID) (CardSummary, error) {
	out := CardSummary{BusinessID: businessID, CustomerID: customerID}
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		sums, err := tx.CardSummaries(ctx, []uuid.UUID{customerID})
		if err != nil {
			return err
		}
		for _, c := range sums {
			if c.BusinessID == businessID {
				out = c
			}
		}
		return nil
	})
	return out, err
}
