package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
)

func TestInstanceNameRoundTrip(t *testing.T) {
	id := uuid.Must(uuid.NewV7())
	name := domain.InstanceName(id)
	if name != "biz-"+id.String() {
		t.Fatalf("name = %q", name)
	}
	got, ok := domain.BusinessOfInstance(name)
	if !ok || got != id {
		t.Fatalf("BusinessOfInstance = %v %v", got, ok)
	}
	for _, bad := range []string{"booka", "booka-qa", "biz-", "biz-not-a-uuid", "biz-" + strings.ToUpper(id.String()),
		"biz-00000000-0000-0000-0000-000000000000", "xbiz-" + id.String(), "biz-" + id.String() + "x"} {
		if domain.IsBusinessInstance(bad) {
			t.Errorf("%q accepted as a business instance", bad)
		}
	}
}

func TestChannelObserve(t *testing.T) {
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC)
	base := domain.Channel{Status: domain.ChannelLinking, Enabled: true}
	cases := []struct {
		name       string
		from       domain.ChannelStatus
		state      string
		phone      string
		want       domain.ChannelStatus
		wantChange bool
	}{
		{"linking stays while the QR is not scanned (close)", domain.ChannelLinking, domain.GatewayClose, "", domain.ChannelLinking, false},
		{"linking stays while connecting", domain.ChannelLinking, domain.GatewayConnecting, "", domain.ChannelLinking, false},
		{"linking becomes connected", domain.ChannelLinking, domain.GatewayOpen, "+573001112233", domain.ChannelConnected, true},
		{"connected drops", domain.ChannelConnected, domain.GatewayClose, "", domain.ChannelDisconnected, true},
		{"connected reconnecting is disconnected", domain.ChannelConnected, domain.GatewayConnecting, "", domain.ChannelDisconnected, true},
		{"disconnected comes back", domain.ChannelDisconnected, domain.GatewayOpen, "+573001112233", domain.ChannelConnected, true},
		{"removed never changes", domain.ChannelRemoved, domain.GatewayOpen, "+573001112233", domain.ChannelRemoved, false},
		{"connected stays connected", domain.ChannelConnected, domain.GatewayOpen, "", domain.ChannelConnected, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ch := base
			ch.Status = c.from
			got, changed := ch.Observe(c.state, c.phone, now)
			if got.Status != c.want || changed != c.wantChange {
				t.Fatalf("got %s changed=%v, want %s changed=%v", got.Status, changed, c.want, c.wantChange)
			}
			if c.want == domain.ChannelConnected && c.wantChange && (got.Phone != c.phone || !got.LinkedAt.Equal(now)) {
				t.Fatalf("phone %q linkedAt %v", got.Phone, got.LinkedAt)
			}
		})
	}
	c := domain.Channel{Status: domain.ChannelConnected, Enabled: true}
	if !c.Serves() {
		t.Error("connected and enabled must serve")
	}
	c.Enabled = false
	if c.Serves() {
		t.Error("a switched-off channel must not serve")
	}
}

func TestIntentOf(t *testing.T) {
	cases := []struct {
		in   domain.Inbound
		want domain.Intent
	}{
		{domain.Inbound{Kind: domain.KindText, Text: "STOP"}, domain.IntentStop},
		{domain.Inbound{Kind: domain.KindText, Text: "  stop. "}, domain.IntentStop},
		{domain.Inbound{Kind: domain.KindText, Text: "Iniciar"}, domain.IntentStart},
		{domain.Inbound{Kind: domain.KindText, Text: "HUMANO"}, domain.IntentHuman},
		{domain.Inbound{Kind: domain.KindText, Text: "húmano!"}, domain.IntentHuman},
		{domain.Inbound{Kind: domain.KindText, Text: "1"}, domain.IntentServices},
		{domain.Inbound{Kind: domain.KindText, Text: "Mis citas"}, domain.IntentAppointments},
		{domain.Inbound{Kind: domain.KindText, Text: "3"}, domain.IntentHuman},
		{domain.Inbound{Kind: domain.KindText, Text: "hola, quiero una cita para el viernes"}, domain.IntentMenu},
		{domain.Inbound{Kind: domain.KindText, Text: "no quiero que me hables, stop por favor ya"}, domain.IntentMenu},
		{domain.Inbound{Kind: domain.KindButton, Text: domain.ButtonServices}, domain.IntentServices},
		{domain.Inbound{Kind: domain.KindButton, Text: domain.ButtonAppointments}, domain.IntentAppointments},
		{domain.Inbound{Kind: domain.KindButton, Text: domain.ButtonHuman}, domain.IntentHuman},
		{domain.Inbound{Kind: domain.KindButton, Text: "someone-else's-button"}, domain.IntentMenu},
		{domain.Inbound{Kind: domain.KindAudio}, domain.IntentUnsupported},
		{domain.Inbound{Kind: domain.KindOther}, domain.IntentUnsupported},
	}
	for _, c := range cases {
		if got := domain.IntentOf(c.in, false); got != c.want {
			t.Errorf("IntentOf(%v %q) = %s, want %s", c.in.Kind, c.in.Text, got, c.want)
		}
	}
}

