package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// ProposalKind is what a proposal of the assistant would do (BOT3, ADR-0039 §5).
type ProposalKind string

// Proposal kinds.
const (
	ProposalBook       ProposalKind = "BOOK"
	ProposalCancel     ProposalKind = "CANCEL"
	ProposalReschedule ProposalKind = "RESCHEDULE"
	// ProposalWaitlist puts the customer on the waitlist of a full day (LE-5, ADR-0044).
	ProposalWaitlist ProposalKind = "WAITLIST"
)

// ProposalResult is what became of a proposal.
type ProposalResult string

// Proposal results.
const (
	ResultAccepted ProposalResult = "ACCEPTED" // the customer pressed yes and it was done
	ResultDeclined ProposalResult = "DECLINED" // the customer pressed no
	ResultFailed   ProposalResult = "FAILED"   // yes, but a rule refused it (ErrorCode)
	ResultReplaced ProposalResult = "REPLACED" // a newer proposal of the conversation replaced it
)

// ProposalTTL bounds how long a proposal can be accepted (and never after the proposed start).
const ProposalTTL = 30 * time.Minute

// Proposal is a change the model proposed and only the customer's button carries out: nothing is
// booked, canceled or moved without it. The button reply arrives from the customer's number
// through the authenticated webhook; the server checks the number, the business, the expiry and
// that it was not used.
type Proposal struct {
	ID             uuid.UUID
	BusinessID     uuid.UUID
	ConversationID uuid.UUID
	CustomerPhone  string
	Kind           ProposalKind
	// BOOK: service, professional and start; RESCHEDULE: appointment and new start; CANCEL:
	// appointment.
	ServiceID, ProfessionalID, AppointmentID uuid.UUID
	Start                                    time.Time
	CustomerName                             string // BOOK, new customers
	// UseLoyaltyReward (BOOK, FID-6): the free service of a loyalty reward of the customer.
	UseLoyaltyReward bool
	// WAITLIST (LE-5): the service, the professional (uuid.Nil: any), the business's day
	// (YYYY-MM-DD) and the part of it (MORNING, AFTERNOON, EVENING, ALL_DAY).
	WaitlistDate, WaitlistWindow string
	// Summary describes it in the customer's words (service, professional, date).
	Summary   string
	ExpiresAt time.Time
	UsedAt    time.Time
	Result    ProposalResult
	ErrorCode string
	CreatedAt time.Time
}

// Open reports whether the customer can still accept or decline it.
func (p Proposal) Open(now time.Time) bool { return p.UsedAt.IsZero() && now.Before(p.ExpiresAt) }

// ProposalExpiry is when a proposal made at now for start expires.
func ProposalExpiry(now, start time.Time) time.Time {
	exp := now.Add(ProposalTTL)
	if !start.IsZero() && start.Before(exp) {
		return start
	}
	return exp
}

const proposalPrefix = "prop:"

// ProposalButtonID is the id of the yes or no button of a proposal.
func ProposalButtonID(id uuid.UUID, yes bool) string {
	if yes {
		return proposalPrefix + id.String() + ":yes"
	}
	return proposalPrefix + id.String() + ":no"
}

// ParseProposalButton reads the id of a proposal button.
func ParseProposalButton(button string) (id uuid.UUID, yes, ok bool) {
	rest, found := strings.CutPrefix(button, proposalPrefix)
	if !found {
		return uuid.Nil, false, false
	}
	raw, answer, found := strings.Cut(rest, ":")
	if !found || (answer != "yes" && answer != "no") {
		return uuid.Nil, false, false
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, false, false
	}
	return id, answer == "yes", true
}

// ProposalButtons are the buttons of a proposal.
func ProposalButtons(p Proposal) []Button {
	yes, no := "✅ Agendar", "✏️ Cambiar"
	switch p.Kind {
	case ProposalCancel:
		yes, no = "Cancelar cita", "No, mantenerla"
	case ProposalReschedule:
		yes, no = "Confirmar cambio", "No, dejarla igual"
	case ProposalWaitlist:
		yes, no = "✅ Anotarme", "No, gracias"
	case ProposalBook:
	}
	return []Button{{Label: yes, ID: ProposalButtonID(p.ID, true)}, {Label: no, ID: ProposalButtonID(p.ID, false)}}
}

// ProposalReply is the message with the summary and the buttons.
func ProposalReply(p Proposal) Reply {
	title := "📅 Confirma tu cita"
	switch p.Kind {
	case ProposalCancel:
		title = "¿Cancelar esta cita?"
	case ProposalReschedule:
		title = "🔁 Confirma el cambio"
	case ProposalWaitlist:
		title = "🕒 Lista de espera"
	case ProposalBook:
	}
	return Reply{Kind: KindProposal, Title: title, Text: p.Summary, Buttons: ProposalButtons(p)}
}

// ProposalFooter goes under the buttons of a proposal.
const ProposalFooter = "Booka · Toca un botón para responder"
