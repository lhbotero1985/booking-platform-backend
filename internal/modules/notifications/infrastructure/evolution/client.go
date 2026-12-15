// Package evolution sends the WhatsApp notifications through Evolution API (W1, ADR-0037): a
// self-hosted WhatsApp Web gateway on the internal Docker network, used as a bridge while Meta
// approves the business (Meta Cloud API stays the target, ADR-0009).
//
// It sends plain text (no templates nor buttons): the customer's single-use links go in the text.
// Messages are paced (one at a time, with a minimum and random pause) so the number does not look
// like a bulk sender.
//
// Secrets: the API key travels only in the apikey header; it is never logged nor part of an error.
// Errors carry a code and the HTTP status, never Evolution's text (it may quote the number).
package evolution

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application"
)

// Config of the client.
type Config struct {
	BaseURL  string // http://evolution:8080
	APIKey   string
	Instance string
	// Interval is the minimum pause between two messages; up to half of it is added at random.
	Interval time.Duration
	// LinksBaseURL is the public origin of the API (the links' pages and GET /app);
	// RescheduleURL, when set, is the frontend's reschedule page.
	LinksBaseURL  string
	RescheduleURL string
	// HTTPClient defaults to a client with a 20-second timeout.
	HTTPClient *http.Client
}

// Client implements application.Sender and application.TextSender for the WHATSAPP channel.
type Client struct {
	cfg  Config
	http *http.Client

	turn chan struct{} // one message at a time (a lock a canceled job stops waiting for)
	last time.Time
	// now, sleep and jitter are replaced in tests.
	now    func() time.Time
	sleep  func(ctx context.Context, d time.Duration) error
	jitter func(maxD time.Duration) time.Duration
}

// New builds the client.
func New(cfg Config) *Client {
	h := cfg.HTTPClient
	if h == nil {
		h = &http.Client{Timeout: 20 * time.Second}
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	return &Client{cfg: cfg, http: h, turn: make(chan struct{}, 1), now: time.Now, sleep: sleepCtx, jitter: randomUpTo}
}

// Send implements application.Sender: the text of the message kind to m.To.
func (c *Client) Send(ctx context.Context, m application.Outgoing) (string, error) {
	text, ok := Text(m, c.cfg)
	if !ok {
		return "", &application.DeliveryError{Code: "TEMPLATE_MISSING", Permanent: true, Err: fmt.Errorf("evolution: no text for %s", m.Kind)}
	}
	return c.SendText(ctx, m.To, text)
}

type sendRequest struct {
	Number      string `json:"number"`
	Text        string `json:"text"`
	LinkPreview bool   `json:"linkPreview"`
}

type sendResponse struct {
	Key struct {
		ID string `json:"id"`
	} `json:"key"`
}

// SendText implements application.TextSender.
func (c *Client) SendText(ctx context.Context, to, text string) (string, error) {
	body, err := json.Marshal(sendRequest{Number: strings.TrimPrefix(to, "+"), Text: text})
	if err != nil {
		return "", err
	}
	select {
	case c.turn <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-c.turn }()
	if err := c.pace(ctx); err != nil {
		return "", err
	}
	defer func() { c.last = c.now() }()

	status, raw, err := c.do(ctx, http.MethodPost, "/message/sendText/"+url.PathEscape(c.cfg.Instance), body)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return "", classify(status, raw)
	}
	var out sendResponse
	if err := json.Unmarshal(raw, &out); err != nil || out.Key.ID == "" {
		// Sent, but the id is unreadable: never resend (the customer would get it twice).
		return "evolution-unknown", nil //nolint:nilerr // delivered; only the id is missing
	}
	return out.Key.ID, nil
}

// pace waits until the pause after the previous message has passed.
func (c *Client) pace(ctx context.Context) error {
	if c.last.IsZero() || c.cfg.Interval <= 0 {
		return nil
	}
	wait := c.last.Add(c.cfg.Interval + c.jitter(c.cfg.Interval/2)).Sub(c.now())
	if wait <= 0 {
		return nil
	}
	return c.sleep(ctx, wait)
}

// State is the connection state of the instance: "open" when the phone is linked, "close" or
// "connecting" otherwise.
func (c *Client) State(ctx context.Context) (string, error) {
	status, raw, err := c.do(ctx, http.MethodGet, "/instance/connectionState/"+url.PathEscape(c.cfg.Instance), nil)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", classify(status, raw)
	}
	var out struct {
		Instance struct {
			State string `json:"state"`
		} `json:"instance"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Instance.State == "" {
		return "", &application.DeliveryError{Code: "PROVIDER_ERROR", Err: errors.New("evolution: unreadable connection state")}
	}
	return out.Instance.State, nil
}

// maxResponse bounds what is read from Evolution.
const maxResponse = 64 << 10

func (c *Client) do(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+path, rd)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("apikey", c.cfg.APIKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req) //nolint:gosec // the URL is the configured internal origin
	if err != nil {
		// The URL error may contain the full address; keep only the cause.
		return 0, nil, &application.DeliveryError{Code: "PROVIDER_UNREACHABLE", Err: unwrapTransport(err)}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return 0, nil, &application.DeliveryError{Code: "PROVIDER_UNREACHABLE", Err: unwrapTransport(err)}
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

// classify maps a failed answer of Evolution to a delivery error. Only a number without WhatsApp
// is permanent: everything else (instance disconnected, wrong key, gateway down) is configuration
// or a transient failure, and the message is retried.
func classify(status int, raw []byte) error {
	err := fmt.Errorf("evolution: HTTP %d", status)
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return &application.DeliveryError{Code: "AUTH_FAILED", Err: err}
	case status == http.StatusNotFound:
		return &application.DeliveryError{Code: "INSTANCE_NOT_FOUND", Err: err}
	case status == http.StatusTooManyRequests:
		return &application.DeliveryError{Code: "RATE_LIMITED", Err: err}
	case status == http.StatusBadRequest && notOnWhatsApp(raw):
		return &application.DeliveryError{Code: "RECIPIENT_UNAVAILABLE", Permanent: true, Err: err}
	case status == http.StatusBadRequest && bytes.Contains(bytes.ToLower(raw), []byte("connection closed")):
		return &application.DeliveryError{Code: "INSTANCE_DISCONNECTED", Err: err}
	case status >= 500:
		return &application.DeliveryError{Code: "PROVIDER_ERROR", Err: err}
	}
	return &application.DeliveryError{Code: fmt.Sprintf("EVOLUTION_%d", status), Err: err}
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

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func randomUpTo(maxD time.Duration) time.Duration {
	if maxD <= 0 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(maxD)))
	if err != nil {
		return 0
	}
	return time.Duration(n.Int64())
}
