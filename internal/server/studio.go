package server

import (
	"encoding/json"
	"errors"
	"nabugate/internal/adminstore"
	"net/http"
	"time"
)

func (s *Server) studioProjects(w http.ResponseWriter, r *http.Request) {
	owner, _ := r.Context().Value(consoleEmailCtxKey{}).(string)
	writeJSON(w, http.StatusOK, map[string]any{"projects": s.admin.StudioProjects(owner, time.Now().UTC())})
}
func (s *Server) updateStudioProject(w http.ResponseWriter, r *http.Request) {
	owner, _ := r.Context().Value(consoleEmailCtxKey{}).(string)
	var in struct {
		Workspace string   `json:"workspace"`
		Daily     *float64 `json:"daily_budget_usd"`
		Monthly   *float64 `json:"monthly_budget_usd"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.Daily == nil || in.Monthly == nil {
		writeError(w, http.StatusBadRequest, "invalid project settings")
		return
	}
	if err := s.admin.UpdateStudioProject(owner, r.PathValue("name"), in.Workspace, *in.Daily, *in.Monthly); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, adminstore.ErrTokenNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err.Error())
		return
	}
	s.studioProjects(w, r)
}
