package application

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// Config of the assistant.
type Config struct {
	// Enabled is the platform's switch (ASSISTANT_ENABLED): off, nothing is answered nor linked.
	Enabled bool
	// Allowlist (E.164), when set, are the only numbers the assistant answers (outside PROD).
	Allowlist []string
	// MaxInstances caps the linked numbers of the server (ASSISTANT_MAX_INSTANCES, §6.1).
	MaxInstances int
	// PublicAppURL is the client web (the business's page is PublicAppURL/<slug>; the privacy
	// policy, PublicAppURL/privacidad).
	PublicAppURL string
	// MaxMessagesPerHour caps what the model answers to one number (plan §9: 30); more are
	// received but not answered by the model.
	MaxMessagesPerHour int
	// Provider links the new numbers (ASSISTANT_PROVIDER, ADR-0041); "" is Evolution. Each
	// channel keeps the provider it was linked with.
	Provider domain.Provider
	// MetaSignup lets the owners connect their own number with Meta's Embedded Signup (BOT7 M4)
	// when Provider is meta; empty: they cannot.
	MetaSignup MetaSignupConfig
	// BookaNumberID is Booka's notifications number (WHATSAPP_PHONE_NUMBER_ID): no business's
	// assistant can use it, because the webhook keeps its messages in notifications.
	BookaNumberID string
}

// Deps of the service.
type Deps struct {
	Store Store
	// Gateway is Evolution: it links the owners' numbers and carries the Evolution channels.
	Gateway Gateway
	// Meta carries the channels of Meta's Cloud API (BOT7); nil until it is configured: their
	// messages are not sent.
	Meta Messenger
	// MetaNumbers checks the numbers the administrator links (BOT7 M5); nil: no Meta linking.
	MetaNumbers MetaNumbers
	// Signup onboards the owners' own Meta numbers and Sealer keeps their tokens (BOT7 M4); nil:
	// no Embedded Signup.
	Signup     MetaSignup
	Sealer     Sealer
	Businesses Businesses
	Authz      Authorizer
	Clock      clock.Clock
	Logger     *slog.Logger
	Config     Config
	// Model answers free text (BOT2); nil keeps the menu assistant of BOT1.
	Model Model
	// Knowledge reads the business, its catalog and agenda, and the customer for the model.
	Knowledge Knowledge
	// Booking carries out the proposals the customer accepts (BOT3); the model needs it.
	Booking Booking
	// Team names the members who answer from the inbox (BOT4); nil records them as "Equipo".
	Team Team
	// Notifier emails the team when a customer asks for a person (BOT4); nil sends nothing.
	Notifier TeamNotifier
	// Transcriber turns voice notes into text (BOT2a); nil asks the customer to write instead.
	Transcriber Transcriber
	// Loyalty reads the stamp card program and the customer's card (FID-6); nil: none.
	Loyalty Loyalty
}

// Service implements the assistant use cases.
type Service struct {
	store     Store
	gw        Gateway
	meta      Messenger
	metaNums  MetaNumbers
	signup    MetaSignup
	sealer    Sealer
	biz       Businesses
	authz     Authorizer
	clock     clock.Clock
	logger    *slog.Logger
	cfg       Config
	model     Model
	knowledge Knowledge
	booking   Booking
	team      Team
	notifier  TeamNotifier
	// transcriber: nil when voice notes are not understood.
	transcriber Transcriber
	// loyalty: nil when the model knows nothing of the loyalty program (FID-6).
	loyalty Loyalty
	// waitlist: nil when the model does not offer the waitlist (LE-5).
	waitlist Waitlist
	// plans: the assistant messages of each plan (phase PG); nil applies no caps.
	plans subscriptions.PlanFeatures
}

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	if d.Config.MaxMessagesPerHour == 0 {
		d.Config.MaxMessagesPerHour = 30
	}
	if d.Knowledge == nil || d.Booking == nil {
		d.Model = nil // the model needs the business's data and the bookings
	}
	if d.Config.Provider == "" {
		d.Config.Provider = domain.ProviderEvolution
	}
	return &Service{store: d.Store, gw: d.Gateway, meta: d.Meta, metaNums: d.MetaNumbers, signup: d.Signup, sealer: d.Sealer, biz: d.Businesses, authz: d.Authz, clock: d.Clock, logger: d.Logger, cfg: d.Config,
		model: d.Model, knowledge: d.Knowledge, booking: d.Booking, team: d.Team, notifier: d.Notifier,
		transcriber: d.Transcriber, loyalty: d.Loyalty}
}

