// Package openai transcribes the voice notes of the WhatsApp assistant with OpenAI's speech to
// text (BOT2a, assistant-plan.md §7): POST /v1/audio/transcriptions, in Spanish, with the names of
// the business as hints and the tokens' log-probabilities to tell a doubtful transcript.
//
// The audio is sent once and dropped; the API key travels only in the Authorization header. Errors
// carry the HTTP status and OpenAI's error type, never its message nor the transcript.
package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
)

// DefaultModel is the transcription model (gpt-4o-mini-transcribe, chosen in BOT0, is deprecated
// by OpenAI and shuts down on 2027-02-26).
const DefaultModel = "gpt-transcribe"

// Config of the transcriber.
type Config struct {
	APIKey string
	Model  string // DefaultModel when empty
	// BaseURL defaults to https://api.openai.com (tests point it at a fake server).
	BaseURL string
	// HTTPClient defaults to a client with a 40-second timeout.
	HTTPClient *http.Client
}

// Transcriber implements application.Transcriber.
type Transcriber struct {
	key, model, base string
	http             *http.Client
}

// New builds the transcriber.
func New(cfg Config) *Transcriber {
	t := &Transcriber{key: cfg.APIKey, model: cfg.Model, base: strings.TrimRight(cfg.BaseURL, "/"), http: cfg.HTTPClient}
	if t.model == "" {
		t.model = DefaultModel
	}
	if t.base == "" {
		t.base = "https://api.openai.com"
	}
	if t.http == nil {
		t.http = &http.Client{Timeout: 40 * time.Second}
	}
	return t
}

// maxAnswer bounds OpenAI's answer (the text of 2 minutes and its log-probabilities).
const maxAnswer = 1 << 20

// Error is a failed transcription: the HTTP status and OpenAI's error type.
type Error struct {
	Status int
	Type   string
	Param  string // the request field OpenAI objected to
}

func (e *Error) Error() string {
	if e.Param != "" {
		return fmt.Sprintf("openai: transcription failed (%d %s, %s)", e.Status, e.Type, e.Param)
	}
	return fmt.Sprintf("openai: transcription failed (%d %s)", e.Status, e.Type)
}

// Transcribe implements application.Transcriber.
func (t *Transcriber) Transcribe(ctx context.Context, a application.Audio, hints application.TranscribeHints) (application.Transcript, error) {
	if len(a.Data) == 0 {
		return application.Transcript{}, errors.New("openai: empty audio")
	}
	body, contentType, err := t.form(a, hints)
	if err != nil {
		return application.Transcript{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.base+"/v1/audio/transcriptions", body)
	if err != nil {
		return application.Transcript{}, err
	}
	req.Header.Set("Authorization", "Bearer "+t.key)
	req.Header.Set("Content-Type", contentType)
	resp, err := t.http.Do(req) //nolint:gosec // the URL is the configured API origin
	if err != nil {
		var ue interface{ Unwrap() error }
		if errors.As(err, &ue) && ue.Unwrap() != nil {
			err = ue.Unwrap() // the URL error repeats the address
		}
		return application.Transcript{}, fmt.Errorf("openai: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return application.Transcript{}, fmt.Errorf("openai: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error struct {
				Type  string `json:"type"`
				Code  string `json:"code"`
				Param string `json:"param"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		typ := e.Error.Code
		if typ == "" {
			typ = e.Error.Type
		}
		param := ""
		if e.Error.Param != "" {
			param = short(e.Error.Param)
		}
		return application.Transcript{}, &Error{Status: resp.StatusCode, Type: short(typ), Param: param}
	}
	var out struct {
		Text     string `json:"text"`
		Logprobs []struct {
			Logprob float64 `json:"logprob"`
		} `json:"logprobs"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return application.Transcript{}, &Error{Status: resp.StatusCode, Type: "unreadable"}
	}
	return application.Transcript{Text: strings.TrimSpace(out.Text), Confidence: confidence(out.Logprobs)}, nil
}

// form builds the multipart request: the audio, the model, Spanish, JSON with log-probabilities
// and the hints (keywords on gpt-transcribe; a short prompt on the older models).
func (t *Transcriber) form(a application.Audio, hints application.TranscribeHints) (io.Reader, string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	mediaType, ext := fileType(a.MIME)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="voice.`+ext+`"`)
	h.Set("Content-Type", mediaType)
	fw, err := w.CreatePart(h)
	if err != nil {
		return nil, "", err
	}
	if _, err := fw.Write(a.Data); err != nil {
		return nil, "", err
	}
	fields := [][2]string{{"model", t.model}, {"response_format", "json"}, {"include[]", "logprobs"}}
	if strings.HasPrefix(t.model, "gpt-transcribe") {
		fields = append(fields, [2]string{"languages[]", "es"})
		for _, k := range hints.Keywords {
			fields = append(fields, [2]string{"keywords[]", k})
		}
		fields = append(fields, [2]string{"prompt", "Nota de voz de un cliente por WhatsApp a un negocio de belleza en Colombia: pide o cambia una cita."})
	} else {
		fields = append(fields, [2]string{"language", "es"})
		if len(hints.Keywords) > 0 {
			fields = append(fields, [2]string{"prompt", "Nota de voz de un cliente a un negocio de belleza en Colombia. Nombres: " +
				strings.Join(hints.Keywords, ", ") + "."})
		}
	}
	for _, f := range fields {
		if err := w.WriteField(f[0], f[1]); err != nil {
			return nil, "", err
		}
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return &buf, w.FormDataContentType(), nil
}

// fileType is the content type and extension OpenAI accepts for an audio type: WhatsApp's voice
// notes are ogg/opus; other audio files keep their type.
func fileType(mimeType string) (string, string) {
	mt, _, err := mime.ParseMediaType(mimeType)
	if err != nil {
		return "audio/ogg", "ogg"
	}
	switch mt {
	case "audio/ogg", "audio/opus", "application/ogg":
		return "audio/ogg", "ogg"
	case "audio/mpeg", "audio/mp3":
		return "audio/mpeg", "mp3"
	case "audio/mp4", "audio/m4a", "audio/x-m4a", "audio/aac":
		return "audio/mp4", "m4a"
	case "audio/wav", "audio/x-wav", "audio/wave":
		return "audio/wav", "wav"
	case "audio/webm":
		return "audio/webm", "webm"
	case "audio/flac", "audio/x-flac":
		return "audio/flac", "flac"
	}
	return "audio/ogg", "ogg"
}

// confidence is the geometric mean of the tokens' probabilities (0 without log-probabilities).
func confidence(lps []struct {
	Logprob float64 `json:"logprob"`
},
) float64 {
	if len(lps) == 0 {
		return 0
	}
	var sum float64
	for _, l := range lps {
		sum += l.Logprob
	}
	return math.Exp(sum / float64(len(lps)))
}

// short keeps an error type loggable: letters, digits and _ only, at most 40.
func short(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '_' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, s)
	if len(s) > 40 {
		s = s[:40]
	}
	if s == "" {
		return "error"
	}
	return s
}
