package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"nabugate/internal/config"
	"nabugate/internal/policy"
	"nabugate/internal/provider"
	"nabugate/internal/router"
	"nabugate/internal/usage"
)

// The home page's price table is what a new account pays: the first rung that
// serves without approval, from the billing table, with nothing about routing.
func TestPublicPricesListWhatANewAccountPays(t *testing.T) {
	adapters := map[string]provider.Adapter{
		"open": provider.NewOpenAIAdapter("open", "http://open.invalid", "k", nil),
		"held": provider.NewOpenAIAdapter("held", "http://held.invalid", "k", nil),
	}
	models := map[string]config.ModelRoute{
		"claude-a": {
			Primary:  config.Target{Provider: "open", Model: "a"},
			Fallback: []config.Target{{Provider: "open", Model: "b"}},
		},
		// The held-back provider answers first, but not for a new account.
		"behind-approval": {
			Primary:  config.Target{Provider: "held", Model: "a"},
			Fallback: []config.Target{{Provider: "open", Model: "b"}},
		},
		"only-held": {Primary: config.Target{Provider: "held", Model: "a"}},
		"no-key":    {Primary: config.Target{Provider: "absent", Model: "a"}},
		"our-own":   {Primary: config.Target{Provider: "open", Model: "free"}},
		"unpriced":  {Primary: config.Target{Provider: "open", Model: "unknown"}},
	}
	embeddings := map[string]config.ModelRoute{"embed": {Primary: config.Target{Provider: "open", Model: "a"}}}
	r := router.New(adapters, models, nil, nil, nil, embeddings, nil, discardLogger())
	tracker := usage.New(map[string]usage.Price{
		"open/a": {Input: 4, Output: 20}, "open/b": {Input: 2, Output: 10},
		"held/a": {Input: 9, Output: 9}, "open/free": {},
	})
	s := New(r, policy.New(nil, nil), tracker, nil, discardLogger())
	s.SetProviderMetas(map[string]config.ProviderMeta{"held": {Access: "request"}})

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/prices", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	var got []publicPrice
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	want := []publicPrice{{Model: "behind-approval", Input: 2, Output: 10}, {Model: "claude-a", Input: 4, Output: 20}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("prices = %+v, want %+v", got, want)
	}
	if strings.Contains(body, "provider") || strings.Contains(body, "open") {
		t.Errorf("the public list names a provider: %s", body)
	}
}

// A row is an offer to call that name. An alias that spells a model and is
// answered by another here (its vendor's key is missing, or the console put a
// fallback first) is left out rather than sold as the model it is not.
func TestPublicPricesLeaveOutANameAnotherModelAnswers(t *testing.T) {
	adapters := map[string]provider.Adapter{
		"open": provider.NewOpenAIAdapter("open", "http://open.invalid", "k", nil),
	}
	sonnet := config.Target{Provider: "open", Model: "anthropic/claude-sonnet-5"}
	absent := func(model string) config.ModelRoute {
		return config.ModelRoute{Primary: config.Target{Provider: "absent", Model: model}, Fallback: []config.Target{sonnet}}
	}
	models := map[string]config.ModelRoute{
		"claude-opus-5-5":    absent("claude-opus-5-5"),
		"claude-sonnet-5-5":  absent("claude-sonnet-5-5"),
		"nabu-claude-haiku":  absent("claude-haiku-5-5"),
		"nabu-claude-sonnet": absent("claude-sonnet-5-5"), // any Sonnet
		"nabu-claude":        absent("claude-opus-5-5"),   // any Claude
		"nabu-fast":          absent("gemini-3-flash"),    // no model at all
		"claude-sonnet-5":    {Primary: sonnet},
		"claude-reordered": {
			Primary:  config.Target{Provider: "open", Model: "claude-reordered"},
			Fallback: []config.Target{sonnet},
		},
	}
	r := router.New(adapters, models, nil, nil, nil, nil, nil, discardLogger())
	r.SetAliasSettings(map[string]router.AliasSetting{"claude-reordered": {Primary: router.RungKey(sonnet)}})
	price := usage.Price{Input: 2, Output: 10}
	tracker := usage.New(map[string]usage.Price{"claude-sonnet-5": price, "claude-reordered": price})
	s := New(r, policy.New(nil, nil), tracker, nil, discardLogger())

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/prices", nil))
	var rows []publicPrice
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, row := range rows {
		got = append(got, row.Model)
	}
	want := []string{"claude-sonnet-5", "nabu-claude", "nabu-claude-sonnet", "nabu-fast"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("listed %v, want %v", got, want)
	}
}
