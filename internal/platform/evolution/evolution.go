// Package evolution is the HTTP client of Evolution API, the self-hosted WhatsApp Web gateway
// (ADR-0037, ADR-0040): it manages one instance per business for the WhatsApp assistant (create,
// link by QR or pairing code, state, webhook, logout, delete) and sends its messages.
//
// The gateway lives on the internal Docker network. Secrets: the API key travels only in the
// apikey header; it is never logged nor part of an error. Errors carry the HTTP status and a code,
// never Evolution's text (it may quote a phone number).
package evolution

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Config of the client.
type Config struct {
	BaseURL string // http://evolution:8080
	APIKey  string
	// HTTPClient defaults to a client with a 20-second timeout.
	HTTPClient *http.Client
}

// Client talks to one Evolution API server.
type Client struct {
	base, key string
	http      *http.Client
}

// New builds the client.
func New(cfg Config) *Client {
	h := cfg.HTTPClient
	if h == nil {
		h = &http.Client{Timeout: 20 * time.Second}
	}
	return &Client{base: strings.TrimRight(cfg.BaseURL, "/"), key: cfg.APIKey, http: h}
}

// Error codes.
const (
	CodeUnreachable       = "UNREACHABLE"        // network failure or timeout
	CodeAuth              = "AUTH_FAILED"        // wrong API key
	CodeNotFound          = "INSTANCE_NOT_FOUND" // no such instance
	CodeDisconnected      = "INSTANCE_DISCONNECTED"
	CodeNotOnWhatsApp     = "RECIPIENT_UNAVAILABLE" // the number has no WhatsApp
	CodeRateLimited       = "RATE_LIMITED"
	CodeProvider          = "PROVIDER_ERROR" // 5xx or an unreadable answer
	CodeRejected          = "REJECTED"       // other 4xx
	CodeAlreadyExists     = "INSTANCE_EXISTS"
	CodeTooLarge          = "TOO_LARGE" // an answer over the limit
	CodeNoMedia           = "NO_MEDIA"  // the media could not be read from the answer
	maxResponse           = 256 << 10   // a QR code in base64 is ~10 KB
	instanceCreateTimeout = 30 * time.Second
)

// Error is a failed call.
type Error struct {
	Code   string
	Status int // 0 when the server was not reached
	err    error
}

func (e *Error) Error() string {
	if e.Status == 0 {
		return fmt.Sprintf("evolution: %s: %v", e.Code, e.err)
	}
	return fmt.Sprintf("evolution: %s (HTTP %d)", e.Code, e.Status)
}

func (e *Error) Unwrap() error { return e.err }

// Permanent reports whether retrying the same call cannot succeed (a number without WhatsApp).
func (e *Error) Permanent() bool { return e.Code == CodeNotOnWhatsApp }

// IsCode reports whether err is an *Error with code.
func IsCode(err error, code string) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}

// Connection states of an instance.
const (
	StateOpen       = "open"       // the phone is linked
	StateConnecting = "connecting" // waiting for the QR or the pairing code
	StateClose      = "close"      // not linked
)

// CreateInstance creates a WhatsApp Web (Baileys) instance that ignores groups, does not read
// the chats aloud (no read receipts nor "online") and does not import the history. An existing
// instance is CodeAlreadyExists.
func (c *Client) CreateInstance(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, instanceCreateTimeout)
	defer cancel()
	body := map[string]any{
		"instanceName": name, "integration": "WHATSAPP-BAILEYS", "qrcode": false,
		"groupsIgnore": true, "rejectCall": false, "alwaysOnline": false, "readMessages": false,
		"readStatus": false, "syncFullHistory": false,
	}
	status, raw, err := c.do(ctx, http.MethodPost, "/instance/create", body)
	if err != nil {
		return err
	}
	if status == http.StatusForbidden && bytes.Contains(bytes.ToLower(raw), []byte("already in use")) {
		return &Error{Code: CodeAlreadyExists, Status: status}
	}
	return expect(status, raw, http.StatusOK, http.StatusCreated)
}

