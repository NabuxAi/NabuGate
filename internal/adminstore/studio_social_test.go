package adminstore

import (
	"testing"
	"time"
)

func TestStudioTeamPermissionsAndSpend(t *testing.T) {
	s := ownerStore(t)
	now := time.Now().UTC()
	for _, x := range []struct{ name, email string }{{"alice-key", "alice@example.test"}, {"bob-key", "bob@example.test"}, {"cara-key", "cara@example.test"}} {
		if _, _, err := s.NewToken(x.name, []string{"nabu-*"}, 60, nil, x.email, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CreateStudioTeam("alice@example.test", "Research"); err != nil {
		t.Fatal(err)
	}
	id := s.StudioTeamsFor("alice@example.test", now)[0].ID
	if len(s.StudioTeamsFor("bob@example.test", now)) != 0 {
		t.Fatal("team leaked before invitation")
	}
	if err := s.InviteStudioTeam("bob@example.test", id, "cara@example.test", "viewer"); err != ErrStudioNotFound {
		t.Fatal("non-owner invited")
	}
	if err := s.InviteStudioTeam("alice@example.test", id, "bob@example.test", "contributor"); err != nil {
		t.Fatal(err)
	}
	if err := s.InviteStudioTeam("alice@example.test", id, "cara@example.test", "viewer"); err != nil {
		t.Fatal(err)
	}
	if err := s.AssignStudioProjectTeam("bob@example.test", "bob-key", id); err != ErrStudioNotFound {
		t.Fatal("unaccepted invite assigned")
	}
	if err := s.AcceptStudioTeam("bob@example.test", id); err != nil {
		t.Fatal(err)
	}
	if err := s.AcceptStudioTeam("cara@example.test", id); err != nil {
		t.Fatal(err)
	}
	if err := s.AssignStudioProjectTeam("cara@example.test", "cara-key", id); err != ErrStudioNotFound {
		t.Fatal("viewer assigned")
	}
	if err := s.AssignStudioProjectTeam("bob@example.test", "alice-key", id); err != ErrStudioNotFound {
		t.Fatal("foreign project assigned")
	}
	if err := s.AssignStudioProjectTeam("alice@example.test", "alice-key", id); err != nil {
		t.Fatal(err)
	}
	if err := s.AssignStudioProjectTeam("bob@example.test", "bob-key", id); err != nil {
		t.Fatal(err)
	}
	s.RecordUsage("alice-key", "test", "nabu-fast", UsageEntry{Requests: 1, CostUSD: 1})
	s.RecordUsage("bob-key", "test", "nabu-fast", UsageEntry{Requests: 1, CostUSD: 2})
	a := s.StudioTeamsFor("alice@example.test", now)[0]
	if a.MonthUSD != 3 || a.Projects != 2 || len(a.Spend) != 2 || len(a.Members) != 2 {
		t.Fatalf("owner report %+v", a)
	}
	b := s.StudioTeamsFor("bob@example.test", now)[0]
	if b.MonthUSD != 3 || len(b.Spend) != 1 || b.Spend[0].Email != "bob@example.test" || len(b.Members) != 0 {
		t.Fatalf("contributor report %+v", b)
	}
	c := s.StudioTeamsFor("cara@example.test", now)[0]
	if c.MonthUSD != 3 || len(c.Spend) != 0 || len(c.Members) != 0 {
		t.Fatalf("viewer report %+v", c)
	}
	if err := s.RemoveStudioTeamMember("bob@example.test", id, "cara@example.test"); err != ErrStudioNotFound {
		t.Fatal("contributor revoked another member")
	}
	if err := s.RemoveStudioTeamMember("alice@example.test", id, "bob@example.test"); err != nil {
		t.Fatal(err)
	}
	if len(s.StudioTeamsFor("bob@example.test", now)) != 0 || s.StudioProjects("bob@example.test", now)[0].TeamID != "" {
		t.Fatal("revocation did not detach")
	}
	if got := s.StudioTeamsFor("alice@example.test", now)[0].MonthUSD; got != 1 {
		t.Fatalf("revoked spend still present: %v", got)
	}
}
func TestStudioCatalogReviewAndPrivacy(t *testing.T) {
	s := ownerStore(t)
	if err := s.SubmitStudioListing("alice@example.test", "Summary", "A useful summary", "nabu-fast", "Summarize the text"); err != nil {
		t.Fatal(err)
	}
	if len(s.StudioCatalog("bob@example.test", false)) != 0 {
		t.Fatal("pending listing leaked")
	}
	admin := s.StudioCatalog("moderator@example.test", true)
	if len(admin) != 1 || admin[0].Status != "pending" || admin[0].Mine {
		t.Fatalf("wrong review queue %+v", admin)
	}
	id := admin[0].ID
	if err := s.WithdrawStudioListing("bob@example.test", id); err != ErrStudioNotFound {
		t.Fatal("foreign listing changed")
	}
	if err := s.ReviewStudioListing(id, "published"); err != nil {
		t.Fatal(err)
	}
	if got := s.StudioCatalog("bob@example.test", false); len(got) != 1 || got[0].Status != "published" || got[0].Mine {
		t.Fatalf("wrong catalog %+v", got)
	}
	if err := s.WithdrawStudioListing("alice@example.test", id); err != nil {
		t.Fatal(err)
	}
	if len(s.StudioCatalog("bob@example.test", false)) != 0 {
		t.Fatal("withdrawn listing visible")
	}
}
