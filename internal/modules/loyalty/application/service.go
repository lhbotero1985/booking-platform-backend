// Package application holds the loyalty use cases (ADR-0043): the OWNER configures the stamp card
// of the business (FID-1); its staff reads it.
//
// Rules (enforced by depguard): may import domain, the identity and catalog contracts and platform
// packages; no HTTP, database drivers or River.
package application

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	catalog "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/contract"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	loyalty "github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/domain"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// Audited actions.
const (
	AuditProgramCreated = "loyalty.program_created"
	AuditProgramUpdated = "loyalty.program_updated"
)

// Field error codes.
const (
	CodeRequired       = "REQUIRED"
	CodeInvalidStamps  = "INVALID_STAMPS_REQUIRED"
	CodeInvalidList    = "INVALID_SERVICES"
	CodeUnknownService = "SERVICE_NOT_FOUND"
)

// FieldError is a validation failure on one input field.
type FieldError struct{ Field, Code string }

// ValidationError groups every invalid field of a request.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for _, f := range e.Fields {
		parts = append(parts, f.Field+":"+f.Code)
	}
	return "loyalty: validation failed (" + strings.Join(parts, ", ") + ")"
}

func (e *ValidationError) add(field, code string) {
	e.Fields = append(e.Fields, FieldError{field, code})
}

func (e *ValidationError) orNil() error {
	if len(e.Fields) == 0 {
		return nil
	}
	return e
}

// Store runs a unit of work in a transaction.
type Store interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error
}

// Tx is the persistence available inside a transaction (always scoped by business).
type Tx interface {
	// ProgramByBusiness returns the program of the business; false when it has none.
	ProgramByBusiness(ctx context.Context, businessID uuid.UUID) (domain.Program, bool, error)
	// SaveProgram creates or replaces the program with its lists of services.
	SaveProgram(ctx context.Context, p domain.Program) error
	AppendAudit(ctx context.Context, e *audit.Entry) error
	StampsTx
	CardsTx
	MetricsTx
}

// Identity is what this module needs from the identity contract.
type Identity interface {
	RequireBusinessRole(ctx context.Context, p identity.Principal, businessID uuid.UUID, allowed ...identity.Role) (identity.Role, error)
}

// Service implements the loyalty use cases.
type Service struct {
	store      Store
	identity   Identity
	services   catalog.Services
	customers  scheduling.CustomerDirectory
	businesses Businesses
	clock      clock.Clock
	// rewards hears of the rewards completed appointments earn (FID-5); nil: nobody.
	rewards loyalty.RewardListener
}

// SetRewardListener links who is told of each reward a completed appointment earns (FID-5: the
// notifications). Wiring only, before serving.
func (s *Service) SetRewardListener(l loyalty.RewardListener) { s.rewards = l }

// Deps are the persistence and the contracts of other modules the use cases need.
type Deps struct {
	Store      Store
	Identity   Identity
	Services   catalog.Services
	Customers  scheduling.CustomerDirectory
	Businesses Businesses
	Clock      clock.Clock // nil: the system clock
}

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	return &Service{store: d.Store, identity: d.Identity, services: d.Services, customers: d.Customers, businesses: d.Businesses, clock: d.Clock}
}

// ServiceSet is a list of services in a request: Set false = absent; IDs nil = every service;
// Invalid = present but not a list of ids.
type ServiceSet struct {
	Set, Invalid bool
	IDs          []uuid.UUID
}

// ProgramInput replaces the program of a business (every field is required).
type ProgramInput struct {
	StampsRequired *int
	Active         *bool
	Earn, Reward   ServiceSet
}

