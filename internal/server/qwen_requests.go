package server

import (
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"nabugate/internal/provider"
	"nabugate/internal/router"
)

// A bounded, volatile attempt log. It is deliberately independent of billing
// so in-flight, failed and multi-step upstream calls are visible. The caller's
// authenticated project is the sole source of attribution.
type qwenTrace struct {
	ID           uint64     `json:"id"`
	Project      string     `json:"project"`
	Alias        string     `json:"alias"`
	Provider     string     `json:"provider"`
	Model        string     `json:"model"`
	Operation    string     `json:"operation,omitempty"`
	Kind         string     `json:"kind"`
	Stream       bool       `json:"stream"`
	Started      time.Time  `json:"started"`
	Finished     *time.Time `json:"finished,omitempty"`
	Status       string     `json:"status"`
	DurationMS   int64      `json:"duration_ms"`
	InputTokens  int        `json:"input_tokens"`
	OutputTokens int        `json:"output_tokens"`
	Estimated    bool       `json:"estimated"`
	HasDetails   bool       `json:"has_details"`
}

const qwenTraceLimit = 1000

type qwenTraceLog struct {
	mu        sync.Mutex
	next      uint64
	active    map[uint64]qwenTrace
	recent    []qwenTrace
	truncated uint64
	details   map[uint64]qwenDetail
}

func knownQwenOperation(raw string) string {
	// A fixed vocabulary, not a free-form logging channel for private text.
	switch strings.TrimSpace(raw) {
	case "menu-concierge", "workspace-assistant", "workspace-translation", "menu-translation", "menu-photo-import", "menu-voice-import", "menu-link-import", "theme-draft", "release-writing", "release-translation", "ui-translation", "chat", "translation", "summarization", "embedding", "vision", "coding", "classification", "tool-call":
		return strings.TrimSpace(raw)
	}
	return ""
}

func windowsProvider(name string) bool {
	var raw string
	switch name {
	case "ollama":
		raw = os.Getenv("OLLAMA_BASE_URL")
	case "zooey_ollama":
		raw = os.Getenv("ZOOEY_OLLAMA_BASE_URL")
	default:
		return false
	}
	monitor, ok := qwenMonitorURL(os.Getenv("QWEN_MONITOR_URL"))
	if !ok || raw == "" {
		return false
	}
	a, e := url.Parse(raw)
	b, _ := url.Parse(monitor)
	// This Windows monitor is paired with the dedicated private inference relay.
	// Same address is not enough for another arbitrary service on the host.
	return e == nil && a.Scheme == "http" && a.User == nil && a.Hostname() == b.Hostname() &&
		a.Port() == "18767" && strings.TrimRight(a.Path, "/") == "/v1" && a.RawQuery == "" && a.Fragment == ""
}

func traceLabel(s string) string {
	if len(s) > 160 {
		return s[:160]
	}
	return s
}

func (l *qwenTraceLog) begin(project, operation string, info router.AttemptInfo) func(provider.Usage, bool, router.TraceText) {
	l.mu.Lock()
	if l.active == nil {
		l.active = make(map[uint64]qwenTrace)
	}
	if len(l.active) >= qwenTraceLimit {
		l.truncated++
		l.mu.Unlock()
		return nil
	}
	l.next++
	id := l.next
	e := qwenTrace{ID: id, Project: traceLabel(project), Alias: traceLabel(info.Alias), Provider: info.Provider, Model: traceLabel(info.Model),
		Operation: operation, Kind: info.Kind, Stream: info.Stream, Started: time.Now(), Status: "running"}
	if info.CaptureContent {
		l.putDetail(id, info.Input, e.Started)
	}
	l.active[id] = e
	l.mu.Unlock()
	return func(u provider.Usage, ok bool, output router.TraceText) {
		l.mu.Lock()
		defer l.mu.Unlock()
		e, exists := l.active[id]
		if !exists {
			return
		}
		delete(l.active, id)
		now := time.Now()
		l.pruneDetails(now)
		if d, ok := l.details[id]; ok {
			d.Output = redactTrace(output)
			l.details[id] = d
		}
		e.Finished = &now
		e.DurationMS = now.Sub(e.Started).Milliseconds()
		e.Status = "failed"
		if ok {
			e.Status = "success"
		}
		e.InputTokens = u.PromptTokens
		e.OutputTokens = u.CompletionTokens
		e.Estimated = u.Estimated
		if len(l.recent) >= qwenTraceLimit {
			if l.recent[0].Finished != nil && now.Sub(*l.recent[0].Finished) <= 5*time.Minute {
				l.truncated++
			}
			copy(l.recent, l.recent[1:])
			l.recent = l.recent[:len(l.recent)-1]
		}
		l.recent = append(l.recent, e)
	}
}

