package claude_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/claude"
)

// fakeAPI answers /v1/messages with the scripted bodies, in order, and keeps the requests.
type fakeAPI struct {
	mu       sync.Mutex
	replies  []string
	status   int
	requests []map[string]any
	headers  []http.Header
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var req map[string]any
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests, f.headers = append(f.requests, req), append(f.headers, r.Header.Clone())
	w.Header().Set("Content-Type", "application/json")
	if f.status != 0 {
		w.WriteHeader(f.status)
		_, _ = io.WriteString(w, `{"type":"error","error":{"type":"invalid_request_error","message":"secret conversation text"}}`)
		return
	}
	reply := f.replies[0]
	f.replies = f.replies[1:]
	_, _ = io.WriteString(w, reply)
}

func message(stop, content string) string {
	return `{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","stop_reason":"` + stop +
		`","content":[` + content + `],"usage":{"input_tokens":100,"output_tokens":10,"cache_read_input_tokens":50,"cache_creation_input_tokens":5}}`
}

var turn = application.ModelTurn{
	Instructions: "instrucciones", Context: "## Negocio\nDon Pepe",
	History: []application.Exchange{{FromCustomer: true, Text: "hola"}, {Text: "¡Hola!"}, {FromCustomer: true, Text: "¿horarios mañana?"}},
	Tools: []application.ToolSpec{{Name: "buscar_horarios", Description: "busca", Schema: map[string]any{
		"type": "object", "properties": map[string]any{"servicio_id": map[string]any{"type": "string"}}, "required": []string{"servicio_id"},
	}}},
	MaxToolRounds: 2,
}

func TestRunWithTools(t *testing.T) {
	api := &fakeAPI{replies: []string{
		message("tool_use", `{"type":"thinking","thinking":"","signature":"sig"},{"type":"tool_use","id":"toolu_1","name":"buscar_horarios","input":{"servicio_id":"s1"}}`),
		message("end_turn", `{"type":"text","text":"Mañana a las 9:00."}`),
	}}
	srv := httptest.NewServer(api)
	defer srv.Close()
	m := claude.New(claude.Config{APIKey: "test-key", Model: "claude-opus-5-5", BaseURL: srv.URL})
	var gotInput string
	ans, err := m.Run(context.Background(), turn, func(_ context.Context, name string, in json.RawMessage) (string, bool) {
		gotInput = name + " " + string(in)
		return `{"horarios":["09:00"]}`, false
	})
	if err != nil {
		t.Fatal(err)
	}
	if ans.Text != "Mañana a las 9:00." || ans.ToolRounds != 1 || ans.Usage.InputTokens != 200 || ans.Usage.CacheReadTokens != 100 {
		t.Fatalf("answer: %+v", ans)
	}
	if gotInput != `buscar_horarios {"servicio_id":"s1"}` {
		t.Fatalf("tool input: %s", gotInput)
	}
	if len(api.requests) != 2 {
		t.Fatalf("requests: %d", len(api.requests))
	}
	first, second := api.requests[0], api.requests[1]
	if first["model"] != "claude-opus-5-5" || first["fallbacks"] != "default" || first["thinking"] != nil {
		t.Fatalf("request: model %v, fallbacks %v, thinking %v", first["model"], first["fallbacks"], first["thinking"])
	}
	if oc, _ := first["output_config"].(map[string]any); oc["effort"] != "low" {
		t.Fatalf("output_config: %v", first["output_config"])
	}
	if !strings.Contains(api.headers[0].Get("anthropic-beta"), "server-side-fallback-2026-07-01") || api.headers[0].Get("Authorization") != "Bearer test-key" {
		t.Fatalf("headers: %v", api.headers[0])
	}
	sys, _ := first["system"].([]any)
	if len(sys) != 2 || sys[1].(map[string]any)["cache_control"] == nil {
		t.Fatalf("system: %v", first["system"])
	}
	tools, _ := first["tools"].([]any)
	if schema := tools[0].(map[string]any)["input_schema"].(map[string]any); schema["required"] == nil || schema["properties"] == nil {
		t.Fatalf("tool schema: %v", schema)
	}
	msgs, _ := first["messages"].([]any)
	if len(msgs) != 3 || msgs[1].(map[string]any)["role"] != "assistant" {
		t.Fatalf("history: %v", msgs)
	}
	// The second request appends the response unchanged (thinking included) and the tool result.
	msgs2, _ := second["messages"].([]any)
	if len(msgs2) != 5 {
		t.Fatalf("second request messages: %d", len(msgs2))
	}
	echoed, _ := json.Marshal(msgs2[3])
	if !strings.Contains(string(echoed), `"signature":"sig"`) || !strings.Contains(string(echoed), "toolu_1") {
		t.Fatalf("response not echoed unchanged: %s", echoed)
	}
	result, _ := json.Marshal(msgs2[4])
	if !strings.Contains(string(result), `"tool_use_id":"toolu_1"`) || !strings.Contains(string(result), "09:00") {
		t.Fatalf("tool result: %s", result)
	}
}

func TestRunRefusalAndErrors(t *testing.T) {
	api := &fakeAPI{replies: []string{message("refusal", "")}}
	srv := httptest.NewServer(api)
	defer srv.Close()
	m := claude.New(claude.Config{APIKey: "test-key", Model: "claude-opus-5-5", BaseURL: srv.URL})
	noTools := func(context.Context, string, json.RawMessage) (string, bool) { return "", true }
	if ans, err := m.Run(context.Background(), turn, noTools); err != nil || !ans.Refused {
		t.Fatalf("refusal: %+v %v", ans, err)
	}
	api.status = http.StatusBadRequest
	_, err := m.Run(context.Background(), turn, noTools)
	if !errors.Is(err, application.ErrModelUnavailable) || strings.Contains(err.Error(), "secret") || !strings.Contains(err.Error(), "400") {
		t.Fatalf("error: %v", err)
	}
	// A model without the server-side fallback does not send it.
	api.status = 0
	api.replies = []string{message("end_turn", `{"type":"text","text":"ok"}`)}
	m = claude.New(claude.Config{APIKey: "test-key", Model: "claude-haiku-5-5", BaseURL: srv.URL})
	if _, err := m.Run(context.Background(), turn, noTools); err != nil {
		t.Fatal(err)
	}
	if last := api.requests[len(api.requests)-1]; last["fallbacks"] != nil {
		t.Fatalf("fallbacks sent to %v", last["model"])
	}
	// Too many tool rounds.
	use := message("tool_use", `{"type":"tool_use","id":"toolu_x","name":"buscar_horarios","input":{}}`)
	api.replies = []string{use, use, use}
	if _, err := m.Run(context.Background(), turn, noTools); !errors.Is(err, application.ErrModelUnavailable) {
		t.Fatalf("rounds: %v", err)
	}
}