// SetLoyalty lets the model explain the business's stamp card, read the customer's card and book
// the free service of a reward (FID-6). Wiring only, before serving.
func (s *Service) SetLoyalty(l Loyalty) { s.loyalty = l }

// SetWaitlist lets the model offer the waitlist of a full day (LE-5, ADR-0044). Wiring only,
// before serving.
func (s *Service) SetWaitlist(w Waitlist) { s.waitlist = w }

// Field error codes (Problem.errors[].message).
const (
	CodeRequired      = "REQUIRED"
	CodeTermsRequired = "TERMS_NOT_ACCEPTED"
	CodeTermsVersion  = "TERMS_VERSION_OUTDATED"
	CodeInvalidPhone  = "INVALID_PHONE"
)

// FieldError is a validation failure on one input field.
type FieldError struct {
	Field string
	Code  string
}

// ValidationError groups every invalid field of a request.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for _, f := range e.Fields {
		parts = append(parts, f.Field+":"+f.Code)
	}
	return "assistant: validation failed (" + strings.Join(parts, ", ") + ")"
}

// StatusUnlinked is the status of a business without a channel.
const StatusUnlinked = "UNLINKED"

// ChannelView is the WhatsApp number of a business as its team sees it.
type ChannelView struct {
	Status          string // StatusUnlinked or a domain.ChannelStatus
	Phone           string
	Enabled         bool
	LinkedAt        time.Time
	TermsVersion    string
	TermsAcceptedAt time.Time
	// CurrentTermsVersion is the version the owner must accept to link.
	CurrentTermsVersion string
	// Available: the platform's assistant is on.
	Available bool
	// Provider of the linked number (evolution or meta); "" when unlinked.
	Provider string
	// MetaSignup is set when the owner connects the number with Meta's Embedded Signup (BOT7
	// M4) instead of a QR.
	MetaSignup *MetaSignupView
	// Plan: what the plan of the business gives its assistant this month (phase PG); nil
	// without plans.
	Plan *PlanView
}

// currentTerms is the version the owner accepts to link a new number: Meta's terms when the new
// numbers are served by the Cloud API.
func (s *Service) currentTerms() string {
	if s.cfg.Provider == domain.ProviderMeta {
		return domain.MetaTermsVersion
	}
	return domain.TermsVersion
}

func (s *Service) view(c domain.Channel, found bool) ChannelView {
	v := ChannelView{Status: StatusUnlinked, CurrentTermsVersion: s.currentTerms(), Available: s.cfg.Enabled}
	if s.signupAvailable() {
		v.MetaSignup = &MetaSignupView{AppID: s.cfg.MetaSignup.AppID, ConfigID: s.cfg.MetaSignup.ConfigID}
	}
	if !found || c.Status == domain.ChannelRemoved {
		return v
	}
	v.Provider = string(c.Provider)
	if v.Provider == "" {
		v.Provider = string(domain.ProviderEvolution)
	}
	v.Status, v.Phone, v.Enabled, v.LinkedAt = string(c.Status), c.Phone, c.Enabled, c.LinkedAt
	v.TermsVersion, v.TermsAcceptedAt = c.TermsVersion, c.TermsAcceptedAt
	return v
}

// Channel returns the business's number (any member of its team). While it is being linked, the
// gateway is asked (best effort) so the page sees the phone linked as soon as it is.
func (s *Service) Channel(ctx context.Context, p identity.Principal, businessID uuid.UUID) (ChannelView, error) {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, identity.RolesStaff...); err != nil {
		return ChannelView{}, err
	}
	c, found, err := s.readChannel(ctx, businessID)
	if err != nil {
		return ChannelView{}, err
	}
	if found && c.Status == domain.ChannelLinking {
		if updated, ok := s.refresh(ctx, c); ok {
			c = updated
		}
	}
	v := s.view(c, found)
	if v.Plan, err = s.planView(ctx, businessID); err != nil {
		return ChannelView{}, err
	}
	return v, nil
}

