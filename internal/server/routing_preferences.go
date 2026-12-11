package server

import (
	"encoding/json"
	"fmt"
	"nabugate/internal/policy"
	"nabugate/internal/router"
	"net/http"
	"strings"
)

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
