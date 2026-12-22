package router

import (
	"context"
	"encoding/json"
	"nabugate/internal/config"
	"nabugate/internal/provider"
	"testing"
)

func TestAdaptivePreferenceAndCapability(t *testing.T) {
	plain := provider.ChatRequest{Messages: []provider.Message{{Role: "user", Content: "Hello"}}}
	complex := provider.ChatRequest{Messages: []provider.Message{{Role: "user", Content: "Analyze the JSON and calculate the answer"}}}
	vision := provider.ChatRequest{Raw: map[string]json.RawMessage{"messages": json.RawMessage(`[{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://example.test/image.png"}}]}]`)}}
	tools := provider.ChatRequest{Raw: map[string]json.RawMessage{"tools": json.RawMessage(`[{"type":"function"}]`)}}
	for _, v := range []struct {
		alias string
		req   provider.ChatRequest
		p     RoutingPreferences
		want  string
	}{
		{"nabu-auto", plain, RoutingPreferences{}, "nabu-speed"},
		{"nabu-auto", complex, RoutingPreferences{}, "nabu-quality"},
		{"nabu-auto", complex, RoutingPreferences{Profile: "speed"}, "nabu-balanced"},
		{"nabu-auto", plain, RoutingPreferences{Profile: "speed", Importance: "high"}, "nabu-quality"},
		{"nabu-auto", plain, RoutingPreferences{Profile: "quality"}, "nabu-quality"},
		{"nabu-auto", vision, RoutingPreferences{Profile: "speed"}, "nabu-vision-free"},
		{"nabu-smart", tools, RoutingPreferences{Profile: "speed"}, "nabu-smart"},
		{"parspack/explicit-model", complex, RoutingPreferences{Profile: "speed"}, "parspack/explicit-model"},
	} {
		if got := adaptiveAlias(v.alias, v.req, v.p); got != v.want {
			t.Errorf("%s/%+v got %s want %s", v.alias, v.p, got, v.want)
		}
	}
}

func TestAdaptiveRespectsProviderPolicy(t *testing.T) {
	adapters := map[string]provider.Adapter{
		"local": fakeAdapter{name: "local", resp: provider.ChatResponse{Content: "local"}},
		"cloud": fakeAdapter{name: "cloud", resp: provider.ChatResponse{Content: "cloud"}},
	}
	routes := map[string]config.ModelRoute{
		"nabu-auto":  {Primary: config.Target{Provider: "cloud", Model: "c"}},
		"nabu-speed": {Primary: config.Target{Provider: "local", Model: "q"}},
		"pinned":     {Primary: config.Target{Provider: "local", Model: "q"}},
	}
	r := New(adapters, routes, nil, nil, nil, nil, nil, discardLogger())
	ctx := context.WithValue(context.Background(), AllowedProvidersCtxKey{}, []string{"cloud"})
	res, err := r.Chat(ctx, "nabu-auto", provider.ChatRequest{Messages: []provider.Message{{Role: "user", Content: "hi"}}})
	if err != nil || res.Provider != "cloud" {
		t.Fatalf("allowed fallback: %+v %v", res, err)
	}
	if _, err := r.Chat(ctx, "pinned", provider.ChatRequest{}); err == nil {
		t.Fatal("forbidden provider executed")
	}
}