// Link is what the owner needs to link the phone: a QR image (data URL, PNG) or, when a number
// was given, an 8-character pairing code to type in WhatsApp.
type Link struct {
	QR          string // data:image/png;base64,…; "" when not given
	PairingCode string // "" when not asked
}

// Connect starts linking the instance. number (digits, with country code) asks for a pairing
// code instead of only a QR. An instance already linked gives an empty Link.
func (c *Client) Connect(ctx context.Context, name, number string) (Link, error) {
	path := "/instance/connect/" + url.PathEscape(name)
	if number != "" {
		path += "?number=" + url.QueryEscape(number)
	}
	status, raw, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return Link{}, err
	}
	if err := expect(status, raw, http.StatusOK); err != nil {
		return Link{}, err
	}
	var out struct {
		Base64      string `json:"base64"`
		PairingCode string `json:"pairingCode"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return Link{}, &Error{Code: CodeProvider, Status: status, err: errors.New("unreadable answer")}
	}
	if !strings.HasPrefix(out.Base64, "data:image/") {
		out.Base64 = ""
	}
	return Link{QR: out.Base64, PairingCode: out.PairingCode}, nil
}

// Instance is the state of an instance.
type Instance struct {
	Name  string
	State string // StateOpen, StateConnecting or StateClose
	// Phone is the linked number in E.164 ("" when not linked).
	Phone string
}

// FetchInstance reads one instance; CodeNotFound when it does not exist.
func (c *Client) FetchInstance(ctx context.Context, name string) (Instance, error) {
	list, err := c.fetch(ctx, "?instanceName="+url.QueryEscape(name))
	if err != nil {
		return Instance{}, err
	}
	for _, in := range list {
		if in.Name == name {
			return in, nil
		}
	}
	return Instance{}, &Error{Code: CodeNotFound, Status: http.StatusNotFound}
}

// ConnectionState reads the live connection of an instance (StateOpen, StateConnecting or
// StateClose); CodeNotFound when it does not exist. Unlike FetchInstance it is not what Evolution
// saved: when Evolution gives up reconnecting an instance it may leave "connecting" saved.
func (c *Client) ConnectionState(ctx context.Context, name string) (string, error) {
	status, raw, err := c.do(ctx, http.MethodGet, "/instance/connectionState/"+url.PathEscape(name), nil)
	if err != nil {
		return "", err
	}
	if status == http.StatusNotFound {
		return "", &Error{Code: CodeNotFound, Status: status}
	}
	if err := expect(status, raw, http.StatusOK); err != nil {
		return "", err
	}
	var out struct {
		Instance struct {
			State string `json:"state"`
		} `json:"instance"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return "", &Error{Code: CodeProvider, Status: status, err: errors.New("unreadable answer")}
	}
	if out.Instance.State == "" {
		return StateClose, nil // known but not loaded: no connection
	}
	return out.Instance.State, nil
}

// ListInstances reads every instance of the server.
func (c *Client) ListInstances(ctx context.Context) ([]Instance, error) {
	return c.fetch(ctx, "")
}

func (c *Client) fetch(ctx context.Context, query string) ([]Instance, error) {
	status, raw, err := c.do(ctx, http.MethodGet, "/instance/fetchInstances"+query, nil)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, nil
	}
	if err := expect(status, raw, http.StatusOK); err != nil {
		return nil, err
	}
	var rows []struct {
		Name             string `json:"name"`
		ConnectionStatus string `json:"connectionStatus"`
		OwnerJid         string `json:"ownerJid"`
	}
	if json.Unmarshal(raw, &rows) != nil {
		return nil, &Error{Code: CodeProvider, Status: status, err: errors.New("unreadable answer")}
	}
	out := make([]Instance, 0, len(rows))
	for _, r := range rows {
		in := Instance{Name: r.Name, State: r.ConnectionStatus}
		if in.State == StateOpen {
			if n := PhoneOf(r.OwnerJid); n != "" {
				in.Phone = "+" + n
			}
		}
		out = append(out, in)
	}
	return out, nil
}

