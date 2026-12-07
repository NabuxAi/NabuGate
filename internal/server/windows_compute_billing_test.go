package server

import (
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"nabugate/internal/adminstore"
	"nabugate/internal/provider"
	"nabugate/internal/usage"
)

func TestWindowsComputeChargesOwnerWithoutVendorInvoice(t *testing.T) {
	store, err := adminstore.Open(filepath.Join(t.TempDir(), "admin.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.EnsureUser("compute-test@example.test", "Test owner"); err != nil {
		t.Fatal(err)
	}
	if _, _, err = store.NewToken("test-windows", []string{"nabu-windows-qwen"}, 120, nil, "compute-test@example.test", nil); err != nil {
		t.Fatal(err)
	}
	before := store.GetUser("compute-test@example.test").Balance
	tr := usage.New(map[string]usage.Price{"ollama/qwen3.5:4b": {Input: .05, Output: .15}})
	s := New(nil, nil, tr, nil, discardLogger())
	s.admin = store
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	got := s.recordMeteredFor(req, "test-windows", "ollama", "qwen3.5:4b", usage.Tokens(provider.Usage{PromptTokens: 1000000, CompletionTokens: 1000000}))
	if math.Abs(got-.20) > 1e-9 {
		t.Fatalf("charged %v", got)
	}
	after := store.GetUser("compute-test@example.test").Balance
	if math.Abs((before-after)-.20) > 1e-9 {
		t.Fatalf("balance debit %v", before-after)
	}
	projects, _, _ := store.Usage()
	row := projects["test-windows"]
	if math.Abs(row.CostUSD-.20) > 1e-9 || row.ProviderCostUSD != 0 || row.Requests != 1 {
		t.Fatalf("wrong accounting %+v", row)
	}
}
