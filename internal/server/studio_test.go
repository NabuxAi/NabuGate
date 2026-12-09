package server

import (
	"encoding/json"
	"nabugate/internal/adminstore"
	"nabugate/internal/policy"
	"nabugate/internal/provider"
	"nabugate/internal/router"
	"nabugate/internal/usage"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStudioProjectSettingsOwnerScope(t *testing.T) {
	s, st := payServer(t, "")
	_, _, err := st.NewToken("owner-project", []string{"nabu-*"}, 60, nil, "alice@example.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	req := asUser(httptest.NewRequest(http.MethodPut, "/api/studio/projects/owner-project", strings.NewReader(`{"workspace":"Studio","daily_budget_usd":2,"monthly_budget_usd":10}`)), "bob@example.test")
	req.SetPathValue("name", "owner-project")
	w := httptest.NewRecorder()
	s.updateStudioProject(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("cross-owner status: %d", w.Code)
	}
	req = asUser(httptest.NewRequest(http.MethodPut, "/api/studio/projects/owner-project", strings.NewReader(`{"workspace":"Studio","daily_budget_usd":2,"monthly_budget_usd":10}`)), "alice@example.test")
	req.SetPathValue("name", "owner-project")
	w = httptest.NewRecorder()
	s.updateStudioProject(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("save status: %d %s", w.Code, w.Body)
	}
	var out struct {
		Projects []adminstore.StudioProject `json:"projects"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Projects) != 1 || out.Projects[0].DailyBudgetUSD != 2 {
		t.Fatalf("bad projection: %s", w.Body)
	}
}

func TestStudioReviewRequiresAdmin(t *testing.T) {
	s, st := payServer(t, "")
	if err := st.SubmitStudioListing("alice@example.test", "Demo", "A demo", "nabu-fast", "Summarize"); err != nil {
		t.Fatal(err)
	}
	id := st.StudioCatalog("alice@example.test", false)[0].ID
	r := asUser(httptest.NewRequest(http.MethodPost, "/api/studio/catalog/"+id+"/review", strings.NewReader(`{"decision":"published"}`)), "alice@example.test")
	r.SetPathValue("id", id)
	w := httptest.NewRecorder()
	requireAdmin(s.reviewStudioListing)(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("review status %d", w.Code)
	}
	if got := st.StudioCatalog("alice@example.test", false)[0].Status; got != "pending" {
		t.Fatalf("non-admin published: %s", got)
	}
}

func TestStudioBudgetAdmissionUsesProjectAndLeavesReadOnlyRoutesAvailable(t *testing.T) {
	_, st := payServer(t, "")
	owner := "studio-budget@example.test"
	if _, err := st.EnsureUser(owner, "Studio test"); err != nil {
		t.Fatal(err)
	}
	st.AddPayment(owner, 10, "paid", "test-only-credit")
	_, key, err := st.NewToken("budget-key", []string{"nabu-*"}, 60, nil, owner, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = st.UpdateStudioProject(owner, "budget-key", "Studio", 1, 0); err != nil {
		t.Fatal(err)
	}
	r := router.New(map[string]provider.Adapter{}, nil, nil, nil, nil, nil, nil, discardLogger())
	s := New(r, policy.New(nil, nil), usage.New(nil), nil, discardLogger())
	s.admin = st
	h := s.auth(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	request := func(method string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/chat/completions", nil)
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		h(w, r)
		return w
	}
	if w := request(http.MethodPost); w.Code != http.StatusNoContent {
		t.Fatalf("below threshold: %d %s", w.Code, w.Body)
	}
	st.RecordUsage("budget-key", "test", "nabu-fast", adminstore.UsageEntry{Requests: 1, CostUSD: 1.05})
	if w := request(http.MethodPost); w.Code != http.StatusPaymentRequired || !strings.Contains(w.Body.String(), "project budget reached") {
		t.Fatalf("over threshold: %d %s", w.Code, w.Body)
	}
	if w := request(http.MethodGet); w.Code != http.StatusNoContent {
		t.Fatalf("GET after threshold: %d %s", w.Code, w.Body)
	}
	if err = st.UpdateStudioProject(owner, "budget-key", "Studio", 0, 0); err != nil {
		t.Fatal(err)
	}
	if w := request(http.MethodPost); w.Code != http.StatusNoContent {
		t.Fatalf("disabled threshold: %d %s", w.Code, w.Body)
	}
}
