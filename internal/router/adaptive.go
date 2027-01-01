package router

import (
	"context"
	"encoding/json"
	"nabugate/internal/config"
	"nabugate/internal/provider"
	"strings"
	"time"
	"unicode/utf8"
)

type RoutingPreferences struct {
	Profile, Importance string
	AllowPaidFallback   bool
	// AttemptTimeout is how long one target may take to answer before the next
	// is tried. Zero leaves every target as long as it needs.
	AttemptTimeout time.Duration
}
type routingPreferencesKey struct{}

func WithRoutingPreferences(ctx context.Context, p RoutingPreferences) context.Context {
	return context.WithValue(ctx, routingPreferencesKey{}, p)
}

func adaptiveAlias(alias string, req provider.ChatRequest, p RoutingPreferences) string {
	switch alias {
	case "nabu-auto", "nabu-fast", "nabu-smart", "nabu-cheap":
	default:
		return alias
	}
	// A multimodal or tool call must never be downgraded to text-only.
	var rawMessages []struct {
		Content json.RawMessage `json:"content"`
	}
	_ = json.Unmarshal(req.Raw["messages"], &rawMessages)
	for _, m := range rawMessages {
		var parts []struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(m.Content, &parts) == nil {
			for _, part := range parts {
				if part.Type == "image_url" || part.Type == "image" || part.Type == "input_image" {
					return "nabu-vision-free"
				}
				if part.Type != "text" && part.Type != "input_text" {
					return alias
				}
			}
		}
	}
	if len(req.Raw["tools"]) > 2 && string(req.Raw["tools"]) != "null" {
		return alias
	}
	if len(req.Raw["functions"]) > 2 && string(req.Raw["functions"]) != "null" {
		return alias
	}

	// Cheap deterministic classifier: no extra model call, no user data logging.
	n := 0
	var b strings.Builder
	for _, m := range req.Messages {
		n += utf8.RuneCountInString(m.Content)
		if b.Len() < 12000 {
			b.WriteString(m.Content)
			b.WriteByte(' ')
		}
	}
	text := strings.ToLower(b.String())
	complex := n > 2000 || len(req.Raw["response_format"]) > 2 || p.Importance == "high" || alias == "nabu-smart"
	for _, word := range []string{"analy", "reasoning", "decision", "json", "calculate", "translate", "translation", "تحلیل", "ترجمه", "تصمیم", "محاسبه", "تحليل", "ترجمة"} {
		if strings.Contains(text, word) {
			complex = true
			break
		}
	}
	switch p.Profile {
	case "quality":
		return "nabu-quality"
	case "speed":
		if p.Importance == "high" {
			return "nabu-quality"
		}
		if complex {
			return "nabu-balanced"
		}
		return "nabu-speed"
	default:
		if complex {
			return "nabu-quality"
		}
		if n > 500 {
			return "nabu-balanced"
		}
		return "nabu-speed"
	}
}

func (r *Router) adaptiveTargets(ctx context.Context, alias string, req provider.ChatRequest) ([]config.Target, bool) {
	p, _ := ctx.Value(routingPreferencesKey{}).(RoutingPreferences)
	next := adaptiveAlias(alias, req, p)
	if next != alias {
		if ts, ok := r.resolveChatTargets(next); ok {
			for _, t := range ts {
				if providerAllowed(ctx, t.Provider) {
					if p.AllowPaidFallback {
						backupAlias := "nabu-smart"
						if next == "nabu-vision-free" {
							backupAlias = "nabu-vision"
						}
						// Explicit consent permits the existing, configured
						// cross-provider ladder, still subject to token policy.
						if backup, ok := r.resolveChatTargets(backupAlias); ok {
							seen := map[string]bool{}
							for _, v := range ts {
								seen[RungKey(v)] = true
							}
							for _, v := range backup {
								if !seen[RungKey(v)] && v.Provider != "llamacpp" && providerAllowed(ctx, v.Provider) {
									ts = append(ts, v)
									seen[RungKey(v)] = true
								}
							}
						}
					}
					return ts, true
				}
			}
		}
	}
	return r.resolveChatTargets(alias)
}
