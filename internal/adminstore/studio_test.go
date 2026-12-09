package adminstore

import (
	"testing"
	"time"
)

func TestStudioProjectBudgetScopeAndPeriods(t *testing.T) {
	s := ownerStore(t)
	_, a, err := s.NewToken("studio-a", []string{"nabu-*"}, 60, nil, "alice@example.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = s.NewToken("studio-b", []string{"nabu-*"}, 60, nil, "bob@example.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.UpdateStudioProject("bob@example.test", "studio-a", "foreign", 1, 3) != ErrTokenNotFound {
		t.Fatal("cross-owner write")
	}
	if err = s.UpdateStudioProject("alice@example.test", "studio-a", "Research", 1, 3); err != nil {
		t.Fatal(err)
	}
	token, _ := s.Lookup(a)
	now := time.Now().UTC()
	s.RecordUsage("studio-a", "test", "nabu-fast", UsageEntry{Requests: 1, CostUSD: .6})
	if s.ProjectBudgetReached(token.Hash, now) {
		t.Fatal("blocked before limit")
	}
	s.RecordUsage("studio-a", "test", "nabu-fast", UsageEntry{Requests: 1, CostUSD: .5})
	if !s.ProjectBudgetReached(token.Hash, now) {
		t.Fatal("daily limit not reached")
	}
	if s.ProjectBudgetReached(token.Hash, now.AddDate(0, 1, 0)) {
		t.Fatal("next month did not reset")
	}
	rows := s.StudioProjects("alice@example.test", now)
	if len(rows) != 1 || rows[0].Workspace != "Research" || rows[0].DayUSD < 1.09 || rows[0].MonthlyBudgetUSD != 3 {
		t.Fatalf("wrong projection: %+v", rows)
	}
	if got := s.StudioProjects("bob@example.test", now); len(got) != 1 || got[0].DayUSD != 0 {
		t.Fatalf("cross-owner leak: %+v", got)
	}
	if err = s.UpdateStudioProject("alice@example.test", "studio-a", "Research", 0, 1); err != nil {
		t.Fatal(err)
	}
	if !s.ProjectBudgetReached(token.Hash, now) {
		t.Fatal("monthly limit not reached")
	}
	if err = s.UpdateStudioProject("alice@example.test", "studio-a", "Research", 0, 0); err != nil {
		t.Fatal(err)
	}
	if s.ProjectBudgetReached(token.Hash, now) {
		t.Fatal("zero limit should disable budget")
	}
	if err = s.Persist(); err != nil {
		t.Fatal(err)
	}
}

func TestStudioBudgetHistoryCannotFollowReusedProjectName(t *testing.T) {
	s := ownerStore(t)
	_, secret, err := s.NewToken("reusable", []string{"nabu-*"}, 60, nil, "alice@example.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	token, _ := s.Lookup(secret)
	s.RecordUsage("reusable", "test", "nabu-fast", UsageEntry{CostUSD: 5, Requests: 1})
	if err = s.DeleteTokenForOwner("alice@example.test", "reusable"); err != nil {
		t.Fatal(err)
	}
	if err = s.ResetUsage("reusable"); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.NewToken("reusable", []string{"nabu-*"}, 60, nil, "bob@example.test", nil); err != nil {
		t.Fatal(err)
	}
	if got := s.StudioProjects("bob@example.test", time.Now()); len(got) != 1 || got[0].MonthUSD != 0 {
		t.Fatalf("inherited history: %+v", got)
	}
	if s.ProjectBudgetReached(token.Hash, time.Now()) {
		t.Fatal("deleted key still has a budget")
	}
}
