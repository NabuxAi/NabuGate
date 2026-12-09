package adminstore

import (
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

type StudioProject struct {
	Name             string  `json:"name"`
	Workspace        string  `json:"workspace"`
	TeamID           string  `json:"team_id"`
	Prefix           string  `json:"prefix"`
	Disabled         bool    `json:"disabled"`
	DailyBudgetUSD   float64 `json:"daily_budget_usd"`
	MonthlyBudgetUSD float64 `json:"monthly_budget_usd"`
	DayUSD           float64 `json:"day_usd"`
	MonthUSD         float64 `json:"month_usd"`
	TrackedSince     string  `json:"tracked_since"`
}

func (s *Store) recordProjectBudgetLocked(t Token, cost float64, now time.Time) bool {
	if cost <= 0 || t.Hash == "" {
		return false
	}
	if s.st.ProjectBudgetDays == nil {
		s.st.ProjectBudgetDays = map[string]map[string]float64{}
	}
	if s.st.ProjectBudgetSince == "" {
		s.st.ProjectBudgetSince = now.UTC().Format("2006-01-02")
	}
	days := s.st.ProjectBudgetDays[t.Hash]
	if days == nil {
		days = map[string]float64{}
		s.st.ProjectBudgetDays[t.Hash] = days
	}
	beforeDay, beforeMonth := s.projectSpendLocked(t.Hash, now)
	days[now.UTC().Format("2006-01-02")] += cost
	cutoff := now.UTC().AddDate(0, 0, -62).Format("2006-01-02")
	for day := range days {
		if day < cutoff {
			delete(days, day)
		}
	}
	return (t.DailyBudgetUSD > 0 && beforeDay < t.DailyBudgetUSD && beforeDay+cost >= t.DailyBudgetUSD) || (t.MonthlyBudgetUSD > 0 && beforeMonth < t.MonthlyBudgetUSD && beforeMonth+cost >= t.MonthlyBudgetUSD)
}

func (s *Store) projectSpendLocked(hash string, now time.Time) (daily, monthly float64) {
	today := now.UTC().Format("2006-01-02")
	month := today[:7]
	for date, cost := range s.st.ProjectBudgetDays[hash] {
		if date == today {
			daily += cost
		}
		if strings.HasPrefix(date, month+"-") && date <= today {
			monthly += cost
		}
	}
	return
}

func (s *Store) StudioProjects(owner string, now time.Time) []StudioProject {
	out := []StudioProject{}
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return out
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.st.Tokens {
		if !strings.EqualFold(t.Owner, owner) {
			continue
		}
		d, m := s.projectSpendLocked(t.Hash, now)
		out = append(out, StudioProject{Name: t.Name, Workspace: t.Workspace, TeamID: t.StudioTeamID, Prefix: t.Prefix, Disabled: t.Disabled, DailyBudgetUSD: t.DailyBudgetUSD, MonthlyBudgetUSD: t.MonthlyBudgetUSD, DayUSD: d, MonthUSD: m, TrackedSince: s.st.ProjectBudgetSince})
	}
	return out
}

func (s *Store) UpdateStudioProject(owner, name, workspace string, daily, monthly float64) error {
	owner = strings.TrimSpace(owner)
	workspace = strings.TrimSpace(workspace)
	if owner == "" {
		return ErrTokenNotFound
	}
	if utf8.RuneCountInString(workspace) > 80 || strings.ContainsAny(workspace, "\r\n\x00") {
		return errors.New("invalid workspace name")
	}
	valid := func(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 && n <= 1000000 }
	if !valid(daily) || !valid(monthly) {
		return errors.New("budget must be between 0 and 1000000 USD")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, t := range s.st.Tokens {
		if !strings.EqualFold(t.Name, name) || !strings.EqualFold(t.Owner, owner) {
			continue
		}
		s.st.Tokens[i].Workspace = workspace
		s.st.Tokens[i].DailyBudgetUSD = daily
		s.st.Tokens[i].MonthlyBudgetUSD = monthly
		if err := s.save(); err != nil {
			s.st.Tokens[i] = t
			return err
		}
		return nil
	}
	return ErrTokenNotFound
}

// A completed request can cross a threshold and concurrent requests may
// already be in flight. This is an admission limit, not a prepaid guarantee.
func (s *Store) ProjectBudgetReached(hash string, now time.Time) bool {
	if hash == "" {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.st.Tokens {
		if t.Hash != hash {
			continue
		}
		d, m := s.projectSpendLocked(hash, now)
		return (t.DailyBudgetUSD > 0 && d >= t.DailyBudgetUSD) || (t.MonthlyBudgetUSD > 0 && m >= t.MonthlyBudgetUSD)
	}
	return false
}
