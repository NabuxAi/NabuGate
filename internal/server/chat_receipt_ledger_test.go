package server

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"nabugate/internal/adminstore"
	"nabugate/internal/config"
	"nabugate/internal/policy"
	"nabugate/internal/provider"
	"nabugate/internal/router"
	"nabugate/internal/usage"
)

func TestPinnedChatReceiptMatchesOwnerLedger(t *testing.T) {
	const owner = "fixture@example.com"
	const project = "receipt-fixture"
	const target = "parspack/openai/gpt-5.5"
	var calls, fallback atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req struct {
			Stream   bool `json:"stream"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if req.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":50,\"completion_tokens\":10,\"total_tokens\":60}}\n\ndata: [DONE]\n\n")
			return
		}
		finish := "stop"
		if len(req.Messages) > 0 && req.Messages[0].Content == "filtered" {
			finish = "content_filter"
		}
		fmt.Fprintf(w, `{"choices":[{"message":{"content":"fixture"},"finish_reason":%q}],"usage":{"prompt_tokens":50,"completion_tokens":10,"total_tokens":60}}`, finish)
	}))
	defer up.Close()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fallback.Add(1); http.Error(w, "wrong target", 500) }))
	defer other.Close()
	store, err := adminstore.Open(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	signUp(t, store, owner)
	store.AddPayment(owner, 5, "success", "fixture-credit")
	_, secret, err := store.NewToken(project, []string{"*"}, 0, nil, owner, nil)
	if err != nil {
		t.Fatal(err)
	}
	adapters := map[string]provider.Adapter{"parspack": provider.NewOpenAIAdapter("parspack", up.URL, "dummy", nil), "other": provider.NewOpenAIAdapter("other", other.URL, "dummy", nil)}
	routes := map[string]config.ModelRoute{"nabu-fast": {Primary: config.Target{Provider: "parspack", Model: "openai/gpt-5.5"}, Fallback: []config.Target{{Provider: "other", Model: "fallback"}}}}
	rt := router.New(adapters, routes, nil, nil, nil, nil, map[string][]string{"parspack": nil, "other": nil}, discardLogger())
	server := New(rt, policy.New(nil, nil), usage.New(map[string]usage.Price{target: {Input: 1000, Output: 1000}}), nil, discardLogger())
	server.SetAdminStore(store)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()
	run := func(msg string, stream bool, required string) (*http.Response, string) {
		body := fmt.Sprintf(`{"model":"nabu-fast","messages":[{"role":"user","content":%q}],"stream":%t}`, msg, stream)
		req, err := http.NewRequest("POST", ts.URL+"/v1/chat/completions", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+secret)
		req.Header.Set("X-Nabu-Require-Target", required)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		return resp, string(raw)
	}
	approx := func(got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 1e-8 {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	filtered, _ := run("filtered", false, target)
	if filtered.StatusCode != 200 || filtered.Header.Get("X-Nabu-Billing") != "filtered-no-charge" || filtered.Header.Get(costHeader) != formatCost(0) {
		t.Fatalf("filtered: %s %v", filtered.Status, filtered.Header)
	}
	approx(store.GetUser(owner).Balance, 5)
	rows, _, _ := store.Usage()
	approx(rows[project].CostUSD, 0)
	approx(rows[project].ProviderCostUSD, 0.06)
	if rows[project].FailedRequests != 1 {
		t.Fatalf("failed usage: %+v", rows[project])
	}
	normal, _ := run("normal", false, target)
	if normal.StatusCode != 200 || normal.Header.Get("X-Nabu-Provider") != "parspack" || normal.Header.Get("X-Nabu-Model") != "openai/gpt-5.5" {
		t.Fatalf("normal: %s %v", normal.Status, normal.Header)
	}
	approx(chargedOn(t, normal), 0.06)
	approx(store.GetUser(owner).Balance, 4.94)
	streamed, body := run("normal", true, target)
	if streamed.StatusCode != 200 || streamed.Header.Get("X-Nabu-Provider") != "parspack" || !strings.Contains(body, "ok") {
		t.Fatalf("stream: %s %v %s", streamed.Status, streamed.Header, body)
	}
	approx(store.GetUser(owner).Balance, 4.88)
	denied, _ := run("normal", false, "parspack/nonexistent")
	if denied.StatusCode != 400 || calls.Load() != 3 || fallback.Load() != 0 {
		t.Fatalf("mismatch: %d, calls=%d fallback=%d", denied.StatusCode, calls.Load(), fallback.Load())
	}
	approx(store.GetUser(owner).Balance, 4.88)
	rows, _, _ = store.Usage()
	approx(rows[project].CostUSD, 0.12)
	approx(rows[project].ProviderCostUSD, 0.18)
	if rows[project].Requests != 2 || rows[project].FailedRequests != 1 {
		t.Fatalf("usage: %+v", rows[project])
	}
}
