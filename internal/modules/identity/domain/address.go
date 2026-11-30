package domain

// Addresses of an account (ADR-0030): where a customer searches businesses from. Personal data:
// never shown to businesses nor logged.

import (
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Address limits (ADR-0030, decisions of the user 2026-11-29).
const (
	MaxAddresses          = 10
	MaxAddressLabel       = 40
	MaxAddressLine        = 200
	MaxAddressDetails     = 100
	MaxAddressPlaceID     = 255
	addressLabelMinLength = 1
)

// Address validation errors; the application maps them to field codes.
var (
	ErrInvalidAddressKind    = errors.New("identity: invalid address kind")
	ErrInvalidAddressLabel   = errors.New("identity: invalid address label")
	ErrInvalidAddressLine    = errors.New("identity: invalid address line")
	ErrInvalidAddressDetails = errors.New("identity: invalid address details")
	ErrInvalidCoordinates    = errors.New("identity: invalid coordinates")
	ErrInvalidPlaceID        = errors.New("identity: invalid place id")
)

// AddressKind is the tab the customer chose (Casa, Trabajo, Otro).
type AddressKind string

// Kinds: one HOME and one WORK per account, any number of OTHER.
const (
	AddressHome  AddressKind = "HOME"
	AddressWork  AddressKind = "WORK"
	AddressOther AddressKind = "OTHER"
)

// ParseAddressKind validates a kind.
func ParseAddressKind(s string) (AddressKind, error) {
	switch k := AddressKind(strings.ToUpper(strings.TrimSpace(s))); k {
	case AddressHome, AddressWork, AddressOther:
		return k, nil
	default:
		return "", ErrInvalidAddressKind
	}
}

// Unique reports whether an account may have only one address of this kind.
func (k AddressKind) Unique() bool { return k == AddressHome || k == AddressWork }

// Address is one of an account's addresses.
type Address struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Kind      AddressKind
	Label     string // OTHER only: its own name ("Casa de mi mamá")
	Line      string // the address text (from Google)
	Details   string // apartment, tower, floor
	Latitude  float64
	Longitude float64
	PlaceID   string // Google's place id; "" without one
	IsDefault bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Validate normalizes the fields (trimmed spaces; no label unless OTHER) and checks them,
// returning every problem found.
func (a *Address) Validate() []error {
	a.Label = strings.TrimSpace(a.Label)
	a.Line = strings.TrimSpace(a.Line)
	a.Details = strings.TrimSpace(a.Details)
	a.PlaceID = strings.TrimSpace(a.PlaceID)
	var errs []error
	if _, err := ParseAddressKind(string(a.Kind)); err != nil {
		errs = append(errs, err)
	}
	if a.Kind != AddressOther {
		a.Label = ""
	} else if n := utf8.RuneCountInString(a.Label); n < addressLabelMinLength || n > MaxAddressLabel || !printable(a.Label) {
		errs = append(errs, ErrInvalidAddressLabel)
	}
	if n := utf8.RuneCountInString(a.Line); n < 1 || n > MaxAddressLine || !printable(a.Line) {
		errs = append(errs, ErrInvalidAddressLine)
	}
	if utf8.RuneCountInString(a.Details) > MaxAddressDetails || !printable(a.Details) {
		errs = append(errs, ErrInvalidAddressDetails)
	}
	if !ValidCoordinates(a.Latitude, a.Longitude) {
		errs = append(errs, ErrInvalidCoordinates)
	}
	if len(a.PlaceID) > MaxAddressPlaceID || !printable(a.PlaceID) || strings.ContainsAny(a.PlaceID, " \t") {
		errs = append(errs, ErrInvalidPlaceID)
	}
	return errs
}

// ValidCoordinates reports whether lat and lng are finite and in range.
func ValidCoordinates(lat, lng float64) bool {
	return !math.IsNaN(lat) && !math.IsNaN(lng) && lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180
}

// printable rejects control characters (new lines included).
func printable(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return utf8.ValidString(s)
}
