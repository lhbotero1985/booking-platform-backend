package application

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
)

// Transcriber turns a voice note into text (BOT2a, assistant-plan.md §7: OpenAI). The audio is
// sent once and never stored.
type Transcriber interface {
	Transcribe(ctx context.Context, a Audio, hints TranscribeHints) (Transcript, error)
}

// Audio is a voice note in memory.
type Audio struct {
	Data []byte
	MIME string // e.g. audio/ogg; codecs=opus
	// Seconds is the length read from the audio itself; 0 when unknown. Meta does not report the
	// length of a voice note (BOT7): its 2-minute limit is checked with this.
	Seconds int
}

// errTooLong: the downloaded voice note is longer than domain.MaxAudioSeconds.
var errTooLong = errors.New("assistant: voice note too long")

// TranscribeHints are words the voice note may carry: the business, its services and
// professionals (they help with names a model would not know).
type TranscribeHints struct {
	Keywords []string
}

// Transcript is the text of a voice note. Confidence (0 to 1) is how sure the provider was; 0
// when it did not say.
type Transcript struct {
	Text       string
	Confidence float64
}

// doubtfulBelow: a transcript less sure than this is DOUBTFUL and the model confirms what matters
// (service, day and time) before proposing anything. Tuned with the evaluation of BOT2a.
const doubtfulBelow = 0.6

// transcribeTimeout bounds the download and the transcription of one voice note.
const transcribeTimeout = 45 * time.Second

// maxKeywords bounds the hints sent with a voice note.
const maxKeywords = 60

// transcribeReceived transcribes the voice notes of a conversation waiting for it, before the turn
// (worker; outside any transaction, like the model). Each one is stored once: a turn that runs
// meanwhile finds it already transcribed. Failures leave a state the turn answers (FAILED); only a
// database error stops the job.
func (s *Service) transcribeReceived(ctx context.Context, businessID, conversationID uuid.UUID, info BusinessInfo, capped bool) error {
	var (
		pending []domain.Message
		ch      domain.Channel
		phone   string
	)
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		msgs, err := tx.ReceivedMessages(ctx, businessID, conversationID)
		if err != nil {
			return err
		}
		for _, m := range msgs {
			if m.Kind == domain.KindAudio && m.Transcript == domain.TranscriptPending {
				pending = append(pending, m)
			}
		}
		if len(pending) == 0 {
			return nil
		}
		c, err := tx.Channel(ctx, businessID)
		if errors.Is(err, ErrNotFound) {
			pending = nil // the turn answers nothing either
			return nil
		}
		if err != nil {
			return err
		}
		conv, err := tx.Conversation(ctx, businessID, conversationID)
		if err != nil {
			return err
		}
		ch, phone = c, conv.CustomerPhone
		if !c.Serves() || !info.Open || !s.cfg.Enabled {
			pending = nil
		}
		return nil
	})
	if err != nil || len(pending) == 0 {
		return err
	}
	var hints *TranscribeHints
	for _, m := range pending {
		u := Usage{}
		switch {
		case s.transcriber == nil || capped: // capped: the plan's messages ran out (phase PG)
			m.Transcript = domain.TranscriptSkipped
		case m.AudioSeconds > domain.MaxAudioSeconds:
			m.Transcript = domain.TranscriptTooLong
		default:
			var n int
			if err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
				n, err = tx.CountTranscribedSince(ctx, businessID, phone, s.clock.Now().Add(-time.Hour))
				return err
			}); err != nil {
				return err
			}
			if n >= domain.MaxAudiosPerHour {
				m.Transcript = domain.TranscriptLimit
				break
			}
			if hints == nil {
				h := s.transcribeHints(ctx, businessID, info)
				hints = &h
			}
			t, secs, err := s.transcribe(ctx, ch, m, *hints)
			if m.AudioSeconds == 0 {
				m.AudioSeconds = secs
			}
			if errors.Is(err, errTooLong) {
				m.Transcript = domain.TranscriptTooLong
				break
			}
			if err != nil {
				s.logger.WarnContext(ctx, "assistant voice note not transcribed", slog.String("business_id", businessID.String()),
					slog.String("conversation_id", conversationID.String()), slog.String("error", err.Error()))
				m.Transcript = domain.TranscriptFailed
				break
			}
			m.Body, m.Transcript = domain.Truncate(t.Text), domain.TranscriptDone
			if t.Confidence > 0 && t.Confidence < doubtfulBelow {
				m.Transcript = domain.TranscriptDoubtful
			}
			if strings.TrimSpace(m.Body) == "" {
				m.Body, m.Transcript = "", domain.TranscriptFailed // silence or noise
			}
			u = Usage{Transcriptions: 1, AudioSeconds: max(m.AudioSeconds, 0)}
		}
		m.Media = nil
		if err := s.store.WithinTx(ctx, func(tx Tx) error {
			saved, err := tx.SaveTranscript(ctx, m)
			if err != nil || !saved || u == (Usage{}) {
				return err
			}
			now := s.clock.Now()
			return tx.AddUsage(ctx, businessID, time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC), u)
		}); err != nil {
			return err
		}
	}
	return nil
}

// transcribe downloads a voice note and transcribes it; the audio is dropped when it returns.
// The seconds are the length read from the audio (0 when unknown).
func (s *Service) transcribe(ctx context.Context, c domain.Channel, m domain.Message, hints TranscribeHints) (Transcript, int, error) {
	if len(m.Media) == 0 {
		return Transcript{}, 0, errors.New("assistant: voice note without a reference")
	}
	msgr := s.messenger(c)
	if msgr == nil {
		return Transcript{}, 0, errors.New("download: " + CodeProviderOff)
	}
	ctx, cancel := context.WithTimeout(ctx, transcribeTimeout)
	defer cancel()
	a, err := msgr.DownloadAudio(ctx, c.Line(), m.Media)
	if err != nil {
		return Transcript{}, 0, errors.New("download: " + msgr.Code(err))
	}
	if a.Seconds > domain.MaxAudioSeconds {
		return Transcript{}, a.Seconds, errTooLong
	}
	t, err := s.transcriber.Transcribe(ctx, a, hints)
	return t, a.Seconds, err
}

// transcribeHints are the names of the business, its services and its professionals (best
// effort: without them the voice note is still transcribed).
func (s *Service) transcribeHints(ctx context.Context, businessID uuid.UUID, info BusinessInfo) TranscribeHints {
	var h TranscribeHints
	seen := map[string]bool{}
	add := func(w string) {
		w = strings.Join(strings.Fields(w), " ")
		k := strings.ToLower(w)
		if w == "" || seen[k] || len(h.Keywords) >= maxKeywords || len([]rune(w)) > 60 || strings.ContainsAny(w, "<>") {
			return
		}
		seen[k] = true
		h.Keywords = append(h.Keywords, w)
	}
	add(info.Name)
	if s.knowledge == nil {
		return h
	}
	cat, err := s.knowledge.Catalog(ctx, businessID)
	if err != nil {
		return h
	}
	for _, p := range cat.Professionals {
		add(p.Name)
	}
	for _, sv := range cat.Services {
		add(sv.Name)
	}
	return h
}
