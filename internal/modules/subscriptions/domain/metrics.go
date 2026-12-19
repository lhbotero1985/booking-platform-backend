package domain

// The current picture of the subscriptions for the administrator's metrics (ADR-0027).

import (
	"sort"
	"time"

	"github.com/google/uuid"
)

// Windows of the snapshot.
const (
	// SoonWindow: demos ending and businesses to be deleted within it are listed.
	SoonWindow = 7 * 24 * time.Hour
	// ExpectedWindow: the renewals expected within it are added up.
	ExpectedWindow = 30 * 24 * time.Hour
)

// PlanCount counts the live subscriptions (ACTIVE or PAST_DUE) of one plan.
type PlanCount struct {
	Key, Name                 string
	Monthly, Annual, Courtesy int
	// Free: on Booka Gratis (phase PG); only the free plan has them.
	Free int
}

// Recurring is the recurring revenue of one currency, in minor units. MRR counts the ACTIVE
// paid subscriptions at the current price of their plan (an annual one as a twelfth);
// PastDueMRR the ones whose renewal failed (at risk).
type Recurring struct {
	Currency                string
	Paying                  int
	MRR, PastDueMRR         int64
	ExpectedNext30Days      int64
	OutstandingCredit       int64
	monthlySum, annualSum   int64
	pastMonthly, pastAnnual int64
}

// ARR is the annual recurring revenue (12 × MRR).
func (r Recurring) ARR() int64 { return 12 * r.MRR }

// ARPA is the average MRR per paying business (0 without any).
func (r Recurring) ARPA() int64 {
	if r.Paying == 0 {
		return 0
	}
	return r.MRR / int64(r.Paying)
}

// PurgeCandidate is a business whose data will be deleted (ADR-0025).
type PurgeCandidate struct {
	BusinessID uuid.UUID
	Status     Status
	// PurgeAt is the earliest deletion: the end of the retention, and at least DeletionNoticeLead
	// after the notice (now, if it was not sent yet).
	PurgeAt time.Time
}

// Snapshot is the picture of every subscription at an instant.
type Snapshot struct {
	Total    int
	ByStatus map[Status]int
	// UpToDate: ACTIVE with a paid period ("al día"); Courtesy: ACTIVE without one, not on Booka
	// Gratis; Free: on Booka Gratis (phase PG).
	UpToDate, Courtesy   int
	Free                 int
	TrialsEndingSoon     int
	CancelingAtPeriodEnd int
	// InRetention: EXPIRED or never paid, waiting for the deletion; PurgeSoon the ones deleted
	// within SoonWindow, the earliest first.
	InRetention int
	PurgeSoon   []PurgeCandidate
	ByPlan      []PlanCount
	Recurring   []Recurring // by currency
}

// NewSnapshot computes the snapshot of subs at now; plans are every plan (active or not).
func NewSnapshot(subs []Subscription, plans []Plan, now time.Time) Snapshot {
	byKey := map[string]Plan{}
	counts := map[string]*PlanCount{}
	rec := map[string]*Recurring{}
	recOf := func(currency string) *Recurring {
		r, ok := rec[currency]
		if !ok {
			r = &Recurring{Currency: currency}
			rec[currency] = r
		}
		return r
	}
	for _, p := range plans {
		byKey[p.Key] = p
		counts[p.Key] = &PlanCount{Key: p.Key, Name: p.Name}
		recOf(p.Currency)
	}
	out := Snapshot{ByStatus: map[Status]int{}}
	for _, st := range []Status{StatusTrialing, StatusPendingPayment, StatusActive, StatusPastDue, StatusExpired, StatusCanceled} {
		out.ByStatus[st] = 0
	}
	soon, expected := now.Add(SoonWindow), now.Add(ExpectedWindow)
	for _, s := range subs {
		out.Total++
		out.ByStatus[s.Status]++
		switch {
		case s.Status == StatusActive && s.Period != "":
			out.UpToDate++
		case s.OnFree():
			out.Free++
		case s.Status == StatusActive:
			out.Courtesy++
		case s.Status == StatusTrialing && s.TrialEndsAt != nil && s.TrialEndsAt.After(now) && !s.TrialEndsAt.After(soon):
			out.TrialsEndingSoon++
		}
		if s.Status == StatusActive && s.CancelAtPeriodEnd {
			out.CancelingAtPeriodEnd++
		}
		if c, ok := purgeCandidate(s, now); ok {
			out.InRetention++
			if !c.PurgeAt.After(soon) {
				out.PurgeSoon = append(out.PurgeSoon, c)
			}
		}
		plan, ok := byKey[s.PlanKey]
		if !ok {
			continue
		}
		if s.Credit > 0 {
			recOf(plan.Currency).OutstandingCredit += s.Credit
		}
		live := s.Status == StatusActive || s.Status == StatusPastDue
		if !live {
			continue
		}
		c := counts[plan.Key]
		if s.OnFree() {
			c.Free++
			continue
		}
		switch s.Period {
		case PeriodMonthly:
			c.Monthly++
		case PeriodAnnual:
			c.Annual++
		default:
			c.Courtesy++
			continue
		}
		r := recOf(plan.Currency)
		price := plan.Price(s.Period)
		if s.Status == StatusActive {
			r.Paying++
			if s.Period == PeriodAnnual {
				r.annualSum += price
			} else {
				r.monthlySum += price
			}
			if !s.CancelAtPeriodEnd && s.PeriodEnd != nil && !s.PeriodEnd.After(expected) {
				r.ExpectedNext30Days += s.RenewalQuote(plan).Amount
			}
		} else { // PAST_DUE: the retries are still expected
			if s.Period == PeriodAnnual {
				r.pastAnnual += price
			} else {
				r.pastMonthly += price
			}
			if s.NextChargeAt != nil && !s.NextChargeAt.After(expected) {
				r.ExpectedNext30Days += s.RenewalQuote(plan).Amount
			}
		}
	}
	sort.Slice(out.PurgeSoon, func(i, j int) bool {
		a, b := out.PurgeSoon[i], out.PurgeSoon[j]
		return a.PurgeAt.Before(b.PurgeAt) || (a.PurgeAt.Equal(b.PurgeAt) && a.BusinessID.String() < b.BusinessID.String())
	})
	sorted := append([]Plan(nil), plans...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].SortOrder < sorted[j].SortOrder })
	for _, p := range sorted {
		out.ByPlan = append(out.ByPlan, *counts[p.Key])
	}
	for _, r := range rec {
		r.MRR = r.monthlySum + r.annualSum/12
		r.PastDueMRR = r.pastMonthly + r.pastAnnual/12
		out.Recurring = append(out.Recurring, *r)
	}
	sort.Slice(out.Recurring, func(i, j int) bool { return out.Recurring[i].Currency < out.Recurring[j].Currency })
	return out
}

func purgeCandidate(s Subscription, now time.Time) (PurgeCandidate, bool) {
	deadline := s.RetentionDeadline()
	if deadline == nil {
		return PurgeCandidate{}, false
	}
	at := *deadline
	notice := now
	if s.DeletionNoticeAt != nil {
		notice = *s.DeletionNoticeAt
	}
	if earliest := notice.Add(DeletionNoticeLead); earliest.After(at) {
		at = earliest
	}
	return PurgeCandidate{BusinessID: s.BusinessID, Status: s.Status, PurgeAt: at}, true
}