func TestReplies(t *testing.T) {
	b := domain.Business{Name: "*Barbería* _Don_ ~Pepe~", PublicURL: "https://app.example.test/don-pepe", PrivacyURL: "https://app.example.test/privacidad"}
	n := domain.Notice(b)
	for _, want := range []string{"*Barbería Don Pepe*", domain.PrivacyEmail, "https://app.example.test/privacidad", "*HUMANO*", "*STOP*", "90 días"} {
		if !strings.Contains(n.Text, want) {
			t.Errorf("notice lacks %q", want)
		}
	}
	m := domain.Menu(b)
	if len(m.Buttons) != 3 || m.Buttons[0].ID != domain.ButtonServices || m.Title != "Barbería Don Pepe" {
		t.Errorf("menu = %+v", m)
	}
	r, ok := domain.Answer(domain.IntentServices, b)
	if !ok || !strings.Contains(r.Text, b.PublicURL) {
		t.Errorf("services = %+v", r)
	}
	if _, ok := domain.Answer(domain.IntentMenu, b); ok {
		t.Error("the menu intent has no answer of its own")
	}
	r, _ = domain.Answer(domain.IntentServices, domain.Business{})
	if !strings.Contains(r.Text, "el negocio") || strings.Contains(r.Text, "http") {
		t.Errorf("services without a page = %q", r.Text)
	}
	long := domain.Truncate(strings.Repeat("ñ", domain.MaxBody+10))
	if len([]rune(long)) != domain.MaxBody {
		t.Errorf("truncate = %d runes", len([]rune(long)))
	}
}

// With the model, free text and the menu's numbers go to it; buttons and the fixed words do not.
func TestIntentOfWithChat(t *testing.T) {
	cases := []struct {
		in   domain.Inbound
		want domain.Intent
	}{
		{domain.Inbound{Kind: domain.KindText, Text: "hola"}, domain.IntentChat},
		{domain.Inbound{Kind: domain.KindText, Text: "1"}, domain.IntentChat},
		{domain.Inbound{Kind: domain.KindText, Text: "¿Qué precio tiene el corte?"}, domain.IntentChat},
		{domain.Inbound{Kind: domain.KindText, Text: "Menú"}, domain.IntentMenu},
		{domain.Inbound{Kind: domain.KindText, Text: "STOP"}, domain.IntentStop},
		{domain.Inbound{Kind: domain.KindText, Text: "iniciar"}, domain.IntentStart},
		{domain.Inbound{Kind: domain.KindText, Text: "humano"}, domain.IntentHuman},
		{domain.Inbound{Kind: domain.KindButton, Text: domain.ButtonServices}, domain.IntentServices},
		{domain.Inbound{Kind: domain.KindAudio}, domain.IntentUnsupported},
		{domain.Inbound{Kind: domain.KindOther}, domain.IntentUnsupported},
		// A voice note's transcript reads as written text (BOT2a).
		{domain.Inbound{Kind: domain.KindAudio, Text: "  "}, domain.IntentUnsupported},
		{domain.Inbound{Kind: domain.KindAudio, Text: "Quiero un corte mañana a las 3"}, domain.IntentChat},
		{domain.Inbound{Kind: domain.KindAudio, Text: "Humano."}, domain.IntentHuman},
		{domain.Inbound{Kind: domain.KindAudio, Text: "Stop"}, domain.IntentStop},
		{domain.Inbound{Kind: domain.KindText, Text: "quiero hablar con una persona por favor ya"}, domain.IntentChat},
	}
	for _, c := range cases {
		if got := domain.IntentOf(c.in, true); got != c.want {
			t.Errorf("IntentOf(%v %q, chat) = %s, want %s", c.in.Kind, c.in.Text, got, c.want)
		}
	}
}

