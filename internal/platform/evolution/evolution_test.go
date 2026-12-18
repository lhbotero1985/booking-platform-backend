package evolution_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/platform/evolution"
)

const key = "test-api-key-0123456789-abcdefghijklmnop"

type call struct {
	method, path string
	body         map[string]any
}

func server(t *testing.T, answer func(c call) (int, string)) (*evolution.Client, *[]call) {
	t.Helper()
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apikey") != key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		c := call{method: r.Method, path: r.URL.RequestURI()}
		if b, _ := io.ReadAll(r.Body); len(b) > 0 {
			_ = json.Unmarshal(b, &c.body)
		}
		calls = append(calls, c)
		status, body := answer(c)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return evolution.New(evolution.Config{BaseURL: srv.URL + "/", APIKey: key}), &calls
}

func TestInstanceLifecycle(t *testing.T) {
	ctx := context.Background()
	c, calls := server(t, func(c call) (int, string) {
		switch {
		case c.path == "/instance/create" && c.body["instanceName"] == "biz-dup":
			return http.StatusForbidden, `{"status":403,"response":{"message":["This name \"biz-dup\" is already in use."]}}`
		case c.path == "/instance/create":
			return http.StatusCreated, `{"instance":{"instanceName":"biz-1"}}`
		case strings.HasPrefix(c.path, "/instance/connect/biz-1"):
			return http.StatusOK, `{"pairingCode":"WZYEH1YY","code":"2@abc","base64":"data:image/png;base64,iVBOR","count":1}`
		case strings.HasPrefix(c.path, "/instance/fetchInstances"):
			return http.StatusOK, `[{"name":"biz-1","connectionStatus":"open","ownerJid":"573009998877@s.whatsapp.net"},{"name":"booka","connectionStatus":"close","ownerJid":null}]`
		case strings.HasPrefix(c.path, "/webhook/set/"):
			return http.StatusCreated, `{}`
		case c.path == "/instance/logout/biz-gone", c.path == "/instance/delete/biz-gone":
			return http.StatusNotFound, `{}`
		case strings.HasPrefix(c.path, "/instance/"):
			return http.StatusOK, `{}`
		}
		return http.StatusTeapot, ``
	})
	if err := c.CreateInstance(ctx, "biz-1"); err != nil {
		t.Fatal(err)
	}
	if b := (*calls)[0].body; b["groupsIgnore"] != true || b["syncFullHistory"] != false || b["integration"] != "WHATSAPP-BAILEYS" {
		t.Fatalf("create body %v", b)
	}
	if err := c.CreateInstance(ctx, "biz-dup"); !evolution.IsCode(err, evolution.CodeAlreadyExists) {
		t.Fatalf("duplicate: %v", err)
	}
	l, err := c.Connect(ctx, "biz-1", "573009998877")
	if err != nil || l.PairingCode != "WZYEH1YY" || !strings.HasPrefix(l.QR, "data:image/png") {
		t.Fatalf("connect %+v %v", l, err)
	}
	if p := (*calls)[len(*calls)-1].path; p != "/instance/connect/biz-1?number=573009998877" {
		t.Fatalf("connect path %q", p)
	}
	in, err := c.FetchInstance(ctx, "biz-1")
	if err != nil || in.State != evolution.StateOpen || in.Phone != "+573009998877" {
		t.Fatalf("fetch %+v %v", in, err)
	}
	if _, err := c.FetchInstance(ctx, "biz-missing"); !evolution.IsCode(err, evolution.CodeNotFound) {
		t.Fatalf("missing: %v", err)
	}
	list, err := c.ListInstances(ctx)
	if err != nil || len(list) != 2 || list[1].Phone != "" {
		t.Fatalf("list %+v %v", list, err)
	}
	if err := c.SetWebhook(ctx, "biz-1", "http://booka-api:8080/webhooks/evolution/assistant", "X-Booka-Webhook-Token", "secret"); err != nil {
		t.Fatal(err)
	}
	wh := (*calls)[len(*calls)-1].body["webhook"].(map[string]any)
	if wh["url"] != "http://booka-api:8080/webhooks/evolution/assistant" || len(wh["events"].([]any)) != 2 {
		t.Fatalf("webhook body %v", wh)
	}
	if err := c.Logout(ctx, "biz-gone"); err != nil {
		t.Fatalf("logout of a missing instance: %v", err)
	}
	if err := c.DeleteInstance(ctx, "biz-gone"); err != nil {
		t.Fatalf("delete of a missing instance: %v", err)
	}
}

// The live state (found on QA, 2026-12-17): fetchInstances kept "connecting" for an instance
// Evolution had given up reconnecting, while connectionState said "close".
func TestConnectionState(t *testing.T) {
	ctx := context.Background()
	c, _ := server(t, func(c call) (int, string) {
		switch c.path {
		case "/instance/connectionState/biz-open":
			return http.StatusOK, `{"instance":{"instanceName":"biz-open","state":"open"}}`
		case "/instance/connectionState/biz-unloaded":
			return http.StatusOK, `{"instance":{"instanceName":"biz-unloaded"}}`
		case "/instance/connectionState/biz-gone":
			return http.StatusNotFound, `{"status":404,"response":{"message":["The \"biz-gone\" instance does not exist"]}}`
		case "/instance/connectionState/biz-broken":
			return http.StatusOK, `not json`
		}
		return http.StatusInternalServerError, ``
	})
	for name, want := range map[string]string{"biz-open": evolution.StateOpen, "biz-unloaded": evolution.StateClose} {
		if got, err := c.ConnectionState(ctx, name); err != nil || got != want {
			t.Errorf("%s: %q %v, want %q", name, got, err, want)
		}
	}
	for name, code := range map[string]string{"biz-gone": evolution.CodeNotFound, "biz-broken": evolution.CodeProvider, "biz-5xx": evolution.CodeProvider} {
		if _, err := c.ConnectionState(ctx, name); !evolution.IsCode(err, code) {
			t.Errorf("%s: %v, want %s", name, err, code)
		}
	}
}

