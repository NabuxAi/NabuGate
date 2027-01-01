package server

import (
	"encoding/json"
	"fmt"
	"nabugate/internal/policy"
	"nabugate/internal/router"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// An attempt timeout below a second would skip healthy targets; above two
// minutes the adapters' own limit ends the call first.
const (
	minAttemptTimeoutMS = 1000
	maxAttemptTimeoutMS = 120000
)

// attemptTimeoutMS reads how long one target may take before the next is tried.
// Zero means the caller set no limit.
func attemptTimeoutMS(r *http.Request, raw map[string]json.RawMessage) (int, error) {
	var ms int
	b, set := raw["nabu_attempt_timeout_ms"]
	if set && json.Unmarshal(b, &ms) != nil {
		return 0, fmt.Errorf("nabu_attempt_timeout_ms must be a whole number of milliseconds")
	}
	if v := strings.TrimSpace(r.Header.Get("X-Nabu-Attempt-Timeout-Ms")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0, fmt.Errorf("X-Nabu-Attempt-Timeout-Ms must be a whole number of milliseconds")
		}
		ms, set = n, true
	}
	if set && (ms < minAttemptTimeoutMS || ms > maxAttemptTimeoutMS) {
		return 0, fmt.Errorf("attempt timeout must be between %d and %d milliseconds", minAttemptTimeoutMS, maxAttemptTimeoutMS)
	}
	return ms, nil
}

func routingPreferences(r *http.Request, raw map[string]json.RawMessage) (router.RoutingPreferences, error) {
	var p router.RoutingPreferences
	if pol, ok := r.Context().Value(policyCtxKey{}).(policy.Policy); ok {
		p.Profile = pol.RoutingProfile
	}
	for _, f := range []struct {
		key, header string
		dest        *string
	}{
		{"nabu_routing", "X-Nabu-Routing", &p.Profile},
		{"nabu_importance", "X-Nabu-Importance", &p.Importance},
	} {
		if b, ok := raw[f.key]; ok {
			if err := json.Unmarshal(b, f.dest); err != nil {
				return p, fmt.Errorf("%s must be a string", f.key)
			}
		}
		if v := strings.TrimSpace(r.Header.Get(f.header)); v != "" {
			*f.dest = v
		}
	}
	if b, ok := raw["nabu_allow_paid_fallback"]; ok {
		if err := json.Unmarshal(b, &p.AllowPaidFallback); err != nil {
			return p, fmt.Errorf("nabu_allow_paid_fallback must be a boolean")
		}
	}
	ms, err := attemptTimeoutMS(r, raw)
	if err != nil {
		return p, err
	}
	p.AttemptTimeout = time.Duration(ms) * time.Millisecond
	v, err := policy.RoutingProfile(p.Profile)
	if err != nil {
		return p, err
	}
	p.Profile = v
	p.Importance = strings.ToLower(strings.TrimSpace(p.Importance))
	switch p.Importance {
	case "", "low", "normal", "high":
	default:
		return p, fmt.Errorf("importance must be low, normal or high")
	}
	return p, nil
}
