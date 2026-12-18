package meta

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const token = "EAAtestTOKENvalue1234567890"

func newClient(t *testing.T, h http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL, GraphVersion: "v23.0", AccessToken: token}), srv
}

func TestSend(t *testing.T) {
	var path, auth string
	var got Message
	c, _ := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		path, auth = r.URL.Path, r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got)
		_, _ = io.WriteString(w, `{"messages":[{"id":"wamid.1"}]}`)
	})
	m := NewMessage("+573001234567", "text")
	m.Text = &Text{Body: "hola"}
	id, err := c.Send(context.Background(), "100000000000001", m)
	if err != nil || id != "wamid.1" {
		t.Fatalf("%q %v", id, err)
	}
	if path != "/v23.0/100000000000001/messages" || auth != "Bearer "+token {
		t.Errorf("%s %q", path, auth)
	}
	if got.To != "573001234567" || got.MessagingProduct != "whatsapp" || got.RecipientType != "individual" || got.Text.Body != "hola" {
		t.Errorf("%+v", got)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		status    int
		body      string
		code      string
		permanent bool
	}{
		{401, `{"error":{"code":190}}`, CodeAuth, false},
		{429, `{"error":{"code":130429}}`, CodeRateLimited, false},
		{400, `{"error":{"code":131030,"message":"+573001234567 not allowed"}}`, CodeRecipientNotAllowed, true},
		{400, `{"error":{"code":131026}}`, CodeRecipientUnavailable, true},
		{400, `{"error":{"code":131047}}`, CodeWindowClosed, true},
		{404, `{"error":{"code":132001}}`, CodeTemplateInvalid, true},
		{503, `down`, CodeProvider, false},
		{403, `{"error":{"code":10}}`, CodePermission, false},
		{400, `{"error":{"code":100,"fbtrace_id":"T1"}}`, "META_100", true},
		{200, `{"messages":[]}`, CodeUnexpected, false},
	}
	for _, tc := range cases {
		c, _ := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, tc.body)
		})
		_, err := c.Send(context.Background(), "1", NewMessage("+573001234567", "text"))
		var e *Error
		if !errors.As(err, &e) || e.Code != tc.code || e.Permanent != tc.permanent {
			t.Errorf("%d %s: %v", tc.status, tc.body, err)
			continue
		}
		if e.Rejected() != strings.HasPrefix(tc.code, "META_") {
			t.Errorf("%s: Rejected = %v", tc.code, e.Rejected())
		}
		if msg := err.Error(); strings.Contains(msg, token) || strings.Contains(msg, "3001234567") {
			t.Errorf("error leaks data: %s", msg)
		}
	}
}

func TestUnreachableAndConfig(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	c := New(Config{BaseURL: srv.URL, GraphVersion: "v23.0", AccessToken: token})
	_, err := c.Send(context.Background(), "100000000000001", NewMessage("+57300", "text"))
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeUnreachable || e.Permanent {
		t.Fatalf("%v", err)
	}
	if strings.Contains(err.Error(), "100000000000001") || strings.Contains(err.Error(), token) {
		t.Errorf("leaks the URL: %v", err)
	}
	c = New(Config{BaseURL: "://bad", GraphVersion: "v23.0", AccessToken: token})
	if _, err := c.Send(context.Background(), "1", NewMessage("+57300", "text")); !errors.As(err, &e) || e.Code != CodeConfig || !e.Permanent {
		t.Errorf("bad endpoint: %v", err)
	}
}

func TestMediaAndDownload(t *testing.T) {
	var mediaQuery, dlAuth string
	var base string
	c, srv := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v23.0/m-1":
			mediaQuery = r.URL.RawQuery
			_, _ = io.WriteString(w, `{"url":"`+base+`/file/m-1","mime_type":"audio/ogg; codecs=opus","file_size":5,"id":"m-1"}`)
		case "/file/m-1":
			dlAuth = r.Header.Get("Authorization")
			_, _ = io.WriteString(w, "OGG!!")
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":{"code":100}}`)
		}
	})
	base = srv.URL
	ctx := context.Background()
	m, err := c.Media(ctx, "100000000000001", "m-1")
	if err != nil || m.MIMEType != "audio/ogg; codecs=opus" || m.FileSize != 5 {
		t.Fatalf("%+v %v", m, err)
	}
	if mediaQuery != "phone_number_id=100000000000001" {
		t.Errorf("media query %q", mediaQuery)
	}
	data, err := c.Download(ctx, m.URL, 1<<20)
	if err != nil || string(data) != "OGG!!" || dlAuth != "Bearer "+token {
		t.Fatalf("%q %v %q", data, err, dlAuth)
	}
	// Over the limit.
	var e *Error
	if _, err := c.Download(ctx, m.URL, 3); !errors.As(err, &e) || e.Code != CodeTooLarge || !e.Permanent {
		t.Errorf("limit: %v", err)
	}
	// Unknown media.
	if _, err := c.Media(ctx, "1", "nope"); !errors.As(err, &e) || e.Code != "META_100" {
		t.Errorf("unknown media: %v", err)
	}
}

