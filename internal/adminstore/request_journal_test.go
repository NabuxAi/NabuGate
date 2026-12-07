package adminstore

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRequestHistorySurvivesRestartAndTornLine(t *testing.T) {
	p := filepath.Join(t.TempDir(), "requests.jsonl")
	l, err := OpenRequestLog(p, 10)
	if err != nil {
		t.Fatal(err)
	}
	l.Add(RequestEntry{Project: "first", Model: "qwen", Tokens: 42})
	l.Add(RequestEntry{Project: "other", Model: "gemini", Tokens: 10})
	l2, err := OpenRequestLog(p, 10)
	if err != nil {
		t.Fatal(err)
	}
	rows := l2.Recent(map[string]bool{"first": true}, 10)
	if len(rows) != 1 || rows[0].Tokens != 42 || !l2.Persistent() {
		t.Fatal(rows)
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("{broken")
	f.Close()
	l3, err := OpenRequestLog(p, 10)
	if err != nil || len(l3.Recent(nil, 10)) != 2 {
		t.Fatal(err)
	}
	l3.Add(RequestEntry{Project: "third", Tokens: 99})
	l4, err := OpenRequestLog(p, 10)
	if err != nil || len(l4.Recent(nil, 10)) != 3 || l4.Recent(nil, 10)[0].Tokens != 99 {
		t.Fatal("valid record after torn tail was lost", err)
	}
}
func TestBoundedJournalRotation(t *testing.T) {
	p := filepath.Join(t.TempDir(), "test.jsonl")
	j, err := OpenJournal(p, 64, func([]byte) {})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		if err = j.Append(map[string]int{"n": i}); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	_, err = OpenJournal(p, 64, func(b []byte) { n++ })
	if err != nil || n == 0 || n >= 20 {
		t.Fatal(n, err)
	}
	for _, name := range []string{p, p + ".old"} {
		st, e := os.Stat(name)
		if e != nil || st.Size() > 64 {
			t.Fatal(name, e)
		}
	}
}
