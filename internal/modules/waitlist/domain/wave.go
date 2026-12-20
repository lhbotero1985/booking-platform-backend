package domain

import (
	"time"

	"github.com/google/uuid"
)

// WaveSize is how many customers are told at once of the free times of a day (D1).
const WaveSize = 3

// WaveWait is how long a wave waits before the next customers are told.
const WaveWait = 30 * time.Minute

// Slot is a free start with a professional.
type Slot struct {
	ProfessionalID uuid.UUID
	Start          time.Time
}

// Offer is a free time offered to an entry (at most once per entry, professional and start).
type Offer struct {
	ID, BusinessID, EntryID, ProfessionalID uuid.UUID
	Start, CreatedAt                        time.Time
}

// Open tells whether the offer still holds its place in the wave: told less than WaveWait ago.
func (o Offer) Open(now time.Time) bool { return now.Sub(o.CreatedAt) < WaveWait }

// Waiting is an active entry with the free times that fit it and were not offered to it yet,
// earliest first.
type Waiting struct {
	Entry Entry
	Slots []Slot
}

// PlanWave picks who is told now (D1): entries in their order of arrival, at most WaveSize open
// offers per day counting open (the number already open on each day), one offer per entry, its
// earliest free time. waitingMore reports whether someone with a free time had to wait for the
// next wave.
func PlanWave(waiting []Waiting, open map[time.Time]int) (picked []Candidate, waitingMore bool) {
	used := make(map[time.Time]int, len(open))
	for d, n := range open {
		used[d] = n
	}
	for _, w := range waiting {
		if len(w.Slots) == 0 {
			continue
		}
		if used[w.Entry.Date] >= WaveSize {
			waitingMore = true
			continue
		}
		used[w.Entry.Date]++
		picked = append(picked, Candidate{Entry: w.Entry, Slot: w.Slots[0]})
	}
	return picked, waitingMore
}

// Candidate is an entry and the free time it is offered.
type Candidate struct {
	Entry Entry
	Slot  Slot
}
