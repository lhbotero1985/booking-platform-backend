package domain

import (
	"strings"
	"testing"
	"time"
)

func TestSpendParsing(t *testing.T) {
	m, err := ParseMonth("2026-11")
	if err != nil || !m.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("month %s %v", m, err)
	}
	if (Spend{Month: m}).MonthLabel() != "2026-11" {
		t.Fatal("label")
	}
	for _, bad := range []string{"", "2026-13", "2026-11-01", "11-2026"} {
		if _, err := ParseMonth(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
	if c, err := ParseCurrency(" cop "); err != nil || c != "COP" {
		t.Fatalf("currency %q %v", c, err)
	}
	for _, bad := range []string{"", "CO", "COPS", "C0P"} {
		if _, err := ParseCurrency(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
	if !ValidSpendAmount(0) || !ValidSpendAmount(MaxSpendMinor) || ValidSpendAmount(-1) || ValidSpendAmount(MaxSpendMinor+1) {
		t.Fatal("amount bounds")
	}
	if _, err := ParseSpendNote(strings.Repeat("ñ", MaxSpendNote)); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseSpendNote(strings.Repeat("a", MaxSpendNote+1)); err == nil {
		t.Fatal("long note accepted")
	}
}
