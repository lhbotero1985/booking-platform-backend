package application

import (
	"context"
	"errors"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
)

// ClinicalAppointment returns an appointment of the business and its customer for a clinical pass
// (CL6; the identity module's ClinicalAppointments). It authorizes as the appointment's detail:
// the owner, reception and the assistant any, a professional only its own. One of another business,
// or missing, is authz.ErrNotFound.
func (s *Service) ClinicalAppointment(ctx context.Context, p identity.Principal, businessID, id uuid.UUID) (identity.ClinicalAppointment, error) {
	role, err := s.d.Authz.RequireBusinessRole(ctx, p, businessID, identity.RolesStaff...)
	if err != nil {
		return identity.ClinicalAppointment{}, err
	}
	var out identity.ClinicalAppointment
	err = s.d.Store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		a, err := tx.AppointmentByID(ctx, id)
		if err != nil {
			return err
		}
		if err := s.authorize(ctx, actor{p: p, role: domain.ActorBusiness, businessID: businessID, staffRole: role}, a); err != nil {
			return err
		}
		out = identity.ClinicalAppointment{ID: a.ID, BusinessID: a.BusinessID, CustomerID: a.Customer.CustomerID,
			CustomerName: a.Customer.Name, CustomerPhone: a.Customer.Phone, Start: a.Start}
		c, err := tx.CustomerByID(ctx, businessID, a.Customer.CustomerID)
		switch {
		case err == nil:
			out.CustomerName, out.CustomerPhone, out.CustomerEmail = c.FullName, c.Phone, c.Email
		case !errors.Is(err, ErrCustomerNotFound):
			return err
		}
		return nil
	})
	if errors.Is(err, ErrAppointmentNotFound) {
		return identity.ClinicalAppointment{}, authz.ErrNotFound
	}
	if err == nil && out.CustomerID == uuid.Nil {
		return identity.ClinicalAppointment{}, authz.ErrNotFound // no customer to attend
	}
	return out, err
}
