package application

// Plans (phase 11B, ADR-0023, decisions of the user 2026-11-28): each business pays its own
// plan; a plan bounds the ACTIVE professionals of the business. The platform administrator edits
// the plans and, until payments exist, sets the plan of a business.

import (
	"context"
	"errors"
	"strconv"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Audited actions of plans.
const (
	AuditPlanUpdated = "plan.updated"
	AuditPlanChanged = "subscription.plan_changed"
)

// Errors of plans.
var (
	ErrPlanNotFound  = errors.New("subscriptions: plan not found")
	ErrPlanNameTaken = errors.New("subscriptions: another plan has that name")
	ErrPlanInactive  = errors.New("subscriptions: the plan is not offered")
	// ErrPlanNotPurchasable: the free plan (Booka Gratis) is not bought nor assigned; a business
	// gets it when its demo or paid plan ends (phase PG, PG-B3).
	ErrPlanNotPurchasable = errors.New("subscriptions: the free plan is not bought")
)

// Field error codes of plans.
const (
	CodeRequired                 = "REQUIRED"
	CodeInvalidName              = "INVALID_NAME"
	CodeInvalidPlan              = "INVALID_PLAN"
	CodeInvalidPrice             = "INVALID_PRICE"
	CodeInvalidSortOrder         = "INVALID_SORT_ORDER"
	CodeInvalidProfessionals     = "INVALID_MAX_PROFESSIONALS"
	CodeInvalidAppointments      = "INVALID_MONTHLY_APPOINTMENTS"
	CodeInvalidWhatsAppMessages  = "INVALID_WHATSAPP_MESSAGES"
	CodeInvalidAssistantMessages = "INVALID_ASSISTANT_MESSAGES"
)

// Bounds of a plan's sort order.
const (
	minPlanSortOrder = 0
	maxPlanSortOrder = 1000
)

// FieldError is a validation failure on one input field.
type FieldError struct{ Field, Code string }

// ValidationError groups every invalid field of a request.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "subscriptions: validation failed" }

func (e *ValidationError) add(field, code string) {
	e.Fields = append(e.Fields, FieldError{field, code})
}

func (e *ValidationError) orNil() error {
	if len(e.Fields) == 0 {
		return nil
	}
	return e
}

// PlanTooSmallError refuses a plan whose limit is below the business's ACTIVE professionals
// (decision of the user: the owner deactivates the extra ones first).
type PlanTooSmallError struct{ Active, Max int }

func (e *PlanTooSmallError) Error() string {
	return "subscriptions: " + strconv.Itoa(e.Active) + " active professionals do not fit in the plan (at most " +
		strconv.Itoa(e.Max) + ")"
}

// PlansTx is the persistence of plans and demos inside a transaction.
type PlansTx interface {
	// LockOwnerTrial serializes the creations of one account's businesses.
	LockOwnerTrial(ctx context.Context, ownerID uuid.UUID) error
	OwnerHadTrial(ctx context.Context, ownerID uuid.UUID) (bool, error)
	// OwnerHasPendingPayment: one of the account's businesses is PENDING_PAYMENT.
	OwnerHasPendingPayment(ctx context.Context, ownerID uuid.UUID) (bool, error)
	Plans(ctx context.Context, onlyActive bool) ([]domain.Plan, error)
	// PlanByKey returns ErrPlanNotFound when absent; forUpdate locks the row.
	PlanByKey(ctx context.Context, key string, forUpdate bool) (domain.Plan, error)
	// UpdatePlan returns ErrPlanNameTaken when another plan has the name.
	UpdatePlan(ctx context.Context, p domain.Plan) error
}

// planOf returns the plan of sub (nil without one).
func planOf(ctx context.Context, tx Tx, sub domain.Subscription, forUpdate bool) (*domain.Plan, error) {
	if sub.PlanKey == "" {
		return nil, nil
	}
	p, err := tx.PlanByKey(ctx, sub.PlanKey, forUpdate)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ActivePlans returns the plans offered, in order (public, no authentication).
func (s *Service) ActivePlans(ctx context.Context) ([]domain.Plan, error) {
	var out []domain.Plan
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		out, err = tx.Plans(ctx, true)
		return err
	})
	return out, err
}

// AllPlans returns every plan, the inactive ones too (PLATFORM_ADMIN).
func (s *Service) AllPlans(ctx context.Context, p contract.Principal) ([]domain.Plan, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return nil, err
	}
	var out []domain.Plan
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		out, err = tx.Plans(ctx, false)
		return err
	})
	return out, err
}

