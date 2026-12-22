package policy

import (
	"fmt"
	"strings"
)

// RoutingProfile is a preference, never an authorization grant.
func RoutingProfile(raw string) (string, error) {
	switch v := strings.ToLower(strings.TrimSpace(raw)); v {
	case "", "balanced":
		return "balanced", nil
	case "speed", "quality":
		return v, nil
	default:
		return "", fmt.Errorf("routing profile must be speed, balanced or quality")
	}
}
