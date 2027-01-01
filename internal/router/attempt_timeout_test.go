package router

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"nabugate/internal/config"
	"nabugate/internal/provider"
)

// slowAdapter answers after delay, or fails when its context ends first. With
// deltas it streams them, each after gap.
type slowAdapter struct {
	name       string
	delay, gap time.Duration
	deltas     []string
	tools      bool
}

func (s slowAdapter) Name() string { return s.name }

func (s slowAdapter) wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

func (s slowAdapter) Chat(ctx context.Context, _ provider.ChatRequest) (provider.ChatResponse, error) {
	if err := s.wait(ctx, s.delay); err != nil {
		return provider.ChatResponse{}, err
	}
	return provider.ChatResponse{Content: s.name}, nil
}

func (s slowAdapter) ChatStream(ctx context.Context, _ provider.ChatRequest, onDelta provider.DeltaFunc) (provider.Usage, error) {
	if err := s.wait(ctx, s.delay); err != nil {
		return provider.Usage{}, err
	}
	for _, d := range s.deltas {
		emit := func() error { return onDelta(d) }
		if s.tools {
			emit = func() error { return provider.ToolDeltas(ctx)(json.RawMessage(`[]`)) }
		}
		if err := emit(); err != nil {
			return provider.Usage{}, err
		}
		if err := s.wait(ctx, s.gap); err != nil {
			return provider.Usage{}, err
		}
	}
	return provider.Usage{}, nil
}

const testLimit = 40 * time.Millisecond

func limitRouter(adapters ...provider.Adapter) *Router {
	live := map[string]provider.Adapter{}
	route := config.ModelRoute{}
	for i, a := range adapters {
		t := config.Target{Provider: a.Name(), Model: "m"}
		if i == 0 {
			route.Primary = t
		} else {
			route.Fallback = append(route.Fallback, t)
		}
		live[a.Name()] = a
	}
	return New(live, map[string]config.ModelRoute{"pinned": route}, nil, nil, nil, nil, nil, discardLogger())
}

func withLimit(d time.Duration) context.Context {
	return WithRoutingPreferences(context.Background(), RoutingPreferences{AttemptTimeout: d})
}

func TestHungTargetGivesWayToTheNext(t *testing.T) {
	r := limitRouter(slowAdapter{name: "hung", delay: time.Minute}, slowAdapter{name: "next"})
	res, err := r.Chat(withLimit(testLimit), "pinned", provider.ChatRequest{})
	if err != nil || res.Provider != "next" {
		t.Fatalf("got %q, %v; want next", res.Provider, err)
	}
}

func TestNoLimitWithoutThePreference(t *testing.T) {
	r := limitRouter(slowAdapter{name: "slow", delay: 3 * testLimit}, slowAdapter{name: "next"})
	res, err := r.Chat(context.Background(), "pinned", provider.ChatRequest{})
	if err != nil || res.Provider != "slow" {
		t.Fatalf("got %q, %v; want slow", res.Provider, err)
	}
}

// Cutting the last target short would turn a slow answer into no answer. A
// target with no adapter behind it is not somewhere to go.
func TestLastUsableTargetIsNotCutShort(t *testing.T) {
	r := limitRouter(slowAdapter{name: "slow", delay: 3 * testLimit}, slowAdapter{name: "keyless"})
	delete(r.adapters, "keyless")
	res, err := r.Chat(withLimit(testLimit), "pinned", provider.ChatRequest{})
	if err != nil || res.Provider != "slow" {
		t.Fatalf("got %q, %v; want slow", res.Provider, err)
	}
}

func TestTheLimitIsNamedAsTheReason(t *testing.T) {
	r := limitRouter(slowAdapter{name: "hung", delay: time.Minute}, fakeAdapter{name: "down", err: errors.New("refused")})
	_, err := r.Chat(withLimit(testLimit), "pinned", provider.ChatRequest{})
	if err == nil || !strings.Contains(err.Error(), "no answer within") || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("error does not say what happened: %v", err)
	}
}

// A caller who hangs up is not a target that timed out.
func TestCallerCancelIsNotReportedAsTheLimit(t *testing.T) {
	r := limitRouter(slowAdapter{name: "hung", delay: time.Minute}, slowAdapter{name: "next", delay: time.Minute})
	ctx, cancel := context.WithTimeout(withLimit(time.Minute), testLimit)
	defer cancel()
	_, err := r.Chat(ctx, "pinned", provider.ChatRequest{})
	if err == nil || strings.Contains(err.Error(), "no answer within") {
		t.Fatalf("caller's own deadline reported as the limit: %v", err)
	}
}

func TestStreamFallsBackOnlyBeforeTheFirstDelta(t *testing.T) {
	next := slowAdapter{name: "next", deltas: []string{"n"}}
	for _, v := range []struct {
		name, provider, text string
		first                slowAdapter
	}{
		{"hung", "next", "n", slowAdapter{name: "first", delay: time.Minute, deltas: []string{"x"}}},
		{"long but started", "first", "abc", slowAdapter{name: "first", gap: testLimit, deltas: []string{"a", "b", "c"}}},
	} {
		t.Run(v.name, func(t *testing.T) {
			var got strings.Builder
			res, err := limitRouter(v.first, next).ChatStream(withLimit(testLimit), "pinned", provider.ChatRequest{},
				func(string, string) {}, func(d string) error { got.WriteString(d); return nil })
			if err != nil || res.Provider != v.provider || got.String() != v.text {
				t.Fatalf("got %q from %q, %v; want %q from %q", got.String(), res.Provider, err, v.text, v.provider)
			}
		})
	}
}

func TestToolDeltaEndsTheLimit(t *testing.T) {
	first := slowAdapter{name: "first", gap: testLimit, deltas: []string{"1", "2", "3"}, tools: true}
	calls := 0
	ctx := provider.WithToolDeltas(withLimit(testLimit), func(json.RawMessage) error { calls++; return nil })
	res, err := limitRouter(first, slowAdapter{name: "next", deltas: []string{"n"}}).ChatStream(ctx, "pinned",
		provider.ChatRequest{}, func(string, string) {}, func(string) error { return nil })
	if err != nil || res.Provider != "first" || calls != 3 {
		t.Fatalf("got %q after %d tool deltas, %v", res.Provider, calls, err)
	}
}

// The incident this exists for: nabu-smart resolves to a one-target chain that
// hangs, and the caller has agreed to a paid backup.
func TestSmartReachesThePaidBackup(t *testing.T) {
	r := New(map[string]provider.Adapter{
		"free": slowAdapter{name: "free", delay: time.Minute},
		"paid": slowAdapter{name: "paid"},
	}, map[string]config.ModelRoute{
		"nabu-quality": {Primary: config.Target{Provider: "free", Model: "f"}},
		"nabu-smart":   {Primary: config.Target{Provider: "paid", Model: "p"}},
	}, nil, nil, nil, nil, nil, discardLogger())
	ctx := WithRoutingPreferences(context.Background(), RoutingPreferences{AllowPaidFallback: true, AttemptTimeout: testLimit})
	res, err := r.Chat(ctx, "nabu-smart", provider.ChatRequest{})
	if err != nil || res.Provider != "paid" {
		t.Fatalf("got %q, %v; want paid", res.Provider, err)
	}
}
