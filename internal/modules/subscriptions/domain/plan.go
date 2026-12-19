package domain

// Plans (phase 11B, ADR-0023, decisions of the user 2026-11-28): each business pays its own plan,
// monthly or annual (20% below twelve months); a plan bounds the ACTIVE professionals of the
// business. The platform administrator edits the plans; a plan is never deleted.
//
// Each plan also says what it includes per calendar month (phase PG, docs/plan/free-plan.md,
// ADR-0042): online appointments, WhatsApp notices sent by Booka, customer messages answered by
// the assistant, and the "Hecho con Booka" mark. "Booka Gratis" is the free plan: both prices at 0.

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// TrialMaxProfessionals bounds the ACTIVE professionals of a business without a plan (demo or
// pending payment): like Booka Pro, so a team can try the platform.
const TrialMaxProfessionals = 5

// What a business without a plan (demo or pending payment) includes per month: everything
// (decision D5 of the user), with these caps.
const (
	TrialWhatsAppMessages  = 500
	TrialAssistantMessages = 100
)

// Bounds of the plans.
const (
	MaxPlanProfessionals = 10000
	MaxMonthlyPrice      = 100_000_000_000
	MaxAnnualPrice       = 1_000_000_000_000
	// MaxMonthlyAppointments, MaxWhatsAppMessages and MaxAssistantMessages bound what a plan includes.
	MaxMonthlyAppointments = 100_000
	MaxWhatsAppMessages    = 100_000
	MaxAssistantMessages   = 1_000_000
)

// Errors of plans.
var (
	ErrInvalidPlanName  = errors.New("subscriptions: invalid plan name")
	ErrInvalidPlanLimit = errors.New("subscriptions: invalid professionals limit")
	ErrInvalidPrice     = errors.New("subscriptions: invalid price")
)

var planKey = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Plan is an entry of the list of plans.
type Plan struct {
	Key              string // stable ("solo", "pro", "premium")
	Name             string
	MaxProfessionals *int // nil: unlimited
	MonthlyPrice     int64
	AnnualPrice      int64 // minor units of Currency
	Currency         string
	SortOrder        int
	Active           bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
	// MonthlyAppointments bounds the online appointments of a month (nil: unlimited).
	MonthlyAppointments *int
	// WhatsAppMessages caps the WhatsApp notices Booka sends for the business in a month (0: emails
	// only; past the cap the notices go by email).
	WhatsAppMessages int
	// AssistantMessages caps the customer messages the assistant answers in a month (0: no
	// assistant); a voice note counts one per started 30 seconds.
	AssistantMessages int
	// PoweredByBooka shows "Hecho con Booka" on the business's public page.
	PoweredByBooka bool
}

// Free tells whether the plan costs nothing (Booka Gratis): it is never bought nor renewed.
func (p Plan) Free() bool { return p.MonthlyPrice == 0 && p.AnnualPrice == 0 }

// IsPlanKey tells whether k is a well-formed plan key.
func IsPlanKey(k string) bool { return len(k) >= 2 && len(k) <= 40 && planKey.MatchString(k) }

// ParsePlanName validates the name of a plan (2 to 60 characters).
func ParsePlanName(raw string) (string, error) {
	n := strings.Join(strings.Fields(raw), " ")
	if c := utf8.RuneCountInString(n); c < 2 || c > 60 {
		return "", ErrInvalidPlanName
	}
	return n, nil
}

// ValidPlanLimit tells whether n is a valid professionals limit (nil is unlimited).
func ValidPlanLimit(n *int) bool { return n == nil || (*n >= 1 && *n <= MaxPlanProfessionals) }

// ValidMonthlyPrice and ValidAnnualPrice check a price in minor units.
func ValidMonthlyPrice(p int64) bool { return p >= 1 && p <= MaxMonthlyPrice }

// ValidAnnualPrice checks an annual price in minor units.
func ValidAnnualPrice(p int64) bool { return p >= 1 && p <= MaxAnnualPrice }

// ValidMonthlyAppointments checks the online appointments per month of a plan (nil: unlimited).
func ValidMonthlyAppointments(n *int) bool {
	return n == nil || (*n >= 1 && *n <= MaxMonthlyAppointments)
}

// ValidWhatsAppMessages checks the WhatsApp notices per month of a plan.
func ValidWhatsAppMessages(n int) bool { return n >= 0 && n <= MaxWhatsAppMessages }

// ValidAssistantMessages checks the assistant messages per month of a plan.
func ValidAssistantMessages(n int) bool { return n >= 0 && n <= MaxAssistantMessages }

// Features is what a business gets from its plan.
type Features struct {
	MonthlyAppointments *int // nil: unlimited
	WhatsAppMessages    int
	AssistantMessages   int
	PoweredByBooka      bool
}

// FeaturesOf is what a plan includes; nil (no plan: demo or pending payment) includes
// everything, with the trial caps.
func FeaturesOf(p *Plan) Features {
	if p == nil {
		return Features{WhatsAppMessages: TrialWhatsAppMessages, AssistantMessages: TrialAssistantMessages}
	}
	var appts *int
	if p.MonthlyAppointments != nil {
		n := *p.MonthlyAppointments
		appts = &n
	}
	return Features{
		MonthlyAppointments: appts, WhatsAppMessages: p.WhatsAppMessages,
		AssistantMessages: p.AssistantMessages, PoweredByBooka: p.PoweredByBooka,
	}
}

// Limit is how many ACTIVE professionals a business may have.
type Limit struct {
	Max       int
	Unlimited bool
}

// Allows tells whether a business with active professionals may have one more.
func (l Limit) Allows(active int) bool { return l.Unlimited || active < l.Max }

// Fits tells whether active professionals fit in the limit.
func (l Limit) Fits(active int) bool { return l.Unlimited || active <= l.Max }

// LimitOf is the limit of a plan; nil (no plan: demo or pending payment) is
// TrialMaxProfessionals.
func LimitOf(p *Plan) Limit {
	switch {
	case p == nil:
		return Limit{Max: TrialMaxProfessionals}
	case p.MaxProfessionals == nil:
		return Limit{Unlimited: true}
	default:
		return Limit{Max: *p.MaxProfessionals}
	}
}
