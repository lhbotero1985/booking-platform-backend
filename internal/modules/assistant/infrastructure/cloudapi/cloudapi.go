// Package cloudapi adapts the Graph client (internal/platform/meta) to the assistant's
// application.Messenger (BOT7, ADR-0041 §2): the messages of the numbers served by Meta's
// WhatsApp Cloud API, addressed by their phone number id.
package cloudapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/meta"
)

// Limits of an interactive message with reply buttons (WhatsApp Cloud API).
const (
	maxButtons     = 3
	maxButtonTitle = 20
	maxButtonID    = 256
	maxHeader      = 60
	maxBody        = 1024
	maxFooter      = 60
	maxText        = 4096
	// maxAudio bounds a downloaded voice note (WhatsApp audio is at most 16 MB).
	maxAudio = 16 << 20
)

// CodeNoMedia is the error of a voice note without a usable reference.
const CodeNoMedia = "NO_MEDIA"

// CodeTokenUnavailable is the error code when the business token of a number could not be read (retried).
const CodeTokenUnavailable = "TOKEN_UNAVAILABLE" //nolint:gosec // an error code, not a credential

// TokenSource gives the business token of a number a business connected itself (BOT7 M4); ""
// for Booka's own numbers, sent with the client's token.
type TokenSource interface {
	Token(ctx context.Context, phoneNumberID string) (string, error)
}

// Messenger implements application.Messenger.
type Messenger struct {
	c      *meta.Client
	tokens TokenSource
}

// New builds the adapter; every number is sent with c's token until WithTokens.
func New(c *meta.Client) *Messenger { return &Messenger{c: c} }

// WithTokens makes the numbers businesses connected themselves send with their own token.
func (m *Messenger) WithTokens(t TokenSource) *Messenger {
	m.tokens = t
	return m
}

// client is the Graph client of a number: its business token, or Booka's.
func (m *Messenger) client(ctx context.Context, line string) (*meta.Client, error) {
	if m.tokens == nil {
		return m.c, nil
	}
	tok, err := m.tokens.Token(ctx, line)
	if err != nil {
		return nil, &meta.Error{Code: CodeTokenUnavailable}
	}
	if tok == "" {
		return m.c, nil
	}
	return m.c.WithToken(tok), nil
}

var _ application.Messenger = (*Messenger)(nil)

// SendText implements application.Messenger.
func (m *Messenger) SendText(ctx context.Context, line, to, text string) (string, error) {
	c, err := m.client(ctx, line)
	if err != nil {
		return "", err
	}
	msg := meta.NewMessage(to, "text")
	msg.Text = &meta.Text{Body: cut(text, maxText)}
	return c.Send(ctx, line, msg)
}

// SendButtons implements application.Messenger: reply buttons (at most 3); a menu with more is
// refused (CodeGatewayRejected), so the assistant sends its text, which has the numbers.
func (m *Messenger) SendButtons(ctx context.Context, line, to, title, text, footer string, buttons []domain.Button) (string, error) {
	if len(buttons) == 0 || len(buttons) > maxButtons || strings.TrimSpace(text) == "" {
		return "", &meta.Error{Code: application.CodeGatewayRejected, Permanent: true}
	}
	in := &meta.Interactive{Type: "button", Body: meta.InteractiveText{Text: cut(text, maxBody)}}
	if t := strings.TrimSpace(title); t != "" {
		in.Header = &meta.InteractiveTitle{Type: "text", Text: cut(t, maxHeader)}
	}
	if f := strings.TrimSpace(footer); f != "" {
		in.Footer = &meta.InteractiveText{Text: cut(f, maxFooter)}
	}
	for _, b := range buttons {
		if b.ID == "" || len(b.ID) > maxButtonID {
			return "", &meta.Error{Code: application.CodeGatewayRejected, Permanent: true}
		}
		in.Action.Buttons = append(in.Action.Buttons, meta.ReplyButton{Type: "reply", Reply: meta.Reply{ID: b.ID, Title: cut(b.Label, maxButtonTitle)}})
	}
	c, err := m.client(ctx, line)
	if err != nil {
		return "", err
	}
	msg := meta.NewMessage(to, "interactive")
	msg.Interactive = in
	return c.Send(ctx, line, msg)
}

// mediaRef is the reference of a voice note received through Meta's webhook: its media id.
type mediaRef struct {
	ID string `json:"id"`
}

// DownloadAudio implements application.Messenger: the media id is read from Meta (which checks
// it belongs to the number) and the file downloaded; it is kept in memory only.
func (m *Messenger) DownloadAudio(ctx context.Context, line string, media json.RawMessage) (application.Audio, error) {
	var ref mediaRef
	if json.Unmarshal(media, &ref) != nil || ref.ID == "" || strings.ContainsAny(ref.ID, "/?#") {
		return application.Audio{}, &meta.Error{Code: CodeNoMedia, Permanent: true}
	}
	c, err := m.client(ctx, line)
	if err != nil {
		return application.Audio{}, err
	}
	info, err := c.Media(ctx, line, ref.ID)
	if err != nil {
		return application.Audio{}, err
	}
	if info.FileSize > maxAudio {
		return application.Audio{}, &meta.Error{Code: meta.CodeTooLarge, Permanent: true}
	}
	data, err := c.Download(ctx, info.URL, maxAudio)
	if err != nil {
		return application.Audio{}, err
	}
	return application.Audio{Data: data, MIME: info.MIMEType, Seconds: oggSeconds(data)}, nil
}

// oggSeconds is the length of an Ogg Opus file (WhatsApp's voice notes): the granule position of
// its last page counts 48 kHz samples. 0 when it is not Ogg.
func oggSeconds(data []byte) int {
	i := bytes.LastIndex(data, []byte("OggS"))
	if i < 0 || len(data) < i+14 {
		return 0
	}
	g := binary.LittleEndian.Uint64(data[i+6 : i+14])
	if g == 0 || g == ^uint64(0) || g > 48000*3600*24 {
		return 0
	}
	return int((g + 47999) / 48000)
}

var _ application.MetaNumbers = (*Messenger)(nil)

// MetaNumber implements application.MetaNumbers: a number Meta does not know, or the token
// cannot use, is application.ErrNotFound.
func (m *Messenger) MetaNumber(ctx context.Context, phoneNumberID string) (application.MetaNumber, error) {
	n, err := m.c.PhoneNumber(ctx, phoneNumberID)
	var e *meta.Error
	if errors.As(err, &e) && (e.Rejected() || e.Code == meta.CodePermission) {
		return application.MetaNumber{}, application.ErrNotFound
	}
	if err != nil {
		return application.MetaNumber{}, err
	}
	return application.MetaNumber{Phone: meta.E164(n.DisplayPhoneNumber)}, nil
}

// Permanent implements application.Messenger.
func (m *Messenger) Permanent(err error) bool {
	var e *meta.Error
	return errors.As(err, &e) && e.Permanent
}

// Code implements application.Messenger: a request Meta refused (META_<code>) is
// CodeGatewayRejected, so refused buttons go out as text.
func (m *Messenger) Code(err error) string {
	var e *meta.Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &e) && e.Rejected():
		return application.CodeGatewayRejected
	case errors.As(err, &e):
		return e.Code
	case errors.Is(err, context.DeadlineExceeded):
		return "TIMEOUT"
	}
	return "ERROR"
}

// cut bounds s to n characters (runes), ending in "…" when cut.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}
