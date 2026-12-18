package cloudapi

import (
	"context"
	"errors"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/meta"
)

// Signup implements application.MetaSignup (BOT7 M4) over the Graph client: every call but the
// code exchange runs with the business token it is given.
type Signup struct {
	c         *meta.Client
	appID     string
	appSecret string
}

// NewSignup builds the adapter; appSecret is WHATSAPP_APP_SECRET (never logged).
func NewSignup(c *meta.Client, appID, appSecret string) *Signup {
	return &Signup{c: c, appID: appID, appSecret: appSecret}
}

var _ application.MetaSignup = (*Signup)(nil)

// Exchange implements application.MetaSignup.
func (s *Signup) Exchange(ctx context.Context, code string) (string, error) {
	return s.c.ExchangeCode(ctx, s.appID, s.appSecret, code)
}

// Number implements application.MetaSignup: the number must be one of the account's, and
// readable with the business token.
func (s *Signup) Number(ctx context.Context, token, wabaID, phoneNumberID string) (application.SignupNumber, error) {
	c := s.c.WithToken(token)
	ok, err := c.AccountHasNumber(ctx, wabaID, phoneNumberID)
	if err != nil {
		return application.SignupNumber{}, notFound(err)
	}
	if !ok {
		return application.SignupNumber{}, application.ErrNotFound
	}
	n, err := c.NumberState(ctx, phoneNumberID)
	if err != nil {
		return application.SignupNumber{}, notFound(err)
	}
	return application.SignupNumber{Phone: meta.E164(n.DisplayPhoneNumber), Registered: n.PlatformType == "CLOUD_API"}, nil
}

// notFound turns a refusal by Meta (unknown id, no permission over it) into ErrNotFound.
func notFound(err error) error {
	var e *meta.Error
	if errors.As(err, &e) && (e.Rejected() || e.Code == meta.CodePermission) {
		return application.ErrNotFound
	}
	return err
}

// Subscribe implements application.MetaSignup.
func (s *Signup) Subscribe(ctx context.Context, token, wabaID string) error {
	return s.c.WithToken(token).SubscribeApp(ctx, wabaID)
}

// Unsubscribe implements application.MetaSignup.
func (s *Signup) Unsubscribe(ctx context.Context, token, wabaID string) error {
	return s.c.WithToken(token).UnsubscribeApp(ctx, wabaID)
}

// Register implements application.MetaSignup.
func (s *Signup) Register(ctx context.Context, token, phoneNumberID, pin string) error {
	return s.c.WithToken(token).Register(ctx, phoneNumberID, pin)
}

// Health implements application.MetaSignup.
func (s *Signup) Health(ctx context.Context, token, phoneNumberID string) (application.MetaHealth, error) {
	n, err := s.c.WithToken(token).NumberState(ctx, phoneNumberID)
	if err != nil {
		return application.MetaHealth{}, err
	}
	return application.MetaHealth{Serving: n.Status == "CONNECTED", Status: n.Status, Quality: n.QualityRating}, nil
}

// Code implements application.MetaSignup: Meta's class of error (META_<code> when it refused the
// request itself), never its text.
func (s *Signup) Code(err error) string {
	var e *meta.Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &e):
		return e.Code
	case errors.Is(err, context.DeadlineExceeded):
		return "TIMEOUT"
	}
	return "ERROR"
}

// Rejected implements application.MetaSignup.
func (s *Signup) Rejected(err error) bool {
	var e *meta.Error
	return errors.As(err, &e) && e.Rejected()
}

// Revoked implements application.MetaSignup: the token was rejected or lost its permission over
// the number.
func (s *Signup) Revoked(err error) bool {
	var e *meta.Error
	return errors.As(err, &e) && (e.Code == meta.CodeAuth || e.Code == meta.CodePermission)
}