func TestAudioReplies(t *testing.T) {
	seen := map[string]bool{}
	for _, st := range []domain.TranscriptState{domain.TranscriptTooLong, domain.TranscriptLimit, domain.TranscriptFailed, domain.TranscriptSkipped} {
		r := domain.AudioReply(st)
		if r.Kind != domain.KindText || r.Text == "" || seen[r.Text] {
			t.Errorf("AudioReply(%s) = %+v", st, r)
		}
		seen[r.Text] = true
	}
	if !domain.TranscriptDone.Heard() || !domain.TranscriptDoubtful.Heard() || domain.TranscriptFailed.Heard() || domain.TranscriptPending.Heard() {
		t.Error("Heard")
	}
}

func TestProposalButtonsAndExpiry(t *testing.T) {
	id := uuid.Must(uuid.NewV7())
	for _, yes := range []bool{true, false} {
		b := domain.ProposalButtonID(id, yes)
		got, gotYes, ok := domain.ParseProposalButton(b)
		if !ok || got != id || gotYes != yes || len(b) > 100 {
			t.Fatalf("%q → %v %v %v", b, got, gotYes, ok)
		}
		if domain.IntentOf(domain.Inbound{Kind: domain.KindButton, Text: b}, true) != domain.IntentProposal {
			t.Fatalf("intent of %q", b)
		}
	}
	for _, bad := range []string{"prop:", "prop:x:yes", "prop:" + id.String() + ":maybe", "prop:" + id.String(), "menu:services"} {
		if _, _, ok := domain.ParseProposalButton(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
	// Typed, the id is text, not a button.
	if domain.IntentOf(domain.Inbound{Kind: domain.KindText, Text: domain.ProposalButtonID(id, true)}, true) != domain.IntentChat {
		t.Error("typed id is not chat")
	}
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC)
	if got := domain.ProposalExpiry(now, now.Add(2*time.Hour)); !got.Equal(now.Add(domain.ProposalTTL)) {
		t.Errorf("expiry: %v", got)
	}
	if got := domain.ProposalExpiry(now, now.Add(10*time.Minute)); !got.Equal(now.Add(10 * time.Minute)) {
		t.Errorf("expiry before the start: %v", got)
	}
	p := domain.Proposal{ExpiresAt: now.Add(time.Minute)}
	if !p.Open(now) || p.Open(now.Add(time.Minute)) {
		t.Error("open")
	}
	p.UsedAt = now
	if p.Open(now) {
		t.Error("used is open")
	}
}

func TestTakeAndRelease(t *testing.T) {
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC)
	a, b := uuid.New(), uuid.New()
	c := domain.Conversation{Status: domain.ConversationBot}
	if c.Waiting() || !errors.Is(c.Release(), domain.ErrNotTaken) {
		t.Fatal("a conversation of the assistant is neither waiting nor releasable")
	}
	if !c.HandOff(now) || c.HandOff(now) || !c.Waiting() || !c.HandedOffAt.Equal(now) {
		t.Fatalf("hand off: %+v", c)
	}
	if err := c.Take(a, "  Ana \n Dueña ", false, now); err != nil || c.TakenByName != "Ana Dueña" || c.Waiting() {
		t.Fatalf("take: %+v %v", c, err)
	}
	if err := c.Take(a, "Ana", false, now); err != nil {
		t.Fatalf("take again: %v", err)
	}
	if err := c.Take(b, "Beto", false, now); !errors.Is(err, domain.ErrTakenByOther) {
		t.Fatalf("take another's: %v", err)
	}
	if err := c.Take(b, "", true, now); err != nil || c.TakenBy != b || c.TakenByName != "Equipo" {
		t.Fatalf("force: %+v %v", c, err)
	}
	if err := c.Release(); err != nil || c.Status != domain.ConversationBot || c.TakenBy != uuid.Nil || !c.HandedOffAt.IsZero() {
		t.Fatalf("release: %+v %v", c, err)
	}
	// Taking one of the assistant passes it to the team.
	if err := c.Take(a, "Ana", false, now); err != nil || c.Status != domain.ConversationHuman || c.HandedOffAt.IsZero() {
		t.Fatalf("take from the assistant: %+v %v", c, err)
	}
	closed := domain.Conversation{Status: domain.ConversationClosed}
	if !errors.Is(closed.Take(a, "Ana", true, now), domain.ErrConversationClosed) || !errors.Is(closed.Release(), domain.ErrConversationClosed) {
		t.Fatal("a closed conversation changed")
	}
	if n := domain.MemberName(strings.Repeat("ñ", 300)); len([]rune(n)) != domain.MaxNameLength {
		t.Fatalf("name not bounded: %d", len([]rune(n)))
	}
	if m := (domain.Message{Direction: domain.Out, AuthorUserID: a}); m.Author() != domain.AuthorStaff {
		t.Fatal("staff author")
	}
	if domain.ButtonText(domain.ProposalButtonID(uuid.New(), true)) == "" || domain.ButtonText(domain.ButtonHuman) != "🙋 Una persona" {
		t.Fatal("button text")
	}
}

