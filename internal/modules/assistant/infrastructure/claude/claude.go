// Package claude implements the assistant's Model with Claude through the Messages API
// (BOT2, ADR-0039): a manual tool loop that sends back each response unchanged within the turn
// and rebuilds earlier turns from their text only, so no thinking block is ever replayed out of
// the conversation that produced it.
package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
)

// Config configures the model.
type Config struct {
	APIKey string
	// Model is the model id (ASSISTANT_MODEL); the pilot chooses it by measuring (BOT5).
	Model string
	// Effort is low, medium or high: low keeps answers fast for a chat (plan §10: < 6 s p90).
	Effort    string
	MaxTokens int64
	// Timeout bounds each request; the job's lease is longer.
	Timeout time.Duration
	// BaseURL overrides the API origin (tests).
	BaseURL string
}

// Model implements application.Model.
type Model struct {
	client anthropic.Client
	cfg    Config
}

// New builds the model client.
func New(cfg Config) *Model {
	if cfg.MaxTokens == 0 {
		cfg.MaxTokens = 2048
	}
	if cfg.Effort == "" {
		cfg.Effort = "low"
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	opts := []option.RequestOption{option.WithAPIKey(cfg.APIKey), option.WithMaxRetries(1), option.WithRequestTimeout(cfg.Timeout)}
	if cfg.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(cfg.BaseURL))
	}
	return &Model{client: anthropic.NewClient(opts...), cfg: cfg}
}

// serverFallback lists the models that accept the server-side refusal fallback in its "default"
// form: a declined request is answered by another model inside the same call.
var serverFallback = map[string]bool{
	"claude-opus-5-5": true, "claude-sonnet-5-5": true, "claude-opus-5": true, "claude-fable-5-2": true, "claude-fable-5-1": true,
}

// Run implements application.Model.
func (m *Model) Run(ctx context.Context, t application.ModelTurn, exec application.ToolExecutor) (application.ModelAnswer, error) {
	params := anthropic.BetaMessageNewParams{
		Model:     m.cfg.Model,
		MaxTokens: m.cfg.MaxTokens,
		System: []anthropic.BetaTextBlockParam{
			{Text: t.Instructions},
			{Text: t.Context, CacheControl: anthropic.NewBetaCacheControlEphemeralParam()},
		},
		Tools:        tools(t.Tools),
		Messages:     history(t.History),
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffort(m.cfg.Effort)},
		// Also caches the history: each turn only appends to it.
		CacheControl: anthropic.NewBetaCacheControlEphemeralParam(),
	}
	if serverFallback[m.cfg.Model] {
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
	}
	var ans application.ModelAnswer
	for {
		resp, err := m.client.Beta.Messages.New(ctx, params)
		if err != nil {
			return ans, fmt.Errorf("%w: %s", application.ErrModelUnavailable, errorKind(err))
		}
		u := resp.Usage
		ans.Usage = ans.Usage.Add(application.ModelUsage{
			InputTokens: u.InputTokens, OutputTokens: u.OutputTokens, CacheReadTokens: u.CacheReadInputTokens, CacheWriteTokens: u.CacheCreationInputTokens,
		})
		switch resp.StopReason {
		case anthropic.BetaStopReasonRefusal:
			ans.Refused = true
			return ans, nil
		case anthropic.BetaStopReasonToolUse:
			if ans.ToolRounds >= t.MaxToolRounds {
				return ans, fmt.Errorf("%w: too many tool rounds", application.ErrModelUnavailable)
			}
			ans.ToolRounds++
			// The response goes back unchanged (thinking blocks included) before its results.
			params.Messages = append(params.Messages, resp.ToParam())
			var results []anthropic.BetaContentBlockParamUnion
			for _, b := range resp.Content {
				if use, ok := b.AsAny().(anthropic.BetaToolUseBlock); ok {
					out, isErr := exec(ctx, use.Name, json.RawMessage(use.JSON.Input.Raw()))
					results = append(results, anthropic.NewBetaToolResultBlock(use.ID, out, isErr))
				}
			}
			params.Messages = append(params.Messages, anthropic.NewBetaUserMessage(results...))
		default: // end_turn, max_tokens, stop_sequence
			var parts []string
			for _, b := range resp.Content {
				if text, ok := b.AsAny().(anthropic.BetaTextBlock); ok && strings.TrimSpace(text.Text) != "" {
					parts = append(parts, strings.TrimSpace(text.Text))
				}
			}
			ans.Text = strings.Join(parts, "\n\n")
			if ans.Text == "" {
				return ans, fmt.Errorf("%w: empty answer (%s)", application.ErrModelUnavailable, resp.StopReason)
			}
			return ans, nil
		}
	}
}

func tools(specs []application.ToolSpec) []anthropic.BetaToolUnionParam {
	out := make([]anthropic.BetaToolUnionParam, 0, len(specs))
	for _, s := range specs {
		props, _ := s.Schema["properties"].(map[string]any)
		required, _ := s.Schema["required"].([]string)
		tool := anthropic.BetaToolParam{
			Name: s.Name, Description: anthropic.String(s.Description),
			InputSchema: anthropic.BetaToolInputSchemaParam{Properties: props, Required: required},
		}
		out = append(out, anthropic.BetaToolUnionParam{OfTool: &tool})
	}
	return out
}

// history turns the stored conversation into alternating messages (text only).
func history(h []application.Exchange) []anthropic.BetaMessageParam {
	out := make([]anthropic.BetaMessageParam, 0, len(h))
	for _, e := range h {
		block := anthropic.NewBetaTextBlock(e.Text)
		if e.FromCustomer {
			out = append(out, anthropic.NewBetaUserMessage(block))
			continue
		}
		out = append(out, anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{Content: []anthropic.BetaContentBlockParamUnion{block}}})
	}
	return out
}

// errorKind names an API failure without its body (it could quote the conversation).
func errorKind(err error) string {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		return fmt.Sprintf("status %d", apiErr.StatusCode)
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "timeout"
	}
	return "request failed"
}
