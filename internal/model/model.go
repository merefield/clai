package model

import "encoding/json"

const (
	RiskNone       = "none"
	RiskReversible = "reversible change"
	RiskDanger     = "danger zone"
)

type Variable struct {
	Name   string `json:"name"`
	Prompt string `json:"prompt"`
}

type Reply struct {
	// NeedsAgent is only requested on the first round of an ordinary terminal
	// request. The routing reply itself is never executed.
	NeedsAgent bool       `json:"needs_agent,omitempty"`
	Command    string     `json:"cmd"`
	Info       string     `json:"info"`
	Risk       string     `json:"risk"`
	Variables  []Variable `json:"variables"`
}

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

type Message struct {
	Role       string          `json:"role"`
	Content    json.RawMessage `json:"content"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall      `json:"tool_calls,omitempty"`
	// CopyCommand is local history metadata, never part of a provider message.
	CopyCommand string `json:"-"`
}

func TextMessage(role, content string) Message {
	b, _ := json.Marshal(content)
	return Message{Role: role, Content: b}
}

func NullMessage(role string) Message {
	return Message{Role: role, Content: json.RawMessage("null")}
}

func (m Message) ContentText() string {
	if len(m.Content) == 0 || string(m.Content) == "null" {
		return ""
	}
	var value string
	if json.Unmarshal(m.Content, &value) == nil {
		return value
	}
	return string(m.Content)
}

type CommandResult struct {
	Command  string `json:"command"`
	ExitCode int    `json:"exit_code"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	Edited   bool   `json:"edited"`
	// Local only. Shell exits can have the same status as a launch failure,
	// a stream or terminal error, or an interrupt.
	StartError  error `json:"-"`
	RunError    error `json:"-"`
	Interrupted bool  `json:"-"`
}

type ToolDefinition map[string]any
