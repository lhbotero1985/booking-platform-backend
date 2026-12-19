package httpapi

// The cards (FID-4, ADR-0043): the customer's, the one in the customer's file, the manual
// adjustment and the program on the public page.

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	catalog "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

type serviceNameDTO struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func toServiceNames(in []catalog.ServiceName) []serviceNameDTO {
	out := make([]serviceNameDTO, len(in))
	for i, s := range in {
		out[i] = serviceNameDTO{ID: s.ID, Name: s.Name}
	}
	return out
}

type businessRefDTO struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Slug string    `json:"slug"`
}

type myCardDTO struct {
	Business         businessRefDTO   `json:"business"`
	StampsRequired   int              `json:"stampsRequired"`
	Active           bool             `json:"active"`
	Stamps           int              `json:"stamps"`
	TotalStamps      int              `json:"totalStamps"`
	AvailableRewards int              `json:"availableRewards"`
	ReservedRewards  int              `json:"reservedRewards"`
	RedeemedRewards  int              `json:"redeemedRewards"`
	RewardServices   []serviceNameDTO `json:"rewardServices"`
}

// myCards serves GET /api/v1/me/loyalty.
func (h *Handler) myCards(w http.ResponseWriter, r *http.Request) {
	cards, err := h.svc.MyCards(r.Context(), principal(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := struct {
		Cards []myCardDTO `json:"cards"`
	}{Cards: make([]myCardDTO, len(cards))}
	for i, c := range cards {
		out.Cards[i] = myCardDTO{
			Business:       businessRefDTO{ID: c.Business.ID, Name: c.Business.Name, Slug: c.Business.Slug},
			StampsRequired: c.Program.StampsRequired, Active: c.Program.Active,
			Stamps: c.Card.Stamps, TotalStamps: c.Card.TotalStamps,
			AvailableRewards: c.Card.Available, ReservedRewards: c.Card.Reserved, RedeemedRewards: c.Card.Redeemed,
			RewardServices: toServiceNames(c.RewardServices),
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type movementDTO struct {
	ID            uuid.UUID  `json:"id"`
	Delta         int        `json:"delta"`
	Reason        *string    `json:"reason"`
	AppointmentID *uuid.UUID `json:"appointmentId"`
	CreatedBy     *uuid.UUID `json:"createdBy"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type customerCardDTO struct {
	Program          *programDTO   `json:"program"`
	Stamps           int           `json:"stamps"`
	TotalStamps      int           `json:"totalStamps"`
	AvailableRewards int           `json:"availableRewards"`
	ReservedRewards  int           `json:"reservedRewards"`
	RedeemedRewards  int           `json:"redeemedRewards"`
	History          []movementDTO `json:"history"`
}

func toCustomerCardDTO(c application.CustomerCard) customerCardDTO {
	out := customerCardDTO{
		Stamps: c.Card.Stamps, TotalStamps: c.Card.TotalStamps,
		AvailableRewards: c.Card.Available, ReservedRewards: c.Card.Reserved, RedeemedRewards: c.Card.Redeemed,
		History: make([]movementDTO, len(c.History)),
	}
	if c.Program != nil {
		out.Program = toProgramDTO(*c.Program)
	}
	for i, m := range c.History {
		d := movementDTO{ID: m.ID, Delta: m.Delta, CreatedAt: m.At.UTC()}
		if m.Reason != "" {
			reason := m.Reason
			d.Reason = &reason
		}
		if m.AppointmentID != uuid.Nil {
			id := m.AppointmentID
			d.AppointmentID = &id
		}
		if m.By != uuid.Nil {
			by := m.By
			d.CreatedBy = &by
		}
		out.History[i] = d
	}
	return out
}

// pathIDs parses {businessId} and {customerId}; a malformed one is a 404.
func pathIDs(r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	biz, err1 := uuid.Parse(r.PathValue("businessId"))
	customer, err2 := uuid.Parse(r.PathValue("customerId"))
	return biz, customer, err1 == nil && err2 == nil && biz != uuid.Nil && customer != uuid.Nil
}

// customerCard serves GET /api/v1/business/{businessId}/customers/{customerId}/loyalty.
func (h *Handler) customerCard(w http.ResponseWriter, r *http.Request) {
	biz, customer, ok := pathIDs(r)
	if !ok {
		h.fail(w, r, contract.ErrNotFound)
		return
	}
	c, err := h.svc.CustomerCard(r.Context(), principal(r), biz, customer)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toCustomerCardDTO(c))
}

type adjustmentRequest struct {
	Delta  *int   `json:"delta"`
	Reason string `json:"reason"`
}

// adjust serves POST /api/v1/business/{businessId}/customers/{customerId}/loyalty/adjustments.
func (h *Handler) adjust(w http.ResponseWriter, r *http.Request) {
	var req adjustmentRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	biz, customer, ok := pathIDs(r)
	if !ok {
		h.fail(w, r, contract.ErrNotFound)
		return
	}
	c, err := h.svc.AdjustStamps(r.Context(), principal(r), biz, customer, application.Adjustment{Delta: req.Delta, Reason: req.Reason})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toCustomerCardDTO(c))
}

type publicProgramDTO struct {
	StampsRequired int              `json:"stampsRequired"`
	EarnServices   []serviceNameDTO `json:"earnServices"`
	RewardServices []serviceNameDTO `json:"rewardServices"`
}

// publicProgram serves GET /api/v1/businesses/{slug}/loyalty-program (no authentication): the
// active program of a public business, or null.
func (h *Handler) publicProgram(w http.ResponseWriter, r *http.Request) {
	p, ok, err := h.svc.PublicProgram(r.Context(), r.PathValue("slug"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := struct {
		Program *publicProgramDTO `json:"program"`
	}{}
	if ok {
		out.Program = &publicProgramDTO{StampsRequired: p.StampsRequired, EarnServices: toServiceNames(p.EarnServices), RewardServices: toServiceNames(p.RewardServices)}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
