package server

import (
	"context"
	"encoding/json"
	"nabugate/internal/mcpclient"
	"net/http"
	"time"
)

func (s *Server) WithRemoteMCP(servers map[string]mcpclient.Server) *Server {
	s.remoteMCP = servers
	return s
}
func (s *Server) remoteClient(w http.ResponseWriter, r *http.Request) (*mcpclient.Client, bool) {
	name := r.PathValue("server")
	if !s.aliasAllowed(w, r, "nabu-mcp-"+name) {
		return nil, false
	}
	cfg, ok := s.remoteMCP[name]
	if !ok {
		writeError(w, 404, "MCP server is not configured")
		return nil, false
	}
	client, err := mcpclient.New(cfg, r.Header.Get("X-Nabu-MCP-Token"))
	if err != nil {
		writeError(w, 400, err.Error())
		return nil, false
	}
	return client, true
}
func (s *Server) remoteMCPTools(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	c, ok := s.remoteClient(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := c.Initialize(ctx); err != nil {
		writeError(w, 502, err.Error())
		return
	}
	defer c.Close(ctx)
	tools, err := c.ListReadTools(ctx)
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"tools": tools})
}
func (s *Server) remoteMCPCall(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&in) != nil || in.Name == "" {
		writeError(w, 400, "invalid MCP call")
		return
	}
	// History access is explicitly scoped to a chat, never an implicit global search.
	if r.PathValue("server") == "telegram" && (in.Name == "telegram_get_messages" || in.Name == "telegram_search_messages") {
		chat, ok := in.Arguments["chat"].(string)
		if !ok || chat == "" {
			writeError(w, 400, "select a Telegram chat first")
			return
		}
		if ids, exists := in.Arguments["ids"]; exists && ids != nil {
			if list, ok := ids.([]any); !ok || len(list) > 30 {
				writeError(w, 400, "at most 30 message IDs")
				return
			}
		}
		if v, ok := in.Arguments["limit"].(float64); !ok || v > 30 || v < 1 {
			in.Arguments["limit"] = 30
		}
		if v, ok := in.Arguments["text_limit"].(float64); !ok || v > 600 || v < 50 {
			in.Arguments["text_limit"] = 600
		}
	}
	c, ok := s.remoteClient(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := c.Initialize(ctx); err != nil {
		writeError(w, 502, err.Error())
		return
	}
	defer c.Close(ctx)
	result, err := c.CallRead(ctx, in.Name, in.Arguments)
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, result)
}
