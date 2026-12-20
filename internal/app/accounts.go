package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	bizpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/infrastructure/postgres"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	notifpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/postgres"
	profpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/infrastructure/postgres"
	schedpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/postgres"
	waitpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/config"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/media"
)

// accountPurger implements the identity application's AccountPurger (ADR-0029, T3): every
// module anonymizes its rows of a deleted account in one transaction, then the images go.
type accountPurger struct {
	pool       *pgxpool.Pool
	identity   *idpg.Store
	notif      *notifpg.Store
	scheduling *schedpg.Store
	profs      *profpg.Store
	businesses *bizpg.Store
	waitlist   *waitpg.Store
	files      media.Store
	owned      interface {
		PurgeOwnedBusiness(ctx context.Context, businessID uuid.UUID) error
	}
	logger *slog.Logger
}

// PurgeOwnedBusiness implements idapp.AccountPurger (the subscriptions module's deletion).
func (a accountPurger) PurgeOwnedBusiness(ctx context.Context, businessID uuid.UUID) error {
	return a.owned.PurgeOwnedBusiness(ctx, businessID)
}

// PurgeAccount implements idapp.AccountPurger. Order: identity first (it locks the account and
// checks the deletion is still due), then the messages (they find the appointments by the
// account), the history, the profiles and the creation keys.
func (a accountPurger) PurgeAccount(ctx context.Context, userID uuid.UUID, cutoff, now time.Time, audit idapp.AuditEntry) error {
	var keys []string
	err := db.WithTx(ctx, a.pool, func(tx pgx.Tx) error {
		ctx := db.ContextWithTx(ctx, tx)
		if err := a.identity.AnonymizeAccount(ctx, userID, cutoff, now, audit); err != nil {
			return err
		}
		if err := a.notif.AnonymizeAccount(ctx, userID); err != nil {
			return err
		}
		// LE-1: its own entries go; those the business registered for its customer stay without
		// the account. The offers made to it go with their notices.
		if err := a.waitlist.AnonymizeAccount(ctx, userID); err != nil {
			return err
		}
		if err := a.scheduling.AnonymizeAccount(ctx, userID, now); err != nil {
			return err
		}
		var err error
		if keys, err = a.profs.AnonymizeAccount(ctx, userID, now); err != nil {
			return err
		}
		return a.businesses.AnonymizeAccount(ctx, userID)
	})
	if errors.Is(err, idpg.ErrDeletionNotDue) {
		return nil // it came back meanwhile
	}
	if err != nil {
		return err
	}
	for _, k := range keys { // a failure leaves an orphan file, not personal data in the database
		if err := a.files.Delete(ctx, k); err != nil {
			a.logger.WarnContext(ctx, "deleted account: image not removed", slog.String("error", err.Error()))
		}
	}
	return nil
}

// LinkAccountDeletion plugs the anonymization of deleted accounts into the worker (ADR-0029,
// T3): businesses is the subscriptions service (it deletes the businesses the account owned
// alone; LinkBilling must have plugged its purger).
func LinkAccountDeletion(cfg config.Config, pool *pgxpool.Pool, identity *idapp.Service, businesses interface {
	PurgeOwnedBusiness(ctx context.Context, businessID uuid.UUID) error
}, logger *slog.Logger,
) error {
	files, err := media.NewLocal(cfg.MediaDir)
	if err != nil {
		return err
	}
	identity.SetAccountPurger(accountPurger{
		pool: pool, identity: idpg.NewStore(pool, nil), notif: notifpg.NewStore(pool, nil), scheduling: schedpg.NewStore(pool),
		profs: profpg.NewStore(pool), businesses: bizpg.NewStore(pool), waitlist: waitpg.NewStore(pool, nil), files: files, owned: businesses, logger: logger,
	})
	return nil
}
