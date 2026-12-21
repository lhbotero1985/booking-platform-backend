package domain

import (
	"time"

	"github.com/google/uuid"
)

// SweepStatus is the state of a sweep.
type SweepStatus string

// Sweep states.
const (
	SweepRunning SweepStatus = "RUNNING"
	SweepDone    SweepStatus = "DONE"
	SweepFailed  SweepStatus = "FAILED"
)

// SweepTrigger is who started a sweep.
type SweepTrigger string

// Sweep triggers (D5).
const (
	TriggerScheduled SweepTrigger = "SCHEDULED"
	TriggerManual    SweepTrigger = "MANUAL"
	// TriggerDetails is the daily run that only details pending places (no search): Google caps
	// Place Details per day, so a weekly sweep alone would take months to detail a city.
	TriggerDetails SweepTrigger = "DETAILS"
)

// Sweep is one search of the cities on Google Places.
type Sweep struct {
	ID          uuid.UUID
	Trigger     SweepTrigger
	Status      SweepStatus
	Cities      []string
	StartedAt   time.Time
	FinishedAt  *time.Time
	StartedBy   *uuid.UUID
	SearchCalls int // Text Search with only IDs: free
	DetailCalls int // Place Details Enterprise: billed past the free cap
	Found       int // places the search returned (with repeats across categories)
	NewPlaces   int
	Detailed    int
	Pending     int // places left without details by the budget
	CostMicros  int64
	Error       string
}

// Billing of Google Places (verified 2026-12-21, docs/plan/prospecting-plan.md).
const (
	// DetailsPriceMicros is the price of one Place Details Enterprise call (20 USD per 1,000).
	DetailsPriceMicros int64 = 20_000
	// DetailsFreePerMonth are the free Place Details Enterprise calls of each month.
	DetailsFreePerMonth = 1000
)

// MonthCostMicros is the estimated cost of the details calls of a month.
func MonthCostMicros(detailCalls int) int64 {
	return int64(max(0, detailCalls-DetailsFreePerMonth)) * DetailsPriceMicros
}

// DetailsAllowed is how many more details calls fit this month in the budget, given the calls
// already made.
func DetailsAllowed(callsThisMonth int, budgetMicros int64) int {
	free := max(0, DetailsFreePerMonth-callsThisMonth)
	spent := MonthCostMicros(callsThisMonth)
	paid := int((budgetMicros - spent) / DetailsPriceMicros)
	return free + max(0, paid)
}

// SweepWeekday and SweepHour are when the weekly sweep starts, in Bogota time (D5).
const (
	SweepWeekday = time.Monday
	SweepHour    = 6
)

// DetailsHour is when the daily details run starts, in Bogota time (after the weekly sweep).
const DetailsHour = 7

// DailySlot is the start of the current daily details slot at now: the last 07:00 in loc.
func DailySlot(now time.Time, loc *time.Location) time.Time {
	t := now.In(loc)
	slot := time.Date(t.Year(), t.Month(), t.Day(), DetailsHour, 0, 0, 0, loc)
	if slot.After(t) {
		slot = slot.AddDate(0, 0, -1)
	}
	return slot
}

// WeeklySlot is the start of the current weekly slot at now: the last Monday 06:00 in loc.
func WeeklySlot(now time.Time, loc *time.Location) time.Time {
	t := now.In(loc)
	days := (int(t.Weekday()) - int(SweepWeekday) + 7) % 7
	slot := time.Date(t.Year(), t.Month(), t.Day()-days, SweepHour, 0, 0, 0, loc)
	if slot.After(t) {
		slot = slot.AddDate(0, 0, -7)
	}
	return slot
}
