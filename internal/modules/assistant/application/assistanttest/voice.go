package assistanttest

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
)

// SaveTranscript implements application.Tx (BOT2a).
func (t *tx) SaveTranscript(_ context.Context, m domain.Message) (bool, error) {
	for i, o := range t.s.Messages {
		if o.ID == m.ID && o.BusinessID == m.BusinessID && o.Direction == domain.In && o.Kind == domain.KindAudio &&
			o.Status == domain.StatusReceived && o.Transcript == domain.TranscriptPending {
			t.s.Messages[i].Body, t.s.Messages[i].Transcript, t.s.Messages[i].Media = m.Body, m.Transcript, nil
			if o.AudioSeconds == 0 {
				t.s.Messages[i].AudioSeconds = m.AudioSeconds
			}
			return true, nil
		}
	}
	return false, nil
}

// CountTranscribedSince implements application.Tx (BOT2a).
func (t *tx) CountTranscribedSince(_ context.Context, businessID uuid.UUID, phone string, since time.Time) (int, error) {
	n := 0
	for _, m := range t.s.Messages {
		c, ok := t.s.Conversations[m.ConversationID]
		if ok && m.BusinessID == businessID && c.CustomerPhone == phone && m.Direction == domain.In && m.Kind == domain.KindAudio &&
			m.Transcript.Heard() && !m.CreatedAt.Before(since) {
			n++
		}
	}
	return n, nil
}

// DownloadAudio implements application.Gateway: the audio is the reference itself, so a test
// names what the transcriber hears with the media of the inbound message. Fail["download"] fails.
func (g *Gateway) DownloadAudio(_ context.Context, name string, media json.RawMessage) (application.Audio, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.Fail["download"]; err != nil {
		return application.Audio{}, err
	}
	g.Downloads = append(g.Downloads, name)
	return application.Audio{Data: append([]byte(nil), media...), MIME: "audio/ogg; codecs=opus", Seconds: g.AudioSeconds}, nil
}

// Transcriber is an in-memory application.Transcriber: it hears Heard[string(audio)].
type Transcriber struct {
	mu    sync.Mutex
	Heard map[string]application.Transcript
	// Err, when set, is returned once.
	Err   error
	Calls []application.TranscribeHints
}

// NewTranscriber returns a transcriber that hears nothing yet.
func NewTranscriber() *Transcriber {
	return &Transcriber{Heard: map[string]application.Transcript{}}
}

// Transcribe implements application.Transcriber.
func (t *Transcriber) Transcribe(_ context.Context, a application.Audio, hints application.TranscribeHints) (application.Transcript, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Calls = append(t.Calls, hints)
	if err := t.Err; err != nil {
		t.Err = nil
		return application.Transcript{}, err
	}
	tr, ok := t.Heard[string(a.Data)]
	if !ok {
		return application.Transcript{}, errors.New("transcriber: unknown audio")
	}
	return tr, nil
}

// Count is how many voice notes were sent to the transcriber.
func (t *Transcriber) Count() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.Calls)
}
