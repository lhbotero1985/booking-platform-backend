package assistanttest

import (
	"context"
	"errors"
	"sync"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
)

// SignupError is an error of the fake Meta: Rejected for a bad code, Revoked for a token that no
// longer works.
type SignupError struct {
	Code     string
	Rejected bool
	Revoked  bool
}

func (e *SignupError) Error() string { return "meta: " + e.Code }

// Signup is an in-memory application.MetaSignup (BOT7 M4): Meta's Embedded Signup and the
// business's account.
type Signup struct {
	mu sync.Mutex
	// Codes are the valid codes and the token each gives (a code is used once).
	Codes map[string]string
	// Numbers are the numbers of each account, by "wabaID/phoneNumberID".
	Numbers map[string]application.SignupNumber
	// Subscribed counts the subscriptions of each account; Unsubscribed lists the stopped ones.
	Subscribed   map[string]int
	Unsubscribed []string
	// Registered holds the PIN each number was registered with.
	Registered map[string]string
	// States are the states of the numbers (absent: serving).
	States map[string]application.MetaHealth
	// Checks counts the Health calls by number.
	Checks map[string]int
	// RevokedTokens no longer work.
	RevokedTokens map[string]bool
	// Fail, when set, is returned by the call named by its key ("exchange", "number",
	// "subscribe", "unsubscribe", "register", "health").
	Fail map[string]error
}

// NewSignup returns a fake Meta without codes nor numbers.
func NewSignup() *Signup {
	return &Signup{
		Codes: map[string]string{}, Numbers: map[string]application.SignupNumber{}, Subscribed: map[string]int{},
		Registered: map[string]string{}, States: map[string]application.MetaHealth{}, Checks: map[string]int{},
		RevokedTokens: map[string]bool{}, Fail: map[string]error{},
	}
}

func (s *Signup) revoked(token string) error {
	if s.RevokedTokens[token] {
		return &SignupError{Code: "190", Revoked: true}
	}
	return nil
}

// Exchange implements application.MetaSignup.
func (s *Signup) Exchange(_ context.Context, code string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.Fail["exchange"]; err != nil {
		return "", err
	}
	tok, ok := s.Codes[code]
	if !ok {
		return "", &SignupError{Code: "100", Rejected: true}
	}
	delete(s.Codes, code)
	return tok, nil
}

// Number implements application.MetaSignup.
func (s *Signup) Number(_ context.Context, token, wabaID, phoneNumberID string) (application.SignupNumber, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.Fail["number"]; err != nil {
		return application.SignupNumber{}, err
	}
	if err := s.revoked(token); err != nil {
		return application.SignupNumber{}, err
	}
	n, ok := s.Numbers[wabaID+"/"+phoneNumberID]
	if !ok {
		return application.SignupNumber{}, application.ErrNotFound
	}
	if _, done := s.Registered[phoneNumberID]; done {
		n.Registered = true
	}
	return n, nil
}

// Subscribe implements application.MetaSignup.
func (s *Signup) Subscribe(_ context.Context, token, wabaID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.Fail["subscribe"]; err != nil {
		return err
	}
	if err := s.revoked(token); err != nil {
		return err
	}
	s.Subscribed[wabaID]++
	return nil
}

// Unsubscribe implements application.MetaSignup.
func (s *Signup) Unsubscribe(_ context.Context, token, wabaID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.Fail["unsubscribe"]; err != nil {
		return err
	}
	if err := s.revoked(token); err != nil {
		return err
	}
	s.Unsubscribed = append(s.Unsubscribed, wabaID)
	return nil
}

// Register implements application.MetaSignup.
func (s *Signup) Register(_ context.Context, token, phoneNumberID, pin string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.Fail["register"]; err != nil {
		return err
	}
	if err := s.revoked(token); err != nil {
		return err
	}
	s.Registered[phoneNumberID] = pin
	return nil
}

// Health implements application.MetaSignup.
func (s *Signup) Health(_ context.Context, token, phoneNumberID string) (application.MetaHealth, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Checks[phoneNumberID]++
	if err := s.Fail["health"]; err != nil {
		return application.MetaHealth{}, err
	}
	if err := s.revoked(token); err != nil {
		return application.MetaHealth{}, err
	}
	if h, ok := s.States[phoneNumberID]; ok {
		return h, nil
	}
	return application.MetaHealth{Serving: true, Status: "CONNECTED", Quality: "GREEN"}, nil
}

// Code implements application.MetaSignup.
func (s *Signup) Code(err error) string {
	var e *SignupError
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// Rejected implements application.MetaSignup.
func (s *Signup) Rejected(err error) bool {
	var e *SignupError
	return errors.As(err, &e) && e.Rejected
}

// Revoked implements application.MetaSignup.
func (s *Signup) Revoked(err error) bool {
	var e *SignupError
	return errors.As(err, &e) && e.Revoked
}
