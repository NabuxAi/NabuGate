package router

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"nabugate/internal/provider"
)

// --- Attempt timeout ---
//
// Fallback only helps a caller who is still waiting. On 2027-01-01 Parspack
// stopped answering for an hour and a half without refusing anything: callers
// hung up after 25 seconds, the gateway was prepared to wait 120, and so the
// next rung was never reached.
//
// Only the caller knows how long it will wait, and a long generation is not a
// hung one, so the gateway does not guess: a request names its limit
// (nabu_attempt_timeout_ms) and without one nothing changes. The last rung that
// can serve is never cut short. There is nothing to hand over to, and a slow
// answer beats none.

// attemptLimit bounds one rung until it answers. A nil *attemptLimit is no
// limit, so callers need not ask whether there is one.
type attemptLimit struct {
	after  time.Duration
	timer  *time.Timer
	cancel context.CancelCauseFunc
	cause  error
	ctx    context.Context
}

// limitAttempt returns the context to call this rung with. later are the rungs
// still to come and usable says which of them could serve this call.
func limitAttempt(ctx context.Context, later []attempt, usable func(attempt) bool) (context.Context, *attemptLimit) {
	prefs, _ := ctx.Value(routingPreferencesKey{}).(RoutingPreferences)
	if prefs.AttemptTimeout <= 0 {
		return ctx, nil
	}
	for _, next := range later {
		if !usable(next) {
			continue
		}
		limited, cancel := context.WithCancelCause(ctx)
		l := &attemptLimit{
			after:  prefs.AttemptTimeout,
			cancel: cancel,
			cause:  fmt.Errorf("no answer within %s, moving to the next target", prefs.AttemptTimeout),
			ctx:    limited,
		}
		l.timer = time.AfterFunc(l.after, func() { cancel(l.cause) })
		return limited, l
	}
	return ctx, nil
}

// answered ends the limit at a stream's first delta: from there on the rung is
// committed to and may take as long as it needs. It fails when the limit ran out
// first, so the caller drops that delta and the next rung starts clean.
func (l *attemptLimit) answered() error {
	if l == nil || l.timer.Stop() {
		return nil
	}
	return l.cause
}

// done releases the limit, and names it as the reason when it is what ended the
// call. "context canceled" alone reads as the caller having hung up.
func (l *attemptLimit) done(err error) error {
	if l == nil {
		return err
	}
	l.timer.Stop()
	if err != nil && context.Cause(l.ctx) == l.cause {
		err = l.cause
	}
	l.cancel(nil)
	return err
}

func canChat(a attempt) bool { return a.adapter != nil }

func canStream(a attempt) bool {
	_, ok := a.adapter.(provider.StreamAdapter)
	return ok
}

// limitToolDeltas makes a tool-call delta end the limit exactly as text does.
func limitToolDeltas(ctx context.Context, l *attemptLimit, started *bool) context.Context {
	onTools := provider.ToolDeltas(ctx)
	if onTools == nil {
		return ctx
	}
	return provider.WithToolDeltas(ctx, func(raw json.RawMessage) error {
		if !*started {
			if err := l.answered(); err != nil {
				return err
			}
		}
		*started = true
		return onTools(raw)
	})
}
