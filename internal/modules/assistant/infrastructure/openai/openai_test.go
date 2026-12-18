package openai_test

import (
	"context"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/openai"
)

const key = "sk-test-0123456789abcdefghij"

type seen struct {
	auth, file, fileType, fileName string
	fields                         map[string][]string
}

func server(t *testing.T, status int, answer string, got *seen) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" || r.Method != http.MethodPost {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		got.auth = r.Header.Get("Authorization")
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := r.ParseMultipartForm(1 << 20); err != nil { //nolint:gosec // test server; the body is capped above
			t.Fatal(err)
		}
		got.fields = r.MultipartForm.Value
		f, h, err := r.FormFile("file")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(f)
		got.file, got.fileType, got.fileName = string(b), h.Header.Get("Content-Type"), h.Filename
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestTranscribeSendsTheAudioAndReadsTheText(t *testing.T) {
	var got seen
	srv := server(t, http.StatusOK, `{"text":" Quiero un corte con Laura mañana a las 3 ","logprobs":[{"token":"Qu","logprob":-0.1,"bytes":[1]},{"token":"iero","logprob":-0.3,"bytes":[1]}],"usage":{"type":"tokens"}}`, &got)
	tr := openai.New(openai.Config{APIKey: key, BaseURL: srv.URL})
	out, err := tr.Transcribe(context.Background(), application.Audio{Data: []byte("OggS-audio"), MIME: "audio/ogg; codecs=opus"},
		application.TranscribeHints{Keywords: []string{"Barbería Demo", "Laura", "Corte clásico"}})
	if err != nil {
		t.Fatal(err)
	}
	if out.Text != "Quiero un corte con Laura mañana a las 3" {
		t.Errorf("text = %q", out.Text)
	}
	if want := math.Exp(-0.2); math.Abs(out.Confidence-want) > 1e-9 {
		t.Errorf("confidence = %v, want %v", out.Confidence, want)
	}
	if got.auth != "Bearer "+key || got.file != "OggS-audio" || got.fileType != "audio/ogg" || got.fileName != "voice.ogg" {
		t.Errorf("request = %+v", got)
	}
	f := got.fields
	if f["model"][0] != openai.DefaultModel || f["response_format"][0] != "json" || f["include[]"][0] != "logprobs" ||
		f["languages[]"][0] != "es" || f["language"] != nil || strings.Join(f["keywords[]"], "|") != "Barbería Demo|Laura|Corte clásico" ||
		f["prompt"] == nil {
		t.Errorf("fields = %v", f)
	}
}

// The older models take one language and the names in the prompt.
func TestTranscribeOlderModel(t *testing.T) {
	var got seen
	srv := server(t, http.StatusOK, `{"text":"hola"}`, &got)
	tr := openai.New(openai.Config{APIKey: key, BaseURL: srv.URL, Model: "gpt-4o-mini-transcribe"})
	out, err := tr.Transcribe(context.Background(), application.Audio{Data: []byte("x"), MIME: "audio/mpeg"},
		application.TranscribeHints{Keywords: []string{"Laura"}})
	if err != nil || out.Text != "hola" || out.Confidence != 0 {
		t.Fatalf("%+v %v", out, err)
	}
	f := got.fields
	if f["language"][0] != "es" || f["languages[]"] != nil || f["keywords[]"] != nil || !strings.Contains(f["prompt"][0], "Laura") ||
		got.fileName != "voice.mp3" {
		t.Errorf("fields = %v, file %s", f, got.fileName)
	}
}

// Errors name the status and OpenAI's code, never its message nor the key.
func TestTranscribeErrors(t *testing.T) {
	var got seen
	srv := server(t, http.StatusUnauthorized, `{"error":{"message":"Incorrect API key provided: sk-test-0123…","type":"invalid_request_error","code":"invalid_api_key"}}`, &got)
	tr := openai.New(openai.Config{APIKey: key, BaseURL: srv.URL})
	_, err := tr.Transcribe(context.Background(), application.Audio{Data: []byte("x")}, application.TranscribeHints{})
	if err == nil || !strings.Contains(err.Error(), "401 invalid_api_key") || strings.Contains(err.Error(), "sk-") {
		t.Fatalf("err = %v", err)
	}
	var got2 seen
	bad := server(t, http.StatusBadRequest, `{"error":{"message":"Invalid file format.","type":"invalid_request_error","param":"file","code":"invalid_value"}}`, &got2)
	_, err = openai.New(openai.Config{APIKey: key, BaseURL: bad.URL}).Transcribe(context.Background(), application.Audio{Data: []byte("x")}, application.TranscribeHints{})
	if err == nil || !strings.Contains(err.Error(), "400 invalid_value, file") || strings.Contains(err.Error(), "Invalid file") {
		t.Fatalf("err = %v", err)
	}
	if _, err := tr.Transcribe(context.Background(), application.Audio{}, application.TranscribeHints{}); err == nil {
		t.Fatal("empty audio")
	}
	down := openai.New(openai.Config{APIKey: key, BaseURL: "http://127.0.0.1:1"})
	_, err = down.Transcribe(context.Background(), application.Audio{Data: []byte("x")}, application.TranscribeHints{})
	if err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("err = %v", err)
	}
}
