package server

import (
	"context"
	"encoding/json"
	"nabugate/internal/policy"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRoutingPreferencesPrecedence(t *testing.T) {
	r := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	r = r.WithContext(context.WithValue(r.Context(), policyCtxKey{}, policy.Policy{RoutingProfile: "quality"}))
	p, err := routingPreferences(r, nil)
	if err != nil || p.Profile != "quality" {
		t.Fatalf("key default: %+v %v", p, err)
	}
	raw := map[string]json.RawMessage{"nabu_routing": json.RawMessage(`"speed"`)}
	p, err = routingPreferences(r, raw)
	if err != nil || p.Profile != "speed" {
		t.Fatalf("request: %+v %v", p, err)
	}
	r.Header.Set("X-Nabu-Routing", "balanced")
	r.Header.Set("X-Nabu-Importance", "high")
	p, err = routingPreferences(r, raw)
	if err != nil || p.Profile != "balanced" || p.Importance != "high" {
		t.Fatalf("headers: %+v %v", p, err)
	}
	r.Header.Set("X-Nabu-Routing", "bad")
	if _, err = routingPreferences(r, raw); err == nil {
		t.Fatal("invalid profile accepted")
	}
}

func TestAttemptTimeoutPreference(t *testing.T) {
	for _, v := range []struct {
		name, body, header string
		want               time.Duration
		bad                bool
	}{
		{name: "unset"},
		{name: "body", body: "15000", want: 15 * time.Second},
		{name: "header wins", body: "15000", header: "9000", want: 9 * time.Second},
		{name: "zero", body: "0", bad: true},
		{name: "too short", header: "999", bad: true},
		{name: "too long", body: "120001", bad: true},
		{name: "not a number", body: `"soon"`, bad: true},
		{name: "header not a number", header: "15s", bad: true},
	} {
		t.Run(v.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/v1/chat/completions", nil)
			raw := map[string]json.RawMessage{}
			if v.body != "" {
				raw["nabu_attempt_timeout_ms"] = json.RawMessage(v.body)
			}
			if v.header != "" {
				r.Header.Set("X-Nabu-Attempt-Timeout-Ms", v.header)
			}
			p, err := routingPreferences(r, raw)
			if (err != nil) != v.bad || (!v.bad && p.AttemptTimeout != v.want) {
				t.Fatalf("got %s, %v", p.AttemptTimeout, err)
			}
		})
	}
}
