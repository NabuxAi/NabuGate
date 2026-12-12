package mcpclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestScopedReadOnlyClient(t *testing.T) {
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer caller-test" {
			t.Error("wrong credential")
		}
		var v struct {
			ID     int
			Method string
		}
		json.NewDecoder(r.Body).Decode(&v)
		if v.Method == "notifications/initialized" {
			w.WriteHeader(202)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		result := any(map[string]any{})
		switch v.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "test-session")
			result = map[string]string{"protocolVersion": "2025-03-26"}
		case "tools/list":
			if r.Header.Get("Mcp-Session-Id") != "test-session" {
				t.Error("session missing")
			}
			result = map[string]any{"tools": []map[string]any{
				{"name": "read", "inputSchema": map[string]string{"type": "object"}, "annotations": map[string]bool{"readOnlyHint": true}},
				{"name": "write", "inputSchema": map[string]string{"type": "object"}, "annotations": map[string]bool{"readOnlyHint": false}},
			}}
		case "tools/call":
			calls++
			result = map[string]any{"content": []any{}}
		}
		json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": v.ID, "result": result})
	}))
	defer server.Close()
	c, err := New(Server{URL: server.URL, ReadTools: []string{"read", "write"}}, "caller-test")
	if err != nil {
		t.Fatal(err)
	}
	c.http = server.Client()
	ctx := context.Background()
	if err = c.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = c.CallRead(ctx, "write", nil); err == nil {
		t.Fatal("write allowed")
	}
	if _, err = c.CallRead(ctx, "read", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("calls=%d", calls)
	}
}
func TestRequiresTLSAndPersonalToken(t *testing.T) {
	if _, err := New(Server{URL: "http://example.test"}, "x"); err == nil {
		t.Fatal("non-TLS accepted")
	}
	if _, err := New(Server{URL: "https://example.test/mcp"}, ""); err == nil {
		t.Fatal("missing credential accepted")
	}
}
