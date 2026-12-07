package router

import (
	"bytes"
	"context"
	"encoding/json"

	"nabugate/internal/provider"
)

// AttemptInfo describes only the shape and routing of a provider call.
// Text is collected only for explicitly enabled projects; media and tool arguments are omitted.
type AttemptInfo struct {
	Alias, Provider, Model, Kind string
	Stream                       bool
	CaptureContent               bool
	Input                        TraceText
}

type AttemptObserver func(AttemptInfo) func(provider.Usage, bool, TraceText)
type attemptObserverKey struct{}

func WithAttemptObserver(ctx context.Context, observer AttemptObserver) context.Context {
	return context.WithValue(ctx, attemptObserverKey{}, observer)
}

func observeAttempt(ctx context.Context, info AttemptInfo) func(provider.Usage, bool, TraceText) {
	if observer, ok := ctx.Value(attemptObserverKey{}).(AttemptObserver); ok {
		if finish := observer(info); finish != nil {
			return finish
		}
	}
	return func(provider.Usage, bool, TraceText) {}
}

// ChatKind inspects only structural metadata, not the user's text.
func ChatKind(req provider.ChatRequest) string {
	var messages []struct {
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(req.Raw["messages"], &messages) == nil {
		for _, msg := range messages {
			var parts []struct {
				Type string `json:"type"`
			}
			if len(msg.Content) > 0 && msg.Content[0] == '[' && json.Unmarshal(msg.Content, &parts) == nil {
				for _, part := range parts {
					if part.Type == "image_url" || part.Type == "input_image" {
						return "vision"
					}
				}
			}
		}
	}
	var tools []json.RawMessage
	if json.Unmarshal(req.Raw["tools"], &tools) == nil && len(tools) > 0 {
		return "tools"
	}
	if v := bytes.TrimSpace(req.Raw["response_format"]); len(v) > 0 && !bytes.Equal(v, []byte("null")) {
		return "structured"
	}
	return "chat"
}

// Avoid parsing chat shapes on unrelated providers or without an observer.
func observeChatAttempt(ctx context.Context, info AttemptInfo, req provider.ChatRequest) func(provider.Usage, bool, TraceText) {
	if _, ok := ctx.Value(attemptObserverKey{}).(AttemptObserver); !ok || (info.Provider != "ollama" && info.Provider != "zooey_ollama") {
		return func(provider.Usage, bool, TraceText) {}
	}
	info.Kind = ChatKind(req)
	if traceContentEnabled(ctx) {
		info.CaptureContent = true
		info.Input = traceMessages(req)
	}
	return observeAttempt(ctx, info)
}
