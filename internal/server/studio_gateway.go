package server

import (
	"net/http"
	"net/url"
	"strings"
)

const studioProjectHeader = "X-Nabu-Studio-Project"
const studioGatewayPrefix = "/api/studio/gateway"

// Only the fixed Studio endpoints are mounted. This is not a general proxy.
// They use the regular API handlers and identical project billing and limits.
func (s *Server) mountStudioGateway(mux *http.ServeMux) {
	for _, route := range []struct {
		method, path string
		handler      http.HandlerFunc
	}{
		{"GET", "/v1/models", s.handleModels},
		{"GET", "/v1/health", s.handleKeyHealth},
		{"GET", "/v1/agents", s.handleAgents},
		{"GET", "/v1/skills", s.handleSkills},
		{"GET", "/v1/templates", s.handleTemplates},
		{"POST", "/v1/templates/{name}/run", s.handleTemplateRun},
		{"POST", "/v1/chat/completions", s.handleChat},
		{"POST", "/v1/audio/transcriptions", s.handleTranscription},
	} {
		mux.Handle(route.method+" "+studioGatewayPrefix+route.path, s.studioGateway(route.handler))
	}
}

// Cookie-based inference requires a deliberate custom header, same-origin
// browser context, and a valid session. Do not add the header to CORS allowed
// request headers. Same-site (sibling domain) is not enough.
func studioSameOrigin(r *http.Request) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	if site != "" && site != "same-origin" {
		return false
	}
	origin := r.Header.Get("Origin")
	base := publicBase(r)
	if origin != "" {
		return strings.EqualFold(origin, base)
	}
	if ref := r.Referer(); ref != "" {
		u, err := url.Parse(ref)
		return err == nil && u.User == nil && strings.EqualFold(u.Scheme+"://"+u.Host, base)
	}
	return site == "same-origin"
}

func (s *Server) studioGateway(next http.HandlerFunc) http.Handler {
	return s.consoleAuth(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !studioSameOrigin(r) || r.Header.Get("Authorization") != "" {
			writeError(w, http.StatusForbidden, "Studio requires a same-origin console session")
			return
		}
		name, err := url.PathUnescape(r.Header.Get(studioProjectHeader))
		if err != nil || strings.TrimSpace(name) == "" || len(name) > 1024 {
			writeError(w, http.StatusBadRequest, "select a Studio project")
			return
		}
		t, ok := s.admin.StudioTokenForOwner(studioOwner(r), name)
		if !ok {
			writeError(w, http.StatusNotFound, "project not found or disabled")
			return
		}
		// Use the canonical API path for metering, tracing and handler semantics.
		// Clone retains the ServeMux path values (e.g. template name).
		req := r.Clone(r.Context())
		req.URL.Path = strings.TrimPrefix(r.URL.Path, studioGatewayPrefix)
		req.URL.RawPath = ""
		req.RequestURI = req.URL.RequestURI()
		s.serveAuthorized(w, req, maxRequestBytes, next, &t)
	})
}
