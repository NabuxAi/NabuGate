package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nabugate/internal/config"
	"nabugate/internal/policy"
	"nabugate/internal/provider"
	"nabugate/internal/router"
	"nabugate/internal/usage"
)

// The real path: an upstream that accepts the request and never answers, a
// second that does, and nothing of the gateway's own fields sent to either.
func TestChatMovesOnFromAHungUpstream(t *testing.T) {
	release := make(chan struct{})
	hung := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer hung.Close()
	defer close(release)
	cap, h := capturingUpstream(t)
	next := newHTTPServer(t, h)

	r := router.New(map[string]provider.Adapter{
		"parspack": provider.NewOpenAIAdapter("parspack", hung.URL, "k", nil),
		"paid":     provider.NewOpenAIAdapter("paid", next.URL, "k", nil),
	}, map[string]config.ModelRoute{
		"nabu-quality": {Primary: config.Target{Provider: "parspack", Model: "ling"}},
		"nabu-smart":   {Primary: config.Target{Provider: "paid", Model: "flash"}},
	}, nil, nil, nil, nil, nil, discardLogger())
	ts := httptest.NewServer(New(r, policy.New(nil, nil), usage.New(nil), nil, discardLogger()).Handler())
	defer ts.Close()

	body := `{"model":"nabu-smart","nabu_allow_paid_fallback":true,"nabu_attempt_timeout_ms":1000,"messages":[{"role":"user","content":"hi"}]}`
	resp, err := http.Post(ts.URL+"/v1/chat/completions", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("X-Nabu-Provider"); resp.StatusCode != http.StatusOK || got != "paid" {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("status %d from %q: %s", resp.StatusCode, got, b)
	}
	for field := range cap.get() {
		if strings.HasPrefix(field, "nabu_") {
			t.Errorf("%s was forwarded upstream", field)
		}
	}
}
