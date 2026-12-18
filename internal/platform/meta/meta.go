// Package meta is the client of the WhatsApp Cloud API of Meta (Graph API), shared by the
// notifications (Booka's number: templates and replies) and the WhatsApp assistant (the
// businesses' numbers: text, buttons and voice notes) — ADR-0041 §4.
//
// Secrets: the access token travels only in the Authorization header, and only to the Graph API
// or to Meta's media hosts; it is never logged and never part of an error. Errors carry Meta's
// numeric code and trace id, not Meta's text (which may quote the recipient).
package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Error codes (Error.Code).
const (
	CodeUnreachable          = "PROVIDER_UNREACHABLE" // network failure or timeout
	CodeConfig               = "CONFIG_INVALID"       // the endpoint cannot be built
	CodeAuth                 = "AUTH_FAILED"          // token rejected (retried: it may be replaced)
	CodeRateLimited          = "RATE_LIMITED"
	CodeRecipientNotAllowed  = "RECIPIENT_NOT_ALLOWED" // not a registered recipient of a test number
	CodeRecipientUnavailable = "RECIPIENT_UNAVAILABLE" // not on WhatsApp, or cannot receive
	CodeWindowClosed         = "WINDOW_CLOSED"         // free text more than 24 h after the customer wrote
	CodeTemplateInvalid      = "TEMPLATE_INVALID"
	CodeProvider             = "PROVIDER_ERROR" // Meta's own failure
	CodePermission           = "PERMISSION_DENIED"
	CodeUnexpected           = "UNEXPECTED_RESPONSE"
	CodeTooLarge             = "TOO_LARGE"  // a media file over the limit
	CodeMediaHost            = "MEDIA_HOST" // a media URL outside Meta's hosts
	CodeRequestPrefix        = "META_"      // META_<code>: Meta refused the request itself
)

// Error is a failed call.
type Error struct {
	Code      string
	Permanent bool // retrying the same call cannot succeed
	Status    int  // HTTP status; 0 when Meta was not reached
	MetaCode  int
	Trace     string
	err       error
}

func (e *Error) Error() string {
	if e.Status == 0 {
		return fmt.Sprintf("meta: %s: %v", e.Code, e.err)
	}
	return fmt.Sprintf("meta: %s: http %d, meta code %d, trace %q", e.Code, e.Status, e.MetaCode, e.Trace)
}

func (e *Error) Unwrap() error { return e.err }

// Rejected reports whether Meta refused the request itself (a META_<code> error).
func (e *Error) Rejected() bool { return strings.HasPrefix(e.Code, CodeRequestPrefix) }

// Config of the client.
type Config struct {
	BaseURL      string // https://graph.facebook.com
	GraphVersion string // v23.0
	AccessToken  string
	// HTTPClient defaults to a client with a 15-second timeout.
	HTTPClient *http.Client
}

// Client calls the Graph API.
type Client struct {
	cfg  Config
	http *http.Client
}

