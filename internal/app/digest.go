package app

import (
	"context"

	"github.com/google/uuid"

	bizcontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/contract"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	professionals "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/digest"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/config"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/mail"
)

// DigestAccounts is what the daily notice needs from identity: the accounts' emails and the
// business's owners.
type DigestAccounts interface {
	identity.Accounts
	identity.OwnerEmails
}

// NewStaffDigestSender builds the sender of the daily notice of the appointments left open
// (FID-2, P80): the professional's email, or the owners' without an account, by SMTP.
func NewStaffDigestSender(cfg config.Config, accounts DigestAccounts, profs professionals.Agenda, businesses bizcontract.PublicBooking) (*digest.Sender, error) {
	mailer, err := mail.NewSMTP(mail.Config{
		Host: cfg.SMTP.Host, Port: cfg.SMTP.Port, From: cfg.SMTP.From,
		Username: cfg.SMTP.Username, Password: cfg.SMTP.Password, TLSMode: cfg.SMTP.TLSMode,
	})
	if err != nil {
		return nil, err
	}
	return &digest.Sender{
		Recipients: digestRecipients{emailRecipients: emailRecipients{accounts: accounts, profs: profs}, owners: accounts},
		Mailer:     mailer, PortalURL: cfg.PublicAppURL,
		Business: func(ctx context.Context, id uuid.UUID) (string, bool, error) {
			sums, err := businesses.BusinessSummaries(ctx, []uuid.UUID{id})
			b, ok := sums[id]
			return b.Name, ok, err
		},
	}, nil
}

type digestRecipients struct {
	emailRecipients
	owners identity.OwnerEmails
}

func (r digestRecipients) OwnerEmails(ctx context.Context, businessID uuid.UUID) ([]string, error) {
	return r.owners.OwnerEmails(ctx, businessID)
}
