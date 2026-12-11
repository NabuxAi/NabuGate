package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoutingOverlayPreservesBaseAndRejectsCredentials(t *testing.T) {
	cfg, err := Parse(`server: {port: 8080}
providers:
 p: {type: openai, enabled: true, base_url: "http://localhost/v1"}
models:
 nabu-existing: {primary: {provider: p, model: old}}
`)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "routing-overrides.yaml")
	if err = os.WriteFile(path, []byte("models:\n  nabu-auto: {primary: {provider: p, model: new}}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = applyRoutingOverlay(cfg, path); err != nil {
		t.Fatal(err)
	}
	if cfg.Models["nabu-existing"].Primary.Model != "old" || cfg.Models["nabu-auto"].Primary.Model != "new" || len(cfg.Providers) != 1 {
		t.Fatal("overlay lost base config")
	}
	if err = os.WriteFile(path, []byte("server: {port: 9999}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = applyRoutingOverlay(cfg, path); err == nil {
		t.Fatal("unexpected full configuration accepted")
	}
}
