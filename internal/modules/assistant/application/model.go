package application

import (
	"context"
	"encoding/json"
	"errors"
)

// Model is the language model behind the assistant (BOT2: Claude through the Messages API,
// ADR-0039). One Run is one turn: it may call tools several times before the final answer.
type Model interface {
	Run(ctx context.Context, t ModelTurn, exec ToolExecutor) (ModelAnswer, error)
}

// ModelTurn is what the model gets for a turn. Instructions and Context are stable between turns
// of a business (they are cached); History alternates customer and assistant, oldest first, and
// ends with the customer.
type ModelTurn struct {
	Instructions string
	Context      string
	History      []Exchange
	Tools        []ToolSpec
	// MaxToolRounds bounds the calls to tools in the turn (plan §9: 8).
	MaxToolRounds int
}

// Exchange is one message of the history.
type Exchange struct {
	FromCustomer bool
	Text         string
}

// ToolSpec describes a tool to the model; Schema is a JSON Schema object.
type ToolSpec struct {
	Name        string
	Description string
	Schema      map[string]any
}

// ToolExecutor runs a tool the model asked for. The result goes back to the model as text; a
// failed call returns isError so the model can explain it or try another way.
type ToolExecutor func(ctx context.Context, name string, input json.RawMessage) (result string, isError bool)

// ModelAnswer is the end of a turn.
type ModelAnswer struct {
	Text       string
	ToolRounds int
	Usage      ModelUsage
	// Refused is true when the provider declined the request (no Text to send).
	Refused bool
}

// ModelUsage is what a turn cost, in tokens.
type ModelUsage struct {
	InputTokens, OutputTokens, CacheReadTokens, CacheWriteTokens int64
}

// Add sums usages.
func (u ModelUsage) Add(o ModelUsage) ModelUsage {
	return ModelUsage{
		InputTokens: u.InputTokens + o.InputTokens, OutputTokens: u.OutputTokens + o.OutputTokens,
		CacheReadTokens: u.CacheReadTokens + o.CacheReadTokens, CacheWriteTokens: u.CacheWriteTokens + o.CacheWriteTokens,
	}
}

// ErrModelUnavailable means the model could not answer (network, limits, provider error); the
// customer gets the menu instead.
var ErrModelUnavailable = errors.New("assistant: model unavailable")

// ErrBusy means another turn of the conversation is running; the job is retried shortly.
var ErrBusy = errors.New("assistant: conversation busy")
