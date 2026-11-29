package contract

import (
	"context"

	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// UserCounts are the accounts of the platform (the administrator's metrics, ADR-0027). Owners
// and Professionals have an active membership of that role; WithoutBusiness none (the customers
// of the app), platform administrators excluded. New are the accounts created in each period.
type UserCounts struct {
	Total, Owners, Professionals, WithoutBusiness int
	New                                           []period.Count
}

// UserCounter counts the accounts.
type UserCounter interface {
	CountUsers(ctx context.Context, r period.Range) (UserCounts, error)
}
