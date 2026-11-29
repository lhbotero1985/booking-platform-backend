package domain

// The spend of the acquisition of businesses (task M3, ADR-0028): what the platform spent in a
// month through a channel, in one currency. With the first payments it gives the CAC.

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// MaxSpendMinor bounds an amount (minor units), as the column does.
const MaxSpendMinor = 100_000_000_000_000

// MaxSpendNote bounds the note of a spend entry (characters).
const MaxSpendNote = 200

// Spend errors.
var (
	ErrInvalidMonth    = errors.New("subscriptions: month must be YYYY-MM")
	ErrInvalidAmount   = errors.New("subscriptions: amount out of range")
	ErrInvalidCurrency = errors.New("subscriptions: currency must be ISO 4217")
	ErrInvalidNote     = errors.New("subscriptions: note too long")
)

// Spend is what was spent in a month (its first day, UTC) through a channel, in one currency.
type Spend struct {
	ID                   uuid.UUID
	Month                time.Time
	Channel, Currency    string
	Amount               int64
	Note                 string
	CreatedAt, UpdatedAt time.Time
}

// MonthLabel is the month as YYYY-MM.
func (s Spend) MonthLabel() string { return s.Month.Format(monthLayout) }

const monthLayout = "2006-01"

// ParseMonth reads YYYY-MM as its first day (UTC).
func ParseMonth(s string) (time.Time, error) {
	t, err := time.Parse(monthLayout, s)
	if err != nil {
		return time.Time{}, ErrInvalidMonth
	}
	return t, nil
}

// ValidSpendAmount tells whether an amount (minor units) may be recorded: 0 (nothing spent) to
// MaxSpendMinor.
func ValidSpendAmount(a int64) bool { return a >= 0 && a <= MaxSpendMinor }

// ParseCurrency reads an ISO 4217 code (three letters, any case).
func ParseCurrency(s string) (string, error) {
	c := strings.ToUpper(strings.TrimSpace(s))
	if len(c) != 3 {
		return "", ErrInvalidCurrency
	}
	for _, r := range c {
		if r < 'A' || r > 'Z' {
			return "", ErrInvalidCurrency
		}
	}
	return c, nil
}

// ParseSpendNote trims a note and checks its length.
func ParseSpendNote(s string) (string, error) {
	n := strings.TrimSpace(s)
	if utf8.RuneCountInString(n) > MaxSpendNote {
		return "", ErrInvalidNote
	}
	return n, nil
}
