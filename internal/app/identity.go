package app

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	bizcontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/argon2"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	subcontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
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

// membershipSubscriptions is what the memberships need of the subscriptions module.
type membershipSubscriptions interface {
	subcontract.Entitlements
	subcontract.ClinicalStatuses
}

// LinkMembershipBusinesses gives the caller's memberships their businesses (P-1): name, slug,
// status and time zone from the businesses module, whether the subscription lets it operate and
// the status of Booka Clinical (PC-C3).
func LinkMembershipBusinesses(identity *application.Service, businesses bizcontract.PublicBooking, entitlements membershipSubscriptions) {
	identity.SetMembershipBusinesses(func(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]application.MembershipBusiness, error) {
		sums, err := businesses.BusinessSummaries(ctx, ids)
		if err != nil {
			return nil, err
		}
		entitled, err := entitlements.EntitledAmong(ctx, ids)
		if err != nil {
			return nil, err
		}
		out := make(map[uuid.UUID]application.MembershipBusiness, len(sums))
		for id, s := range sums {
			// A user belongs to a handful of businesses: one read each.
			clinical, ok, err := entitlements.PeekClinicalStatus(ctx, id)
			if err != nil {
				return nil, err
			}
			if !ok {
				clinical = ""
			}
			out[id] = application.MembershipBusiness{Name: s.Name, Slug: s.Slug, TimeZone: s.TimeZone, Status: s.Status, Entitled: entitled[id],
				Clinical: clinical}
		}
		return out, nil
	})
}

// LinkPatientCustomers gives patient tokens of Booka Clinical the account's customer records
// (PC-C17): those with its verified email, only in businesses that have Booka Clinical (active or
// read-only), so nothing of other businesses reaches the clinical backend.
func LinkPatientCustomers(identity *application.Service, customers interface {
	CustomersByEmail(ctx context.Context, email string) ([]schedapp.CustomerRef, error)
}, clinical subcontract.ClinicalStatuses) {
	identity.SetPatientCustomers(func(ctx context.Context, email string) ([]application.PatientCustomer, error) {
		refs, err := customers.CustomersByEmail(ctx, email)
		if err != nil {
			return nil, err
		}
		out := []application.PatientCustomer{}
		has := map[uuid.UUID]bool{}
		for _, r := range refs {
			ok, seen := has[r.BusinessID]
			if !seen {
				_, ok, err = clinical.PeekClinicalStatus(ctx, r.BusinessID)
				if err != nil {
					return nil, err
				}
				has[r.BusinessID] = ok
			}
			if ok {
				out = append(out, application.PatientCustomer{BusinessID: r.BusinessID, CustomerID: r.CustomerID})
			}
		}
		return out, nil
	})
}
