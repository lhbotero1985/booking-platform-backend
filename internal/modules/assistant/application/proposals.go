package application

// Proposals (BOT3, ADR-0039 §5): the model proposes a booking, a cancellation or a reschedule
// with a tool; the server checks it, stores it and sends the summary with buttons. Only the
// customer's button carries it out, here, without the model, in the turn's transaction.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
)

// Tool names of the proposals.
const (
	ToolProposeBooking    = "proponer_cita"
	ToolProposeCancel     = "proponer_cancelacion"
	ToolProposeReschedule = "proponer_cambio"
	ToolProposeWaitlist   = "proponer_lista_espera"
)

// waitlistWindows maps the tool's band to the waitlist's window.
var waitlistWindows = map[string]string{
	"manana": "MORNING", "tarde": "AFTERNOON", "noche": "EVENING", "todo_el_dia": "ALL_DAY",
}

var waitlistWindowText = map[string]string{
	"MORNING": "en la mañana", "AFTERNOON": "en la tarde", "EVENING": "en la noche", "ALL_DAY": "a cualquier hora",
}

// waitlistTool proposes the waitlist of a full day (LE-5).
func waitlistTool() ToolSpec {
	return ToolSpec{
		Name: ToolProposeWaitlist,
		Description: "Propone anotar al cliente en la lista de espera de un día sin cupo: úsala solo cuando buscar_horarios no encontró " +
			"ningún horario que le sirva ese día. Si se libera uno, el sistema le avisa por WhatsApp y correo. El sistema le envía el " +
			"resumen con los botones Anotarme y No; solo se anota si toca Anotarme.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"servicio_id":    map[string]any{"type": "string", "description": "id del servicio (sección Servicios)"},
				"profesional_id": map[string]any{"type": "string", "description": "id del profesional, solo si el cliente lo pidió"},
				"fecha":          map[string]any{"type": "string", "description": "día que espera, AAAA-MM-DD, local del negocio"},
				"franja": map[string]any{"type": "string", "enum": []string{"manana", "tarde", "noche", "todo_el_dia"},
					"description": "mañana antes de 12, tarde 12-18, noche desde 18, o todo el día"},
				"nombre_cliente": map[string]any{"type": "string", "description": "nombre y apellido; obligatorio si el cliente es nuevo"},
			},
			"required": []string{"servicio_id", "fecha", "franja"},
		},
	}
}

// maxNameRunes bounds a new customer's name (as the scheduling module does).
const maxNameRunes = 120

// proposalTools are the proposal tools; with a loyalty program a booking may use a reward (FID-6).
func proposalTools(loyalty bool) []ToolSpec {
	book := map[string]any{
		"servicio_id":    map[string]any{"type": "string", "description": "id del servicio (sección Servicios)"},
		"profesional_id": map[string]any{"type": "string", "description": "id del profesional del horario elegido"},
		"fecha":          map[string]any{"type": "string", "description": "AAAA-MM-DD, local del negocio"},
		"hora":           map[string]any{"type": "string", "description": "HH:MM en 24 horas, local del negocio"},
		"nombre_cliente": map[string]any{"type": "string", "description": "nombre y apellido; obligatorio si el cliente es nuevo"},
	}
	if loyalty {
		book["usar_premio"] = map[string]any{"type": "boolean",
			"description": "true si el cliente aceptó usar un premio de fidelización disponible (consultar_tarjeta): la cita sale gratis"}
	}
	return []ToolSpec{
		{
			Name: ToolProposeBooking,
			Description: "Propone al cliente una cita concreta que viste libre en buscar_horarios. El sistema le envía el resumen con los botones " +
				"Agendar y Cambiar; la cita solo se crea si el cliente toca Agendar. Una propuesta nueva reemplaza la anterior.",
			Schema: map[string]any{
				"type":       "object",
				"properties": book,
				"required":   []string{"servicio_id", "profesional_id", "fecha", "hora"},
			},
		},
		{
			Name: ToolProposeCancel,
			Description: "Propone cancelar una cita próxima del cliente (sección Cliente). El sistema le envía el resumen con los botones " +
				"Cancelar cita y No; solo se cancela si el cliente lo confirma con el botón.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"cita_id": map[string]any{"type": "string", "description": "id de la cita (Próximas citas)"}},
				"required":   []string{"cita_id"},
			},
		},
		{
			Name: ToolProposeReschedule,
			Description: "Propone mover una cita próxima del cliente a otro horario libre del mismo servicio y profesional (búscalo antes con " +
				"buscar_horarios). El sistema le envía el resumen con los botones Confirmar cambio y No; solo se mueve con el botón.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"cita_id": map[string]any{"type": "string", "description": "id de la cita (Próximas citas)"},
					"fecha":   map[string]any{"type": "string", "description": "nueva fecha, AAAA-MM-DD"},
					"hora":    map[string]any{"type": "string", "description": "nueva hora, HH:MM en 24 horas"},
				},
				"required": []string{"cita_id", "fecha", "hora"},
			},
		},
	}
}

