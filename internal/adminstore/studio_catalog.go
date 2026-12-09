package adminstore

import (
	"errors"
	"strings"
	"time"
)

type StudioListing struct {
	ID          string    `json:"id"`
	Owner       string    `json:"owner"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Model       string    `json:"model"`
	Prompt      string    `json:"prompt"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}
type StudioListingView struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Model       string    `json:"model"`
	Prompt      string    `json:"prompt"`
	Status      string    `json:"status"`
	Mine        bool      `json:"mine"`
	CreatedAt   time.Time `json:"created_at"`
}

func (s *Store) StudioCatalog(owner string, admin bool) []StudioListingView {
	owner = studioEmail(owner)
	out := []StudioListingView{}
	if owner == "" {
		return out
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := len(s.st.StudioListings) - 1; i >= 0; i-- {
		x := s.st.StudioListings[i]
		if x.Status == "withdrawn" {
			continue
		}
		if x.Status != "published" && x.Owner != owner && !admin {
			continue
		}
		out = append(out, StudioListingView{ID: x.ID, Title: x.Title, Description: x.Description, Model: x.Model, Prompt: x.Prompt, Status: x.Status, Mine: x.Owner == owner, CreatedAt: x.CreatedAt})
	}
	return out
}
func (s *Store) SubmitStudioListing(owner, title, description, model, prompt string) error {
	owner = studioEmail(owner)
	title = strings.TrimSpace(title)
	description = strings.TrimSpace(description)
	model = strings.TrimSpace(model)
	prompt = strings.TrimSpace(prompt)
	if owner == "" || !studioText(title, 80) || !studioText(description, 500) || !studioText(model, 240) || !studioText(prompt, 4000) {
		return ErrStudioInvalid
	}
	id, err := studioID()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, x := range s.st.StudioListings {
		if x.Owner == owner && x.Status != "withdrawn" {
			count++
		}
	}
	if count >= 20 || len(s.st.StudioListings) >= 5000 {
		return errors.New("listing limit reached")
	}
	s.st.StudioListings = append(s.st.StudioListings, StudioListing{ID: id, Owner: owner, Title: title, Description: description, Model: model, Prompt: prompt, Status: "pending", CreatedAt: time.Now().UTC()})
	if err = s.save(); err != nil {
		s.st.StudioListings = s.st.StudioListings[:len(s.st.StudioListings)-1]
		return err
	}
	return nil
}
func (s *Store) ReviewStudioListing(id, decision string) error {
	if decision != "published" && decision != "rejected" {
		return ErrStudioInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, x := range s.st.StudioListings {
		if x.ID != id || x.Status != "pending" {
			continue
		}
		s.st.StudioListings[i].Status = decision
		if err := s.save(); err != nil {
			s.st.StudioListings[i].Status = x.Status
			return err
		}
		return nil
	}
	return ErrStudioNotFound
}
func (s *Store) WithdrawStudioListing(owner, id string) error {
	owner = studioEmail(owner)
	if owner == "" {
		return ErrStudioNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, x := range s.st.StudioListings {
		if x.ID != id || x.Owner != owner || x.Status == "withdrawn" {
			continue
		}
		s.st.StudioListings[i].Status = "withdrawn"
		if err := s.save(); err != nil {
			s.st.StudioListings[i].Status = x.Status
			return err
		}
		return nil
	}
	return ErrStudioNotFound
}
