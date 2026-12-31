package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// One person talking for minutes is one speaker turn. Returned as one segment
// it carries a single timestamp for the whole recording, so a caller asked to
// cite a moment can only cite "somewhere in these thirty minutes".
func TestSegmentsFromWordsBreaksALongTurn(t *testing.T) {
	var words []timedWord
	for i := 0; i < 600; i++ { // five minutes, one speaker, no punctuation
		at := float64(i) * 0.5
		words = append(words, timedWord{Text: fmt.Sprintf("w%d", i), Start: at, End: at + 0.4, Speaker: "s1"})
	}
	segs := segmentsFromWords(words)

	if len(segs) < 20 {
		t.Fatalf("segments = %d for five minutes of one speaker", len(segs))
	}
	var got []string
	for i, s := range segs {
		if s.ID != i {
			t.Errorf("segment %d has id %d", i, s.ID)
		}
		if s.End-s.Start > maxSegmentSeconds {
			t.Errorf("segment %d lasts %.1fs: %+v", i, s.End-s.Start, s)
		}
		got = append(got, strings.Fields(s.Text)...)
	}
	if len(got) != len(words) || got[0] != "w0" || got[599] != "w599" {
		t.Errorf("%d words survived, want all %d in order", len(got), len(words))
	}
}

func TestSegmentsFromWordsBreaksWhereSpeechDoes(t *testing.T) {
	segs := segmentsFromWords([]timedWord{
		{Text: "سلام", Start: 0, End: 0.4},
		{Text: "خوبی؟", Start: 0.4, End: 0.9}, // a sentence ends
		{Text: "بله", Start: 1.0, End: 1.3},
		{Text: "ممنون", Start: 4.0, End: 4.5}, // after a silence
		{Text: "  ", Start: 4.5, End: 4.6},    // not a word
		{Text: "ok", Start: 4.6, End: 4.8, Speaker: "s2"},
	})
	want := []TranscriptionSegment{
		{ID: 0, Start: 0, End: 0.9, Text: "سلام خوبی؟"},
		{ID: 1, Start: 1.0, End: 1.3, Text: "بله"},
		{ID: 2, Start: 4.0, End: 4.5, Text: "ممنون"},
		{ID: 3, Start: 4.6, End: 4.8, Text: "ok"},
	}
	if fmt.Sprint(segs) != fmt.Sprint(want) {
		t.Errorf("segments = %+v\nwant       %+v", segs, want)
	}
}

// gemini-3.5-transcribe has been reported placing a few words about a thousand
// seconds before their neighbours. Such a word must not drag its segment there.
func TestSegmentsFromWordsNeverRunBackwards(t *testing.T) {
	segs := segmentsFromWords([]timedWord{
		{Text: "one.", Start: 1200, End: 1201},
		{Text: "two", Start: 200, End: 200.5},
		{Text: "three", Start: 1201.5, End: 1202},
	})
	if len(segs) != 2 || segs[1].Start < 1201 || segs[1].End != 1202 {
		t.Errorf("segments = %+v", segs)
	}
}

// The recordings ReelMind indexes are mostly one voice, and Scribe served most
// of them: every one came back as a single segment while the word timings sat
// unused in the same response.
func TestElevenLabsSplitsASingleSpeaker(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"language_code":"fas","text":"یک دو. سه","words":[
			{"text":"یک","start":0,"end":0.4,"type":"word","speaker_id":"speaker_0"},
			{"text":"دو.","start":0.5,"end":0.9,"type":"word","speaker_id":"speaker_0"},
			{"text":"سه","start":30,"end":30.4,"type":"word","speaker_id":"speaker_0"}]}`)
	}))
	defer srv.Close()

	out, err := NewElevenLabsAdapter("elevenlabs", srv.URL, "k").Transcribe(context.Background(), TranscriptionRequest{
		Model: "scribe_v2", Audio: []byte("x"), Filename: "a.mp3", Granularities: []string{"segment"},
	})
	if err != nil {
		t.Fatalf("transcribe: %v", err)
	}
	if len(out.Segments) != 2 || out.Segments[0].End != 0.9 || out.Segments[1].Start != 30 {
		t.Errorf("segments = %+v", out.Segments)
	}
}

// Every OpenAI-wire upstream reads the container from the extension and none
// of them lists .opus, though the bytes are the Ogg they do accept.
func TestOggOpusIsUploadedUnderANameUpstreamsAccept(t *testing.T) {
	var name string
	a, done := newTranscribeServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, name, _ = parseUpload(t, r)
		_ = json.NewEncoder(w).Encode(map[string]any{"text": "ok"})
	})
	defer done()

	for _, tc := range []struct{ file, audio, want string }{
		{"123.speech.opus", "OggS\x00rest", "123.speech.ogg"},
		{"LOUD.OPUS", "OggS\x00rest", "LOUD.ogg"},
		{"a.opus", "not an ogg container", "a.opus"}, // renaming it would be a lie
		{"a.mp3", "OggS\x00rest", "a.mp3"},
	} {
		if _, err := a.Transcribe(context.Background(), TranscriptionRequest{
			Model: "whisper-1", Audio: []byte(tc.audio), Filename: tc.file,
		}); err != nil {
			t.Fatalf("transcribe %s: %v", tc.file, err)
		}
		if name != tc.want {
			t.Errorf("%s uploaded as %q, want %q", tc.file, name, tc.want)
		}
	}
}

func TestAdaptersNameTheModelsThatCannotTime(t *testing.T) {
	jsonOnly := NewOpenAIAdapter("openai-transcribe", "http://x", "k", nil)
	jsonOnly.SetTranscribeFormat("json")
	verbose := NewOpenAIAdapter("openai", "http://x", "k", nil)
	gemini := NewGeminiAdapter("gemini", "http://x", "k")

	for _, tc := range []struct {
		a     UntimedTranscriber
		model string
		want  bool
	}{
		{gemini, "gemini-3.5-flash", true},
		{gemini, "gemini-3.5-transcribe", false},
		{jsonOnly, "gpt-4o-transcribe", true},
		{verbose, "whisper-1", false},
	} {
		if got := tc.a.TranscribesUntimed(tc.model); got != tc.want {
			t.Errorf("%s: TranscribesUntimed = %v, want %v", tc.model, got, tc.want)
		}
	}
}