type proposalInput struct {
	ServiceID      string `json:"servicio_id"`
	ProfessionalID string `json:"profesional_id"`
	Date           string `json:"fecha"`
	Time           string `json:"hora"`
	Name           string `json:"nombre_cliente"`
	AppointmentID  string `json:"cita_id"`
	Band           string `json:"franja"`
	UseReward      bool   `json:"usar_premio"`
}

// proposalNote tells the model what happens next.
const proposalNote = "El sistema le enviará al cliente, justo después de tu mensaje, el resumen con los botones. " +
	"En tu respuesta di en una frase corta que lo revise y toque el botón para confirmar; no repitas el resumen completo. " +
	"Todavía NO está hecho: solo se hace cuando el cliente toque el botón."

// propose checks a proposal of the model and keeps it for the end of the turn.
func (s *Service) propose(ctx context.Context, name string, input json.RawMessage, t modelTurn, prof BusinessProfile, cat Catalog,
	customer *Customer, st *turnState,
) (map[string]any, error) {
	var in proposalInput
	if err := json.Unmarshal(input, &in); err != nil {
		return nil, toolError("entrada inválida")
	}
	loc := prof.Location
	now := s.clock.Now()
	p := domain.Proposal{
		ID: uuid.Must(uuid.NewV7()), BusinessID: t.conv.BusinessID, ConversationID: t.conv.ID, CustomerPhone: t.conv.CustomerPhone,
		CreatedAt: now,
	}
	names := map[uuid.UUID]string{}
	for _, pr := range cat.Professionals {
		names[pr.ID] = pr.Name
	}
	switch name {
	case ToolProposeBooking:
		svc := findService(cat, in.ServiceID)
		if svc == nil {
			return nil, toolError("ese servicio no existe en este negocio; usa un id de la sección Servicios")
		}
		pro, err := uuid.Parse(strings.TrimSpace(in.ProfessionalID))
		if err != nil || !slices.Contains(svc.ProfessionalIDs, pro) {
			return nil, toolError("ese profesional no hace este servicio")
		}
		start, err := s.offeredStart(ctx, t.conv.BusinessID, svc.ID, pro, in.Date, in.Time, loc)
		if err != nil {
			return nil, err
		}
		p.Kind, p.ServiceID, p.ProfessionalID, p.Start = domain.ProposalBook, svc.ID, pro, start
		price := "Precio: " + money(svc.PriceMinor, svc.Currency)
		if in.UseReward {
			if err := s.checkReward(ctx, t.conv.BusinessID, svc.ID, customer, st.program); err != nil {
				return nil, err
			}
			p.UseLoyaltyReward, price = true, "Precio: gratis con tu premio de fidelización 🎁"
		}
		lines := []string{
			fmt.Sprintf("*%s* con %s", svc.Name, names[pro]),
			whenShort(start.In(loc)),
			price,
		}
		if customer == nil {
			full := strings.Join(strings.Fields(in.Name), " ")
			if full == "" || len([]rune(full)) > maxNameRunes {
				return nil, toolError("el cliente es nuevo: pregúntale su nombre y apellido y pásalo en nombre_cliente")
			}
			p.CustomerName = full
			lines = append(lines, "A nombre de: "+full)
		}
		p.Summary = strings.Join(lines, "\n")
	case ToolProposeWaitlist:
		if err := s.proposeWaitlist(in, cat, names, customer, loc, now, &p); err != nil {
			return nil, err
		}
	case ToolProposeCancel, ToolProposeReschedule:
		v, err := upcomingVisit(customer, in.AppointmentID)
		if err != nil {
			return nil, err
		}
		p.AppointmentID = v.ID
		if name == ToolProposeCancel {
			p.Kind = domain.ProposalCancel
			p.Summary = fmt.Sprintf("*%s* con %s\n%s", v.Service, v.Professional, whenShort(v.Start.In(loc)))
			p.ExpiresAt = domain.ProposalExpiry(now, v.Start)
			break
		}
		start, err := s.offeredStart(ctx, t.conv.BusinessID, v.ServiceID, v.ProfessionalID, in.Date, in.Time, loc)
		if err != nil {
			return nil, err
		}
		p.Kind, p.Start = domain.ProposalReschedule, start
		p.Summary = fmt.Sprintf("*%s* con %s\nAntes: %s\nAhora: %s", v.Service, v.Professional, whenShort(v.Start.In(loc)), whenShort(start.In(loc)))
	default:
		return nil, toolError("herramienta desconocida")
	}
	if p.ExpiresAt.IsZero() {
		p.ExpiresAt = domain.ProposalExpiry(now, p.Start)
	}
	st.proposal = &p
	return map[string]any{"ok": true, "resumen": p.Summary, "nota": proposalNote}, nil
}

