package server

import (
	"context"
	"encoding/json"
	"nabugate/internal/policy"
	"net/http/httptest"
	"testing"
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
