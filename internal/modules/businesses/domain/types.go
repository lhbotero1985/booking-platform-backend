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
)

var typeKey = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// TypeRef is a type of a business as shown: its key and name.
type TypeRef struct{ Key, Name string }

// BusinessType is an entry of the list of types.
type BusinessType struct {
	Key       string // stable: lowercase letters, digits and hyphens ("unas", "cejas-pestanas")
	Name      string
	SortOrder int
	Active    bool
	CreatedAt time.Time
	UpdatedAt time.Time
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
