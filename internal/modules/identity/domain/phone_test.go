package domain_test

import (
	"errors"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
)

func TestParsePhone(t *testing.T) {
	for raw, want := range map[string]string{
		"3001234567": "+573001234567", " (300) 123-4567 ": "+573001234567", "+57 300 123 4567": "+573001234567",
		// A +57 3XX mobile is accepted as before, even where the metadata has no range yet.
		"+57 399 222 2222": "+573992222222",
		// Other countries (the clients' country selector): valid for their country.
		"+1 415 555 2671": "+14155552671", "+34 612 345 678": "+34612345678", "+52 55 1234 5678": "+525512345678",
	} {
		if got, err := domain.ParsePhone(raw); err != nil || got != want {
			t.Errorf("%q → %q %v", raw, got, err)
		}
	}
	for _, raw := range []string{"", "12345", "2001234567", "+0573001234567", "abc", "+34 612 345 6789", "+1 555 555 0123", "+57 30011122"} {
		if _, err := domain.ParsePhone(raw); !errors.Is(err, domain.ErrInvalidPhone) {
			t.Errorf("%q: %v, want ErrInvalidPhone", raw, err)
		}
	}
}
