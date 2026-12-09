package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// ManagedRealtimeConnection describes a server-side WebSocket connection.
// Headers contain credentials and must never be returned to a client.
type ManagedRealtimeConnection struct {
	URL string
	Protocol string
	Model string
	Headers http.Header
}

// ManagedRealtime resolves an allowlisted hosted realtime model to its
// documented wire protocol. It deliberately does not open a connection or
// authorize billing; the server's live relay is responsible for both.
func ManagedRealtime(provider, model, key, sessionID string) (ManagedRealtimeConnection, error) {
	var c ManagedRealtimeConnection
	model = strings.TrimPrefix(strings.TrimSpace(model), "models/")
	key = strings.TrimSpace(key)
	if key == "" || strings.ContainsAny(key, "\r\n") {
		return c, fmt.Errorf("managed realtime: missing or invalid provider key")
	}
	c.Model = model
	c.Headers = make(http.Header)
	bearer := func() { c.Headers.Set("Authorization", "Bearer "+key) }
	oneOf := func(models ...string) bool {
		for _, m := range models { if model == m { return true } }
		return false
	}
	gemini := oneOf("gemini-3.8-live", "gemini-3.8-live-extended-thinking")
	switch provider {
	case "llmapi":
		if !gemini { return ManagedRealtimeConnection{}, fmt.Errorf("llmapi: unsupported live model") }
		c.URL = "wss://api.llmapi.ai/ws/google.ai.generativelanguage.v1beta.GenerativeService.BidiGenerateContent"
		c.Protocol = "gemini"
		c.Headers.Set("x-goog-api-key", key)
	case "speko":
		if strings.TrimSpace(sessionID) == "" || len(sessionID) > 256 || strings.ContainsAny(sessionID, "\r\n") {
			return ManagedRealtimeConnection{}, fmt.Errorf("speko: unique session id required")
		}
		bearer()
		c.Headers.Set("Idempotency-Key", sessionID)
		switch {
		case gemini:
			c.URL, c.Protocol = "wss://router.speko.dev/v1/bidi", "gemini"
		case model == "gpt-live-1":
			c.URL, c.Protocol = "wss://router.speko.dev/v1/live", "gpt-live"
		case oneOf("gpt-realtime-2", "gpt-realtime-2.1", "gpt-realtime-2.1-mini", "grok-voice-3.0", "grok-voice-think-fast-2.0"):
			c.URL, c.Protocol = "wss://router.speko.dev/v1/realtime?model="+url.QueryEscape(model), "openai-realtime"
		default:
			return ManagedRealtimeConnection{}, fmt.Errorf("speko: unsupported live model")
		}
	case "zabio":
		if !gemini && !oneOf("gemini-3.1-flash-live-preview", "gemini-2.5-flash-native-audio-preview-12-2025", "gpt-realtime-2.1", "gpt-realtime-2.1-mini", "gpt-realtime-2", "gpt-realtime-1.5", "grok-voice-3.0", "grok-voice-latest", "grok-voice-2.0") {
			return ManagedRealtimeConnection{}, fmt.Errorf("zabio: unsupported live model")
		}
		bearer()
		c.URL, c.Protocol = "wss://api.zabio.ai/v1/realtime?model="+url.QueryEscape(model), "openai-realtime"
	default:
		return ManagedRealtimeConnection{}, fmt.Errorf("unknown managed realtime provider")
	}
	return c,nil
}

// GeminiSetupFrame builds the first native Gemini message with the approved
// model pinned by the gateway, preserving all other setup fields. The relay
// must send this frame itself and reject any later client setup frame.
func (c ManagedRealtimeConnection) GeminiSetupFrame(setup json.RawMessage) ([]byte,error) {
	if c.Protocol != "gemini" || c.Model == "" {
		return nil, fmt.Errorf("native Gemini protocol required")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(setup,&fields); err != nil || fields == nil {
		return nil, fmt.Errorf("invalid Gemini setup")
	}
	fields["model"], _ = json.Marshal("models/"+c.Model)
	return json.Marshal(map[string]any{"setup":fields})
}
