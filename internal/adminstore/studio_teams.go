package adminstore

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrStudioNotFound = errors.New("studio resource not found")
var ErrStudioForbidden = errors.New("studio action not permitted")
var ErrStudioInvalid = errors.New("invalid studio settings")

type StudioMember struct {
	Email  string `json:"email"`
	Role   string `json:"role"`
	Status string `json:"status"`
}
type StudioTeam struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Owner   string         `json:"owner"`
	Members []StudioMember `json:"members"`
}
type StudioMemberSpend struct {
	Email    string  `json:"email"`
	DayUSD   float64 `json:"day_usd"`
	MonthUSD float64 `json:"month_usd"`
	Projects int     `json:"projects"`
}
type StudioTeamView struct {
	ID       string              `json:"id"`
	Name     string              `json:"name"`
	Owner    string              `json:"owner"`
	Role     string              `json:"role"`
	Status   string              `json:"status"`
	Members  []StudioMember      `json:"members,omitempty"`
	Spend    []StudioMemberSpend `json:"spend,omitempty"`
	DayUSD   float64             `json:"day_usd"`
	MonthUSD float64             `json:"month_usd"`
	Projects int                 `json:"projects"`
}

func studioID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}
func studioEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }
func validStudioEmail(email string) bool {
	a, err := mail.ParseAddress(email)
	return len(email) <= 254 && err == nil && a.Address == email
}
func studioText(s string, max int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0)
}
func (t StudioTeam) membership(email string) (role, status string) {
	if email == "" {
		return "", ""
	}
	if t.Owner == email {
		return "owner", "active"
	}
	for _, m := range t.Members {
		if m.Email == email {
			return m.Role, m.Status
		}
	}
	return "", ""
}
func (s *Store) teamIndexLocked(id string) int {
	for i, t := range s.st.StudioTeams {
		if t.ID == id {
			return i
		}
	}
	return -1
}
func (s *Store) StudioTeamsFor(email string, now time.Time) []StudioTeamView {
	email = studioEmail(email)
	out := []StudioTeamView{}
	if email == "" {
		return out
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.st.StudioTeams {
		role, status := t.membership(email)
		if role == "" {
			continue
		}
		v := StudioTeamView{ID: t.ID, Name: t.Name, Owner: t.Owner, Role: role, Status: status}
		if role == "owner" {
			v.Members = append([]StudioMember{}, t.Members...)
		}
		if status == "active" {
			byOwner := map[string]*StudioMemberSpend{}
			for _, p := range s.st.Tokens {
				if p.StudioTeamID != t.ID {
					continue
				}
				owner := studioEmail(p.Owner)
				r, st := t.membership(owner)
				if st != "active" || (r != "owner" && r != "contributor") {
					continue
				}
				day, month := s.projectSpendLocked(p.Hash, now)
				v.DayUSD += day
				v.MonthUSD += month
				v.Projects++
				if role == "owner" || owner == email {
					a := byOwner[owner]
					if a == nil {
						a = &StudioMemberSpend{Email: owner}
						byOwner[owner] = a
					}
					a.DayUSD += day
					a.MonthUSD += month
					a.Projects++
				}
			}
			for _, sp := range byOwner {
				v.Spend = append(v.Spend, *sp)
			}
		}
		out = append(out, v)
	}
	return out
}
func (s *Store) CreateStudioTeam(owner, name string) error {
	owner = studioEmail(owner)
	name = strings.TrimSpace(name)
	if owner == "" || !studioText(name, 80) {
		return ErrStudioInvalid
	}
	id, err := studioID()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, t := range s.st.StudioTeams {
		if t.Owner == owner {
			count++
			if strings.EqualFold(t.Name, name) {
				return errors.New("team name already exists")
			}
		}
	}
	if count >= 20 {
		return errors.New("team limit reached")
	}
	s.st.StudioTeams = append(s.st.StudioTeams, StudioTeam{ID: id, Name: name, Owner: owner, Members: []StudioMember{}})
	if err = s.save(); err != nil {
		s.st.StudioTeams = s.st.StudioTeams[:len(s.st.StudioTeams)-1]
		return err
	}
	return nil
}
func (s *Store) InviteStudioTeam(owner, id, email, role string) error {
	owner = studioEmail(owner)
	email = studioEmail(email)
	if owner == "" || email == owner || !validStudioEmail(email) || (role != "viewer" && role != "contributor") {
		return ErrStudioInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.teamIndexLocked(id)
	if i < 0 || s.st.StudioTeams[i].Owner != owner {
		return ErrStudioNotFound
	}
	t := &s.st.StudioTeams[i]
	if r, _ := t.membership(email); r != "" {
		return errors.New("member or invitation already exists")
	}
	if len(t.Members) >= 50 {
		return errors.New("team member limit reached")
	}
	t.Members = append(t.Members, StudioMember{Email: email, Role: role, Status: "invited"})
	if err := s.save(); err != nil {
		t.Members = t.Members[:len(t.Members)-1]
		return err
	}
	return nil
}
func (s *Store) AcceptStudioTeam(email, id string) error {
	email = studioEmail(email)
	if email == "" {
		return ErrStudioNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.teamIndexLocked(id)
	if i < 0 {
		return ErrStudioNotFound
	}
	for j, m := range s.st.StudioTeams[i].Members {
		if m.Email != email {
			continue
		}
		if m.Status == "active" {
			return nil
		}
		if m.Status != "invited" {
			return ErrStudioNotFound
		}
		s.st.StudioTeams[i].Members[j].Status = "active"
		if err := s.save(); err != nil {
			s.st.StudioTeams[i].Members[j].Status = m.Status
			return err
		}
		return nil
	}
	return ErrStudioNotFound
}
func (s *Store) RemoveStudioTeamMember(actor, id, email string) error {
	actor = studioEmail(actor)
	email = studioEmail(email)
	if actor == "" || email == "" {
		return ErrStudioNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.teamIndexLocked(id)
	if i < 0 {
		return ErrStudioNotFound
	}
	t := &s.st.StudioTeams[i]
	if (actor != t.Owner && actor != email) || email == t.Owner {
		return ErrStudioNotFound
	}
	j := -1
	for k, m := range t.Members {
		if m.Email == email {
			j = k
			break
		}
	}
	if j < 0 {
		return ErrStudioNotFound
	}
	oldMembers := append([]StudioMember{}, t.Members...)
	t.Members = append(t.Members[:j], t.Members[j+1:]...)
	detached := []int{}
	for k, p := range s.st.Tokens {
		if p.StudioTeamID == id && studioEmail(p.Owner) == email {
			s.st.Tokens[k].StudioTeamID = ""
			detached = append(detached, k)
		}
	}
	if err := s.save(); err != nil {
		t.Members = oldMembers
		for _, k := range detached {
			s.st.Tokens[k].StudioTeamID = id
		}
		return err
	}
	return nil
}
func (s *Store) DeleteStudioTeam(owner, id string) error {
	owner = studioEmail(owner)
	if owner == "" {
		return ErrStudioNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.teamIndexLocked(id)
	if i < 0 || s.st.StudioTeams[i].Owner != owner {
		return ErrStudioNotFound
	}
	oldTeams := append([]StudioTeam{}, s.st.StudioTeams...)
	s.st.StudioTeams = append(s.st.StudioTeams[:i], s.st.StudioTeams[i+1:]...)
	detached := []int{}
	for j, p := range s.st.Tokens {
		if p.StudioTeamID == id {
			s.st.Tokens[j].StudioTeamID = ""
			detached = append(detached, j)
		}
	}
	if err := s.save(); err != nil {
		s.st.StudioTeams = oldTeams
		for _, j := range detached {
			s.st.Tokens[j].StudioTeamID = id
		}
		return err
	}
	return nil
}
func (s *Store) AssignStudioProjectTeam(owner, name, id string) error {
	owner = studioEmail(owner)
	if owner == "" {
		return ErrStudioNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if id != "" {
		i := s.teamIndexLocked(id)
		if i < 0 {
			return ErrStudioNotFound
		}
		role, status := s.st.StudioTeams[i].membership(owner)
		if status != "active" || (role != "owner" && role != "contributor") {
			return ErrStudioNotFound
		}
	}
	for j, p := range s.st.Tokens {
		if !strings.EqualFold(p.Name, name) || studioEmail(p.Owner) != owner {
			continue
		}
		s.st.Tokens[j].StudioTeamID = id
		if err := s.save(); err != nil {
			s.st.Tokens[j].StudioTeamID = p.StudioTeamID
			return err
		}
		return nil
	}
	return ErrStudioNotFound
}
