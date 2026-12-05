package httpapi

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

type membershipItem struct {
	BusinessID uuid.UUID              `json:"businessId"`
	Role       string                 `json:"role"`
	Business   membershipBusinessItem `json:"business"`
	// Clinical is Booka Clinical of the business (PC-C3); null when it has none.
	Clinical *membershipClinicalItem `json:"clinical"`
}

type membershipClinicalItem struct {
	Status string `json:"status"`
}

// membershipBusinessItem is the business of a membership (P-1).
type membershipBusinessItem struct {
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Status   string `json:"status"`
	TimeZone string `json:"timeZone"`
	Entitled bool   `json:"entitled"`
}

func toMembershipItem(m application.MembershipDetail) membershipItem {
	b := m.Business
	out := membershipItem{BusinessID: m.BusinessID, Role: string(m.Role), Business: membershipBusinessItem{
		Name: b.Name, Slug: b.Slug, Status: b.Status, TimeZone: b.TimeZone, Entitled: b.Entitled,
	}}
	if b.Clinical != "" {
		out.Clinical = &membershipClinicalItem{Status: b.Clinical}
	}
	return out
}

// membershipsResponse uses the list envelope of api-design.md. A user belongs to a handful of
// businesses at most, so the list is not paginated (nextCursor is always absent).
type membershipsResponse struct {
	Items []membershipItem `json:"items"`
}

func (h *Handler) myMemberships(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	ms, err := h.svc.MyMembershipDetails(r.Context(), p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := membershipsResponse{Items: make([]membershipItem, 0, len(ms))}
	for _, m := range ms {
		out.Items = append(out.Items, toMembershipItem(m))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
