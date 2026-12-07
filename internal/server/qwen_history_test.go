package server

import (
	"nabugate/internal/provider"
	"nabugate/internal/router"
	"testing"
	"time"
)

func TestQwenHistorySurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	s := &Server{}
	if err := s.SetRequestHistory(dir); err != nil {
		t.Fatal(err)
	}
	info := router.AttemptInfo{Provider: "ollama", Model: "qwen", Kind: "chat"}
	done := s.qwenTraces.begin("product", "chat", info)
	done(provider.Usage{PromptTokens: 10}, true, router.TraceText{})
	s.qwenTraces.begin("product", "chat", info)
	recovered := &Server{}
	if err := recovered.SetRequestHistory(dir); err != nil {
		t.Fatal(err)
	}
	rows, _, _ := recovered.qwenTraces.snapshot(time.Now())
	if len(rows) != 2 || rows[0].Status != "interrupted" || rows[1].Status != "success" || rows[1].InputTokens != 10 {
		t.Fatal(rows)
	}
	if recovered.qwenTraces.next != 2 {
		t.Fatal("lost stable IDs")
	}
}
