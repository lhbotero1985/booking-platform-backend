package domain_test

import (
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
)

func TestParseTypeKey(t *testing.T) {
	for _, ok := range []string{"spa", "unas", "cejas-pestanas", " barberia ", "a1", strings.Repeat("a", 40)} {
		if _, err := domain.ParseTypeKey(ok); err != nil {
			t.Errorf("%q rejected", ok)
		}
	}
	for _, bad := range []string{"", "a", "Spa", "uñas", "spa-", "-spa", "cejas--pestanas", "spa pies", strings.Repeat("a", 41)} {
		if _, err := domain.ParseTypeKey(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestParseTypeName(t *testing.T) {
	if n, err := domain.ParseTypeName("  Uñas   (manos y pies) "); err != nil || n != "Uñas (manos y pies)" {
		t.Errorf("trim: %q %v", n, err)
	}
	for _, bad := range []string{"", "x", strings.Repeat("ñ", 61)} {
		if _, err := domain.ParseTypeName(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := domain.ParseTypeName(strings.Repeat("ñ", 60)); err != nil {
		t.Error("60 characters (120 bytes) rejected")
	}
	if !domain.ValidSortOrder(0) || !domain.ValidSortOrder(1000) || domain.ValidSortOrder(-1) || domain.ValidSortOrder(1001) {
		t.Error("ValidSortOrder")
	}
}
