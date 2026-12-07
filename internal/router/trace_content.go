package router

import (
	"context"
	"encoding/json"
	"strings"

	"nabugate/internal/provider"
)

const traceTextLimit = 16 * 1024

type TraceText struct {
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

func (t *TraceText) Append(s string) {
	if s == "" {
		return
	}
	n := traceTextLimit - len(t.Text)
	if n <= 0 {
		t.Truncated = true
		return
	}
	if len(s) > n {
		s = s[:n]
		t.Truncated = true
	}
	t.Text += s
}

type traceContentKey struct{}

func WithTraceContent(ctx context.Context) context.Context {
	return context.WithValue(ctx, traceContentKey{}, true)
}
func traceContentEnabled(ctx context.Context) bool {
	on, _ := ctx.Value(traceContentKey{}).(bool)
	return on
}

func traceRole(role string) string {
	switch role {
	case "system", "developer", "user", "assistant", "tool":
		return role
	}
	return "message"
}

func traceMessages(req provider.ChatRequest) TraceText {
	var out TraceText
	var msgs []struct {
		Role      string          `json:"role"`
		Content   json.RawMessage `json:"content"`
		ToolCalls json.RawMessage `json:"tool_calls"`
	}
	if json.Unmarshal(req.Raw["messages"], &msgs) == nil && len(msgs) > 0 {
		for _, m := range msgs {
			out.Append("[" + traceRole(m.Role) + "]\n")
			var text string
			if json.Unmarshal(m.Content, &text) == nil {
				out.Append(text)
			} else {
				var parts []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				}
				if json.Unmarshal(m.Content, &parts) == nil {
					for _, p := range parts {
						switch p.Type {
						case "text", "input_text", "output_text":
							out.Append(p.Text + "\n")
						default:
							out.Append("[non-text attachment omitted]\n")
						}
					}
				} else {
					out.Append("[non-text content omitted]")
				}
			}
			if len(m.ToolCalls) > 0 && string(m.ToolCalls) != "null" {
				out.Append("\n[tool calls; arguments omitted]")
			}
			out.Append("\n\n")
			if out.Truncated {
				break
			}
		}
	} else {
		for _, m := range req.Messages {
			out.Append("[" + traceRole(m.Role) + "]\n")
			out.Append(m.Content)
			out.Append("\n\n")
			if out.Truncated {
				break
			}
		}
	}
	out.Text = strings.ToValidUTF8(out.Text, "")
	return out
}