// BOT7 (ADR-0041): each provider names the channel's number its way.
func TestChannelProvider(t *testing.T) {
	evo := domain.Channel{Instance: "biz-x", Provider: domain.ProviderEvolution}
	if !evo.Evolution() || evo.Line() != "biz-x" {
		t.Fatalf("evolution: %v %q", evo.Evolution(), evo.Line())
	}
	if old := (domain.Channel{Instance: "biz-x"}); !old.Evolution() || old.Line() != "biz-x" {
		t.Fatal("a channel without provider is an Evolution one")
	}
	meta := domain.Channel{Provider: domain.ProviderMeta, PhoneNumberID: "100000000000001"}
	if meta.Evolution() || meta.Line() != "100000000000001" {
		t.Fatalf("meta: %v %q", meta.Evolution(), meta.Line())
	}
	if !domain.ProviderMeta.Valid() || !domain.ProviderEvolution.Valid() || domain.Provider("twilio").Valid() || domain.Provider("").Valid() {
		t.Fatal("Valid")
	}
}

func TestMessageUnitsAndLimitReply(t *testing.T) {
	for _, c := range []struct {
		m    domain.Message
		want int
	}{
		{domain.Message{Kind: domain.KindText}, 1},
		{domain.Message{Kind: domain.KindAudio, AudioSeconds: 0}, 1},
		{domain.Message{Kind: domain.KindAudio, AudioSeconds: 30}, 1},
		{domain.Message{Kind: domain.KindAudio, AudioSeconds: 31}, 2},
		{domain.Message{Kind: domain.KindAudio, AudioSeconds: 90}, 3},
		{domain.Message{Kind: domain.KindAudio, AudioSeconds: 91}, 4},
	} {
		if got := domain.MessageUnits(c.m); got != c.want {
			t.Errorf("%s %ds: %d, want %d", c.m.Kind, c.m.AudioSeconds, got, c.want)
		}
	}
	r := domain.LimitReply(domain.Business{Name: "Don Pepe", PublicURL: "https://app.example.test/don-pepe"})
	if !strings.Contains(r.Text, "https://app.example.test/don-pepe") || !strings.Contains(r.Text, "HUMANO") {
		t.Fatalf("limit reply: %q", r.Text)
	}
	if r := domain.LimitReply(domain.Business{Name: "Don Pepe"}); strings.Contains(r.Text, "en línea:") || !strings.Contains(r.Text, "HUMANO") {
		t.Fatalf("limit reply without a page: %q", r.Text)
	}
}
