package config

import (
	"net/url"
	"strings"
)

// withholdHostedCilla prevents a stale mounted or inline deployment config
// from restoring the hosted Cilla API while reseller permission is unresolved.
// Do not silently substitute a different voice for one of its explicit aliases.
func (c *Config) withholdHostedCilla() {
	blocked := map[string]bool{"oncilla": true}
	for name, p := range c.Providers {
		u, err := url.Parse(p.BaseURL)
		if strings.EqualFold(name, "oncilla") || (err == nil && strings.EqualFold(u.Hostname(), "api.oncillaai.com")) {
			blocked[name] = true
		}
	}
	for name := range blocked {
		delete(c.Providers, name)
	}
	removedRegistry := map[string]bool{}
	for name, entry := range c.Registry {
		kept := make([]Serving, 0, len(entry.Serves))
		for _, s := range entry.Serves {
			if !blocked[s.Provider] {
				kept = append(kept, s)
			}
		}
		if len(kept) == 0 && len(entry.Serves) > 0 {
			removedRegistry[name] = true
			delete(c.Registry, name)
		} else if len(kept) != len(entry.Serves) {
			entry.Serves = kept
			c.Registry[name] = entry
		}
	}
	blockedTarget := func(t Target) bool {
		return blocked[t.Provider] || (t.Provider == "" && removedRegistry[t.Model])
	}
	for _, routes := range []map[string]ModelRoute{c.Models, c.Images, c.Videos, c.Audio, c.Transcription, c.Embeddings, c.Decisions, c.Live} {
		for alias, route := range routes {
			switch alias {
			case "cilla-lite", "cilla-mini", "nabu-voice-fa-fast":
				delete(routes, alias)
				continue
			}
			if blockedTarget(route.Primary) {
				delete(routes, alias)
				continue
			}
			kept := make([]Target, 0, len(route.Fallback))
			for _, t := range route.Fallback {
				if !blockedTarget(t) {
					kept = append(kept, t)
				}
			}
			if len(kept) != len(route.Fallback) {
				route.Fallback = kept
				routes[alias] = route
			}
		}
	}
	for name, voices := range c.Voices {
		for p := range blocked {
			delete(voices, p)
		}
		if len(voices) == 0 {
			delete(c.Voices, name)
		}
	}
}
