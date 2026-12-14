package domain

// Business types (2026-11-28, decisions of the user; frontend gaps G-07 and G-08): a global list
// the platform administrator manages; each business has 1 to 3 of them, the main one first.

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxBusinessTypes is how many types a business may have.
const MaxBusinessTypes = 3

// Errors of business types.
var (
	ErrInvalidTypeKey  = errors.New("businesses: invalid type key")
	ErrInvalidTypeName = errors.New("businesses: invalid type name")
	ErrInvalidSort     = errors.New("businesses: invalid sort order")
	// ErrInvalidClinical means the clinical kind or the suggested profession of a type is not valid
	// (CL3): an unknown value, a profession without a kind, or one of the other regime.
	ErrInvalidClinical = errors.New("businesses: invalid clinical kind or profession")
)

// Clinical kinds of a business type (CL3, ADR-0035): a type that brings Booka Clinical.
const (
	ClinicalHealth    = "HEALTH"    // a health provider: clinical records
	ClinicalAesthetic = "AESTHETIC" // an aesthetic center: the aesthetic sheet
)

// ClinicalAesthetics is the profession of an aesthetic center's staff (esteticista o cosmetóloga).
const ClinicalAesthetics = "AESTHETICS"

// healthProfessions are the health professions of the clinical backend (its providers domain).
var healthProfessions = map[string]bool{"MEDICINE": true, "DENTISTRY": true, "NURSING": true, "NURSING_ASSISTANT": true,
	"PSYCHOLOGY": true, "PHYSIOTHERAPY": true, "NUTRITION": true, "OPTOMETRY": true, "BACTERIOLOGY": true, "OTHER": true}

// ValidateClinical checks the clinical kind ("" none) and the suggested profession ("" none) of a
// type: a profession needs a kind; a health type suggests a health profession and an aesthetic
// type only AESTHETICS.
func ValidateClinical(kind, profession string) error {
	switch {
	case kind == "" && profession == "":
		return nil
	case kind == ClinicalHealth && (profession == "" || healthProfessions[profession]):
		return nil
	case kind == ClinicalAesthetic && (profession == "" || profession == ClinicalAesthetics):
		return nil
	}
	return ErrInvalidClinical
}

var typeKey = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// TypeRef is a type of a business as shown: its key and name.
type TypeRef struct{ Key, Name string }

// BusinessType is an entry of the list of types.
type BusinessType struct {
	Key       string // stable: lowercase letters, digits and hyphens ("unas", "cejas-pestanas")
	Name      string
	SortOrder int
	Active    bool
	// Clinical: HEALTH or AESTHETIC when the type brings Booka Clinical ("" none, CL3), and the
	// profession it suggests ("" none).
	Clinical           string
	ClinicalProfession string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// ParseTypeKey validates the key of a type (2 to 40 characters).
func ParseTypeKey(raw string) (string, error) {
	k := strings.TrimSpace(raw)
	if len(k) < 2 || len(k) > 40 || !typeKey.MatchString(k) {
		return "", ErrInvalidTypeKey
	}
	return k, nil
}

// IsTypeKey tells whether k (already trimmed) is a valid type key.
func IsTypeKey(k string) bool {
	_, err := ParseTypeKey(k)
	return err == nil && k == strings.TrimSpace(k)
}

// ParseTypeName validates the name of a type (2 to 60 characters).
func ParseTypeName(raw string) (string, error) {
	n := strings.Join(strings.Fields(raw), " ")
	if c := utf8.RuneCountInString(n); c < 2 || c > 60 {
		return "", ErrInvalidTypeName
	}
	return n, nil
}

// ValidSortOrder tells whether n is a valid sort order (0 to 1000).
func ValidSortOrder(n int) bool { return n >= 0 && n <= 1000 }

// Types returns the active types of the business, the main one first.
func (b *Business) Types() []TypeRef { return append([]TypeRef(nil), b.types...) }

// TypeKeys returns the keys of the active types, the main one first.
func (b *Business) TypeKeys() []string {
	out := make([]string, 0, len(b.types))
	for _, t := range b.types {
		out = append(out, t.Key)
	}
	return out
}

// SetTypes replaces the types of the business (already validated: 1 to MaxBusinessTypes, active,
// no repeats).
func (b *Business) SetTypes(types []TypeRef, now time.Time) {
	b.types = append([]TypeRef(nil), types...)
	b.updatedAt = now
}
