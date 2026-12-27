package server

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"nabugate/internal/config"
	"nabugate/internal/policy"
	"nabugate/internal/router"
	"nabugate/internal/usage"
)

func TestWithheldCillaNotAdvertisedOrRouted(t *testing.T) {
	var blocked, healthy atomic.Int32
	held := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		blocked.Add(1)
		http.Error(w, "must not reach withheld service", 500)
	}))
	defer held.Close()
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		healthy.Add(1)
		w.Header().Set("Content-Type", "audio/wav")
		fmt.Fprint(w, "fixture")
	}))
	defer ok.Close()
	t.Setenv("CILLA_API_KEY", "fixture")
	t.Setenv("NABU_ROUTING_OVERLAY", "")
	t.Setenv(config.EnvConfigYAML, fmt.Sprintf(`
providers:
  oncilla: {enabled: true, type: openai, base_url: %q, api_key_env: CILLA_API_KEY, passthrough: true}
  other: {enabled: true, type: openai, base_url: %q}
audio:
  cilla-lite:
    primary: {provider: oncilla, model: cilla-lite}
  cilla-mini:
    primary: {provider: oncilla, model: cilla-mini}
  nabu-voice-fa-fast:
    primary: {provider: oncilla, model: cilla-mini}
    fallback: [{provider: other, model: speech}]
  nabu-voice-fa:
    primary: {provider: other, model: speech}
pricing:
  other/speech: {per_million_chars: 1}
`, held.URL, ok.URL))
	cfg, err := config.Resolve("unused")
	if err != nil {
		t.Fatal(err)
	}
	adapters, _ := cfg.BuildAdapters()
	r := router.New(adapters, cfg.Models, cfg.Images, cfg.Audio, cfg.Embeddings, cfg.Transcription, cfg.Passthroughs(adapters), discardLogger())
	r.SetCallerAdapter(cfg.CallerAdapter)
	s := New(r, policy.New(nil, nil), usage.New(cfg.Pricing), nil, discardLogger())
	s.SetProviderMetas(cfg.ProviderMetas())
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	for _, path := range []string{"/v1/models", "/api/public/models"} {
		res, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != 200 || !strings.Contains(string(body), "nabu-voice-fa") {
			t.Fatalf("catalogue missing healthy voice: %s", body)
		}
		for _, id := range []string{"cilla-lite", "cilla-mini", "nabu-voice-fa-fast", "oncilla"} {
			if strings.Contains(string(body), id) {
				t.Fatalf("%s advertised %s", path, id)
			}
		}
	}
	for _, id := range []string{"cilla-lite", "cilla-mini", "nabu-voice-fa-fast", "oncilla/cilla-mini"} {
		res, err := http.Post(ts.URL+"/v1/audio/speech", "application/json", strings.NewReader(fmt.Sprintf("{\"model\":%q,\"input\":\"fixture\"}", id)))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode < 400 || res.StatusCode >= 500 {
			t.Fatalf("%s: HTTP %d", id, res.StatusCode)
		}
	}
	if blocked.Load() != 0 || healthy.Load() != 0 {
		t.Fatalf("withheld routes sent upstream: %d %d", blocked.Load(), healthy.Load())
	}
	res, err := http.Post(ts.URL+"/v1/audio/speech", "application/json", strings.NewReader(`{"model":"nabu-voice-fa","input":"fixture"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || healthy.Load() != 1 || blocked.Load() != 0 {
		t.Fatalf("healthy voice HTTP %d, calls %d/%d", res.StatusCode, healthy.Load(), blocked.Load())
	}
}
