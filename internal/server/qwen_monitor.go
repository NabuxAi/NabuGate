package server

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// The telemetry source is configured by the operator, never by an API caller.
// Only private or loopback IP addresses are accepted; redirects and ambient
// HTTP proxies are disabled. The fixed read-only path cannot proxy other URLs.
var qwenMonitorClient = &http.Client{
	Timeout: 4 * time.Second,
	Transport: &http.Transport{
		DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
	},
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type qwenMonitorGPU struct {
	Name  string   `json:"name"`
	Util  *float64 `json:"util"`
	Used  *float64 `json:"used"`
	Total *float64 `json:"total"`
	Temp  *float64 `json:"temp"`
	Power *float64 `json:"power"`
}

type qwenMonitorModel struct {
	Name          string `json:"name"`
	Size          *int64 `json:"size"`
	SizeVRAM      *int64 `json:"size_vram"`
	ContextLength *int64 `json:"context_length"`
}

type qwenMonitorRequest struct {
	T        float64  `json:"t"`
	Status   int      `json:"status"`
	Seconds  *float64 `json:"seconds"`
	Endpoint string   `json:"endpoint"`
}

type qwenMonitorSample struct {
	T    float64  `json:"t"`
	GPU  *float64 `json:"gpu"`
	VRAM *float64 `json:"vram"`
	RPM  *int64   `json:"rpm"`
}

// The explicit schema excludes unknown upstream fields (including any prompt,
// credentials, or log text). Only numeric telemetry and model names cross it.
type qwenMonitorSnapshot struct {
	T      float64         `json:"t"`
	GPU    *qwenMonitorGPU `json:"gpu"`
	Ollama struct {
		Online bool               `json:"online"`
		Models []qwenMonitorModel `json:"models"`
	} `json:"ollama"`
	Requests struct {
		Available  bool                 `json:"available"`
		RPM        *int64               `json:"rpm"`
		Success60  *int64               `json:"success60"`
		Errors60   *int64               `json:"errors60"`
		Requests5M *int64               `json:"requests5m"`
		Mean60     *float64             `json:"mean60"`
		Recent     []qwenMonitorRequest `json:"recent"`
	} `json:"requests"`
	History []qwenMonitorSample `json:"history"`
}

func qwenMonitorURL(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "http" || u.User != nil || u.Port() == "" ||
		u.RawQuery != "" || u.Fragment != "" || u.Path != "/api/status" || u.RawPath != "" {
		return "", false
	}
	ip := net.ParseIP(u.Hostname())
	if ip == nil || (!ip.IsPrivate() && !ip.IsLoopback()) {
		return "", false
	}
	return u.String(), true
}

func (s *Server) qwenMonitor(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	endpoint, ok := qwenMonitorURL(os.Getenv("QWEN_MONITOR_URL"))
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Qwen telemetry source is not configured")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, endpoint, nil)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Qwen telemetry is unavailable")
		return
	}
	resp, err := qwenMonitorClient.Do(req)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Windows Qwen telemetry is unavailable")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		writeError(w, http.StatusServiceUnavailable, "Windows Qwen telemetry is unavailable")
		return
	}
	const max = 128 * 1024
	body, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	var snapshot qwenMonitorSnapshot
	if err != nil || len(body) > max || json.Unmarshal(body, &snapshot) != nil || snapshot.T <= 0 {
		writeError(w, http.StatusBadGateway, "Invalid Qwen telemetry")
		return
	}
	if len(snapshot.History) > 150 {
		snapshot.History = snapshot.History[len(snapshot.History)-150:]
	}
	if len(snapshot.Requests.Recent) > 12 {
		snapshot.Requests.Recent = snapshot.Requests.Recent[:12]
	}
	if len(snapshot.Ollama.Models) > 20 {
		snapshot.Ollama.Models = snapshot.Ollama.Models[:20]
	}
	// Request paths are limited to the known inference APIs.
	for i := range snapshot.Requests.Recent {
		switch snapshot.Requests.Recent[i].Endpoint {
		case "/v1/chat/completions", "/api/chat", "/api/generate", "/v1/completions", "/v1/responses":
		default:
			snapshot.Requests.Recent[i].Endpoint = "other"
		}
	}
	writeJSON(w, http.StatusOK, snapshot)
}