// proposeWaitlist checks a waitlist proposal: the service, the professional, a date from today
// on and the band. The waitlist checks again, when the customer accepts, that the day is still
// full and the limits.
func (s *Service) proposeWaitlist(in proposalInput, cat Catalog, names map[uuid.UUID]string, customer *Customer, loc *time.Location,
	now time.Time, p *domain.Proposal,
) error {
	if s.waitlist == nil {
		return toolError("herramienta desconocida")
	}
	svc := findService(cat, in.ServiceID)
	if svc == nil {
		return toolError("ese servicio no existe en este negocio; usa un id de la sección Servicios")
	}
	who := "con cualquier profesional"
	if raw := strings.TrimSpace(in.ProfessionalID); raw != "" {
		pro, err := uuid.Parse(raw)
		if err != nil || !slices.Contains(svc.ProfessionalIDs, pro) {
			return toolError("ese profesional no hace este servicio")
		}
		p.ProfessionalID, who = pro, "con "+names[pro]
	}
	day, err := time.ParseInLocation(time.DateOnly, strings.TrimSpace(in.Date), loc)
	if err != nil {
		return toolError("fecha inválida (usa AAAA-MM-DD)")
	}
	if day.Before(dayStart(now.In(loc))) {
		return toolError("esa fecha ya pasó")
	}
	window, ok := waitlistWindows[strings.TrimSpace(in.Band)]
	if !ok {
		return toolError("franja inválida: manana, tarde, noche o todo_el_dia")
	}
	p.Kind, p.ServiceID, p.WaitlistDate, p.WaitlistWindow = domain.ProposalWaitlist, svc.ID, day.Format(time.DateOnly), window
	lines := []string{
		fmt.Sprintf("*%s* %s", svc.Name, who),
		fmt.Sprintf("%s %d de %s, %s", weekdays[day.Weekday()], day.Day(), months[day.Month()], waitlistWindowText[window]),
		"Si se libera un horario te avisamos por aquí y por correo. No es una cita: gana quien reserve primero.",
	}
	if customer == nil {
		full := strings.Join(strings.Fields(in.Name), " ")
		if full == "" || len([]rune(full)) > maxNameRunes {
			return toolError("el cliente es nuevo: pregúntale su nombre y apellido y pásalo en nombre_cliente")
		}
		p.CustomerName = full
		lines = append(lines, "A nombre de: "+full)
	}
	p.Summary = strings.Join(lines, "\n")
	return nil
}

