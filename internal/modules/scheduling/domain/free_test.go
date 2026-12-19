package domain_test

import (
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
)

func TestServiceSnapshotFree(t *testing.T) {
	cases := []struct {
		in       domain.ServiceSnapshot
		wantList int64
	}{
		{domain.ServiceSnapshot{PriceMinor: 30_000}, 30_000},
		{domain.ServiceSnapshot{PriceMinor: 24_000, ListPriceMinor: 30_000, DiscountPercent: 20}, 30_000},
		{domain.ServiceSnapshot{}, 0},
	}
	for _, c := range cases {
		got := c.in.Free()
		if !got.LoyaltyReward || got.PriceMinor != 0 || got.DiscountPercent != 0 || got.ListPrice() != c.wantList {
			t.Errorf("Free(%+v) = %+v", c.in, got)
		}
	}
}
