package policy

import (
	"strings"
	"testing"
)

// TestAdminOnlyForSimpleKeys guards the /v1/usage visibility rule: only the
// simple full-access api_keys are admins. A rich key that omits `project:` must
// NOT be treated as admin (that would leak every project's usage).
func TestAdminOnlyForSimpleKeys(t *testing.T) {
	e := New([]string{"admin_key"}, []KeyConfig{
		{Key: "scoped_key", Project: "crm", Allow: []string{"nabu-fast"}},
		{Key: "no_project_key", Allow: []string{"*"}}, // rich key, project omitted
	})

	cases := map[string]bool{
		"admin_key":      true,
		"scoped_key":     false,
		"no_project_key": false,
	}
	for key, wantAdmin := range cases {
		pol, ok := e.Lookup(key)
		if !ok {
			t.Fatalf("key %q not found", key)
		}
		if pol.Admin != wantAdmin {
			t.Errorf("key %q: Admin = %v, want %v", key, pol.Admin, wantAdmin)
		}
	}
}

func TestRichKeyKeepsItsProviderList(t *testing.T) {
	e := New(nil, []KeyConfig{{
		Key: "k", Project: "crm", Allow: []string{"*"}, Providers: []string{"openai"},
	}})
	pol, ok := e.Lookup("k")
	if !ok || len(pol.Providers) != 1 || pol.Providers[0] != "openai" {
		t.Fatalf("providers = %#v ok=%v", pol.Providers, ok)
	}
}

// TestKeyKnownByItsHash: a key given as key_sha256 works like one given by value,
// limits included, and the hash itself opens nothing.
func TestKeyKnownByItsHash(t *testing.T) {
	const secret = "correct-horse-battery-staple"
	const hash = "87cbebfeebc05f7c54ac9336c4b4bbec831227a641951a4bde7edd56020f8590"
	e := New(nil, []KeyConfig{{KeySHA256: " " + strings.ToUpper(hash) + "\n", Project: "clean", Allow: []string{"nabu-fast"}, RateLimit: 2}})
	if !e.Enabled() {
		t.Fatal("a hashed key alone must switch authentication on")
	}
	pol, ok := e.Lookup(secret)
	if !ok || pol.Admin || pol.Project != "clean" || !pol.Allows("nabu-fast") || pol.Allows("nabu-smart") {
		t.Fatalf("Lookup = %+v, %v", pol, ok)
	}
	for _, wrong := range []string{"", hash, strings.ToUpper(hash), secret + " "} {
		if _, ok := e.Lookup(wrong); ok {
			t.Errorf("%q was accepted", wrong)
		}
	}
	if !e.RateOK(secret) || !e.RateOK(secret) || e.RateOK(secret) {
		t.Error("the rate limit of a hashed key is not enforced")
	}
	if p := e.Projects(); len(p) != 1 || p[0] != "clean" {
		t.Errorf("Projects = %v", p)
	}
}

// TestEmptyKeysDisableAuth documents that blank keys are skipped, so an unset
// ${VAR} in api_keys can't become a usable empty-string token.
func TestEmptyKeysDisableAuth(t *testing.T) {
	e := New([]string{""}, []KeyConfig{{Key: ""}})
	if e.Enabled() {
		t.Error("Enabled() = true for all-blank keys, want false (no valid tokens)")
	}
}

// TestAllowsGlobsAndProviderWildcards covers both the existing flat-alias glob
// behavior and the provider-namespace grants used for passthrough models, where
// a model ID like "openai/gpt-5.5" is itself nested under the provider.
func TestAllowsGlobsAndProviderWildcards(t *testing.T) {
	cases := []struct {
		name    string
		allow   []string
		alias   string
		allowed bool
	}{
		{"empty allows all", nil, "parspack/openai/gpt-5.5", true},
		{"star allows all", []string{"*"}, "parspack/openai/gpt-5.5", true},
		{"flat glob matches", []string{"nabu-*"}, "nabu-fast", true},
		{"flat exact mismatch", []string{"nabu-fast"}, "nabu-smart", false},
		{"provider /* matches nested id", []string{"parspack/*"}, "parspack/openai/gpt-5.5", true},
		{"provider /* matches single segment", []string{"parspack/*"}, "parspack/grok", true},
		{"provider /** matches nested id", []string{"parspack/**"}, "parspack/openai/gpt-5.5", true},
		{"provider /* rejects other provider", []string{"parspack/*"}, "dahl/openai/gpt", false},
		{"provider /* rejects bare provider suffix", []string{"parspack/*"}, "parspackery/x", false},
		{"mixed list", []string{"nabu-fast", "parspack/*"}, "parspack/anthropic/claude-sonnet-4.6", true},
	}
	for _, c := range cases {
		p := Policy{Allow: c.allow}
		if got := p.Allows(c.alias); got != c.allowed {
			t.Errorf("%s: Allow=%v alias=%q -> %v, want %v", c.name, c.allow, c.alias, got, c.allowed)
		}
	}
}
