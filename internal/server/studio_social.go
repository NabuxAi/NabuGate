package server

import (
	"encoding/json"
	"errors"
	"nabugate/internal/adminstore"
	"net/http"
	"time"
)

func studioOwner(r *http.Request) string {
	owner, _ := r.Context().Value(consoleEmailCtxKey{}).(string)
	return owner
}
func studioAdmin(r *http.Request) bool {
	admin, _ := r.Context().Value(consoleAdminCtxKey{}).(bool)
	return admin
}
func decodeStudio(w http.ResponseWriter, r *http.Request, dst any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid studio settings")
		return false
	}
	return true
}
func studioError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	status := http.StatusBadRequest
	if errors.Is(err, adminstore.ErrStudioNotFound) || errors.Is(err, adminstore.ErrTokenNotFound) {
		status = http.StatusNotFound
	}
	writeError(w, status, err.Error())
	return true
}
func (s *Server) studioTeams(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"teams": s.admin.StudioTeamsFor(studioOwner(r), time.Now().UTC())})
}
func (s *Server) createStudioTeam(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decodeStudio(w, r, &in) || studioError(w, s.admin.CreateStudioTeam(studioOwner(r), in.Name)) {
		return
	}
	s.studioTeams(w, r)
}
func (s *Server) inviteStudioTeam(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if !decodeStudio(w, r, &in) || studioError(w, s.admin.InviteStudioTeam(studioOwner(r), r.PathValue("id"), in.Email, in.Role)) {
		return
	}
	s.studioTeams(w, r)
}
func (s *Server) acceptStudioTeam(w http.ResponseWriter, r *http.Request) {
	if studioError(w, s.admin.AcceptStudioTeam(studioOwner(r), r.PathValue("id"))) {
		return
	}
	s.studioTeams(w, r)
}
func (s *Server) removeStudioTeamMember(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if !decodeStudio(w, r, &in) || studioError(w, s.admin.RemoveStudioTeamMember(studioOwner(r), r.PathValue("id"), in.Email)) {
		return
	}
	s.studioTeams(w, r)
}
func (s *Server) deleteStudioTeam(w http.ResponseWriter, r *http.Request) {
	if studioError(w, s.admin.DeleteStudioTeam(studioOwner(r), r.PathValue("id"))) {
		return
	}
	s.studioTeams(w, r)
}
func (s *Server) assignStudioProjectTeam(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TeamID string `json:"team_id"`
	}
	if !decodeStudio(w, r, &in) || studioError(w, s.admin.AssignStudioProjectTeam(studioOwner(r), r.PathValue("name"), in.TeamID)) {
		return
	}
	s.studioProjects(w, r)
}
func (s *Server) studioCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"listings": s.admin.StudioCatalog(studioOwner(r), studioAdmin(r))})
}
func (s *Server) submitStudioListing(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Model       string `json:"model"`
		Prompt      string `json:"prompt"`
	}
	if !decodeStudio(w, r, &in) || studioError(w, s.admin.SubmitStudioListing(studioOwner(r), in.Title, in.Description, in.Model, in.Prompt)) {
		return
	}
	s.studioCatalog(w, r)
}
func (s *Server) reviewStudioListing(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Decision string `json:"decision"`
	}
	if !decodeStudio(w, r, &in) || studioError(w, s.admin.ReviewStudioListing(r.PathValue("id"), in.Decision)) {
		return
	}
	s.studioCatalog(w, r)
}
func (s *Server) withdrawStudioListing(w http.ResponseWriter, r *http.Request) {
	if studioError(w, s.admin.WithdrawStudioListing(studioOwner(r), r.PathValue("id"))) {
		return
	}
	s.studioCatalog(w, r)
}
