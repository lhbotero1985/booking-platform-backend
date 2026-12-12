package application

// Reconciliation of payments (ADR-0036): a gateway retries its events only a few times, so the
// payments still PENDING after a while are looked up at the gateway and their final status is
// applied through the same path as the event (same event id: never applied twice).

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
)

// Window of the reconciliation: payments pending for at least ReconcileAfter (their event had
// time to arrive) and created less than ReconcileWindow ago (older ones were abandoned).
const (
	ReconcileAfter  = 10 * time.Minute
	ReconcileWindow = 48 * time.Hour
	reconcileBatch  = 50
)

// ReconcilePayments looks up at the gateway the pending payments of the window and applies the
// final status of each; it returns how many final statuses it applied. A gateway without lookups
// does nothing.
// A failed lookup does not stop the others; their errors are returned joined.
func (s *Service) ReconcilePayments(ctx context.Context) (int, error) {
	lookup, ok := s.gateway.(TransactionLookup)
	if s.gateway == nil || !ok {
		return 0, nil
	}
	gateway := s.gateway.Name()
	now := s.clock.Now()
	var refs []string
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		refs, err = tx.PendingPayments(ctx, gateway, now.Add(-ReconcileWindow), now.Add(-ReconcileAfter), reconcileBatch)
		return err
	})
	if err != nil {
		return 0, err
	}
	decided := 0
	var errs []error
	for _, ref := range refs {
		ev, found, err := lookup.LookupTransaction(ctx, ref)
		if err != nil {
			errs = append(errs, fmt.Errorf("payment lookup: %w", err))
			continue
		}
		if !found || ev.Status == domain.PaymentPending || ev.Reference != ref {
			continue
		}
		if err := s.applyEvent(ctx, gateway, ev); err != nil {
			errs = append(errs, err)
			continue
		}
		decided++
	}
	return decided, errors.Join(errs...)
}