func (s *Service) readChannel(ctx context.Context, businessID uuid.UUID) (domain.Channel, bool, error) {
	var c domain.Channel
	err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		c, err = tx.Channel(ctx, businessID)
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return domain.Channel{}, false, nil
	}
	return c, err == nil, err
}

// refresh asks the gateway for the channel's state and stores a change; false when nothing
// changed or the gateway did not answer.
func (s *Service) refresh(ctx context.Context, c domain.Channel) (domain.Channel, bool) {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	in, err := s.gw.FetchInstance(cctx, c.Instance)
	if errors.Is(err, ErrNotFound) {
		in, err = GatewayInstance{State: domain.GatewayClose}, nil
	}
	if err != nil {
		return c, false
	}
	if c.Status == domain.ChannelLinking && in.State == domain.GatewayClose {
		// Right after the phone accepts the link WhatsApp asks for a restart (code 515), and
		// Evolution may not reconnect (an instance it logged out never does). While
		// the owner is linking (the panel asks for the state), the saved session is reopened; an
		// abandoned link is left closed (the monitor does not do this).
		if _, err := s.gw.Connect(cctx, c.Instance, ""); err != nil {
			s.logger.WarnContext(ctx, "assistant instance not reconnected", slog.String("business_id", c.BusinessID.String()),
				slog.String("code", s.gw.Code(err)))
		}
		return c, false
	}
	return s.observe(ctx, c.BusinessID, c.Instance, in.State, in.Phone)
}

// observe stores what the gateway reported about an instance.
func (s *Service) observe(ctx context.Context, businessID uuid.UUID, instance, state, phone string) (domain.Channel, bool) {
	var out domain.Channel
	changed := false
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		c, err := tx.ChannelForUpdate(ctx, businessID)
		if err != nil {
			return err
		}
		if c.Instance != instance {
			return ErrNotFound
		}
		out = c
		next, ok := c.Observe(state, phone, s.clock.Now())
		if !ok {
			return nil
		}
		out, changed = next, true
		return tx.SaveChannel(ctx, next)
	})
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			s.logger.ErrorContext(ctx, "assistant channel state not stored", slog.String("business_id", businessID.String()), slog.String("error", err.Error()))
		}
		return domain.Channel{}, false
	}
	if changed {
		s.logger.InfoContext(ctx, "assistant channel state", slog.String("business_id", businessID.String()), slog.String("status", string(out.Status)))
	}
	return out, changed
}

// LinkInput starts linking the business's number.
type LinkInput struct {
	AcceptTerms  bool
	TermsVersion string
	// PhoneNumber (E.164), optional, asks for an 8-character pairing code besides the QR.
	PhoneNumber string
}

// LinkResult is what the owner needs to link the phone.
type LinkResult struct {
	Channel     ChannelView
	QR          string
	PairingCode string
}

var e164 = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)

