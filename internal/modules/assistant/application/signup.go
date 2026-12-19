package application

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// BOT7 M4 (ADR-0041 §4): the owner connects the business's own WhatsApp number with Meta's
// Embedded Signup. The browser runs Meta's flow and sends Booka the code and the ids it returned;
// Booka trades the code for the business token, checks the number belongs to that account,
// subscribes its app to the account's webhooks, registers a new number (a WhatsApp Business app
// number, coexistence, is already registered) and keeps the token sealed. The number then serves
// like any Meta channel, sent with its own token.

// MetaSignupConfig is what the portal needs to open Meta's flow (public values).
type MetaSignupConfig struct {
	AppID    string // META_APP_ID
	ConfigID string // META_EMBEDDED_SIGNUP_CONFIG_ID
}

// MetaSignupView tells the portal it can offer "Connect with WhatsApp" and how.
type MetaSignupView struct {
	AppID    string
	ConfigID string
}

// Field error codes of the connection.
const (
	CodeInvalidCode = "INVALID_CODE" // the code is missing, malformed, expired or used
)

// AuditMetaConnected is recorded when the owner connects their own Meta number.
const AuditMetaConnected = "assistant.meta_connected"

// MetaConnectInput is what Embedded Signup returned to the browser.
type MetaConnectInput struct {
	Code          string
	WABAID        string
	PhoneNumberID string
	AcceptTerms   bool
	TermsVersion  string
}

// signupAvailable: the owners connect Meta numbers here.
func (s *Service) signupAvailable() bool {
	return s.cfg.Enabled && s.cfg.Provider == domain.ProviderMeta && s.signup != nil && s.sealer != nil && s.meta != nil &&
		s.cfg.MetaSignup.AppID != "" && s.cfg.MetaSignup.ConfigID != ""
}

