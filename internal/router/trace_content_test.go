package router

import (
	"encoding/json"
	"nabugate/internal/provider"
	"strings"
	"testing"
)

func TestTraceMessagesOmitsMediaAndBoundsText(t *testing.T) {
	req := provider.ChatRequest{Raw: map[string]json.RawMessage{"messages": json.RawMessage(`[{"role":"user","content":[{"type":"text","text":"read menu"},{"type":"image_url","image_url":{"url":"data:image/png;base64,fixture"}}]}]`)}}
	r := traceMessages(req)
	if !strings.Contains(r.Text, "read menu") || strings.Contains(r.Text, "base64") || !strings.Contains(r.Text, "attachment omitted") {
		t.Fatal("unexpected text projection")
	}
	var long TraceText
	long.Append(strings.Repeat("a", 20000))
	if len(long.Text) != traceTextLimit || !long.Truncated {
		t.Fatal("capture unbounded")
	}
}
