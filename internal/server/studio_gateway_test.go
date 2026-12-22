package server

import (
	"nabugate/internal/adminstore"
	"nabugate/internal/policy"
	"nabugate/internal/provider"
	"nabugate/internal/router"
	"nabugate/internal/usage"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestStudioGatewayProjectSelectionAndPolicy(t *testing.T) {
	t.Setenv("NABU_PUBLIC_URL", "")
	_, st := payServer(t, "")
	owner, bob := "alice@example.test", "bob@example.test"
	for _, email := range []string{owner, bob} {
		if err := st.SignupUser(email, "test-password-only"); err != nil {
			t.Fatal(err)
		}
		st.AddPayment(email, 20, "paid", "unit-test-credit")
	}
	session, _, err := st.AuthenticateUser(owner, "test-password-only")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = st.NewToken("my-project", []string{"nabu-fast"}, 60, nil, owner, []string{"test"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = st.NewToken("foreign-project", []string{"nabu-*"}, 60, nil, bob, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err = st.NewToken("restricted", []string{"nabu-*"}, 60, []string{"other.example.test"}, owner, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err = st.NewToken("disabled", []string{"nabu-*"}, 60, nil, owner, nil); err != nil {
		t.Fatal(err)
	}
	if err = st.SetTokenDisabled("disabled", true); err != nil {
		t.Fatal(err)
	}
	r := router.New(map[string]provider.Adapter{}, nil, nil, nil, nil, nil, nil, discardLogger())
	s := New(r, policy.New(nil, nil), usage.New(nil), nil, discardLogger())
	s.admin = st
	called := 0
	mux := http.NewServeMux()
	mux.Handle("POST "+studioGatewayPrefix+"/v1/chat/completions", s.studioGateway(func(w http.ResponseWriter, r *http.Request) {
		if !s.aliasAllowed(w, r, r.URL.Query().Get("model")) {
			return
		}
		if s.project(r) != "my-project" || r.URL.Path != "/v1/chat/completions" {
			t.Errorf("wrong project or route: %s %s", s.project(r), r.URL.Path)
		}
		pol, ok := r.Context().Value(policyCtxKey{}).(policy.Policy)
		if !ok || len(pol.Providers) != 1 || pol.Providers[0] != "test" {
			t.Error("provider policy lost")
		}
		called++
		st.RecordUsage(s.project(r), "test", "model", adminstore.UsageEntry{Requests: 1, CostUSD: 0.3})
		w.WriteHeader(http.StatusNoContent)
	}))
	request := func(name, model, origin, site, cookie string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "https://gate.example.test"+studioGatewayPrefix+"/v1/chat/completions?model="+url.QueryEscape(model), nil)
		if name != "" {
			req.Header.Set(studioProjectHeader, url.PathEscape(name))
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if site != "" {
			req.Header.Set("Sec-Fetch-Site", site)
		}
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: consoleCookie, Value: cookie})
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	for _, tc := range []struct {
		name, model, origin, site, cookie string
		status                            int
	}{
		{"my-project", "nabu-fast", "https://gate.example.test", "same-origin", "", 401},
		{"my-project", "nabu-fast", "https://evil.example.test", "cross-site", session, 403},
		{"my-project", "nabu-fast", "https://gate.example.test", "same-site", session, 403},
		{"my-project", "nabu-fast", "", "", session, 403},
		{"", "nabu-fast", "https://gate.example.test", "same-origin", session, 400},
		{"foreign-project", "nabu-fast", "https://gate.example.test", "same-origin", session, 404},
		{"disabled", "nabu-fast", "https://gate.example.test", "same-origin", session, 404},
		{"restricted", "nabu-fast", "https://gate.example.test", "same-origin", session, 403},
		{"my-project", "nabu-smart", "https://gate.example.test", "same-origin", session, 403},
		{"my-project", "nabu-fast", "https://gate.example.test", "same-origin", session, 204},
	} {
		w := request(tc.name, tc.model, tc.origin, tc.site, tc.cookie)
		if w.Code != tc.status {
			t.Fatalf("%s/%s: got %d expected %d: %s", tc.name, tc.model, w.Code, tc.status, w.Body)
		}
	}
	if called != 1 {
		t.Fatalf("handler called %d times", called)
	}
	if st.GetUser(owner).Balance >= 20 || st.GetUser(bob).Balance != 20 {
		t.Fatal("incorrect charge attribution")
	}
	if err := st.UpdateStudioProject(owner, "my-project", "", .2, 0); err != nil {
		t.Fatal(err)
	}
	if w := request("my-project", "nabu-fast", "https://gate.example.test", "same-origin", session); w.Code != 402 || !strings.Contains(w.Body.String(), "project budget reached") {
		t.Fatalf("budget check: %d %s", w.Code, w.Body)
	}
	if err := st.DeleteTokenForOwner(owner, "my-project"); err != nil {
		t.Fatal(err)
	}
	if w := request("my-project", "nabu-fast", "https://gate.example.test", "same-origin", session); w.Code != 404 {
		t.Fatalf("deleted project accessible: %d", w.Code)
	}
}

func TestStudioGatewaySharesBearerRateLimit(t *testing.T) {
	t.Setenv("NABU_PUBLIC_URL", "")
	_, st := payServer(t, "")
	email := "studio-rate@example.test"
	if err := st.SignupUser(email, "test-password-only"); err != nil {
		t.Fatal(err)
	}
	st.AddPayment(email, 10, "paid", "unit-test-credit")
	session, _, err := st.AuthenticateUser(email, "test-password-only")
	if err != nil {
		t.Fatal(err)
	}
	_, key, err := st.NewToken("limited", []string{"nabu-*"}, 1, nil, email, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := router.New(map[string]provider.Adapter{}, nil, nil, nil, nil, nil, nil, discardLogger())
	s := New(r, policy.New(nil, nil), usage.New(nil), nil, discardLogger())
	s.admin = st
	next := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }
	req := httptest.NewRequest("GET", "https://gate.example.test"+studioGatewayPrefix+"/v1/models", nil)
	req.Header.Set(studioProjectHeader, "limited")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.AddCookie(&http.Cookie{Name: consoleCookie, Value: session})
	w := httptest.NewRecorder()
	s.studioGateway(next).ServeHTTP(w, req)
	if w.Code != 204 {
		t.Fatalf("studio: %d %s", w.Code, w.Body)
	}
	req = httptest.NewRequest("GET", "https://gate.example.test/v1/models", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	w = httptest.NewRecorder()
	s.auth(next)(w, req)
	if w.Code != 429 {
		t.Fatalf("bearer rate bucket not shared: %d %s", w.Code, w.Body)
	}
}

func TestStudioGatewayMountsOnlyKnownRoutes(t *testing.T) {
	t.Setenv("NABU_PUBLIC_URL", "")
	_, st := payServer(t, "")
	r := router.New(map[string]provider.Adapter{}, nil, nil, nil, nil, nil, nil, discardLogger())
	s := New(r, policy.New(nil, nil), usage.New(nil), nil, discardLogger())
	s.admin = st
	mux := http.NewServeMux()
	s.mountStudioGateway(mux)
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/v1/models", 401}, {"POST", "/v1/chat/completions", 401}, {"POST", "/v1/audio/transcriptions", 401}, {"POST", "/v1/templates/demo/run", 401},
		{"POST", "/v1/images/generations", 404}, {"GET", "/api/admins", 404},
	} {
		req := httptest.NewRequest(tc.method, "https://gate.example.test"+studioGatewayPrefix+tc.path, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("%s: %d want %d", tc.path, w.Code, tc.status)
		}
	}
}