// ConnectMeta connects the business's own number (OWNER) with what Embedded Signup returned.
func (s *Service) ConnectMeta(ctx context.Context, p identity.Principal, businessID uuid.UUID, in MetaConnectInput) (ChannelView, error) {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, identity.RolesOwner...); err != nil {
		return ChannelView{}, err
	}
	var verr ValidationError
	if in.Code == "" || len(in.Code) > 2048 {
		verr.Fields = append(verr.Fields, FieldError{"code", CodeInvalidCode})
	}
	if !metaID.MatchString(in.WABAID) {
		verr.Fields = append(verr.Fields, FieldError{"wabaId", CodeInvalidID})
	}
	switch {
	case !metaID.MatchString(in.PhoneNumberID):
		verr.Fields = append(verr.Fields, FieldError{"phoneNumberId", CodeInvalidID})
	case s.bookaNumber(in.PhoneNumberID):
		verr.Fields = append(verr.Fields, FieldError{"phoneNumberId", CodeBookaNumber})
	}
	switch {
	case !in.AcceptTerms:
		verr.Fields = append(verr.Fields, FieldError{"acceptTerms", CodeTermsRequired})
	case in.TermsVersion != domain.MetaTermsVersion:
		verr.Fields = append(verr.Fields, FieldError{"termsVersion", CodeTermsVersion})
	}
	if len(verr.Fields) > 0 {
		return ChannelView{}, &verr
	}
	if !s.cfg.Enabled {
		return ChannelView{}, ErrDisabled
	}
	if !s.signupAvailable() {
		return ChannelView{}, ErrLinkUnavailable
	}
	if err := s.planAllows(ctx, businessID); err != nil {
		return ChannelView{}, err
	}
	if _, err := s.biz.BusinessInfo(ctx, businessID); err != nil {
		return ChannelView{}, err
	}
	// Refused before calling Meta (a code is used once): the same checks run again below, locked.
	if err := s.store.WithinTx(ctx, func(tx Tx) error { return s.connectable(ctx, tx, businessID, in.PhoneNumberID) }); err != nil {
		return ChannelView{}, err
	}

	token, err := s.signup.Exchange(ctx, in.Code)
	if err != nil {
		if s.signup.Rejected(err) {
			return ChannelView{}, &ValidationError{Fields: []FieldError{{"code", CodeInvalidCode}}}
		}
		return ChannelView{}, s.signupFailed(ctx, "exchange", businessID, err)
	}
	num, err := s.signup.Number(ctx, token, in.WABAID, in.PhoneNumberID)
	switch {
	case errors.Is(err, ErrNotFound):
		return ChannelView{}, &ValidationError{Fields: []FieldError{{"phoneNumberId", CodeUnknownMetaNumber}}}
	case err != nil:
		return ChannelView{}, s.signupFailed(ctx, "number", businessID, err)
	case !e164.MatchString(num.Phone):
		s.logger.ErrorContext(ctx, "assistant meta number without a phone", slog.String("business_id", businessID.String()))
		return ChannelView{}, fmt.Errorf("%w (number)", ErrGateway)
	}
	if err := s.signup.Subscribe(ctx, token, in.WABAID); err != nil {
		return ChannelView{}, s.signupFailed(ctx, "subscribe", businessID, err)
	}
	var pin string
	if !num.Registered {
		if pin, err = newPIN(); err != nil {
			return ChannelView{}, err
		}
		if err := s.signup.Register(ctx, token, in.PhoneNumberID, pin); err != nil {
			return ChannelView{}, s.signupFailed(ctx, "register", businessID, err)
		}
	}
	owner := businessID[:]
	sealedToken, err := s.sealer.Seal([]byte(token), owner)
	if err != nil {
		return ChannelView{}, err
	}
	var sealedPIN []byte
	if pin != "" {
		if sealedPIN, err = s.sealer.Seal([]byte(pin), owner); err != nil {
			return ChannelView{}, err
		}
	}

	now := s.clock.Now()
	var c domain.Channel
	err = s.store.WithinTx(ctx, func(tx Tx) error {
		if err := s.connectable(ctx, tx, businessID, in.PhoneNumberID); err != nil {
			return err
		}
		prev, err := tx.ChannelForUpdate(ctx, businessID)
		exists := err == nil
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		c = domain.Channel{
			BusinessID: businessID, Provider: domain.ProviderMeta, PhoneNumberID: in.PhoneNumberID, WABAID: in.WABAID,
			Status: domain.ChannelConnected, Phone: num.Phone, Enabled: true, LinkedAt: now,
			TermsVersion: in.TermsVersion, TermsAcceptedBy: p.UserID, TermsAcceptedAt: now, CreatedAt: now, UpdatedAt: now,
		}
		if exists {
			c.CreatedAt = prev.CreatedAt
			if prev.Active() {
				c.Enabled, c.LinkedAt = prev.Enabled, prev.LinkedAt // the same number connected again
			}
		}
		if err := tx.SaveChannel(ctx, c); err != nil {
			return err
		}
		created := now
		if old, err := tx.MetaCredentials(ctx, businessID); err == nil {
			created = old.CreatedAt
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := tx.SaveMetaCredentials(ctx, MetaCredentials{
			BusinessID: businessID, Token: sealedToken, PIN: sealedPIN, KeyVersion: 1, CreatedAt: created, UpdatedAt: now,
		}); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.New(ctx, now, AuditMetaConnected, audit.Success).Actor(p.UserID).Business(businessID).
			Resource("assistant_channel", businessID.String()).Meta("phone_number_id", in.PhoneNumberID).
			Meta("registered_by_booka", strconv.FormatBool(pin != "")).Meta("terms_version", in.TermsVersion))
	})
	if err != nil {
		return ChannelView{}, err
	}
	s.logger.InfoContext(ctx, "assistant meta number connected", slog.String("business_id", businessID.String()),
		slog.Bool("registered_by_booka", pin != ""))
	return s.view(c, true), nil
}

// connectable refuses a business already served by another number (or by Evolution) and a
// number that serves another business; the same number connected again is allowed (a new token).
func (s *Service) connectable(ctx context.Context, tx Tx, businessID uuid.UUID, phoneNumberID string) error {
	prev, err := tx.ChannelForUpdate(ctx, businessID)
	switch {
	case errors.Is(err, ErrNotFound):
	case err != nil:
		return err
	case prev.Active() && (prev.Evolution() || prev.PhoneNumberID != phoneNumberID):
		return ErrAlreadyLinked
	}
	other, err := tx.ChannelByPhoneNumberID(ctx, phoneNumberID)
	switch {
	case errors.Is(err, ErrNotFound):
		return nil
	case err != nil:
		return err
	case other.BusinessID != businessID:
		return ErrNumberInUse
	}
	return nil
}

func (s *Service) signupFailed(ctx context.Context, step string, businessID uuid.UUID, err error) error {
	s.logger.ErrorContext(ctx, "assistant meta signup failed", slog.String("step", step),
		slog.String("business_id", businessID.String()), slog.String("code", s.signup.Code(err)))
	return fmt.Errorf("%w (%s)", ErrGateway, step)
}

// newPIN is a random two-step verification PIN of 6 digits.
func newPIN() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// MetaTokens gives the Meta messenger the business token of a number a business connected
// itself; "" for Booka's own numbers (they are sent with Booka's token).
type MetaTokens struct {
	store  Store
	sealer Sealer
}