// PlanPatch changes a plan; nil fields are kept. SetMaxProfessionals with a nil
// MaxProfessionals makes the plan unlimited, and SetMonthlyAppointments with a nil
// MonthlyAppointments makes its appointments unlimited. The key and the currency never change,
// nor the prices of the free plan (both stay 0).
type PlanPatch struct {
	Name                   *string
	SetMaxProfessionals    bool
	MaxProfessionals       *int
	MonthlyPrice           *int64
	AnnualPrice            *int64
	SortOrder              *int
	Active                 *bool
	SetMonthlyAppointments bool
	MonthlyAppointments    *int
	WhatsAppMessages       *int
	AssistantMessages      *int
	PoweredByBooka         *bool
}

// UpdatePlan edits a plan (PLATFORM_ADMIN). A new price applies to the next charges; a lower
// limit does not deactivate professionals, it only refuses new ones; an inactive plan is no
// longer offered but its businesses keep it. ErrPlanNotFound, ErrPlanNameTaken.
func (s *Service) UpdatePlan(ctx context.Context, p contract.Principal, key string, in PlanPatch) (domain.Plan, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return domain.Plan{}, err
	}
	var verr ValidationError
	var name string
	if in.Name != nil {
		n, err := domain.ParsePlanName(*in.Name)
		if err != nil {
			verr.add("name", required(*in.Name, CodeInvalidName))
		}
		name = n
	}
	if in.SetMaxProfessionals && !domain.ValidPlanLimit(in.MaxProfessionals) {
		verr.add("maxProfessionals", CodeInvalidProfessionals)
	}
	// 0 is checked against the plan: only the free plan has it (and only it).
	if in.MonthlyPrice != nil && *in.MonthlyPrice != 0 && !domain.ValidMonthlyPrice(*in.MonthlyPrice) {
		verr.add("monthlyPrice", CodeInvalidPrice)
	}
	if in.AnnualPrice != nil && *in.AnnualPrice != 0 && !domain.ValidAnnualPrice(*in.AnnualPrice) {
		verr.add("annualPrice", CodeInvalidPrice)
	}
	if in.SortOrder != nil && (*in.SortOrder < minPlanSortOrder || *in.SortOrder > maxPlanSortOrder) {
		verr.add("sortOrder", CodeInvalidSortOrder)
	}
	if in.SetMonthlyAppointments && !domain.ValidMonthlyAppointments(in.MonthlyAppointments) {
		verr.add("monthlyAppointments", CodeInvalidAppointments)
	}
	if in.WhatsAppMessages != nil && !domain.ValidWhatsAppMessages(*in.WhatsAppMessages) {
		verr.add("whatsappMessages", CodeInvalidWhatsAppMessages)
	}
	if in.AssistantMessages != nil && !domain.ValidAssistantMessages(*in.AssistantMessages) {
		verr.add("assistantMessages", CodeInvalidAssistantMessages)
	}
	if err := verr.orNil(); err != nil {
		return domain.Plan{}, err
	}
	if !domain.IsPlanKey(key) {
		return domain.Plan{}, ErrPlanNotFound
	}
	var out domain.Plan
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		plan, err := tx.PlanByKey(ctx, key, true)
		if err != nil {
			return err
		}
		// The free plan keeps both prices at 0; a paid plan never gets 0.
		var price ValidationError
		if in.MonthlyPrice != nil && (*in.MonthlyPrice == 0) != plan.Free() {
			price.add("monthlyPrice", CodeInvalidPrice)
		}
		if in.AnnualPrice != nil && (*in.AnnualPrice == 0) != plan.Free() {
			price.add("annualPrice", CodeInvalidPrice)
		}
		if err := price.orNil(); err != nil {
			return err
		}
		var changed []string
		if in.Name != nil && name != plan.Name {
			plan.Name, changed = name, append(changed, "name")
		}
		if in.SetMaxProfessionals && !sameLimit(plan.MaxProfessionals, in.MaxProfessionals) {
			plan.MaxProfessionals, changed = copyInt(in.MaxProfessionals), append(changed, "maxProfessionals")
		}
		if in.MonthlyPrice != nil && *in.MonthlyPrice != plan.MonthlyPrice {
			plan.MonthlyPrice, changed = *in.MonthlyPrice, append(changed, "monthlyPrice")
		}
		if in.AnnualPrice != nil && *in.AnnualPrice != plan.AnnualPrice {
			plan.AnnualPrice, changed = *in.AnnualPrice, append(changed, "annualPrice")
		}
		if in.SortOrder != nil && *in.SortOrder != plan.SortOrder {
			plan.SortOrder, changed = *in.SortOrder, append(changed, "sortOrder")
		}
		if in.Active != nil && *in.Active != plan.Active {
			plan.Active, changed = *in.Active, append(changed, "active")
		}
		if in.SetMonthlyAppointments && !sameLimit(plan.MonthlyAppointments, in.MonthlyAppointments) {
			plan.MonthlyAppointments, changed = copyInt(in.MonthlyAppointments), append(changed, "monthlyAppointments")
		}
		if in.WhatsAppMessages != nil && *in.WhatsAppMessages != plan.WhatsAppMessages {
			plan.WhatsAppMessages, changed = *in.WhatsAppMessages, append(changed, "whatsappMessages")
		}
		if in.AssistantMessages != nil && *in.AssistantMessages != plan.AssistantMessages {
			plan.AssistantMessages, changed = *in.AssistantMessages, append(changed, "assistantMessages")
		}
		if in.PoweredByBooka != nil && *in.PoweredByBooka != plan.PoweredByBooka {
			plan.PoweredByBooka, changed = *in.PoweredByBooka, append(changed, "poweredByBooka")
		}
		out = plan
		if len(changed) == 0 {
			return nil
		}
		plan.UpdatedAt = s.clock.Now()
		out = plan
		if err := tx.UpdatePlan(ctx, plan); err != nil {
			return err
		}
		e := audit.New(ctx, plan.UpdatedAt, AuditPlanUpdated, audit.Success).Actor(p.UserID).Resource("plan", key)
		for _, f := range changed {
			e.Meta("changed_"+f, "true")
		}
		return tx.AppendAudit(ctx, e)
	})
	return out, err
}

