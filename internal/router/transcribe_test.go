package router

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"nabugate/internal/config"
	"nabugate/internal/provider"
)

// transcriber records what it was asked and answers as told.
type transcriber struct {
	name  string
	text  string
	err   error
	calls *int
	audio *[]byte
}

func (t transcriber) Name() string { return t.name }
func (t transcriber) Chat(context.Context, provider.ChatRequest) (provider.ChatResponse, error) {
	return provider.ChatResponse{}, errors.New("not used")
}
func (t transcriber) Transcribe(_ context.Context, req provider.TranscriptionRequest) (provider.TranscriptionResponse, error) {
	if t.calls != nil {
		*t.calls++
	}
	if t.audio != nil {
		*t.audio = req.Audio
	}
	if t.err != nil {
		return provider.TranscriptionResponse{}, t.err
	}
	return provider.TranscriptionResponse{
		Text:     t.text,
		Language: "fa",
		Duration: 7,
		Segments: []provider.TranscriptionSegment{{ID: 0, Start: 0, End: 7, Text: t.text}},
	}, nil
}

// chatOnly supports no transcription at all.
type chatOnly struct{ name string }

func (c chatOnly) Name() string { return c.name }
func (c chatOnly) Chat(context.Context, provider.ChatRequest) (provider.ChatResponse, error) {
	return provider.ChatResponse{}, errors.New("not used")
}

func routeWith(primary config.Target, fallbacks ...config.Target) map[string]config.ModelRoute {
	return map[string]config.ModelRoute{"nabu-transcribe": {Primary: primary, Fallback: fallbacks}}
}

func TestTranscribeUsesPrimary(t *testing.T) {
	adapters := map[string]provider.Adapter{"a": transcriber{name: "a", text: "spoken words"}}
	r := New(adapters, nil, nil, nil, nil,
		routeWith(config.Target{Provider: "a", Model: "whisper-1"}), nil, discardLogger())

	res, err := r.Transcribe(context.Background(), "nabu-transcribe",
		provider.TranscriptionRequest{Audio: []byte("x"), Filename: "a.wav"})
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if res.Text != "spoken words" || res.Provider != "a" || res.Model != "whisper-1" {
		t.Errorf("got %+v", res)
	}
	if len(res.Segments) != 1 || res.Segments[0].End != 7 {
		t.Errorf("segments = %+v", res.Segments)
	}
}

func TestTranscribeFallsOverToTheNextVendor(t *testing.T) {
	var firstCalls, secondCalls int
	adapters := map[string]provider.Adapter{
		"down": transcriber{name: "down", err: errors.New("502"), calls: &firstCalls},
		"up":   transcriber{name: "up", text: "rescued", calls: &secondCalls},
	}
	r := New(adapters, nil, nil, nil, nil,
		routeWith(config.Target{Provider: "down", Model: "m1"},
			config.Target{Provider: "up", Model: "m2"}), nil, discardLogger())

	res, err := r.Transcribe(context.Background(), "nabu-transcribe",
		provider.TranscriptionRequest{Audio: []byte("x"), Filename: "a.wav"})
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if res.Text != "rescued" || res.Provider != "up" {
		t.Errorf("got %+v", res)
	}
	if firstCalls != 1 || secondCalls != 1 {
		t.Errorf("calls: first=%d second=%d", firstCalls, secondCalls)
	}
}

func TestTranscribeReplaysTheAudioToTheFallback(t *testing.T) {
	// The bytes are held across attempts on purpose: a fallback handed a
	// consumed stream could not retry at all.
	var seen []byte
	adapters := map[string]provider.Adapter{
		"down": transcriber{name: "down", err: errors.New("502")},
		"up":   transcriber{name: "up", text: "ok", audio: &seen},
	}
	r := New(adapters, nil, nil, nil, nil,
		routeWith(config.Target{Provider: "down", Model: "m1"},
			config.Target{Provider: "up", Model: "m2"}), nil, discardLogger())

	if _, err := r.Transcribe(context.Background(), "nabu-transcribe",
		provider.TranscriptionRequest{Audio: []byte("RIFFdata"), Filename: "a.wav"}); err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if string(seen) != "RIFFdata" {
		t.Errorf("fallback received %q", seen)
	}
}

func TestTranscribeSkipsAProviderThatCannotTranscribe(t *testing.T) {
	adapters := map[string]provider.Adapter{
		"chatonly": chatOnly{name: "chatonly"},
		"real":     transcriber{name: "real", text: "words"},
	}
	r := New(adapters, nil, nil, nil, nil,
		routeWith(config.Target{Provider: "chatonly", Model: "m1"},
			config.Target{Provider: "real", Model: "m2"}), nil, discardLogger())

	res, err := r.Transcribe(context.Background(), "nabu-transcribe",
		provider.TranscriptionRequest{Audio: []byte("x"), Filename: "a.wav"})
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if res.Provider != "real" {
		t.Errorf("provider = %s", res.Provider)
	}
}

func TestTranscribeUnknownAlias(t *testing.T) {
	r := New(map[string]provider.Adapter{}, nil, nil, nil, nil, nil, nil, discardLogger())
	_, err := r.Transcribe(context.Background(), "nope",
		provider.TranscriptionRequest{Audio: []byte("x")})
	if err == nil || !strings.Contains(err.Error(), "unknown transcription alias") {
		t.Fatalf("err = %v", err)
	}
}