func dayStart(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// checkReward checks the customer has an available reward and the program gives the service for
// free (FID-6); scheduling checks it again, under lock, when the customer accepts.
func (s *Service) checkReward(ctx context.Context, businessID, serviceID uuid.UUID, customer *Customer, program *LoyaltyProgram) error {
	switch {
	case s.loyalty == nil || program == nil:
		return toolError("este negocio no tiene programa de fidelización; propón la cita sin usar_premio")
	case !program.Rewards(serviceID):
		return toolError("ese servicio no se da gratis con el premio; ofrece uno de los servicios gratis del programa o la cita con su precio")
	case customer == nil || customer.ID == uuid.Nil:
		return toolError("el cliente es nuevo y no tiene premios; propón la cita sin usar_premio")
	}
	c, err := s.loyalty.Card(ctx, businessID, customer.ID)
	if err != nil {
		return err
	}
	if c.Available == 0 {
		return toolError("el cliente no tiene premios disponibles (consultar_tarjeta); propón la cita sin usar_premio")
	}
	return nil
}

func findService(cat Catalog, id string) *CatalogService {
	for i := range cat.Services {
		if cat.Services[i].ID.String() == strings.TrimSpace(id) {
			return &cat.Services[i]
		}
	}
	return nil
}

// offeredStart is the start of a local date and time if the engine offers it now.
func (s *Service) offeredStart(ctx context.Context, businessID, serviceID, professionalID uuid.UUID, date, clock string, loc *time.Location) (time.Time, error) {
	local, err := time.ParseInLocation("2006-01-02 15:04", strings.TrimSpace(date)+" "+strings.TrimSpace(clock), loc)
	if err != nil {
		return time.Time{}, toolError("fecha u hora inválida (usa AAAA-MM-DD y HH:MM)")
	}
	starts, err := s.knowledge.DaySlots(ctx, businessID, serviceID, professionalID, local.Format(time.DateOnly))
	if errors.Is(err, ErrOutsideWindow) || errors.Is(err, ErrNotFound) {
		return time.Time{}, toolError("ese día no se puede reservar con ese profesional; busca otro con buscar_horarios")
	}
	if err != nil {
		return time.Time{}, err
	}
	for _, st := range starts {
		if st.Equal(local) {
			return st.UTC(), nil
		}
	}
	return time.Time{}, toolError("ese horario no está libre; usa uno que hayas visto en buscar_horarios")
}

// upcomingVisit is a pending or confirmed upcoming appointment of the customer.
func upcomingVisit(c *Customer, raw string) (Visit, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if c == nil || err != nil {
		return Visit{}, toolError("esa cita no es de este cliente; usa un id de Próximas citas")
	}
	for _, v := range c.Upcoming {
		if v.ID != id {
			continue
		}
		if v.Status != "PENDING_CONFIRMATION" && v.Status != "CONFIRMED" {
			return Visit{}, toolError("esa cita ya no se puede cambiar ni cancelar (estado: " + statusText(v.Status) + ")")
		}
		return v, nil
	}
	return Visit{}, toolError("esa cita no es de este cliente; usa un id de Próximas citas")
}

// Replies to the proposal buttons.
const (
	textProposalGone = "Esa propuesta ya no está vigente. Escríbeme qué necesitas y lo revisamos de nuevo."
	textProposalDone = "Eso ya quedó listo 👍"
	textTechnical    = "No pude completarlo por un problema técnico. Toca el botón de nuevo en unos minutos o escribe *HUMANO* para hablar con el equipo."
)

// acceptProposal answers the button of a proposal: no carries nothing out; yes does it now, in
// a savepoint of the turn's transaction, and closes the proposal. A rule that refuses it is
// explained; a technical failure leaves the proposal open to press again; a busy agenda returns
// ErrBusy (the turn is retried).
func (s *Service) acceptProposal(ctx context.Context, tx Tx, conv domain.Conversation, button string, now time.Time) (domain.Reply, error) {
	text := func(t string) domain.Reply { return domain.Reply{Kind: domain.KindText, Text: t} }
	id, yes, ok := domain.ParseProposalButton(button)
	if !ok || s.booking == nil {
		return text(textProposalGone), nil
	}
	p, err := tx.ProposalForUpdate(ctx, conv.BusinessID, id)
	if errors.Is(err, ErrNotFound) || (err == nil && p.CustomerPhone != conv.CustomerPhone) {
		return text(textProposalGone), nil
	}
	if err != nil {
		return domain.Reply{}, err
	}
	if !p.UsedAt.IsZero() {
		if p.Result == domain.ResultAccepted {
			return text(textProposalDone), nil
		}
		return text(textProposalGone), nil
	}
	if !p.Open(now) {
		return text(textProposalGone), nil
	}
	p.UsedAt = now
	if !yes {
		p.Result = domain.ResultDeclined
		return text(declinedText(p.Kind)), tx.CloseProposal(ctx, p)
	}
	var appointment uuid.UUID
	err = tx.Savepoint(ctx, func(ctx context.Context) (err error) {
		switch p.Kind {
		case domain.ProposalBook:
			appointment, err = s.booking.Book(ctx, BookingRequest{BusinessID: p.BusinessID, ServiceID: p.ServiceID,
				ProfessionalID: p.ProfessionalID, Phone: p.CustomerPhone, Name: p.CustomerName, Start: p.Start,
				UseLoyaltyReward: p.UseLoyaltyReward})
		case domain.ProposalCancel:
			err = s.booking.Cancel(ctx, p.BusinessID, p.AppointmentID, p.CustomerPhone)
		case domain.ProposalReschedule:
			err = s.booking.Reschedule(ctx, p.BusinessID, p.AppointmentID, p.CustomerPhone, p.Start)
		case domain.ProposalWaitlist:
			if s.waitlist == nil {
				return ErrNotBookable
			}
			err = s.waitlist.Join(ctx, WaitlistRequest{BusinessID: p.BusinessID, ServiceID: p.ServiceID,
				ProfessionalID: p.ProfessionalID, Phone: p.CustomerPhone, Name: p.CustomerName, Date: p.WaitlistDate,
				Window: p.WaitlistWindow})
		}
		return err
	})
	attrs := []any{slog.String("business_id", p.BusinessID.String()), slog.String("proposal_id", p.ID.String()), slog.String("kind", string(p.Kind))}
	if errors.Is(err, ErrBusy) {
		return domain.Reply{}, err
	}
	code, reply := refusal(err, p.Kind)
	switch {
	case err == nil:
		p.Result, p.AppointmentID = domain.ResultAccepted, cmpOr(appointment, p.AppointmentID)
		reply = acceptedText(p)
	case code == "":
		s.logger.ErrorContext(ctx, "assistant proposal failed", append(attrs, slog.String("error", err.Error()))...)
		return text(textTechnical), nil
	default:
		p.Result, p.ErrorCode = domain.ResultFailed, code
	}
	s.logger.InfoContext(ctx, "assistant proposal answered", append(attrs, slog.String("result", string(p.Result)), slog.String("code", p.ErrorCode))...)
	return text(reply), tx.CloseProposal(ctx, p)
}

func cmpOr(a, b uuid.UUID) uuid.UUID {
	if a != uuid.Nil {
		return a
	}
	return b
}

// refusal is the code and the explanation of a rule that refused an accepted proposal; "" for
// a technical error.
func refusal(err error, kind domain.ProposalKind) (string, string) {
	switch {
	case err == nil:
		return "", ""
	case errors.Is(err, ErrSlotTaken):
		return "SLOT_TAKEN", "Lo siento, ese horario se acaba de ocupar 😕 ¿Quieres que busque otro cercano?"
	case errors.Is(err, ErrTooManyAppointments):
		return "TOO_MANY", "Ya tienes el máximo de citas activas en este negocio. Para agendar otra, cancela alguna o escribe *HUMANO* para hablar con el equipo."
	case errors.Is(err, ErrNotBookable):
		return "NOT_BOOKABLE", "Ese servicio o profesional ya no se puede reservar en esa fecha. ¿Buscamos otra opción?"
	case errors.Is(err, ErrCutoffPassed):
		what := "cambiarla"
		if kind == domain.ProposalCancel {
			what = "cancelarla"
		}
		return "CUTOFF", "Ya pasó el plazo del negocio para " + what + " por aquí. Si necesitas ayuda, escribe *HUMANO* y te atiende una persona del equipo."
	case errors.Is(err, ErrRescheduleLimit):
		return "RESCHEDULE_LIMIT", "Esta cita ya se cambió el máximo de veces que permite el negocio. Escribe *HUMANO* si necesitas ayuda."
	case errors.Is(err, ErrNotChangeable), errors.Is(err, ErrNotFound):
		return "NOT_CHANGEABLE", "Esa cita ya no se puede cambiar (puede que ya esté cancelada o atendida)."
	case errors.Is(err, ErrInvalidName):
		return "INVALID_NAME", "Necesito tu nombre y apellido para agendar. ¿Cómo te llamas?"
	case errors.Is(err, ErrWaitlistSlotsAvailable):
		return "WAITLIST_SLOTS_AVAILABLE", "¡Buenas noticias! Ya hay horarios libres ese día, así que no hace falta la lista de espera. ¿Te busco uno?"
	case errors.Is(err, ErrWaitlistLimit):
		return "WAITLIST_LIMIT", "Ya estás en el máximo de listas de espera de este negocio. Puedes salir de alguna desde la app de Booka o escribir *HUMANO*."
	case errors.Is(err, ErrWaitlistDuplicate):
		return "WAITLIST_DUPLICATE", "Ya estás en la lista de espera de ese servicio para ese día 👍 Te avisamos si se libera un horario."
	case errors.Is(err, ErrRewardUnavailable):
		return "REWARD_UNAVAILABLE", "Ya no tienes un premio disponible para ese servicio. ¿Quieres que lo agende con su precio normal?"
	}
	return "", ""
}

func acceptedText(p domain.Proposal) string {
	switch p.Kind {
	case domain.ProposalCancel:
		return "Listo, tu cita fue cancelada:\n" + p.Summary + "\n\nSi quieres agendar otra, escríbeme."
	case domain.ProposalReschedule:
		return "✅ Listo, cambié tu cita:\n" + p.Summary
	case domain.ProposalWaitlist:
		return "✅ Listo, quedaste en la lista de espera:\n" + p.Summary +
			"\n\nSi ya no lo necesitas, puedes salir de la lista desde la app de Booka o escribirme."
	case domain.ProposalBook:
	}
	return "✅ ¡Listo! Tu cita quedó agendada:\n" + p.Summary +
		"\n\nAntes de la cita te llegará un recordatorio. Si necesitas cambiarla o cancelarla, escríbeme por aquí."
}

func declinedText(k domain.ProposalKind) string {
	switch k {
	case domain.ProposalCancel:
		return "Perfecto, tu cita sigue en pie 👍"
	case domain.ProposalReschedule:
		return "Perfecto, tu cita queda como estaba 👍"
	case domain.ProposalWaitlist:
		return "Entendido, no te anoto. Si quieres, te busco otro día con cupo."
	case domain.ProposalBook:
	}
	return "Claro. ¿Qué quieres cambiar: el día, la hora, el profesional o el servicio?"
}

// whenShort is "jueves 17 de diciembre, 4:10 p. m.".
func whenShort(t time.Time) string {
	h, suffix := t.Hour(), "a. m."
	if h >= 12 {
		suffix = "p. m."
	}
	if h %= 12; h == 0 {
		h = 12
	}
	return fmt.Sprintf("%s %d de %s, %d:%02d %s", weekdays[t.Weekday()], t.Day(), months[t.Month()], h, t.Minute(), suffix)
}
