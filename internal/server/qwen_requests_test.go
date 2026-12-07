package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nabugate/internal/provider"
	"nabugate/internal/router"
)

func TestQwenTraceLifecycle(t *testing.T) {
	l := &qwenTraceLog{}
	finish := l.begin("nabusto-production", "menu-translation", router.AttemptInfo{Alias: "nabu-concierge", Provider: "ollama", Model: "qwen3.5:4b", Kind: "structured"})
	rows, stats, _ := l.snapshot(time.Now())
	if len(rows) != 1 || len(stats) != 1 || rows[0].Status != "running" || stats[0].Running != 1 {
		t.Fatal(rows, stats)
	}
	finish(provider.Usage{PromptTokens: 9, CompletionTokens: 3}, true, router.TraceText{})
	rows, stats, _ = l.snapshot(time.Now())
	if len(rows) != 1 || len(stats) != 1 || rows[0].Status != "success" || rows[0].Project != "nabusto-production" || rows[0].Operation != "menu-translation" || stats[0].Completed != 1 || stats[0].OutputTokens != 3 {
		t.Fatal(rows, stats)
	}
	finish = l.begin("other-app", "", router.AttemptInfo{Provider: "ollama", Model: "qwen", Kind: "chat"})
	finish(provider.Usage{}, false, router.TraceText{})
	rows, stats, _ = l.snapshot(time.Now())
	if len(rows) != 2 || rows[0].Status != "failed" {
		t.Fatal(rows, stats)
	}
}

func TestQwenTraceBoundaries(t *testing.T) {
	t.Setenv("QWEN_MONITOR_URL", "http://10.0.24.1:18768/api/status")
	t.Setenv("OLLAMA_BASE_URL", "http://10.0.24.1:18767/v1")
	if !windowsProvider("ollama") || windowsProvider("llamacpp") || knownQwenOperation("unstructured text") != "" {
		t.Fatal("incorrect attribution boundary")
	}
	t.Setenv("OLLAMA_BASE_URL", "https://another-service.example/v1")
	if windowsProvider("ollama") {
		t.Fatal("remote provider counted as Windows")
	}
	s := &Server{qwenTraces: &qwenTraceLog{}}
	h := requireAdmin(s.qwenRequests)
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest(http.MethodGet, "/api/qwen/requests", nil))
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "only admins") {
		t.Fatal(w.Code)
	}
}
