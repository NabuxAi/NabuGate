package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHostedCillaNotInShippedConfigs(t *testing.T) {
	for _, file := range []string{"../../config.default.yaml", "../../config.example.yaml"} {
		c, err := Load(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := c.Providers["oncilla"]; ok {
			t.Fatalf("%s exposes Oncilla", file)
		}
		for _, alias := range []string{"cilla-lite", "cilla-mini", "nabu-voice-fa-fast"} {
			if _, ok := c.Audio[alias]; ok {
				t.Fatalf("%s exposes %s", file, alias)
			}
		}
	}
}

func TestResolveWithholdsLegacyHostedCilla(t *testing.T) {
	t.Setenv("CILLA_API_KEY", "fixture")
	t.Setenv("OTHER_KEY", "fixture")
	t.Setenv(EnvConfigYAML, `
providers:
  oncilla:
    enabled: true
    type: openai
    base_url: https://api.oncillaai.com/v1
    api_key_env: CILLA_API_KEY
    passthrough: true
  renamed:
    enabled: true
    type: openai
    base_url: https://api.oncillaai.com/v1
    api_key_env: CILLA_API_KEY
  other:
    enabled: true
    type: openai
    base_url: https://example.invalid/v1
    api_key_env: OTHER_KEY
audio:
  cilla-lite:
    primary: {provider: oncilla, model: cilla-lite}
  cilla-mini:
    primary: {provider: oncilla, model: cilla-mini}
  nabu-voice-fa-fast:
    primary: {provider: oncilla, model: cilla-mini}
    fallback: [{provider: other, model: speech}]
  nabu-voice-fa:
    primary: {provider: renamed, model: cilla-lite}
  healthy:
    primary: {provider: other, model: speech}
    fallback: [{provider: oncilla, model: cilla-mini}]
voices:
  parisa: {oncilla: parisa}
  marin: {oncilla: parisa, other: marin}
models:
  nabu-fast:
    primary: {provider: other, model: chat}
`)
	overlay := filepath.Join(t.TempDir(), "overlay.yaml")
	if err := os.WriteFile(overlay, []byte("models:\n  nabu-voice-fa-fast:\n    primary: {provider: oncilla, model: cilla-mini}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NABU_ROUTING_OVERLAY", overlay)
	c, err := Resolve("unused")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"oncilla", "renamed"} {
		if _, ok := c.Providers[p]; ok {
			t.Fatalf("provider %s visible", p)
		}
		if _, ok := c.CallerAdapter(p, "fixture"); ok {
			t.Fatalf("BYOK %s enabled", p)
		}
	}
	adapters, _ := c.BuildAdapters()
	if len(adapters) != 1 || adapters["other"] == nil {
		t.Fatalf("wrong active adapters: %v", adapters)
	}
	for _, alias := range []string{"cilla-lite", "cilla-mini", "nabu-voice-fa-fast", "nabu-voice-fa"} {
		if _, ok := c.Audio[alias]; ok {
			t.Fatalf("audio %s retained", alias)
		}
		if _, ok := c.Models[alias]; ok {
			t.Fatalf("overlay %s retained", alias)
		}
	}
	if route, ok := c.Audio["healthy"]; !ok || route.Primary.Provider != "other" || len(route.Fallback) != 0 {
		t.Fatalf("unexpected healthy route: %+v", route)
	}
	if c.Models["nabu-fast"].Primary.Provider != "other" || len(c.Voices["marin"]) != 1 || c.Voices["parisa"] != nil {
		t.Fatal("healthy chat or voice metadata not preserved")
	}
}