// New builds the client.
func New(cfg Config) *Client {
	h := cfg.HTTPClient
	if h == nil {
		h = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{cfg: cfg, http: h}
}

// WithToken is the same client calling with another token: the business token of a number a
// business connected itself (Embedded Signup, BOT7 M4).
func (c *Client) WithToken(token string) *Client {
	cfg := c.cfg
	cfg.AccessToken = token
	return &Client{cfg: cfg, http: c.http}
}

// Message is a message of the Cloud API (POST /{phone-number-id}/messages).
type Message struct {
	MessagingProduct string       `json:"messaging_product"`
	RecipientType    string       `json:"recipient_type"`
	To               string       `json:"to"`
	Type             string       `json:"type"`
	Template         *Template    `json:"template,omitempty"`
	Text             *Text        `json:"text,omitempty"`
	Interactive      *Interactive `json:"interactive,omitempty"`
}

// Template is an approved template with its parameters.
type Template struct {
	Name       string      `json:"name"`
	Language   Language    `json:"language"`
	Components []Component `json:"components,omitempty"`
}

// Language of a template.
type Language struct {
	Code string `json:"code"`
}

// Component of a template (body or button).
type Component struct {
	Type       string      `json:"type"`
	SubType    string      `json:"sub_type,omitempty"` // buttons: quick_reply
	Index      string      `json:"index,omitempty"`    // buttons: "0", "1"…
	Parameters []Parameter `json:"parameters"`
}

// Parameter of a component.
type Parameter struct {
	Type    string `json:"type"`
	Text    string `json:"text,omitempty"`
	Payload string `json:"payload,omitempty"`
}

// Text is a free-text message.
type Text struct {
	PreviewURL bool   `json:"preview_url"`
	Body       string `json:"body"`
}

// Interactive is a message with reply buttons (at most 3).
type Interactive struct {
	Type   string            `json:"type"` // button
	Header *InteractiveTitle `json:"header,omitempty"`
	Body   InteractiveText   `json:"body"`
	Footer *InteractiveText  `json:"footer,omitempty"`
	Action Action            `json:"action"`
}

// InteractiveTitle is the header of an interactive message.
type InteractiveTitle struct {
	Type string `json:"type"` // text
	Text string `json:"text"`
}

// InteractiveText is the body or footer of an interactive message.
type InteractiveText struct {
	Text string `json:"text"`
}

// Action holds the reply buttons.
type Action struct {
	Buttons []ReplyButton `json:"buttons"`
}

// ReplyButton is one reply button.
type ReplyButton struct {
	Type  string `json:"type"` // reply
	Reply Reply  `json:"reply"`
}

// Reply is the id (returned when tapped) and the title of a reply button.
type Reply struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// NewMessage starts a message to an E.164 number (the "+" is dropped, as Meta expects).
func NewMessage(to, typ string) Message {
	return Message{MessagingProduct: "whatsapp", RecipientType: "individual", To: strings.TrimPrefix(to, "+"), Type: typ}
}

type metaError struct {
	Code      int    `json:"code"`
	Subcode   int    `json:"error_subcode"`
	FBTraceID string `json:"fbtrace_id"`
}

// Send sends m from the number phoneNumberID and returns Meta's message id (wamid).
func (c *Client) Send(ctx context.Context, phoneNumberID string, m Message) (string, error) {
	body, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	var out struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	status, raw, err := c.do(ctx, http.MethodPost, c.graph(url.PathEscape(phoneNumberID)+"/messages"), body, 1<<20)
	if err != nil {
		return "", err
	}
	_ = json.Unmarshal(raw, &out) // a non-JSON answer is classified by the status below
	if status >= 200 && status < 300 && len(out.Messages) > 0 && out.Messages[0].ID != "" {
		return out.Messages[0].ID, nil
	}
	return "", classify(status, raw)
}

// Media is what Meta says about a media file: where to download it (a short-lived URL that also
// needs the token) and its type.
type Media struct {
	URL      string `json:"url"`
	MIMEType string `json:"mime_type"`
	FileSize int64  `json:"file_size"`
}

// Media reads a media file received by the number phoneNumberID (Meta checks that it belongs to
// that number).
func (c *Client) Media(ctx context.Context, phoneNumberID, mediaID string) (Media, error) {
	u := c.graph(url.PathEscape(mediaID)) + "?phone_number_id=" + url.QueryEscape(phoneNumberID)
	status, raw, err := c.do(ctx, http.MethodGet, u, nil, 64<<10)
	if err != nil {
		return Media{}, err
	}
	var m Media
	if status < 200 || status >= 300 {
		return Media{}, classify(status, raw)
	}
	if json.Unmarshal(raw, &m) != nil || m.URL == "" {
		return Media{}, &Error{Code: CodeUnexpected, Status: status}
	}
	return m, nil
}

// Download fetches a media URL given by Media, up to limit bytes. The token is only sent to
// Meta's hosts (or to the Graph API's own host, for tests).
func (c *Client) Download(ctx context.Context, mediaURL string, limit int64) ([]byte, error) {
	if !c.mediaHost(mediaURL) {
		return nil, &Error{Code: CodeMediaHost, Permanent: true, err: errors.New("media URL outside Meta")}
	}
	status, raw, err := c.do(ctx, http.MethodGet, mediaURL, nil, limit)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, classify(status, raw)
	}
	return raw, nil
}

