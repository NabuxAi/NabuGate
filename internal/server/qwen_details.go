package server

import (
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"nabugate/internal/router"
)

const qwenDetailLimit = 100
const qwenDetailTTL = 5 * time.Minute

type qwenDetail struct {
	Input   router.TraceText `json:"input"`
	Output  router.TraceText `json:"output"`
	Expires time.Time        `json:"expires"`
}

var traceRedactions = []*regexp.Regexp{
	regexp.MustCompile(`(?is)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(-----END [A-Z ]*PRIVATE KEY-----|$)`),
	regexp.MustCompile(`(?i)\b(?:bearer|basic)\s+[A-Za-z0-9._~+/=-]{8,}`),
	regexp.MustCompile(`(?i)\b(?:sk-[A-Za-z0-9_-]{12,}|AIza[A-Za-z0-9_-]{20,}|gh[pousr]_[A-Za-z0-9_]{12,}|xox[baprs]-[A-Za-z0-9-]{12,}|eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+)`),
	regexp.MustCompile(`(?im)^.*\b(?:password|passwd|secret|api[_ -]?key|access[_ -]?token|refresh[_ -]?token|authorization|cookie|private[_ -]?key)\b.*$`),
	regexp.MustCompile(`(?i)data:[^\s"<>]+;base64,[A-Za-z0-9+/=]+`),
	regexp.MustCompile(`[A-Za-z0-9_+/=-]{64,}`),
}

func redactTrace(t router.TraceText) router.TraceText {
	t.Text = strings.ToValidUTF8(t.Text, "")
	for _, r := range traceRedactions {
		t.Text = r.ReplaceAllString(t.Text, "[redacted]")
	}
	return t
}

func qwenContentAllowed(project string) bool {
	if project == "" || strings.HasPrefix(project, "(") {
		return false
	}
	for _, name := range strings.Split(os.Getenv("QWEN_TRACE_CONTENT_PROJECTS"), ",") {
		if strings.TrimSpace(name) == project {
			return true
		}
	}
	return false
}

// Access to textual details is intentionally separate from the fast metadata poll.
// A maximum of 100 recent captures, five-minute expiry, and no disk persistence.
func (l *qwenTraceLog) pruneDetails(now time.Time) {
	for id, d := range l.details {
		if !now.Before(d.Expires) {
			delete(l.details, id)
		}
	}
}
func (l *qwenTraceLog) putDetail(id uint64, input router.TraceText, now time.Time) {
	l.pruneDetails(now)
	if l.details == nil {
		l.details = make(map[uint64]qwenDetail)
	}
	if len(l.details) >= qwenDetailLimit {
		old := id
		for k := range l.details {
			if k < old {
				old = k
			}
		}
		delete(l.details, old)
	}
	l.details[id] = qwenDetail{Input: redactTrace(input), Expires: now.Add(qwenDetailTTL)}
}
func (l *qwenTraceLog) detail(id uint64, now time.Time) (qwenDetail, bool) {
	if l == nil {
		return qwenDetail{}, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pruneDetails(now)
	d, ok := l.details[id]
	return d, ok
}
func (s *Server) qwenRequestDetail(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid request ID")
		return
	}
	d, ok := s.qwenTraces.detail(id, time.Now())
	if !ok {
		writeError(w, http.StatusNotFound, "request details unavailable or expired")
		return
	}
	writeJSON(w, http.StatusOK, d)
}
