package app

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/argon2"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/config"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/mail"
)

// NewIdentityService wires the identity use cases with their production adapters. inserter
// enqueues jobs in the same transaction as the data (River client).
func NewIdentityService(cfg config.Config, pool *pgxpool.Pool, inserter postgres.JobInserter, logger *slog.Logger, throttle application.AttemptThrottle) (*application.Service, error) {
	hasher, err := argon2.New(argon2.Params{
		MemoryKiB:   cfg.Argon2.MemoryKiB,
		Iterations:  cfg.Argon2.Iterations,
		Parallelism: cfg.Argon2.Parallelism,
	}, cfg.Argon2.MaxConcurrent)
	if err != nil {
		return nil, err
	}
	mailer, err := mail.NewSMTP(mail.Config{
		Host: cfg.SMTP.Host, Port: cfg.SMTP.Port, From: cfg.SMTP.From,
		Username: cfg.SMTP.Username, Password: cfg.SMTP.Password, TLSMode: cfg.SMTP.TLSMode,
	})
	if err != nil {
		return nil, err
	}
	store := postgres.NewStore(pool, inserter)
	svc := application.NewService(application.Deps{
		Store:    store,
		Hasher:   hasher,
		Mailer:   mailer,
		Clock:    clock.System{},
		Config:   application.Config{PublicAppURL: cfg.PublicAppURL},
		Logger:   logger,
		Throttle: throttle,
	})
	svc.SetAddresses(store) // ADR-0030
	return svc, nil
}

// accountDeactivation is the other modules' side of an account that deactivates itself
// (ADR-0029, T2): its appointments as a customer are canceled, its professional profiles become
// inactive and the businesses where it is the only OWNER are paused.
type accountDeactivation struct {
	appointments interface {
		CancelCustomerFutureAppointments(ctx context.Context, userID uuid.UUID) (int, error)
	}
	professionals interface {
		DeactivateProfilesOf(ctx context.Context, userID uuid.UUID) (int, error)
	}
	businesses interface {
		PauseOwnedBy(ctx context.Context, actorUserID uuid.UUID, businessIDs []uuid.UUID) error
	}
}

// AccountDeactivating implements application.DeactivationEffects.
func (a accountDeactivation) AccountDeactivating(ctx context.Context, userID uuid.UUID, soleOwnerOf []uuid.UUID) error {
	if _, err := a.appointments.CancelCustomerFutureAppointments(ctx, userID); err != nil {
		return err
	}
	if _, err := a.professionals.DeactivateProfilesOf(ctx, userID); err != nil {
		return err
	}
	return a.businesses.PauseOwnedBy(ctx, userID, soleOwnerOf)
}

// LinkAccountDeactivation connects the account's pause to the modules it affects (ADR-0029).
// Call after LinkNotifications (the cancellations tell the businesses) and LinkPause.
func LinkAccountDeactivation(identity *application.Service, appointments interface {
	CancelCustomerFutureAppointments(ctx context.Context, userID uuid.UUID) (int, error)
}, professionals interface {
	DeactivateProfilesOf(ctx context.Context, userID uuid.UUID) (int, error)
}, businesses interface {
	PauseOwnedBy(ctx context.Context, actorUserID uuid.UUID, businessIDs []uuid.UUID) error
},
) {
	identity.SetDeactivationEffects(accountDeactivation{appointments: appointments, professionals: professionals, businesses: businesses})
}