func (c *Client) mediaHost(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return false
	}
	host := u.Hostname()
	if b, err := url.Parse(c.cfg.BaseURL); err == nil && b.Host != "" && u.Host == b.Host && u.Scheme == b.Scheme {
		return true
	}
	return u.Scheme == "https" && (host == "lookaside.fbsbx.com" || strings.HasSuffix(host, ".fbsbx.com") ||
		host == "graph.facebook.com" || strings.HasSuffix(host, ".whatsapp.net"))
}

func (c *Client) graph(path string) string {
	return c.cfg.BaseURL + "/" + c.cfg.GraphVersion + "/" + path
}

// do makes the call; the answer over limit is an error (TOO_LARGE).
func (c *Client) do(ctx context.Context, method, u string, body []byte, limit int64) (int, []byte, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, r)
	if err != nil {
		return 0, nil, &Error{Code: CodeConfig, Permanent: true, err: errors.New("invalid endpoint")}
	}
	if c.cfg.AccessToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.AccessToken)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req) //nolint:gosec // G704: the URL is the Graph API or a checked Meta media host
	if err != nil {
		// The error names the URL (ids, no token); the cause class is enough.
		return 0, nil, &Error{Code: CodeUnreachable, err: unwrapTransport(err)}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return 0, nil, &Error{Code: CodeUnreachable, err: err}
	}
	if int64(len(raw)) > limit {
		return resp.StatusCode, nil, &Error{Code: CodeTooLarge, Permanent: true, Status: resp.StatusCode}
	}
	return resp.StatusCode, raw, nil
}