// SetWebhook points the instance's events at target, authenticated with token in header:
// new messages and changes of the connection. Idempotent.
func (c *Client) SetWebhook(ctx context.Context, name, target, header, token string) error {
	body := map[string]any{"webhook": map[string]any{
		"enabled": true, "url": target, "headers": map[string]string{header: token},
		"byEvents": false, "base64": false, "events": []string{"MESSAGES_UPSERT", "CONNECTION_UPDATE"},
	}}
	status, raw, err := c.do(ctx, http.MethodPost, "/webhook/set/"+url.PathEscape(name), body)
	if err != nil {
		return err
	}
	return expect(status, raw, http.StatusOK, http.StatusCreated)
}

// Logout unlinks the phone of the instance (the instance stays). A missing or already
// unlinked instance is not an error.
func (c *Client) Logout(ctx context.Context, name string) error {
	status, raw, err := c.do(ctx, http.MethodDelete, "/instance/logout/"+url.PathEscape(name), nil)
	if err != nil {
		return err
	}
	if status == http.StatusNotFound || status == http.StatusBadRequest {
		return nil
	}
	return expect(status, raw, http.StatusOK)
}

// DeleteInstance removes the instance. A missing instance is not an error.
func (c *Client) DeleteInstance(ctx context.Context, name string) error {
	status, raw, err := c.do(ctx, http.MethodDelete, "/instance/delete/"+url.PathEscape(name), nil)
	if err != nil {
		return err
	}
	if status == http.StatusNotFound {
		return nil
	}
	return expect(status, raw, http.StatusOK)
}

// SendText sends a text from the instance to number (E.164) and returns the message id.
func (c *Client) SendText(ctx context.Context, name, number, text string) (string, error) {
	return c.send(ctx, "/message/sendText/", name, map[string]any{
		"number": strings.TrimPrefix(number, "+"), "text": text, "linkPreview": false,
	})
}

// maxMedia bounds a downloaded media message (its base64 answer): a 2-minute voice note is
// ~0.5 MB; an audio file of the same length, a few MB.
const maxMedia = 16 << 20

// Media is a downloaded media message.
type Media struct {
	Data     []byte
	MIMEType string
}

// DownloadMedia downloads and decrypts a media message the instance received. message is the
// WhatsApp message as the webhook gave it ({"key":…,"message":{"audioMessage":…}}): Evolution
// downloads it with that reference, without needing to have stored it.
func (c *Client) DownloadMedia(ctx context.Context, name string, message json.RawMessage) (Media, error) {
	status, raw, err := c.doLimit(ctx, http.MethodPost, "/chat/getBase64FromMediaMessage/"+url.PathEscape(name),
		map[string]any{"message": message, "convertToMp4": false}, maxMedia)
	if err != nil {
		return Media{}, err
	}
	if err := expect(status, raw, http.StatusOK, http.StatusCreated); err != nil {
		return Media{}, err
	}
	var out struct {
		Base64   string `json:"base64"`
		MIMEType string `json:"mimetype"`
	}
	if json.Unmarshal(raw, &out) != nil || out.Base64 == "" {
		return Media{}, &Error{Status: status, Code: CodeNoMedia}
	}
	data, err := base64.StdEncoding.DecodeString(out.Base64)
	if err != nil {
		return Media{}, &Error{Status: status, Code: CodeNoMedia}
	}
	return Media{Data: data, MIMEType: out.MIMEType}, nil
}

// Button is a reply button: the label the customer sees and the id it answers with.
type Button struct {
	Label, ID string
}