// Link starts (or restarts) linking the business's WhatsApp number (OWNER): it records the terms
// the owner accepts, creates the business's instance in the gateway, points its events at Booka
// and returns the QR (and the pairing code when a number was given).
func (s *Service) Link(ctx context.Context, p identity.Principal, businessID uuid.UUID, in LinkInput) (LinkResult, error) {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, identity.RolesOwner...); err != nil {
		return LinkResult{}, err
	}
	var verr ValidationError
	switch {
	case !in.AcceptTerms:
		verr.Fields = append(verr.Fields, FieldError{"acceptTerms", CodeTermsRequired})
	case in.TermsVersion != domain.TermsVersion:
		verr.Fields = append(verr.Fields, FieldError{"termsVersion", CodeTermsVersion})
	}
	if in.PhoneNumber != "" && !e164.MatchString(in.PhoneNumber) {
		verr.Fields = append(verr.Fields, FieldError{"phoneNumber", CodeInvalidPhone})
	}
	if len(verr.Fields) > 0 {
		return LinkResult{}, &verr
	}
	if !s.cfg.Enabled {
		return LinkResult{}, ErrDisabled
	}
	if err := s.planAllows(ctx, businessID); err != nil {
		return LinkResult{}, err
	}
	if s.cfg.Provider != domain.ProviderEvolution {
		return LinkResult{}, ErrLinkUnavailable
	}
	now := s.clock.Now()
	var c domain.Channel
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		prev, err := tx.ChannelForUpdate(ctx, businessID)
		exists := err == nil
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if exists && (prev.Status == domain.ChannelConnected || (prev.Active() && !prev.Evolution())) {
			return ErrAlreadyLinked
		}
		if !exists || !prev.Active() {
			if err := tx.LockCapacity(ctx); err != nil {
				return err
			}
			n, err := tx.CountActiveChannels(ctx)
			if err != nil {
				return err
			}
			if n >= s.cfg.MaxInstances {
				return ErrCapacity
			}
		}
		c = domain.Channel{
			BusinessID: businessID, Provider: domain.ProviderEvolution, Instance: domain.InstanceName(businessID), Status: domain.ChannelLinking,
			Enabled: true, TermsVersion: in.TermsVersion, TermsAcceptedBy: p.UserID, TermsAcceptedAt: now,
			CreatedAt: now, UpdatedAt: now,
		}
		if exists {
			c.CreatedAt, c.Enabled = prev.CreatedAt, prev.Enabled || !prev.Active()
		}
		if err := tx.SaveChannel(ctx, c); err != nil {
			return err
		}
		e := audit.New(ctx, now, AuditLinkStarted, audit.Success).Actor(p.UserID).Business(businessID).
			Resource("assistant_channel", businessID.String()).Meta("terms_version", in.TermsVersion).
			Meta("pairing_code", strconv.FormatBool(in.PhoneNumber != ""))
		return tx.AppendAudit(ctx, e)
	})
	if err != nil {
		return LinkResult{}, err
	}
	if err := s.gw.CreateInstance(ctx, c.Instance); err != nil {
		return LinkResult{}, s.gatewayFailed(ctx, "create", businessID, err)
	}
	if err := s.gw.SetWebhook(ctx, c.Instance); err != nil {
		return LinkResult{}, s.gatewayFailed(ctx, "webhook", businessID, err)
	}
	number := strings.TrimPrefix(in.PhoneNumber, "+")
	link, err := s.gw.Connect(ctx, c.Instance, number)
	if err != nil {
		return LinkResult{}, s.gatewayFailed(ctx, "connect", businessID, err)
	}
	if number != "" && link.PairingCode == "" {
		// Evolution ties a connecting instance to its first session: after a QR (or a code asked
		// before) it gives no new code. The instance is created again instead of logged out:
		// Evolution never reconnects an instance it logged out, neither after the restart
		// WhatsApp asks for right after the pairing nor after its daily drops (found on QA,
		// 2026-12-17). A linked instance is never touched here.
		cur, err := s.gw.FetchInstance(ctx, c.Instance)
		if err != nil {
			return LinkResult{}, s.gatewayFailed(ctx, "fetch", businessID, err)
		}
		if cur.State == domain.GatewayOpen {
			s.observe(ctx, businessID, c.Instance, cur.State, cur.Phone)
			return LinkResult{}, ErrAlreadyLinked
		}
		if err := s.gw.ResetInstance(ctx, c.Instance); err != nil {
			return LinkResult{}, s.gatewayFailed(ctx, "reset", businessID, err)
		}
		if err := s.gw.SetWebhook(ctx, c.Instance); err != nil {
			return LinkResult{}, s.gatewayFailed(ctx, "webhook", businessID, err)
		}
		if link, err = s.gw.Connect(ctx, c.Instance, number); err != nil {
			return LinkResult{}, s.gatewayFailed(ctx, "connect", businessID, err)
		}
	}
	return LinkResult{Channel: s.view(c, true), QR: link.QR, PairingCode: link.PairingCode}, nil
}