func TestTranscribeAllTargetsFailedNamesTheAlias(t *testing.T) {
	adapters := map[string]provider.Adapter{
		"a": transcriber{name: "a", err: errors.New("boom")},
	}
	r := New(adapters, nil, nil, nil, nil,
		routeWith(config.Target{Provider: "a", Model: "m"}), nil, discardLogger())

	_, err := r.Transcribe(context.Background(), "nabu-transcribe",
		provider.TranscriptionRequest{Audio: []byte("x")})
	if err == nil || !strings.Contains(err.Error(), "all targets failed") {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(err.Error(), "nabu-transcribe") {
		t.Errorf("error should name the alias: %v", err)
	}
}

func TestTranscribeSkipsAMissingProvider(t *testing.T) {
	// A provider whose key env is empty is simply absent; the chain must
	// continue rather than fail on the gap.
	adapters := map[string]provider.Adapter{"present": transcriber{name: "present", text: "ok"}}
	r := New(adapters, nil, nil, nil, nil,
		routeWith(config.Target{Provider: "absent", Model: "m1"},
			config.Target{Provider: "present", Model: "m2"}), nil, discardLogger())

	res, err := r.Transcribe(context.Background(), "nabu-transcribe",
		provider.TranscriptionRequest{Audio: []byte("x")})
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if res.Provider != "present" {
		t.Errorf("provider = %s", res.Provider)
	}
}

// untimed is a transcriber that knows it returns no timestamps.
type untimed struct{ transcriber }

func (untimed) TranscribesUntimed(string) bool { return true }

// A caller that asked for timestamps is not served by the first rung that
// answers if that rung can only return bare text. It goes to the back, so it is
// still there when every engine that can time the words has failed.
func TestTranscribeTriesTimedEnginesFirstWhenTimestampsAreAsked(t *testing.T) {
	route := routeWith(config.Target{Provider: "flash", Model: "m1"},
		config.Target{Provider: "down", Model: "m2"},
		config.Target{Provider: "whisper", Model: "m3"})
	down := transcriber{name: "down", err: errors.New("502")}
	flash := untimed{transcriber{name: "flash", text: "bare"}}

	for _, tc := range []struct {
		name          string
		granularities []string
		whisper       transcriber
		want          string
	}{
		{"timestamps asked", []string{"segment"}, transcriber{name: "whisper", text: "timed"}, "whisper"},
		{"no timestamps asked", nil, transcriber{name: "whisper", text: "timed"}, "flash"},
		{"no timed engine left", []string{"segment"}, down, "flash"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := New(map[string]provider.Adapter{"flash": flash, "down": down, "whisper": tc.whisper},
				nil, nil, nil, nil, route, nil, discardLogger())
			res, err := r.Transcribe(context.Background(), "nabu-transcribe",
				provider.TranscriptionRequest{Audio: []byte("x"), Granularities: tc.granularities})
			if err != nil {
				t.Fatalf("Transcribe: %v", err)
			}
			if res.Provider != tc.want {
				t.Errorf("served by %s, want %s", res.Provider, tc.want)
			}
		})
	}
}

// The credential mode says whose key pays first. Sorting by timestamps may move
// a provider, but must not swap the two keys inside it or spend the gateway's
// key ahead of one the caller brought.
func TestTimedFirstOrder(t *testing.T) {
	flash := untimed{transcriber{name: "flash"}}
	on := func(label, model string, a provider.Adapter, caller bool) attempt {
		return attempt{Target: config.Target{Provider: label, Model: model}, label: label, adapter: a, caller: caller}
	}
	missing := on("missing", "none", nil, false)
	whisper := on("whisper", "whisper-1", transcriber{name: "whisper"}, false)
	scribe := on("scribe", "scribe_v2", transcriber{name: "scribe"}, false)
	scribe.TimedFirst = true
	own, gateway := on("own", "flash", flash, true), on("gateway", "flash", flash, false)
	own.Provider = gateway.Provider

	for _, tc := range []struct {
		name            string
		chosen, drained string
		in              []attempt
		want            string
	}{
		{"marked rung leads, bare text last", "", "", []attempt{gateway, missing, whisper, scribe}, "scribe missing whisper gateway"},
		{"no credit, no lead", "", "scribe", []attempt{gateway, whisper, scribe}, "whisper scribe gateway"},
		{"the console's choice stands", "whisper/whisper-1", "", []attempt{whisper, gateway, scribe}, "whisper scribe gateway"},
		{"own key first", "", "", []attempt{own, gateway, whisper, scribe}, "own whisper scribe gateway"},
		{"gateway key first", "", "", []attempt{gateway, own, whisper, scribe}, "whisper scribe gateway own"},
	} {
		r := &Router{}
		if tc.chosen != "" {
			r.settings = map[string]AliasSetting{"nabu-transcribe": {Primary: tc.chosen}}
		}
		if tc.drained != "" {
			r.drained = map[string]time.Time{tc.drained: time.Now()}
		}
		var order []string
		for _, a := range r.timedFirst("nabu-transcribe", tc.in) {
			order = append(order, a.label)
		}
		if got := strings.Join(order, " "); got != tc.want {
			t.Errorf("%s: order = %s, want %s", tc.name, got, tc.want)
		}
	}
}