// NewMetaTokens builds the token source; a nil sealer gives "" for every number.
func NewMetaTokens(store Store, sealer Sealer) *MetaTokens {
	return &MetaTokens{store: store, sealer: sealer}
}

// Token returns the business token of the active channel of phoneNumberID.
func (m *MetaTokens) Token(ctx context.Context, phoneNumberID string) (string, error) {
	if m == nil || m.sealer == nil {
		return "", nil
	}
	var creds MetaCredentials
	found := false
	err := m.store.WithinTx(ctx, func(tx Tx) error {
		c, err := tx.ChannelByPhoneNumberID(ctx, phoneNumberID)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		creds, err = tx.MetaCredentials(ctx, c.BusinessID)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		found = err == nil
		return err
	})
	if err != nil || !found {
		return "", err
	}
	tok, err := m.sealer.Open(creds.Token, creds.BusinessID[:])
	if err != nil {
		return "", fmt.Errorf("assistant: meta token of a business not opened: %w", err)
	}
	return string(tok), nil
}

// openToken reads and opens the business token inside a transaction; "" without credentials.
func (s *Service) openToken(ctx context.Context, tx Tx, businessID uuid.UUID) (string, error) {
	creds, err := tx.MetaCredentials(ctx, businessID)
	if errors.Is(err, ErrNotFound) || s.sealer == nil {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	tok, err := s.sealer.Open(creds.Token, businessID[:])
	if err != nil {
		return "", err
	}
	return string(tok), nil
}

// disconnectMeta stops the webhooks of an account a business connected itself, after its channel
// was removed (best effort: the token may be revoked already). Its credentials are deleted by
// the caller.
func (s *Service) disconnectMeta(ctx context.Context, businessID uuid.UUID, token, wabaID string) {
	if token == "" || wabaID == "" || s.signup == nil {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := s.signup.Unsubscribe(cctx, token, wabaID); err != nil {
		s.logger.WarnContext(ctx, "assistant meta account not unsubscribed", slog.String("business_id", businessID.String()),
			slog.String("code", s.signup.Code(err)))
	}
}

// monitorMeta checks a number a business connected itself (worker, every MonitorInterval): a
// number Meta no longer serves, or whose token no longer works (the owner removed Booka in
// Meta or in the WhatsApp Business app), is DISCONNECTED; one serving again is CONNECTED.
func (s *Service) monitorMeta(ctx context.Context, c domain.Channel) {
	if s.signup == nil {
		return
	}
	var token string
	if err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		token, err = s.openToken(ctx, tx, c.BusinessID)
		return err
	}); err != nil {
		s.logger.ErrorContext(ctx, "assistant meta token not opened", slog.String("business_id", c.BusinessID.String()))
		return
	}
	if token == "" {
		return // a number of Booka's own account
	}
	h, err := s.signup.Health(ctx, token, c.PhoneNumberID)
	serving := h.Serving
	switch {
	case err != nil && s.signup.Revoked(err):
		serving = false
	case err != nil:
		s.logger.WarnContext(ctx, "assistant meta number not checked", slog.String("business_id", c.BusinessID.String()),
			slog.String("code", s.signup.Code(err)))
		return
	}
	if h.Quality == "RED" {
		s.logger.WarnContext(ctx, "assistant meta number with low quality", slog.String("business_id", c.BusinessID.String()))
	}
	want := domain.ChannelConnected
	if !serving {
		want = domain.ChannelDisconnected
	}
	if c.Status == want {
		return
	}
	err = s.store.WithinTx(ctx, func(tx Tx) error {
		cur, err := tx.ChannelForUpdate(ctx, c.BusinessID)
		if err != nil {
			return err
		}
		if !cur.Active() || cur.PhoneNumberID != c.PhoneNumberID || cur.Status == want {
			return nil
		}
		cur.Status, cur.UpdatedAt = want, s.clock.Now()
		return tx.SaveChannel(ctx, cur)
	})
	if err != nil {
		s.logger.ErrorContext(ctx, "assistant channel state not stored", slog.String("business_id", c.BusinessID.String()), slog.String("error", err.Error()))
		return
	}
	if want == domain.ChannelDisconnected {
		s.logger.WarnContext(ctx, "assistant meta number disconnected: the owner must connect it again", slog.String("business_id", c.BusinessID.String()),
			slog.String("meta_status", h.Status))
	} else {
		s.logger.InfoContext(ctx, "assistant meta number serving again", slog.String("business_id", c.BusinessID.String()))
	}
}