func (s *Service) gatewayFailed(ctx context.Context, step string, businessID uuid.UUID, err error) error {
	s.logger.ErrorContext(ctx, "assistant gateway call failed", slog.String("step", step),
		slog.String("business_id", businessID.String()), slog.String("code", s.gw.Code(err)))
	return fmt.Errorf("%w (%s)", ErrGateway, step)
}

// Unlink unlinks the business's number (OWNER): the channel is REMOVED and its instance logged
// out and deleted. If the gateway fails, the monitor deletes the instance later.
func (s *Service) Unlink(ctx context.Context, p identity.Principal, businessID uuid.UUID) error {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, identity.RolesOwner...); err != nil {
		return err
	}
	now := s.clock.Now()
	var prev domain.Channel
	var metaToken string
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		c, err := tx.ChannelForUpdate(ctx, businessID)
		if errors.Is(err, ErrNotFound) || (err == nil && !c.Active()) {
			return ErrNotLinked
		}
		if err != nil {
			return err
		}
		prev = c
		if !c.Evolution() {
			// A number the business connected itself: its token is kept only to stop the
			// account's webhooks right after (BOT7 M4).
			if metaToken, err = s.openToken(ctx, tx, businessID); err != nil {
				s.logger.WarnContext(ctx, "assistant meta token not opened", slog.String("business_id", businessID.String()))
				metaToken = ""
			}
			if err := tx.DeleteMetaCredentials(ctx, businessID); err != nil {
				return err
			}
		}
		c.Status, c.Phone, c.LinkedAt, c.UpdatedAt = domain.ChannelRemoved, "", time.Time{}, now
		if err := tx.SaveChannel(ctx, c); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.New(ctx, now, AuditUnlinked, audit.Success).Actor(p.UserID).
			Business(businessID).Resource("assistant_channel", businessID.String()))
	})
	if err != nil {
		return err
	}
	if prev.Evolution() {
		s.deleteInstance(ctx, businessID, prev.Instance)
	} else {
		s.disconnectMeta(ctx, businessID, metaToken, prev.WABAID)
	}
	return nil
}

func (s *Service) deleteInstance(ctx context.Context, businessID uuid.UUID, instance string) {
	if err := s.gw.Logout(ctx, instance); err != nil {
		s.logger.WarnContext(ctx, "assistant instance not logged out", slog.String("business_id", businessID.String()), slog.String("code", s.gw.Code(err)))
	}
	if err := s.gw.DeleteInstance(ctx, instance); err != nil {
		s.logger.WarnContext(ctx, "assistant instance not deleted; the monitor retries", slog.String("business_id", businessID.String()), slog.String("code", s.gw.Code(err)))
	}
}

// SetEnabled switches the assistant of the business on or off (OWNER) without unlinking the
// number.
func (s *Service) SetEnabled(ctx context.Context, p identity.Principal, businessID uuid.UUID, enabled bool) (ChannelView, error) {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, identity.RolesOwner...); err != nil {
		return ChannelView{}, err
	}
	if enabled {
		if err := s.planAllows(ctx, businessID); err != nil {
			return ChannelView{}, err
		}
	}
	now := s.clock.Now()
	var out domain.Channel
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		c, err := tx.ChannelForUpdate(ctx, businessID)
		if errors.Is(err, ErrNotFound) || (err == nil && !c.Active()) {
			return ErrNotLinked
		}
		if err != nil {
			return err
		}
		out = c
		if c.Enabled == enabled {
			return nil
		}
		c.Enabled, c.UpdatedAt = enabled, now
		out = c
		if err := tx.SaveChannel(ctx, c); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.New(ctx, now, AuditEnabledChange, audit.Success).Actor(p.UserID).
			Business(businessID).Resource("assistant_channel", businessID.String()).Meta("enabled", strconv.FormatBool(enabled)))
	})
	if err != nil {
		return ChannelView{}, err
	}
	return s.view(out, true), nil
}

// allowed reports whether the assistant may answer phone (the allowlist outside PROD).
func (s *Service) allowed(phone string) bool {
	return len(s.cfg.Allowlist) == 0 || slices.Contains(s.cfg.Allowlist, phone)
}
