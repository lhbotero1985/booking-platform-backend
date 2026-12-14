package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/infrastructure/sqlcgen"
)

// Discounts on services (ADR-0032).

// overlap maps the exclusion constraint of service_discount_services to ErrDiscountOverlap.
func overlap(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23P01" && pgErr.ConstraintName == "service_discount_services_no_overlap" {
		return application.ErrDiscountOverlap
	}
	return err
}

func date(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

func (t *txStore) InsertDiscount(ctx context.Context, d domain.Discount) error {
	err := t.q.InsertDiscount(ctx, sqlcgen.InsertDiscountParams{
		ID: d.ID, BusinessID: d.BusinessID, Name: d.Name, Percent: int16(d.Percent), //nolint:gosec // 1..90
		StartsOn: date(d.StartsOn), EndsOn: date(d.EndsOn), Weekdays: int16(d.Weekdays), EndedAt: d.EndedAt,
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	})
	if err != nil {
		return err
	}
	return t.insertDiscountServices(ctx, d)
}

func (t *txStore) UpdateDiscount(ctx context.Context, d domain.Discount) error {
	err := t.q.UpdateDiscount(ctx, sqlcgen.UpdateDiscountParams{
		BusinessID: d.BusinessID, ID: d.ID, Name: d.Name, Percent: int16(d.Percent), //nolint:gosec // 1..90
		StartsOn: date(d.StartsOn), EndsOn: date(d.EndsOn), Weekdays: int16(d.Weekdays), EndedAt: d.EndedAt,
		UpdatedAt: d.UpdatedAt,
	})
	if err != nil {
		return err
	}
	if err := t.q.DeleteDiscountServices(ctx, sqlcgen.DeleteDiscountServicesParams{BusinessID: d.BusinessID, DiscountID: d.ID}); err != nil {
		return err
	}
	return t.insertDiscountServices(ctx, d)
}

// insertDiscountServices stores the services with copies of the period, for the constraint.
func (t *txStore) insertDiscountServices(ctx context.Context, d domain.Discount) error {
	for _, id := range d.ServiceIDs {
		err := t.q.InsertDiscountService(ctx, sqlcgen.InsertDiscountServiceParams{
			BusinessID: d.BusinessID, DiscountID: d.ID, ServiceID: id,
			StartsOn: date(d.StartsOn), EndsOn: date(d.EndsOn), Ended: d.EndedAt != nil,
		})
		if err != nil {
			return overlap(err)
		}
	}
	return nil
}

func (t *txStore) DiscountByID(ctx context.Context, businessID, id uuid.UUID) (domain.Discount, error) {
	r, err := t.q.DiscountByID(ctx, sqlcgen.DiscountByIDParams{BusinessID: businessID, ID: id})
	if err != nil {
		return domain.Discount{}, notFound(err)
	}
	return discount(sqlcgen.ListDiscountsRow(r)), nil
}

func (t *txStore) ListDiscounts(ctx context.Context, businessID uuid.UUID) ([]domain.Discount, error) {
	rows, err := t.q.ListDiscounts(ctx, businessID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Discount, len(rows))
	for i, r := range rows {
		out[i] = discount(r)
	}
	return out, nil
}

func (t *txStore) DiscountsOn(ctx context.Context, businessID uuid.UUID, day time.Time) ([]domain.Discount, error) {
	rows, err := t.q.DiscountsOn(ctx, sqlcgen.DiscountsOnParams{BusinessID: businessID, Day: date(day)})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Discount, len(rows))
	for i, r := range rows {
		out[i] = discount(sqlcgen.ListDiscountsRow(r))
	}
	return out, nil
}

func (t *txStore) DiscountedAmong(ctx context.Context, days map[uuid.UUID]time.Time) (map[uuid.UUID]bool, error) {
	byDay := map[time.Time][]uuid.UUID{}
	for id, day := range days {
		byDay[day] = append(byDay[day], id)
	}
	out := map[uuid.UUID]bool{}
	for day, ids := range byDay {
		found, err := t.q.DiscountedAmong(ctx, sqlcgen.DiscountedAmongParams{BusinessIds: ids, Day: date(day)})
		if err != nil {
			return nil, err
		}
		for _, id := range found {
			out[id] = true
		}
	}
	return out, nil
}

func discount(r sqlcgen.ListDiscountsRow) domain.Discount {
	return domain.Discount{
		ID: r.ID, BusinessID: r.BusinessID, Name: r.Name, Percent: int(r.Percent),
		StartsOn: r.StartsOn.Time, EndsOn: r.EndsOn.Time, Weekdays: domain.Weekdays(r.Weekdays), //nolint:gosec // 1..127
		ServiceIDs: r.ServiceIds, EndedAt: r.EndedAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}
