package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

// Pages that open the moment they are clicked, from the browser alone:
//
//   - Speculation Rules: while the pointer rests on a link (or a finger presses
//     it), the browser loads the next page in the background, so the click
//     shows a page that is already there.
//   - View Transitions: the old page crossfades into the new one instead of
//     blanking between them. The crossfade is a static <style> in
//     web/index.html; the rules are written in here, from the lists below,
//     because the server reads the same lists to refuse what the browser must
//     never load early.
//
// Both are hints. A browser that knows neither navigates exactly as before.
//
// Every page of the site is one document, index.html, so newStaticSite writes
// the rules into it once and every shell the server sends carries them: the
// public pages, the console under /admin and /panel, and the 404 shell.

// instantNever are addresses no page may load early, as URL patterns (`*` is
// any run of characters, slashes included; the query string is ignored).
//
// A GET on these does something or is not a page. /api/nabu starts single
// sign-on: it sets the flow cookie and hands the browser to NabuAuth, and a
// second start replaces the first one's state, so a pointer resting on "Sign
// in with Nabu" would break the sign-in it was about to make. /api/usage/export
// is a CSV download. /healthz, linked from the landing footer, is a JSON
// status. The rest are the API itself.
var instantNever = []string{
	// Sign-in handshakes, the console API, downloads, the public demo.
	"/api/*", "/admin/api/*",
	// The gateway's own API: OpenAI-wire, live websocket, vendor passthrough.
	"/v1/*", "/elevenlabs/*", "/mcp", "/mcp/*", "/.well-known/*",
	// Not pages.
	"/healthz", "/*.txt", "/*.xml", "/*.json", "/*.csv", "/*.pdf", "/*.zip",
}

// instantConsole is the signed-in console. Its screens do things when they
// open — every screen that offers payment settles pending invoices on load
// (POST /api/me/payments/settle) — so a page rendered in the background while
// a pointer crossed a pricing card on its way elsewhere would do that for
// nobody. The console's own navigation is client-side and never asks the
// browser; for the plain links into it from the public pages (sign in, plans),
// only the document is fetched, and only once the link is pressed: a click
// already under way. Its scripts run after the click, as they always did.
var instantConsole = []string{"/admin", "/admin/*", "/panel", "/panel/*"}

// instantSkip are links the rules leave alone whatever their address: one that
// opens elsewhere, downloads, or jumps within the page (the docs' table of
// contents, the landing page's sections). data-no-prefetch is the way out for
// a link, or for everything inside an element that carries it.
var instantSkip = []string{
	`[data-no-prefetch]`, `[data-no-prefetch] *`,
	`[download]`, `[target]:not([target="_self"])`, `[rel~="nofollow"]`,
	`[href^="#"]`,
}

// speculationRules is the JSON a <script type="speculationrules"> holds.
// Relative patterns resolve against the page itself: this origin only. The
// public pages (home and docs, in every language) are pure reads and are
// rendered ahead while the pointer rests on a link; the console is fetched on
// a press only (see instantConsole).
func speculationRules() []byte {
	type obj = map[string]any
	skip := obj{"not": obj{"selector_matches": instantSkip}}
	never := obj{"not": obj{"href_matches": instantNever}}
	rules := obj{
		"prerender": []any{obj{
			"source": "document",
			"where": obj{"and": []any{
				obj{"href_matches": "/*"},
				never,
				obj{"not": obj{"href_matches": instantConsole}},
				skip,
			}},
			"eagerness": "moderate",
		}},
		"prefetch": []any{obj{
			"source": "document",
			"where": obj{"and": []any{
				obj{"href_matches": instantConsole},
				never,
				skip,
			}},
			"eagerness": "conservative",
		}},
	}
	// encoding/json escapes <, > and & in strings, so nothing in the lists can
	// close the script element early.
	js, err := json.Marshal(rules)
	if err != nil {
		panic(err) // static data: a failure here is a programming error
	}
	return js
}

// withInstantPages writes the speculation rules into the app shell, just
// before </head>. A shell without a head (a test fixture) is left as it is.
func withInstantPages(shell []byte) []byte {
	i := bytes.LastIndex(shell, []byte("</head>"))
	if i < 0 || bytes.Contains(shell, []byte(`type="speculationrules"`)) {
		return shell
	}
	tag := `<script type="speculationrules">` + string(speculationRules()) + "</script>\n  "
	out := make([]byte, 0, len(shell)+len(tag))
	out = append(out, shell[:i]...)
	out = append(out, tag...)
	return append(out, shell[i:]...)
}

// isSpeculative reports whether nobody has clicked yet: the browser is loading
// this in case they do. Chrome says so in Sec-Purpose ("prefetch", or
// "prefetch;prerender" when it renders the page too); older browsers in Purpose
// or X-Moz, Safari's link previews in X-Purpose. Such a request is never a
// visit or a click.
func isSpeculative(r *http.Request) bool {
	for _, h := range []string{"Sec-Purpose", "Purpose", "X-Moz", "X-Purpose"} {
		v := strings.ToLower(strings.TrimSpace(r.Header.Get(h)))
		if strings.HasPrefix(v, "prefetch") || strings.HasPrefix(v, "prerender") || strings.HasPrefix(v, "preview") {
			return true
		}
	}
	return false
}

// instantNeverRe is instantNever compiled the way the browser reads it.
var instantNeverRe = func() *regexp.Regexp {
	parts := make([]string, len(instantNever))
	for i, p := range instantNever {
		parts[i] = strings.ReplaceAll(regexp.QuoteMeta(p), `\*`, `.*`)
	}
	return regexp.MustCompile(`^(?:` + strings.Join(parts, "|") + `)$`)
}()

// isPageLoad reports whether a request loads a page rather than something a
// page loads. A browser too old to send Sec-Fetch-Dest counts as a page load:
// the safe side.
func isPageLoad(r *http.Request) bool {
	switch strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Dest"))) {
	case "document", "iframe", "frame", "":
		return true
	}
	return false
}

// refusesSpeculative reports whether the early load of a page has to wait for
// the click: a page on instantNever, and a navigation that is not a GET.
//
// Only the page itself. A prerendered page sends the same Sec-Purpose on
// every request it makes while hidden — its scripts, styles and images, and
// its own reads and writes to /api — and refusing those would show the reader
// a broken page on the click. Which pages may run early is the rules' call.
func refusesSpeculative(r *http.Request) bool {
	if !isSpeculative(r) || !isPageLoad(r) {
		return false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return true
	}
	return instantNeverRe.MatchString(r.URL.Path)
}

// refuseSpeculative is the server's half: the rules leave those addresses out,
// and this refuses them anyway when a load is early — a link the rules did not
// foresee, another browser's prefetch, a rule an old cached page still carries.
// It answers before anything else runs, so no cookie is set and nothing is
// counted. 503, not a 2xx: the browser drops a failed early load and the click
// makes the real request, whereas a prefetched 204 would be used for the
// navigation and go nowhere.
func refuseSpeculative(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if refusesSpeculative(r) {
			h := w.Header()
			h.Set("Cache-Control", "no-store")
			h.Add("Vary", "Sec-Purpose")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		next.ServeHTTP(w, r)
	})
}
