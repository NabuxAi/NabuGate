package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nabugate/internal/adminstore"
)

func TestQwenMonitorPrivateSource(t *testing.T) {
	for _, v := range []string{"https://127.0.0.1:8080/api/status", "http://example.com:8080/api/status", "http://8.8.8.8:80/api/status", "http://10.0.24.1:18768/admin", "http://user:pass@127.0.0.1:8080/api/status", "http://127.0.0.1:8080/api/status?url=x"} {
		if _, ok := qwenMonitorURL(v); ok {
			t.Errorf("accepted unsafe source %s", v)
		}
	}
	if _, ok := qwenMonitorURL("http://10.0.24.1:18768/api/status"); !ok {
		t.Fatal("rejected private source")
	}
}

func TestQwenMonitorAdminOnlyAndFiltersTelemetry(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/status" || r.Method != http.MethodGet {
			t.Error("unexpected telemetry request")
		}
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("forwarded credentials")
		}
		w.Write([]byte(`{"t":123,"gpu":{"util":78},"ollama":{"online":true,"models":[{"name":"qwen","size_vram":42,"secret":"hidden"}]},"requests":{"rpm":8,"recent":[{"t":123,"status":200,"endpoint":"/private?secret=hidden"}]},"prompt":"hidden"}`))
	}))
	defer upstream.Close()
	t.Setenv("QWEN_MONITOR_URL", upstream.URL+"/api/status")
	store, err := adminstore.Open(t.TempDir() + "/admin.json")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{admin: store}
	mux := http.NewServeMux()
	s.mountConsoleAPI(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/qwen/monitor", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status %d", w.Code)
	}
	h := requireAdmin(s.qwenMonitor)
	for _, admin := range []bool{false, true} {
		w = httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/qwen/monitor", nil)
		r.AddCookie(&http.Cookie{Name: consoleCookie, Value: "sensitive"})
		r.Header.Set("Authorization", "Bearer sensitive")
		h(w, r.WithContext(context.WithValue(r.Context(), consoleAdminCtxKey{}, admin)))
		if !admin {
			if w.Code != 403 {
				t.Fatalf("nonadmin status %d", w.Code)
			}
			continue
		}
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"rpm":8`) || strings.Contains(w.Body.String(), "hidden") {
			t.Fatalf("admin status/body %d %s", w.Code, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("missing no-store")
		}
	}
}

func TestQwenMonitorUnavailable(t *testing.T) {
	s := &Server{}
	t.Setenv("QWEN_MONITOR_URL", "")
	w := httptest.NewRecorder()
	s.qwenMonitor(w, httptest.NewRequest(http.MethodGet, "/api/qwen/monitor", nil))
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "http://127.0.0.1:1/api/status")
		w.WriteHeader(302)
	}))
	defer upstream.Close()
	t.Setenv("QWEN_MONITOR_URL", upstream.URL+"/api/status")
	w = httptest.NewRecorder()
	s.qwenMonitor(w, httptest.NewRequest(http.MethodGet, "/api/qwen/monitor", nil))
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
}