// unwrapTransport drops the *url.Error wrapper (method and URL) and keeps the cause.
func unwrapTransport(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// classify maps Meta's answer to an Error (developers.facebook.com, WhatsApp Cloud API error
// codes). Throttling and Meta's own failures are retried; everything about the request, the
// recipient or the template is permanent. A rejected token is retried: once the token is
// replaced the pending messages go out.
func classify(status int, raw []byte) error {
	var body struct {
		Error *metaError `json:"error"`
	}
	_ = json.Unmarshal(raw, &body)
	code, trace := 0, ""
	if body.Error != nil {
		code, trace = body.Error.Code, body.Error.FBTraceID
	}
	mk := func(c string, permanent bool) error {
		return &Error{Code: c, Permanent: permanent, Status: status, MetaCode: code, Trace: trace}
	}
	switch {
	case code == 190 || status == http.StatusUnauthorized:
		return mk(CodeAuth, false)
	case code == 4 || code == 80007 || code == 130429 || code == 131048 || code == 131056 || status == http.StatusTooManyRequests:
		return mk(CodeRateLimited, false)
	case code == 131030:
		return mk(CodeRecipientNotAllowed, true)
	case code == 131026:
		return mk(CodeRecipientUnavailable, true)
	case code == 131047:
		return mk(CodeWindowClosed, true)
	case code >= 132000 && code < 133000:
		return mk(CodeTemplateInvalid, true)
	case code == 131000 || code == 1 || code == 2 || status >= 500 || status == 0:
		return mk(CodeProvider, false)
	case status == http.StatusForbidden || code == 10 || code == 200:
		return mk(CodePermission, false)
	case status >= 400:
		return mk(fmt.Sprintf("%s%d", CodeRequestPrefix, code), true)
	default:
		return mk(CodeUnexpected, false)
	}
}

// NumberChanges are the changes of a webhook delivery for one phone number, as a body of the same
// shape as Meta's (object, entry, changes), so each receiver parses only its own number's.
type NumberChanges struct {
	PhoneNumberID string // "" for the changes without metadata
	Body          []byte
}

// SplitByNumber groups a webhook body (already verified) by value.metadata.phone_number_id, in
// the order the numbers first appear.
func SplitByNumber(body []byte) ([]NumberChanges, error) {
	var p struct {
		Object string `json:"object"`
		Entry  []struct {
			ID      string            `json:"id"`
			Changes []json.RawMessage `json:"changes"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	type entry struct {
		ID      string            `json:"id"`
		Changes []json.RawMessage `json:"changes"`
	}
	order := []string{}
	groups := map[string][]entry{}
	for _, e := range p.Entry {
		for _, c := range e.Changes {
			var meta struct {
				Value struct {
					Metadata struct {
						PhoneNumberID string `json:"phone_number_id"`
					} `json:"metadata"`
				} `json:"value"`
			}
			_ = json.Unmarshal(c, &meta) // a change of another shape goes with the ones without metadata
			id := meta.Value.Metadata.PhoneNumberID
			if _, ok := groups[id]; !ok {
				order = append(order, id)
			}
			g := groups[id]
			if len(g) == 0 || g[len(g)-1].ID != e.ID {
				g = append(g, entry{ID: e.ID})
			}
			g[len(g)-1].Changes = append(g[len(g)-1].Changes, c)
			groups[id] = g
		}
	}
	out := make([]NumberChanges, 0, len(order))
	for _, id := range order {
		b, err := json.Marshal(struct {
			Object string  `json:"object"`
			Entry  []entry `json:"entry"`
		}{p.Object, groups[id]})
		if err != nil {
			return nil, err
		}
		out = append(out, NumberChanges{PhoneNumberID: id, Body: b})
	}
	return out, nil
}

// PhoneNumber is a WhatsApp number as Meta reports it.
type PhoneNumber struct {
	ID                 string `json:"id"`
	DisplayPhoneNumber string `json:"display_phone_number"`
	VerifiedName       string `json:"verified_name"`
}

// PhoneNumber reads a number the token can use; a META_<code> error when Meta does not know it
// or the token cannot see it.
func (c *Client) PhoneNumber(ctx context.Context, phoneNumberID string) (PhoneNumber, error) {
	u := c.graph(url.PathEscape(phoneNumberID)) + "?fields=id,display_phone_number,verified_name"
	status, raw, err := c.do(ctx, http.MethodGet, u, nil, 64<<10)
	if err != nil {
		return PhoneNumber{}, err
	}
	if status < 200 || status >= 300 {
		return PhoneNumber{}, classify(status, raw)
	}
	var n PhoneNumber
	if json.Unmarshal(raw, &n) != nil || n.ID != phoneNumberID {
		return PhoneNumber{}, &Error{Code: CodeUnexpected, Status: status}
	}
	return n, nil
}

// E164 turns a number as Meta displays it ("+57 300 123 4567", "15551705984") into E.164; "" when
// it is not a number.
func E164(display string) string {
	var b strings.Builder
	for _, r := range display {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' || r == ' ' || r == '-' || r == '(' || r == ')' || r == '.':
		default:
			return ""
		}
	}
	d := b.String()
	if len(d) < 7 || len(d) > 15 || d[0] == '0' {
		return ""
	}
	return "+" + d
}

// --- Embedded Signup (BOT7 M4): onboarding a business's own number -------------------------

// ExchangeCode trades the code Embedded Signup returned to the browser for the business token
// (server to server). The app secret travels in the query string, as Meta requires; neither it,
// the code nor the token is ever part of an error.
func (c *Client) ExchangeCode(ctx context.Context, appID, appSecret, code string) (string, error) {
	q := url.Values{"client_id": {appID}, "client_secret": {appSecret}, "code": {code}}
	status, raw, err := c.WithToken("").do(ctx, http.MethodGet, c.graph("oauth/access_token")+"?"+q.Encode(), nil, 16<<10)
	if err != nil {
		return "", err
	}
	if status < 200 || status >= 300 {
		return "", classify(status, raw)
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if json.Unmarshal(raw, &out) != nil || out.AccessToken == "" {
		return "", &Error{Code: CodeUnexpected, Status: status}
	}
	return out.AccessToken, nil
}

// SubscribeApp subscribes the app to the webhooks of a WhatsApp Business Account.
func (c *Client) SubscribeApp(ctx context.Context, wabaID string) error {
	return c.success(ctx, http.MethodPost, c.graph(url.PathEscape(wabaID)+"/subscribed_apps"), nil)
}

// UnsubscribeApp stops the app's webhooks of a WhatsApp Business Account.
func (c *Client) UnsubscribeApp(ctx context.Context, wabaID string) error {
	return c.success(ctx, http.MethodDelete, c.graph(url.PathEscape(wabaID)+"/subscribed_apps"), nil)
}

// Register registers a number for the Cloud API with its two-step verification PIN (6 digits).
// A number also used by the WhatsApp Business app (coexistence) is already registered.
func (c *Client) Register(ctx context.Context, phoneNumberID, pin string) error {
	body, err := json.Marshal(map[string]string{"messaging_product": "whatsapp", "pin": pin})
	if err != nil {
		return err
	}
	return c.success(ctx, http.MethodPost, c.graph(url.PathEscape(phoneNumberID)+"/register"), body)
}

// success makes a call whose answer is {"success": true}.
func (c *Client) success(ctx context.Context, method, u string, body []byte) error {
	status, raw, err := c.do(ctx, method, u, body, 16<<10)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return classify(status, raw)
	}
	var out struct {
		Success bool `json:"success"`
	}
	if json.Unmarshal(raw, &out) != nil || !out.Success {
		return &Error{Code: CodeUnexpected, Status: status}
	}
	return nil
}

// NumberState is the state of a business number as Meta reports it.
type NumberState struct {
	ID                 string `json:"id"`
	DisplayPhoneNumber string `json:"display_phone_number"`
	// Status: CONNECTED, PENDING, DISCONNECTED, FLAGGED, RESTRICTED, BANNED, DELETED…
	Status string `json:"status"`
	// QualityRating: GREEN, YELLOW, RED or UNKNOWN.
	QualityRating string `json:"quality_rating"`
	// PlatformType is CLOUD_API once the number is registered for the Cloud API.
	PlatformType string `json:"platform_type"`
	// OnBizApp: the number is also used by the WhatsApp Business app (coexistence).
	OnBizApp bool `json:"is_on_biz_app"`
}

// NumberState reads the state of a number the token can use.
func (c *Client) NumberState(ctx context.Context, phoneNumberID string) (NumberState, error) {
	u := c.graph(url.PathEscape(phoneNumberID)) + "?fields=id,display_phone_number,status,quality_rating,platform_type,is_on_biz_app"
	status, raw, err := c.do(ctx, http.MethodGet, u, nil, 64<<10)
	if err != nil {
		return NumberState{}, err
	}
	if status < 200 || status >= 300 {
		return NumberState{}, classify(status, raw)
	}
	var n NumberState
	if json.Unmarshal(raw, &n) != nil || n.ID != phoneNumberID {
		return NumberState{}, &Error{Code: CodeUnexpected, Status: status}
	}
	return n, nil
}

// AccountHasNumber reports whether a number belongs to a WhatsApp Business Account (first 100
// numbers of the account; a business has one or a few).
func (c *Client) AccountHasNumber(ctx context.Context, wabaID, phoneNumberID string) (bool, error) {
	u := c.graph(url.PathEscape(wabaID)+"/phone_numbers") + "?fields=id&limit=100"
	status, raw, err := c.do(ctx, http.MethodGet, u, nil, 256<<10)
	if err != nil {
		return false, err
	}
	if status < 200 || status >= 300 {
		return false, classify(status, raw)
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return false, &Error{Code: CodeUnexpected, Status: status}
	}
	for _, n := range out.Data {
		if n.ID == phoneNumberID {
			return true, nil
		}
	}
	return false, nil
}
