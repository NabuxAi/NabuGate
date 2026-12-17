package server

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"nabugate/internal/adminstore"
	"nabugate/internal/policy"
	"nabugate/internal/router"
	"nabugate/internal/usage"
	"nabugate/web"
)

// The crossfade a transition between two pages needs from both of them.
const instantStyle = `<style data-instant-pages>@media (prefers-reduced-motion: no-preference){@view-transition{navigation:auto}`

var rulesRe = regexp.MustCompile(`<script type="speculationrules">(.*?)</script>`)

type specRule struct {
	Source    string `json:"source"`
	Eagerness string `json:"eagerness"`
	Where     struct {
		And []map[string]json.RawMessage `json:"and"`
	} `json:"where"`
}

// parseRules reads the speculation rules out of a served shell.
func parseRules(t *testing.T, page, body string) map[string][]specRule {
	t.Helper()
	m := rulesRe.FindAllStringSubmatch(body, -1)
	if len(m) != 1 {
		t.Fatalf("%s carries %d speculation-rules blocks, want 1", page, len(m))
	}
	var rules map[string][]specRule
	if err := json.Unmarshal([]byte(m[0][1]), &rules); err != nil {
		t.Fatalf("%s: speculation rules are not JSON: %v\n%s", page, err, m[0][1])
	}
	return rules
}

// hrefNot returns the patterns a rule excludes by address.
func hrefNot(t *testing.T, r specRule) [][]string {
	t.Helper()
	var out [][]string
	for _, cond := range r.Where.And {
		raw, ok := cond["not"]
		if !ok {
			continue
		}
		var not struct {
			Href []string `json:"href_matches"`
		}
		if err := json.Unmarshal(raw, &not); err != nil {
			t.Fatal(err)
		}
		if len(not.Href) > 0 {
			out = append(out, not.Href)
		}
	}
	return out
}

// builtSite is the server's site over the bundle the build actually ships.
func builtSite(t *testing.T) *staticSite {
	t.Helper()
	assets, ok := web.Assets()
	if !ok {
		t.Skip("binary built without the web bundle")
	}
	site, err := newStaticSite(assets)
	if err != nil {
		t.Fatal(err)
	}
	return site
}

// A transition between two pages runs only when the page left and the page
// arrived both ask for it, and the early load only where the page carries the
// rules. Every page is the one shell, in several forms: each must have both,
// compressed or not.
func TestEveryShellOpensInstantly(t *testing.T) {
	site := builtSite(t)
	t.Setenv("NABU_PUBLIC_URL", "")
	console := http.StripPrefix("/panel/", site.console())
	admin := http.StripPrefix("/admin/", site.console())

	pages := []struct {
		path string
		h    http.Handler
	}{
		{"/", site}, {"/docs", site}, {"/en", site}, {"/en/docs", site}, {"/ar/docs", site},
		{"/tokens", site}, {"/no-such-page", site},
		{"/panel/", console}, {"/panel/plans", console}, {"/admin/", admin}, {"/admin/users", admin},
	}
	for _, p := range pages {
		for _, enc := range []string{"", "gzip", "gzip, deflate, br"} {
			resp, body := get(t, p.h, p.path, map[string]string{"Accept-Encoding": enc, "X-Nabu-Mirror-Host": "gate.nabuxai.com"})
			if resp.Header.Get("Content-Encoding") == "gzip" {
				zr, err := gzip.NewReader(strings.NewReader(body))
				if err != nil {
					t.Fatalf("%s (%q): %v", p.path, enc, err)
				}
				raw, _ := io.ReadAll(zr)
				body = string(raw)
			} else if ce := resp.Header.Get("Content-Encoding"); ce != "" {
				t.Fatalf("%s (%q) is %s-encoded: a copy made before the rules were written in", p.path, enc, ce)
			}
			if !strings.Contains(body, instantStyle) {
				t.Errorf("%s (%q) lacks the crossfade style", p.path, enc)
			}
			rules := parseRules(t, p.path, body)
			if len(rules["prerender"]) != 1 || len(rules["prefetch"]) != 1 {
				t.Fatalf("%s: rules = %v, want one prerender and one prefetch rule", p.path, rules)
			}
		}
	}
}

// The public pages are pure reads and are rendered ahead on a resting pointer;
// the console does things when it opens and is only fetched, on a press. Both
// leave out exactly the addresses the server refuses.
func TestSpeculationRulesShape(t *testing.T) {
	site := builtSite(t)
	_, body := get(t, site, "/", nil)
	rules := parseRules(t, "/", body)

	pre, pf := rules["prerender"][0], rules["prefetch"][0]
	if pre.Source != "document" || pre.Eagerness != "moderate" {
		t.Errorf("prerender rule = %s/%s, want document/moderate", pre.Source, pre.Eagerness)
	}
	if pf.Source != "document" || pf.Eagerness != "conservative" {
		t.Errorf("prefetch rule = %s/%s, want document/conservative", pf.Source, pf.Eagerness)
	}
	if got := hrefNot(t, pre); len(got) != 2 || !reflect.DeepEqual(got[0], instantNever) || !reflect.DeepEqual(got[1], instantConsole) {
		t.Errorf("prerender excludes %v, want NEVER then the console", got)
	}
	if got := hrefNot(t, pf); len(got) != 1 || !reflect.DeepEqual(got[0], instantNever) {
		t.Errorf("prefetch excludes %v, want NEVER", got)
	}
	if strings.Contains(string(speculationRules()), "<") {
		t.Error("the rules JSON carries a raw '<': a pattern could close the script element")
	}
}