func sameLimit(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func copyInt(n *int) *int {
	if n == nil {
		return nil
	}
	v := *n
	return &v
}

// LockProfessionalLimit implements contract.ProfessionalLimits: it locks the business's
// subscription in the caller's transaction and returns the limit of its plan (the demo's one
// without a plan; unlimited without a subscription).
func (s *Service) LockProfessionalLimit(ctx context.Context, businessID uuid.UUID) (subscriptions.Limit, error) {
	var out subscriptions.Limit
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		sub, err := tx.SubscriptionByBusiness(ctx, businessID, true)
		if errors.Is(err, ErrNotFound) {
			out = subscriptions.Limit{Unlimited: true}
			return nil
		}
		if err != nil {
			return err
		}
		plan, err := planOf(ctx, tx, sub, false)
		if err != nil {
			return err
		}
		l := domain.LimitOf(plan)
		out = subscriptions.Limit{Max: l.Max, Unlimited: l.Unlimited}
		return nil
	})
	return out, err
}

// ChangePlan sets the plan of a business (PLATFORM_ADMIN until payments exist; ADR-0023). The
// plan must be offered and the business's ACTIVE professionals must fit in it
// (*PlanTooSmallError). The status does not change. The free plan is not assigned here
// (ErrPlanNotPurchasable). ErrNotFound, ErrPlanNotFound, ErrPlanInactive.
func (s *Service) ChangePlan(ctx context.Context, p contract.Principal, businessID uuid.UUID, key string) (domain.Subscription, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return domain.Subscription{}, err
	}
	if !domain.IsPlanKey(key) {
		v := &ValidationError{}
		v.add("plan", required(key, CodeInvalidPlan))
		return domain.Subscription{}, v
	}
	var sub domain.Subscription
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		var err error
		if sub, err = tx.SubscriptionByBusiness(ctx, businessID, true); err != nil {
			return err
		}
		plan, err := tx.PlanByKey(ctx, key, false)
		if err != nil {
			return err
		}
		if plan.Free() {
			return ErrPlanNotPurchasable
		}
		if !plan.Active {
			return ErrPlanInactive
		}
		if s.counter != nil {
			active, err := s.counter.ActiveProfessionals(ctx, businessID)
			if err != nil {
				return err
			}
			if l := domain.LimitOf(&plan); !l.Fits(active) {
				return &PlanTooSmallError{Active: active, Max: l.Max}
			}
		}
		now := s.clock.Now()
		if !sub.SetPlan(key, now) {
			return nil
		}
		if err := tx.UpdateSubscription(ctx, sub); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.New(ctx, now, AuditPlanChanged, audit.Success).Actor(p.UserID).
			Business(businessID).Resource("subscription", businessID.String()).Meta("plan", key))
	})
	return sub, err
}

func required(raw, code string) string {
	if raw == "" {
		return CodeRequired
	}
	return code
}

// FeaturesOf implements contract.PlanFeatures: what the plan of a business includes (everything,
// as in the demo, without a plan or without a subscription).
func (s *Service) FeaturesOf(ctx context.Context, businessID uuid.UUID) (subscriptions.Features, error) {
	var f domain.Features
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		sub, err := tx.SubscriptionByBusiness(ctx, businessID, false)
		if errors.Is(err, ErrNotFound) {
			f = domain.FeaturesOf(nil)
			return nil
		}
		if err != nil {
			return err
		}
		plan, err := planOf(ctx, tx, sub, false)
		if err != nil {
			return err
		}
		f = domain.FeaturesOf(plan)
		return nil
	})
	return subscriptions.Features{
		MonthlyAppointments: f.MonthlyAppointments, WhatsAppMessages: f.WhatsAppMessages,
		AssistantMessages: f.AssistantMessages, PoweredByBooka: f.PoweredByBooka,
	}, err
}