func (s *Server) withQwenTrace(r *http.Request) *http.Request {
	if s.qwenTraces == nil || os.Getenv("QWEN_MONITOR_URL") == "" {
		return r
	}
	project := s.project(r)
	operation := knownQwenOperation(r.Header.Get("X-Nabu-Operation"))
	ctx := r.Context()
	if qwenContentAllowed(project) {
		ctx = router.WithTraceContent(ctx)
	}
	return r.WithContext(router.WithAttemptObserver(ctx, func(info router.AttemptInfo) func(provider.Usage, bool, router.TraceText) {
		if !windowsProvider(info.Provider) {
			return nil
		}
		return s.qwenTraces.begin(project, operation, info)
	}))
}

type qwenProjectStats struct {
	Project      string `json:"project"`
	Running      int    `json:"running"`
	Completed    int    `json:"completed"`
	Failed       int    `json:"failed"`
	InputTokens  int64  `json:"input_tokens"`
	OutputTokens int64  `json:"output_tokens"`
}

func (l *qwenTraceLog) snapshot(now time.Time) ([]qwenTrace, []qwenProjectStats, uint64) {
	rows := make([]qwenTrace, 0, 100)
	stats := make([]qwenProjectStats, 0)
	if l == nil {
		return rows, stats, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pruneDetails(now)
	byProject := map[string]*qwenProjectStats{}
	get := func(p string) *qwenProjectStats {
		if byProject[p] == nil {
			byProject[p] = &qwenProjectStats{Project: p}
		}
		return byProject[p]
	}
	for _, e := range l.active {
		e.DurationMS = now.Sub(e.Started).Milliseconds()
		_, e.HasDetails = l.details[e.ID]
		rows = append(rows, e)
		get(e.Project).Running++
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID > rows[j].ID })
	if len(rows) > 100 {
		rows = rows[:100]
	}
	cutoff := now.Add(-5 * time.Minute)
	for i := len(l.recent) - 1; i >= 0; i-- {
		e := l.recent[i]
		if e.Finished == nil || e.Finished.Before(cutoff) {
			break
		}
		p := get(e.Project)
		p.Completed++
		if e.Status == "failed" {
			p.Failed++
		}
		p.InputTokens += int64(e.InputTokens)
		p.OutputTokens += int64(e.OutputTokens)
		if len(rows) < 100 {
			_, e.HasDetails = l.details[e.ID]
			rows = append(rows, e)
		}
	}
	for _, p := range byProject {
		stats = append(stats, *p)
	}
	sort.Slice(stats, func(i, j int) bool {
		if stats[i].Completed+stats[i].Running == stats[j].Completed+stats[j].Running {
			return stats[i].Project < stats[j].Project
		}
		return stats[i].Completed+stats[i].Running > stats[j].Completed+stats[j].Running
	})
	return rows, stats, l.truncated
}

func (s *Server) qwenRequests(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	rows, stats, dropped := s.qwenTraces.snapshot(time.Now())
	writeJSON(w, http.StatusOK, map[string]any{"requests": rows, "projects": stats, "dropped": dropped, "volatile": true, "window_seconds": 300})
}
