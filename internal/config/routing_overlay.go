package config

import (
	"bytes"
	"fmt"
	"gopkg.in/yaml.v3"
	"os"
	"strings"
)

// A persisted routing overlay is deliberately not a full Config. An old file
// cannot remove project keys, provider definitions or newly shipped defaults.
type RoutingOverlay struct {
	Models map[string]ModelRoute `yaml:"models"`
}

func applyRoutingOverlay(cfg *Config, path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	var overlay RoutingOverlay
	if err := dec.Decode(&overlay); err != nil {
		return fmt.Errorf("routing overlay: %w", err)
	}
	if cfg.Models == nil {
		cfg.Models = map[string]ModelRoute{}
	}
	for alias, route := range overlay.Models {
		if !strings.HasPrefix(alias, "nabu-") {
			return fmt.Errorf("routing overlay: invalid alias %q", alias)
		}
		for _, t := range append([]Target{route.Primary}, route.Fallback...) {
			if t.Model == "" {
				return fmt.Errorf("routing overlay: missing model for %s", alias)
			}
			if t.Provider != "" {
				if _, ok := cfg.Providers[t.Provider]; !ok {
					return fmt.Errorf("routing overlay: unknown provider %q", t.Provider)
				}
			} else {
				if _, ok := cfg.Registry[t.Model]; !ok {
					return fmt.Errorf("routing overlay: unknown registry model %q", t.Model)
				}
			}
		}
	}
	for alias, route := range overlay.Models {
		cfg.Models[alias] = route
	}
	return nil
}