// GetProgram returns the program of the business to its staff; false when it has none.
func (s *Service) GetProgram(ctx context.Context, p identity.Principal, businessID uuid.UUID) (domain.Program, bool, error) {
	if _, err := s.identity.RequireBusinessRole(ctx, p, businessID, identity.RolesStaff...); err != nil {
		return domain.Program{}, false, err
	}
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

// PutProgram creates or replaces the program of the business (OWNER); audited with the changed
// fields. Stamps and rewards already earned are kept whatever changes; a lower number of stamps
// turns the cards that reach it into rewards (FID-2).
func (s *Service) PutProgram(ctx context.Context, p identity.Principal, businessID uuid.UUID, in ProgramInput) (domain.Program, error) {
	if _, err := s.identity.RequireBusinessRole(ctx, p, businessID, identity.RolesOwner...); err != nil {
		return domain.Program{}, err
	}
	if err := validateProgram(in); err != nil {
		return domain.Program{}, err
	}
	if err := s.checkServices(ctx, businessID, in); err != nil {
		return domain.Program{}, err
	}
	now := s.clock.Now()
	var prog domain.Program
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		old, exists, err := tx.ProgramByBusiness(ctx, businessID)
		if err != nil {
			return err
		}
		prog = old
		if !exists {
			prog = domain.Program{BusinessID: businessID, CreatedAt: now}
		}
		prog.StampsRequired = *in.StampsRequired
		prog.EarnServiceIDs, prog.RewardServiceIDs = sorted(in.Earn.IDs), sorted(in.Reward.IDs)
		prog.SetActive(*in.Active, now)
		fields := changed(old, prog, exists)
		if exists && len(fields) == 0 {
			return nil
		}
		prog.UpdatedAt = now
		if err := tx.SaveProgram(ctx, prog); err != nil {
			return err
		}
		// A lower number of stamps turns the cards that reach it into rewards at once.
		if exists && prog.StampsRequired < old.StampsRequired {
			if err := settleCards(ctx, tx, prog, now); err != nil {
				return err
			}
		}
		action := AuditProgramUpdated
		if !exists {
			action = AuditProgramCreated
		}
		e := audit.New(ctx, now, action, audit.Success).Actor(p.UserID).Business(businessID).Resource("loyalty_program", businessID.String()).
			Meta("fields", strings.Join(fields, ","))
		return tx.AppendAudit(ctx, e)
	})
	if err != nil {
		return domain.Program{}, err
	}
	return prog, nil
}

// validateProgram reports every missing or invalid field.
func validateProgram(in ProgramInput) error {
	var verr ValidationError
	switch {
	case in.StampsRequired == nil:
		verr.add("stampsRequired", CodeRequired)
	case domain.ValidateStamps(*in.StampsRequired) != nil:
		verr.add("stampsRequired", CodeInvalidStamps)
	}
	if in.Active == nil {
		verr.add("active", CodeRequired)
	}
	for field, set := range map[string]ServiceSet{"earnServiceIds": in.Earn, "rewardServiceIds": in.Reward} {
		switch {
		case !set.Set:
			verr.add(field, CodeRequired)
		case set.Invalid || domain.ValidateServices(set.IDs) != nil:
			verr.add(field, CodeInvalidList)
		}
	}
	slices.SortFunc(verr.Fields, func(a, b FieldError) int { return strings.Compare(a.Field, b.Field) })
	return verr.orNil()
}

// checkServices rejects ids that are not services of the business.
func (s *Service) checkServices(ctx context.Context, businessID uuid.UUID, in ProgramInput) error {
	ids := slices.Concat(in.Earn.IDs, in.Reward.IDs)
	if len(ids) == 0 {
		return nil
	}
	exists, err := s.services.ExistingServices(ctx, businessID, ids)
	if err != nil {
		return err
	}
	var verr ValidationError
	for field, set := range map[string][]uuid.UUID{"earnServiceIds": in.Earn.IDs, "rewardServiceIds": in.Reward.IDs} {
		for _, id := range set {
			if !exists[id] {
				verr.add(field, CodeUnknownService)
				break
			}
		}
	}
	slices.SortFunc(verr.Fields, func(a, b FieldError) int { return strings.Compare(a.Field, b.Field) })
	return verr.orNil()
}

// changed lists the fields that differ (every field for a new program).
func changed(old, cur domain.Program, exists bool) []string {
	if !exists {
		return []string{"active", "earnServiceIds", "rewardServiceIds", "stampsRequired"}
	}
	var out []string
	if old.Active != cur.Active {
		out = append(out, "active")
	}
	if !sameSet(old.EarnServiceIDs, cur.EarnServiceIDs) {
		out = append(out, "earnServiceIds")
	}
	if !sameSet(old.RewardServiceIDs, cur.RewardServiceIDs) {
		out = append(out, "rewardServiceIds")
	}
	if old.StampsRequired != cur.StampsRequired {
		out = append(out, "stampsRequired")
	}
	return out
}

// sameSet compares two sorted lists where nil (every service) differs from any list.
func sameSet(a, b []uuid.UUID) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	return slices.Equal(a, b)
}

// sorted returns a sorted copy (nil stays nil: every service).
func sorted(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return nil
	}
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return out
}
