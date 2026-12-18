package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
)

// voiceNote delivers a voice note whose reference is ref (the fake gateway "downloads" ref itself,
// so the fake transcriber hears e.voice.Heard[ref]) and runs the jobs.
func (e *env) voiceNote(t *testing.T, id string, seconds int, ref string) {
	t.Helper()
	in := domain.Inbound{Instance: domain.InstanceName(e.biz), WAMessageID: id, From: customer, Kind: domain.KindAudio, AudioSeconds: seconds}
	if ref != "" {
		in.Media = []byte(ref)
	}
	if err := e.svc.ReceiveMessage(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	e.runJobs(t)
}

// inbound is the stored inbound message with a WhatsApp id.
func (e *env) inbound(t *testing.T, id string) domain.Message {
	t.Helper()
	for _, m := range e.store.Messages {
		if m.Direction == domain.In && m.WAMessageID == id {
			return m
		}
	}
	t.Fatalf("no message %s", id)
	return domain.Message{}
}

func lastSent(e *env) string {
	s := e.gw.Messages()
	if len(s) == 0 {
		return ""
	}
	return s[len(s)-1].Text
}

// A voice note is downloaded, transcribed with the business's names as hints and answered like
// text; only the transcript is kept and the usage counts it.
func TestVoiceNoteIsTranscribedAndAnswered(t *testing.T) {
	e := newAIEnv(t, nil)
	e.voice.Heard[`{"n":1}`] = application.Transcript{Text: "Quiero un corte mañana en la tarde con Beto", Confidence: 0.92}
	e.model.Script = []assistanttest.Step{{Text: "Claro, mañana Beto tiene las 3:00 p. m."}}
	e.voiceNote(t, "wa-v1", 14, `{"n":1}`)

	if lastSent(e.env) != "Claro, mañana Beto tiene las 3:00 p. m." {
		t.Fatalf("sent: %+v", e.gw.Messages())
	}
	h := e.model.LastTurn().History
	if len(h) != 1 || !strings.HasPrefix(h[0].Text, "[Nota de voz:] Quiero un corte mañana en la tarde con Beto") {
		t.Fatalf("history: %+v", h)
	}
	m := e.inbound(t, "wa-v1")
	if m.Body != "Quiero un corte mañana en la tarde con Beto" || m.Transcript != domain.TranscriptDone || m.Media != nil ||
		m.AudioSeconds != 14 || m.Status != domain.StatusProcessed {
		t.Fatalf("stored: %+v", m)
	}
	if u := e.store.UsageOf(e.biz, e.month); u.Transcriptions != 1 || u.AudioSeconds != 14 || u.Replies != 1 {
		t.Fatalf("usage: %+v", u)
	}
	if len(e.gw.Downloads) != 1 || e.gw.Downloads[0] != domain.InstanceName(e.biz) {
		t.Fatalf("downloads: %v", e.gw.Downloads)
	}
	hints := strings.Join(e.voice.Calls[0].Keywords, "|")
	for _, want := range []string{"Barbería Don Pepe", "Ana", "Beto", "Corte clásico"} {
		if !strings.Contains(hints, want) {
			t.Fatalf("hints %q lack %q", hints, want)
		}
	}
	// A second run of the same job transcribes nothing again.
	if err := e.svc.ProcessConversation(context.Background(), e.biz, m.ConversationID); err != nil || e.voice.Count() != 1 {
		t.Fatalf("again: %v, %d calls", err, e.voice.Count())
	}
}

// A doubtful transcript reaches the model marked so it confirms what matters.
func TestDoubtfulVoiceNote(t *testing.T) {
	e := newAIEnv(t, nil)
	e.voice.Heard[`{"n":2}`] = application.Transcript{Text: "un corte el viernes a las dos", Confidence: 0.41}
	e.model.Script = []assistanttest.Step{{Text: "¿Te refieres al viernes 18 a las 2:00 p. m.?"}}
	e.voiceNote(t, "wa-v2", 6, `{"n":2}`)
	if h := e.model.LastTurn().History; !strings.HasPrefix(h[0].Text, "[Nota de voz, transcripción dudosa:] un corte el viernes") {
		t.Fatalf("history: %+v", h)
	}
	if m := e.inbound(t, "wa-v2"); m.Transcript != domain.TranscriptDoubtful {
		t.Fatalf("state: %s", m.Transcript)
	}
	if !strings.Contains(e.model.LastTurn().Instructions, "notas de voz") {
		t.Fatal("the instructions must explain the voice notes")
	}
}

// Voice notes that cannot be heard get a fixed answer, without the model.
func TestVoiceNoteProblems(t *testing.T) {
	cases := []struct {
		name    string
		seconds int
		ref     string
		setup   func(e *aiEnv)
		state   domain.TranscriptState
		calls   int
	}{
		{"too long", domain.MaxAudioSeconds + 1, `{"n":3}`, nil, domain.TranscriptTooLong, 0},
		{"transcriber fails", 10, `{"n":3}`, func(e *aiEnv) { e.voice.Err = errors.New("openai: 500") }, domain.TranscriptFailed, 1},
		{"download fails", 10, `{"n":3}`, func(e *aiEnv) { e.gw.Fail["download"] = &assistanttest.GatewayError{Code: "NO_MEDIA"} }, domain.TranscriptFailed, 0},
		{"no reference", 10, "", nil, domain.TranscriptFailed, 0},
		{"silence", 10, `{"n":4}`, func(e *aiEnv) { e.voice.Heard[`{"n":4}`] = application.Transcript{Text: "  "} }, domain.TranscriptFailed, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newAIEnv(t, nil)
			e.voice.Heard[`{"n":3}`] = application.Transcript{Text: "hola", Confidence: 0.9}
			if c.setup != nil {
				c.setup(e)
			}
			e.voiceNote(t, "wa-p", c.seconds, c.ref)
			if got := lastSent(e.env); got != domain.AudioReply(c.state).Text {
				t.Fatalf("answer %q, want %q", got, domain.AudioReply(c.state).Text)
			}
			m := e.inbound(t, "wa-p")
			if m.Transcript != c.state || m.Body != "" || m.Media != nil {
				t.Fatalf("stored: %+v", m)
			}
			if len(e.model.Turns) != 0 || e.voice.Count() != c.calls {
				t.Fatalf("model %d turns, transcriber %d calls", len(e.model.Turns), e.voice.Count())
			}
			// Silence was transcribed (and billed); the others were not.
			billed := c.name == "silence"
			if u := e.store.UsageOf(e.biz, e.month); (u.Transcriptions == 1) != billed || (u.AudioSeconds == 10) != billed {
				t.Fatalf("usage: %+v", u)
			}
		})
	}
}