// SendButtons sends a message with up to three reply buttons and returns its id.
func (c *Client) SendButtons(ctx context.Context, name, number, title, text, footer string, buttons []Button) (string, error) {
	btns := make([]map[string]string, 0, len(buttons))
	for _, b := range buttons {
		btns = append(btns, map[string]string{"type": "reply", "displayText": b.Label, "id": b.ID})
	}
	return c.send(ctx, "/message/sendButtons/", name, map[string]any{
		"number": strings.TrimPrefix(number, "+"), "title": title, "description": text, "footer": footer, "buttons": btns,
	})
}

func (c *Client) send(ctx context.Context, path, name string, body map[string]any) (string, error) {
	status, raw, err := c.do(ctx, http.MethodPost, path+url.PathEscape(name), body)
	if err != nil {
		return "", err
	}
	if err := expect(status, raw, http.StatusOK, http.StatusCreated); err != nil {
		return "", err
	}
	var out struct {
		Key struct {
			ID string `json:"id"`
		} `json:"key"`
	}
	if json.Unmarshal(raw, &out) != nil || out.Key.ID == "" {
		// Sent, but the id is unreadable: never resend (the customer would get it twice).
		return "evolution-unknown", nil //nolint:nilerr // delivered; only the id is missing
	}
	return out.Key.ID, nil
}

func (c *Client) do(ctx context.Context, method, path string, body any) (int, []byte, error) {
	return c.doLimit(ctx, method, path, body, maxResponse)
}

func (c *Client) doLimit(ctx context.Context, method, path string, body any, limit int64) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("apikey", c.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req) //nolint:gosec // the URL is the configured internal origin
	if err != nil {
		// The URL error may contain the full address; keep only the cause.
		return 0, nil, &Error{Code: CodeUnreachable, err: unwrapTransport(err)}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return 0, nil, &Error{Code: CodeUnreachable, err: unwrapTransport(err)}
	}
	if int64(len(raw)) > limit {
		return 0, nil, &Error{Status: resp.StatusCode, Code: CodeTooLarge}
	}
	return resp.StatusCode, raw, nil
}

func unwrapTransport(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// expect returns nil when status is one of ok, otherwise the classified error.
func expect(status int, raw []byte, ok ...int) error {
	for _, s := range ok {
		if status == s {
			return nil
		}
	}
	return classify(status, raw)
}

func classify(status int, raw []byte) error {
	e := &Error{Status: status}
	low := bytes.ToLower(raw)
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		e.Code = CodeAuth
	case status == http.StatusNotFound:
		e.Code = CodeNotFound
	case status == http.StatusTooManyRequests:
		e.Code = CodeRateLimited
	case status == http.StatusBadRequest && notOnWhatsApp(raw):
		e.Code = CodeNotOnWhatsApp
	case status == http.StatusBadRequest && bytes.Contains(low, []byte("connection closed")):
		e.Code = CodeDisconnected
	case status >= 500:
		e.Code = CodeProvider
	default:
		e.Code = CodeRejected
	}
	return e
}

// notOnWhatsApp reads Evolution's answer for a number without WhatsApp:
// {"response":{"message":[{"exists":false,…}]}}.
func notOnWhatsApp(raw []byte) bool {
	var out struct {
		Response struct {
			Message []struct {
				Exists *bool `json:"exists"`
			} `json:"message"`
		} `json:"response"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return false
	}
	for _, m := range out.Response.Message {
		if m.Exists != nil && !*m.Exists {
			return true
		}
	}
	return false
}

// PhoneOf is the number (digits) of the first individual chat id among jids
// (<digits>@s.whatsapp.net, with an optional device suffix): WhatsApp may address a chat by its
// LID and give the number as an alternative. "" when none is a number.
func PhoneOf(jids ...string) string {
	for _, j := range jids {
		if n, ok := strings.CutSuffix(j, "@s.whatsapp.net"); ok {
			n, _, _ = strings.Cut(n, ":")
			if digits(n) {
				return n
			}
		}
	}
	return ""
}

func digits(s string) bool {
	if len(s) < 7 || len(s) > 15 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