// The token is never sent outside Meta: a media URL on another host is refused before any call.
func TestDownloadOnlyFromMeta(t *testing.T) {
	called := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	t.Cleanup(other.Close)
	c := New(Config{BaseURL: "https://graph.facebook.com", GraphVersion: "v23.0", AccessToken: token})
	for _, u := range []string{other.URL + "/x", "http://lookaside.fbsbx.com/x", "https://evil.example/x", "https://lookaside.fbsbx.com.evil.example/x",
		"https://user@lookaside.fbsbx.com/x", "::bad"} {
		var e *Error
		if _, err := c.Download(context.Background(), u, 10); !errors.As(err, &e) || e.Code != CodeMediaHost || !e.Permanent {
			t.Errorf("%s: %v", u, err)
		}
	}
	if called {
		t.Fatal("the token went to another host")
	}
	for _, u := range []string{"https://lookaside.fbsbx.com/whatsapp_business/attachments/?mid=1", "https://scontent.whatsapp.net/v/x"} {
		if !c.mediaHost(u) {
			t.Errorf("%s refused", u)
		}
	}
}

func TestSplitByNumber(t *testing.T) {
	body := `{"object":"whatsapp_business_account","entry":[
	 {"id":"W1","changes":[
	   {"field":"messages","value":{"metadata":{"phone_number_id":"111"},"messages":[{"id":"a"}]}},
	   {"field":"messages","value":{"metadata":{"phone_number_id":"222"},"messages":[{"id":"b"}]}},
	   {"field":"messages","value":{"metadata":{"phone_number_id":"111"},"statuses":[{"id":"c"}]}}]},
	 {"id":"W2","changes":[
	   {"field":"account_update","value":{"event":"x"}},
	   {"field":"messages","value":{"metadata":{"phone_number_id":"222"},"messages":[{"id":"d"}]}}]}]}`
	groups, err := SplitByNumber([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	var order []string
	for _, g := range groups {
		order = append(order, g.PhoneNumberID)
		got[g.PhoneNumberID] = string(g.Body)
	}
	if strings.Join(order, ",") != "111,222," {
		t.Fatalf("order %v", order)
	}
	for id, want := range map[string][]string{"111": {`"a"`, `"c"`, `"W1"`}, "222": {`"b"`, `"d"`, `"W1"`, `"W2"`}, "": {"account_update", `"W2"`}} {
		for _, w := range want {
			if !strings.Contains(got[id], w) {
				t.Errorf("%q lacks %s: %s", id, w, got[id])
			}
		}
		if !strings.Contains(got[id], `"object":"whatsapp_business_account"`) {
			t.Errorf("%q without object", id)
		}
	}
	if strings.Contains(got["111"], `"b"`) || strings.Contains(got["222"], `"a"`) || strings.Contains(got[""], `"a"`) {
		t.Error("a number got another's changes")
	}
	if _, err := SplitByNumber([]byte("nope")); err == nil {
		t.Error("invalid JSON accepted")
	}
}

func TestPhoneNumberAndE164(t *testing.T) {
	var query string
	c, _ := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v23.0/100000000000001" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"code":100,"error_subcode":33}}`)
			return
		}
		query = r.URL.RawQuery
		_, _ = io.WriteString(w, `{"id":"100000000000001","display_phone_number":"+1 555-170-5984","verified_name":"Booka"}`)
	})
	n, err := c.PhoneNumber(context.Background(), "100000000000001")
	if err != nil || n.DisplayPhoneNumber != "+1 555-170-5984" || !strings.Contains(query, "display_phone_number") {
		t.Fatalf("%+v %v %q", n, err, query)
	}
	var e *Error
	if _, err := c.PhoneNumber(context.Background(), "999"); !errors.As(err, &e) || !e.Rejected() {
		t.Fatalf("unknown: %v", err)
	}
	for in, want := range map[string]string{"+1 555-170-5984": "+15551705984", "57 (300) 123.4567": "+573001234567", "15551705984": "+15551705984",
		"": "", "+0 123 456 789": "", "123": "", "+57 300 abc": "", "1234567890123456": ""} {
		if got := E164(in); got != want {
			t.Errorf("E164(%q) = %q, want %q", in, got, want)
		}
	}
}
