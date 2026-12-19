package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/sqlcgen"
)

func (t *txStore) OpenAppointmentsEnded(ctx context.Context, since, until time.Time) ([]application.OpenAppointment, error) {
	rows, err := t.q.OpenAppointmentsEnded(ctx, sqlcgen.OpenAppointmentsEndedParams{SinceAt: since, UntilAt: until})
	if err != nil {
		return nil, err
	}
	out := make([]application.OpenAppointment, len(rows))
	for i, r := range rows {
		out[i] = application.OpenAppointment{
			ID: r.ID, BusinessID: r.BusinessID, ProfessionalID: r.ProfessionalID, Start: r.StartAt,
			CustomerName: r.CustomerName, ServiceName: r.ServiceName,
		}
	}
	return out, nil
}

func (t *txStore) InsertStaffDigest(ctx context.Context, businessID, professionalID uuid.UUID, day time.Time, appointments int, at time.Time) (bool, error) {
	n, err := t.q.InsertStaffDigest(ctx, sqlcgen.InsertStaffDigestParams{
		BusinessID: businessID, ProfessionalID: professionalID, LocalDate: pgtype.Date{Time: day, Valid: true},
		Appointments: int32(appointments), SentAt: at, //nolint:gosec // appointments of one day
	})
	return n == 1, err
}
