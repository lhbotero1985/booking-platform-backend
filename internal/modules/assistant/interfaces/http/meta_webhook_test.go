package httpapi_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	httpapi "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/interfaces/http"
)

const metaNumber = "100000000000001"

func metaBody(messages ...string) string {
	return `{"object":"whatsapp_business_account","entry":[{"id":"W","changes":[` +
		`{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"` + metaNumber + `"},` +
		`"contacts":[{"profile":{"name":"Laura"},"wa_id":"573001112233"}],"messages":[` + strings.Join(messages, ",") + `],` +
		`"statuses":[{"id":"wamid.S","status":"read"}]}},` +
		`{"field":"messages","value":{"metadata":{"phone_number_id":"999"},"messages":[{"id":"wamid.X","from":"573001112233","type":"text","text":{"body":"otro"}}]}}]}]}`
}

func TestParseMeta(t *testing.T) {
	body := metaBody(
		`{"id":"wamid.1","from":"573001112233","timestamp":"1765983600","type":"text","text":{"body":"hola"}}`,
		`{"id":"wamid.2","from":"573001112233","type":"interactive","interactive":{"type":"button_reply","button_reply":{"id":"p:abc","title":"Sí"}}}`,
		`{"id":"wamid.3","from":"573001112233","type":"interactive","interactive":{"type":"list_reply","list_reply":{"id":"svc","title":"x"}}}`,
		`{"id":"wamid.4","from":"573001112233","type":"button","button":{"payload":"menu","text":"Menú"}}`,
		`{"id":"wamid.5","from":"573001112233","type":"audio","audio":{"id":"media-1","mime_type":"audio/ogg; codecs=opus","voice":true}}`,
		`{"id":"wamid.6","from":"573001112233","type":"image","image":{"id":"img"}}`,
		`{"id":"wamid.7","from":"573001112233","type":"reaction","reaction":{"message_id":"wamid.1","emoji":"👍"}}`,
		`{"id":"wamid.8","from":"not-a-phone","type":"text","text":{"body":"x"}}`,
		`{"id":"wamid.9","from":"573001112233","type":"interactive","interactive":{"type":"button_reply","button_reply":{"id":"`+strings.Repeat("x", 101)+`"}}}`,
		`{"id":"","from":"573001112233","type":"text","text":{"body":"x"}}`,
	)
	got, err := httpapi.ParseMeta(metaNumber, []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		id   string
		kind domain.MessageKind
		text string
	}{
		{"wamid.1", domain.KindText, "hola"},
		{"wamid.2", domain.KindButton, "p:abc"},
		{"wamid.3", domain.KindButton, "svc"},
		{"wamid.4", domain.KindButton, "menu"},
		{"wamid.5", domain.KindAudio, ""},
		{"wamid.6", domain.KindOther, ""},
		{"wamid.9", domain.KindOther, ""},
	}
	if len(got) != len(want) {
		t.Fatalf("%d messages: %+v", len(got), got)
	}
	for i, w := range want {
		g := got[i]
		if g.WAMessageID != w.id || g.Kind != w.kind || g.Text != w.text || g.PhoneNumberID != metaNumber || g.Instance != "" || g.From != "+573001112233" {
			t.Errorf("%d: %+v", i, g)
		}
	}
	if got[0].SentAt.Unix() != 1765983600 {
		t.Errorf("sent at %v", got[0].SentAt)
	}
	if string(got[4].Media) != `{"id":"media-1"}` || got[4].AudioSeconds != 0 {
		t.Errorf("audio %s %d", got[4].Media, got[4].AudioSeconds)
	}
	if _, err := httpapi.ParseMeta(metaNumber, []byte("nope")); err == nil {
		t.Error("invalid JSON accepted")
	}
}

type inbox struct {
	got []domain.Inbound
	err error
}

func (i *inbox) ReceiveMessage(_ context.Context, in domain.Inbound) error {
	i.got = append(i.got, in)
	return i.err
}

func TestMetaReceiver(t *testing.T) {
	in := &inbox{}
	r := httpapi.NewMetaReceiver(in, slog.New(slog.DiscardHandler))
	body := metaBody(`{"id":"wamid.1","from":"573001112233","type":"text","text":{"body":"hola"}}`)
	if err := r.ReceiveMeta(context.Background(), metaNumber, []byte(body)); err != nil || len(in.got) != 1 {
		t.Fatalf("%v %+v", err, in.got)
	}
	in.err = errors.New("db down")
	if err := r.ReceiveMeta(context.Background(), metaNumber, []byte(body)); err == nil {
		t.Fatal("a failure must make Meta retry")
	}
	// An unreadable body (already signed by Meta) is not retried.
	if err := r.ReceiveMeta(context.Background(), metaNumber, []byte("nope")); err != nil {
		t.Fatal(err)
	}
}
