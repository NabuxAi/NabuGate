package server

import (
	"encoding/json"
	"testing"

	"nabugate/internal/config"
)

func TestPlanViewPreservesLocalizedTextAndPricing(t *testing.T) {
	s := &Server{}
	s.SetPlans([]config.Plan{{
		ID: "gateway", Name: "Legacy",
		NameI18n:        map[string]string{"en": "Gateway keys", "fr": "Clés de la passerelle"},
		DescriptionI18n: map[string]string{"fr": "Accès aux clés"},
		PriceUSD:        9, Days: 30, Markup: 1.4, IncludesCreditUSD: 2, Providers: []string{"*"},
	}})
	views := s.planViews()
	if len(views) != 1 {
		t.Fatalf("want one plan, got %d", len(views))
	}
	v := views[0]
	if v.NameI18n["fr"] != "Clés de la passerelle" || v.DescriptionI18n["fr"] != "Accès aux clés" {
		t.Fatal("localized offer text lost")
	}
	if v.PriceUSD != 9 || v.Days != 30 || v.Markup != 1.4 || v.Credit != 2 || !v.UnlocksAll {
		t.Fatalf("unexpected offer terms: %+v", v)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	if err = json.Unmarshal(b, &response); err != nil {
		t.Fatal(err)
	}
	if response["name_i18n"] == nil || response["description_i18n"] == nil {
		t.Fatal("missing JSON localization fields")
	}
}