func TestSendAndErrors(t *testing.T) {
	ctx := context.Background()
	c, calls := server(t, func(c call) (int, string) {
		switch c.body["number"] {
		case "573000000000":
			return http.StatusBadRequest, `{"status":400,"response":{"message":[{"exists":false,"jid":"573000000000@s.whatsapp.net"}]}}`
		case "573000000001":
			return http.StatusBadRequest, `{"status":400,"response":{"message":["Connection Closed"]}}`
		case "573000000002":
			return http.StatusInternalServerError, `oops 573000000002`
		}
		return http.StatusCreated, `{"key":{"id":"3EB0ABC"}}`
	})
	id, err := c.SendButtons(ctx, "biz-1", "+573001112233", "Barbería", "¿En qué te ayudo?", "Booka", []evolution.Button{{Label: "📋 Servicios", ID: "menu:services"}})
	if err != nil || id != "3EB0ABC" {
		t.Fatalf("buttons %q %v", id, err)
	}
	b := (*calls)[0]
	if b.path != "/message/sendButtons/biz-1" || b.body["number"] != "573001112233" || len(b.body["buttons"].([]any)) != 1 {
		t.Fatalf("buttons call %+v", b)
	}
	for number, code := range map[string]string{
		"+573000000000": evolution.CodeNotOnWhatsApp, "+573000000001": evolution.CodeDisconnected, "+573000000002": evolution.CodeProvider,
	} {
		_, err := c.SendText(ctx, "biz-1", number, "hola")
		if !evolution.IsCode(err, code) {
			t.Fatalf("%s: %v", number, err)
		}
		if strings.Contains(err.Error(), number[1:]) {
			t.Fatalf("the error quotes the number: %v", err)
		}
	}
	var e *evolution.Error
	_, err = c.SendText(ctx, "biz-1", "+573000000000", "hola")
	if !asError(err, &e) || !e.Permanent() {
		t.Fatal("a number without WhatsApp is permanent")
	}
	bad := evolution.New(evolution.Config{BaseURL: "http://127.0.0.1:1", APIKey: key})
	if _, err := bad.SendText(ctx, "biz-1", "+573001112233", "x"); !evolution.IsCode(err, evolution.CodeUnreachable) {
		t.Fatalf("unreachable: %v", err)
	}
}

func asError(err error, target **evolution.Error) bool {
	e, ok := err.(*evolution.Error) //nolint:errorlint // the client returns it unwrapped
	*target = e
	return ok
}

func TestPhoneOf(t *testing.T) {
	cases := map[string][]string{
		"573001112233": {"573001112233@s.whatsapp.net"},
		"573001112234": {"999@lid", "573001112234:12@s.whatsapp.net"},
		"":             {"1203630@g.us", "status@broadcast", "12@s.whatsapp.net", "57abc@s.whatsapp.net"},
	}
	for want, jids := range cases {
		if got := evolution.PhoneOf(jids...); got != want {
			t.Errorf("PhoneOf(%v) = %q, want %q", jids, got, want)
		}
	}
}

// A voice note is downloaded with the reference the webhook gave (Evolution need not store it).
func TestDownloadMedia(t *testing.T) {
	ctx := context.Background()
	audio := []byte("OggS\x00voice")
	c, calls := server(t, func(c call) (int, string) {
		msg, _ := c.body["message"].(map[string]any)
		key, _ := msg["key"].(map[string]any)
		switch key["id"] {
		case "BAD":
			return http.StatusBadRequest, `{"status":400,"response":{"message":["Error: Not Found"]}}`
		case "EMPTY":
			return http.StatusCreated, `{"mediaType":"audioMessage","base64":""}`
		case "HUGE":
			return http.StatusCreated, `{"base64":"` + strings.Repeat("A", 17<<20) + `"}`
		}
		return http.StatusCreated, `{"mediaType":"audioMessage","mimetype":"audio/ogg; codecs=opus","base64":"` + base64.StdEncoding.EncodeToString(audio) + `"}`
	})
	ref := json.RawMessage(`{"key":{"id":"WA1","remoteJid":"573001112233@s.whatsapp.net"},"message":{"audioMessage":{"mediaKey":"a2V5","directPath":"/v/t62"}}}`)
	m, err := c.DownloadMedia(ctx, "biz-1", ref)
	if err != nil || string(m.Data) != string(audio) || m.MIMEType != "audio/ogg; codecs=opus" {
		t.Fatalf("%+v %v", m, err)
	}
	got := (*calls)[0]
	msg, _ := got.body["message"].(map[string]any)
	if got.path != "/chat/getBase64FromMediaMessage/biz-1" || got.body["convertToMp4"] != false || msg["message"] == nil {
		t.Fatalf("call %+v", got)
	}
	for id, code := range map[string]string{"BAD": evolution.CodeRejected, "EMPTY": evolution.CodeNoMedia, "HUGE": evolution.CodeTooLarge} {
		r := json.RawMessage(strings.Replace(string(ref), `"WA1"`, `"`+id+`"`, 1))
		if _, err := c.DownloadMedia(ctx, "biz-1", r); !evolution.IsCode(err, code) {
			t.Fatalf("%s: %v", id, err)
		}
	}
}
