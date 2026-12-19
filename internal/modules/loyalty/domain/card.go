package domain

import (
	"time"

	"github.com/google/uuid"
)

// Card is the stamp card of a customer in a business: Stamps of the card in progress and
// TotalStamps ever added. A card never expires (D3).
type Card struct {
	BusinessID, CustomerID uuid.UUID
	Stamps, TotalStamps    int
	CreatedAt, UpdatedAt   time.Time
}

// AddStamp adds a stamp and returns how many rewards it completes with required stamps each
// (0 or 1); the card starts again after each one.
func (c *Card) AddStamp(required int, now time.Time) int {
	c.Stamps++
	c.TotalStamps++
	c.UpdatedAt = now
	return c.Settle(required, now)
}

// Settle turns the stamps that reach required into rewards (several when the program lowered
// its required stamps) and returns how many.
func (c *Card) Settle(required int, now time.Time) int {
	if required < MinStamps {
		return 0
	}
	n := c.Stamps / required
	if n > 0 {
		c.Stamps -= n * required
		c.UpdatedAt = now
	}
	return n
}
