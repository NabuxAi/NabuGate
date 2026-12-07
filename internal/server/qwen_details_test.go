package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nabugate/internal/provider"
	"nabugate/internal/router"
)

func TestQwenDetailsPrivacyAndLifetime(t *testing.T) {
	t.Setenv("QWEN_TRACE_CONTENT_PROJECTS", "nabusto-production")
	if !qwenContentAllowed("nabusto-production") || qwenContentAllowed("another") || qwenContentAllowed("(unscoped)") {
		t.Fatal("allow-list mismatch")
	}
	l := &qwenTraceLog{}
	f := l.begin("nabusto-production", "menu-translation", router.AttemptInfo{Provider: "ollama", Model: "qwen", Kind: "chat", CaptureContent: true, Input: router.TraceText{Text: "Translate coffee\npassword: synthetic-fixture"}})
	rows, _, _ := l.snapshot(time.Now())
	if len(rows) != 1 || !rows[0].HasDetails {
		t.Fatal("missing details flag")
	}
	raw, _ := json.Marshal(rows)
	if strings.Contains(string(raw), "Translate coffee") {
		t.Fatal("text in metadata endpoint")
	}
	f(provider.Usage{}, true, router.TraceText{Text: "قهوه"})
	d, ok := l.detail(rows[0].ID, time.Now())
	if !ok || !strings.Contains(d.Input.Text, "Translate coffee") || strings.Contains(d.Input.Text, "synthetic-fixture") || d.Output.Text != "قهوه" {
		t.Fatal("detail filtering failed")
	}
	if _, ok = l.detail(rows[0].ID, time.Now().Add(6*time.Minute)); ok {
		t.Fatal("expired detail exposed")
	}
	h := requireAdmin((&Server{qwenTraces: l}).qwenRequestDetail)
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest(http.MethodGet, "/api/qwen/requests/1", nil))
	if w.Code != 403 {
		t.Fatal("nonadmin", w.Code)
	}
}
