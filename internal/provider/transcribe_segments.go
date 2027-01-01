package provider

import "strings"

// --- Words into segments ---
//
// Vendors that are not whisper time words, not segments, so the adapter has to
// group them. One segment per speaker turn is not enough: a recording of one
// person is a single turn, and a single segment over thirty minutes tells the
// caller nothing about when anything was said.

const (
	// maxSegmentSeconds is the longest stretch one segment may cover. It is the
	// precision of a citation when the transcript has no punctuation to break on.
	maxSegmentSeconds = 15.0
	// segmentPauseSeconds is a silence long enough to end a line of speech.
	segmentPauseSeconds = 1.0
)

// timedWord is one word as a vendor timed it. Speaker is empty when the vendor
// did not say who was talking.
type timedWord struct {
	Text       string
	Start, End float64 // seconds
	Speaker    string
}

// segmentsFromWords groups words into lines of speech. A line ends when the
// speaker changes, a sentence ends, the talking stops, or it has run long enough.
func segmentsFromWords(words []timedWord) []TranscriptionSegment {
	var (
		segs    []TranscriptionSegment
		cur     *TranscriptionSegment
		speaker string
		ended   bool // the last word closed a sentence
	)
	for _, w := range words {
		text := strings.TrimSpace(w.Text)
		if text == "" {
			continue
		}
		if cur == nil || ended || w.Speaker != speaker ||
			w.Start-cur.End >= segmentPauseSeconds || w.End-cur.Start > maxSegmentSeconds {
			start := w.Start
			// A vendor sometimes places a word far before its neighbours.
			// Order is the more reliable of the two, so keep to it.
			if cur != nil && start < cur.Start {
				start = cur.End
			}
			segs = append(segs, TranscriptionSegment{ID: len(segs), Start: start, End: max(start, w.End), Text: text})
			cur = &segs[len(segs)-1]
			speaker = w.Speaker
		} else {
			cur.Text += " " + text
			cur.End = max(cur.End, w.End)
		}
		ended = endsSentence(text)
	}
	return segs
}

// wordsOf is the same timing in the shape a word-level caller reads.
func wordsOf(words []timedWord) []TranscriptionWord {
	var out []TranscriptionWord
	for _, w := range words {
		if text := strings.TrimSpace(w.Text); text != "" {
			out = append(out, TranscriptionWord{Word: text, Start: w.Start, End: w.End})
		}
	}
	return out
}

// endsSentence covers Latin, Persian/Arabic, Devanagari and CJK full stops.
func endsSentence(word string) bool {
	word = strings.TrimRight(word, `"'»”’)]`)
	for _, mark := range []string{".", "!", "?", "…", "؟", "۔", "।", "。", "！", "？"} {
		if strings.HasSuffix(word, mark) {
			return true
		}
	}
	return false
}