// The source shell carries the crossfade too, so `vite dev` and a rebuilt
// bundle cannot lose it.
func TestSourceShellCarriesTheCrossfade(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "web", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(src, []byte(instantStyle)) {
		t.Fatal("web/index.html lacks the data-instant-pages style")
	}
}

// The browser matches href_matches as URL patterns; the server must refuse
// exactly what the rules leave out.
func TestInstantNeverMatchesLikeTheBrowser(t *testing.T) {
	for path, want := range map[string]bool{
		"/api/nabu": true, "/api/nabu/callback": true, "/admin/api/nabu/callback": true,
		"/api/usage/export": true, "/v1/models": true, "/v1/live/ws": true, "/mcp": true,
		"/healthz": true, "/sitemap.xml": true, "/robots.txt": true, "/.well-known/x": true,
		"/": false, "/docs": false, "/en/docs": false, "/panel/plans": false, "/admin/": false,
		"/apis": false, "/healthzz": false, "/v1": false,
	} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("Sec-Purpose", "prefetch;prerender")
		if got := refusesSpeculative(r); got != want {
			t.Errorf("speculative GET %s refused = %v, want %v", path, got, want)
		}
	}
}

// GET /api/nabu starts single sign-on: it sets the flow cookie and redirects.
// Loaded early it must do neither, or a pointer resting on "Sign in with Nabu"
// would replace the state of a sign-in already under way. A page still serves
// an early load, and the click still signs in.
func TestSpeculativeLoadsDoNothing(t *testing.T) {
	t.Setenv("NABUAUTH_CLIENT_ID", "nabugate")
	t.Setenv("NABUAUTH_CLIENT_SECRET", "a-client-secret")
	t.Setenv("NABU_CONSOLE_NABUAUTH_ADMINS", "owner@nabuxai.com")
	t.Setenv("NABU_PUBLIC_URL", "")
	if _, ok := web.Assets(); !ok {
		t.Skip("binary built without the web bundle")
	}
	store, err := adminstore.Open(filepath.Join(t.TempDir(), "admin.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := New(router.New(nil, nil, nil, nil, nil, nil, nil, discardLogger()), policy.New(nil, nil), usage.New(nil), nil, discardLogger())
	srv.SetAdminStore(store)
	h := srv.Handler()

	early := map[string]string{"Sec-Purpose": "prefetch;prerender"}
	for _, hdr := range []map[string]string{early, {"Sec-Purpose": "prefetch"}, {"Purpose": "prefetch"}, {"X-Moz": "prefetch"}, {"X-Purpose": "preview"}} {
		resp, body := get(t, h, "/api/nabu", hdr)
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("early GET /api/nabu with %v = %d, want 503", hdr, resp.StatusCode)
		}
		if c := resp.Header.Values("Set-Cookie"); len(c) != 0 || resp.Header.Get("Location") != "" || body != "" {
			t.Fatalf("early GET /api/nabu started a sign-in: cookies %v, location %q", c, resp.Header.Get("Location"))
		}
		if resp.Header.Get("Cache-Control") != "no-store" || !strings.Contains(resp.Header.Get("Vary"), "Sec-Purpose") {
			t.Fatalf("refusal headers = %v", resp.Header)
		}
	}

	// The click: the same request without the header does what it is for.
	resp, _ := get(t, h, "/api/nabu", nil)
	if resp.StatusCode/100 != 3 || len(resp.Header.Values("Set-Cookie")) == 0 {
		t.Fatalf("GET /api/nabu = %d with cookies %v; want the sign-in to start", resp.StatusCode, resp.Header.Values("Set-Cookie"))
	}

	// A navigation that is not a GET is refused whatever its address.
	for _, dest := range []string{"document", ""} {
		req := httptest.NewRequest(http.MethodPost, "/docs", nil)
		req.Header.Set("Sec-Purpose", "prefetch")
		if dest != "" {
			req.Header.Set("Sec-Fetch-Dest", dest)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("early POST navigation (dest %q) = %d, want 503", dest, rec.Code)
		}
	}

	// Only the load of a page itself is refused. A prerendered page sends the
	// same Sec-Purpose on everything it loads while hidden; its scripts and
	// its own calls to the API must pass, even to an address on instantNever.
	for _, dest := range []string{"document", "iframe", "frame"} {
		resp, _ := get(t, h, "/healthz", map[string]string{"Sec-Purpose": "prefetch;prerender", "Sec-Fetch-Dest": dest})
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("early %s load of /healthz = %d, want 503", dest, resp.StatusCode)
		}
	}
	for _, dest := range []string{"script", "style", "image", "font", "empty"} {
		resp, _ := get(t, h, "/healthz", map[string]string{"Sec-Purpose": "prefetch;prerender", "Sec-Fetch-Dest": dest})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /healthz (dest %s) from a prerendered page = %d, want 200", dest, resp.StatusCode)
		}
		req := httptest.NewRequest(http.MethodPost, "/docs", nil)
		req.Header.Set("Sec-Purpose", "prefetch;prerender")
		req.Header.Set("Sec-Fetch-Dest", dest)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusServiceUnavailable {
			t.Fatalf("POST (dest %s) from a prerendered page was refused", dest)
		}
	}

	// Pages are served to an early load as to a click.
	for _, p := range []string{"/", "/docs", "/en/docs", "/panel/plans", "/panel/login", "/admin/"} {
		resp, body := get(t, h, p, early)
		if resp.StatusCode != http.StatusOK || !strings.Contains(body, `<div id="root">`) {
			t.Fatalf("early GET %s = %d, want the page", p, resp.StatusCode)
		}
	}
}