// At most MaxAudiosPerHour voice notes of a number are transcribed per hour.
func TestVoiceNotesHourlyCap(t *testing.T) {
	e := newAIEnv(t, func(c *application.Config) { c.MaxMessagesPerHour = 100 })
	e.voice.Heard[`{"n":5}`] = application.Transcript{Text: "hola", Confidence: 0.9}
	for i := range domain.MaxAudiosPerHour + 1 {
		e.model.Script = []assistanttest.Step{{Text: "Hola"}}
		e.voiceNote(t, "wa-c"+string(rune('a'+i)), 3, `{"n":5}`)
	}
	if e.voice.Count() != domain.MaxAudiosPerHour {
		t.Fatalf("transcribed %d", e.voice.Count())
	}
	if lastSent(e.env) != domain.AudioReply(domain.TranscriptLimit).Text {
		t.Fatalf("last: %q", lastSent(e.env))
	}
}

// The transcript is a command too: HUMANO hands the conversation over, without the model; then the
// team reads what the customer says by voice in the inbox while the assistant stays silent.
func TestVoiceNoteAsCommandAndForTheTeam(t *testing.T) {
	e := newAIEnv(t, nil)
	e.voice.Heard[`{"n":6}`] = application.Transcript{Text: "Humano.", Confidence: 0.95}
	e.voice.Heard[`{"n":7}`] = application.Transcript{Text: "Es por un reclamo de ayer", Confidence: 0.95}
	e.voiceNote(t, "wa-h1", 2, `{"n":6}`)
	if c := e.conversation(t); c.Status != domain.ConversationHuman || len(e.model.Turns) != 0 {
		t.Fatalf("conversation %s, %d model turns", c.Status, len(e.model.Turns))
	}
	before := len(e.gw.Messages())
	e.voiceNote(t, "wa-h2", 5, `{"n":7}`)
	if len(e.gw.Messages()) != before {
		t.Fatal("the assistant must stay silent while the team answers")
	}
	if m := e.inbound(t, "wa-h2"); m.Body != "Es por un reclamo de ayer" || m.Transcript != domain.TranscriptDone {
		t.Fatalf("stored: %+v", m)
	}
}

// Without a transcriber the customer is asked to write; with the number off nothing is
// transcribed. Either way the reference to download the audio is dropped.
func TestVoiceNoteWithoutTranscription(t *testing.T) {
	e := newEnv(t, nil)
	e.connect(t, e.biz)
	e.voiceNote(t, "wa-n1", 5, `{"n":8}`)
	if got := lastSent(e); got != domain.AudioReply(domain.TranscriptSkipped).Text {
		t.Fatalf("answer %q", got)
	}
	if m := e.inbound(t, "wa-n1"); m.Transcript != domain.TranscriptSkipped || m.Media != nil {
		t.Fatalf("stored: %+v", m)
	}

	a := newAIEnv(t, nil)
	if _, err := a.svc.SetEnabled(context.Background(), a.owner, a.biz, false); err != nil {
		t.Fatal(err)
	}
	a.voiceNote(t, "wa-n2", 5, `{"n":9}`)
	if a.voice.Count() != 0 {
		t.Fatal("transcribed with the assistant off")
	}
}

// Meta does not report the length of a voice note (BOT7): it is read from the downloaded audio,
// for the 2-minute limit and the usage.
func TestVoiceNoteLengthFromTheAudio(t *testing.T) {
	e := newAIEnv(t, nil)
	e.voice.Heard[`{"id":"m1"}`] = application.Transcript{Text: "Quiero un corte", Confidence: 0.9}
	e.model.Script = []assistanttest.Step{{Text: "Claro."}}
	e.gw.AudioSeconds = 21
	e.voiceNote(t, "wa-v1", 0, `{"id":"m1"}`)
	if m := e.inbound(t, "wa-v1"); m.Transcript != domain.TranscriptDone || m.AudioSeconds != 21 {
		t.Fatalf("%s %d", m.Transcript, m.AudioSeconds)
	}
	if u := e.store.UsageOf(e.biz, e.month); u.Transcriptions != 1 || u.AudioSeconds != 21 {
		t.Fatalf("usage %+v", u)
	}
	e.gw.AudioSeconds = domain.MaxAudioSeconds + 1
	e.voiceNote(t, "wa-v2", 0, `{"id":"m1"}`)
	if m := e.inbound(t, "wa-v2"); m.Transcript != domain.TranscriptTooLong || m.Body != "" {
		t.Fatalf("too long: %s %q", m.Transcript, m.Body)
	}
	if u := e.store.UsageOf(e.biz, e.month); u.Transcriptions != 1 {
		t.Fatalf("a too long note was billed: %+v", u)
	}
}
