package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestLocalizationAdminPublication(t *testing.T) {
	path := t.TempDir() + "/state.json"
	ts, _, admin, user := studioServer(t, path)
	endpoint := "/api/admin/localization/fr"
	valid := `{"updates":{"Dashboard":"Tableau personnalisé","Activate — {price}":"Activer — {price}"}}`
	if r, _ := consoleDo(t, ts, user, http.MethodGet, "/api/admin/localization/catalog", ""); r.StatusCode != http.StatusForbidden {
		t.Fatalf("user catalog: %d", r.StatusCode)
	}
	if r, _ := consoleDo(t, ts, user, http.MethodPut, endpoint, valid); r.StatusCode != http.StatusForbidden {
		t.Fatalf("user write: %d", r.StatusCode)
	}
	if r, m := consoleDo(t, ts, admin, http.MethodGet, "/api/admin/localization/catalog", ""); r.StatusCode != http.StatusOK || len(m["sources"].([]any)) < 800 || len(m["languages"].([]any)) != 184 {
		t.Fatalf("catalog: %d", r.StatusCode)
	}
	for _, bad := range []string{
		`{"updates":{"Unknown private field":"data"}}`,
		`{"updates":{"Activate — {price}":"Activer"}}`,
		`{"updates":{"Dashboard":""}}`,
		`{"updates":{"Dashboard":"OK"},"unexpected":true}`,
		`{"updates":{"Dashboard":"OK"}} {"updates":{"Dashboard":"bad"}}`,
	} {
		if r, _ := consoleDo(t, ts, admin, http.MethodPut, endpoint, bad); r.StatusCode != http.StatusBadRequest {
			t.Fatalf("invalid accepted: %d", r.StatusCode)
		}
	}
	if r, _ := consoleDo(t, ts, admin, http.MethodPut, endpoint, valid); r.StatusCode != http.StatusOK {
		t.Fatalf("publish: %d", r.StatusCode)
	}
	read := func(url string) map[string]string {
		r, e := http.Get(url + "/api/public/localization/fr")
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("public read: %d", r.StatusCode)
		}
		var payload struct{ Translations map[string]string }
		if e = json.NewDecoder(r.Body).Decode(&payload); e != nil {
			t.Fatal(e)
		}
		return payload.Translations
	}
	if got := read(ts.URL); got["Dashboard"] != "Tableau personnalisé" || len(got) != 2 {
		t.Fatalf("public overrides: %v", got)
	}
	ts.Close()
	ts2, _, _, _ := studioServer(t, path)
	if got := read(ts2.URL); got["Dashboard"] != "Tableau personnalisé" {
		t.Fatal("translation lost after restart")
	}
	if r, _ := consoleDo(t, ts2, admin, http.MethodPut, endpoint, `{"updates":{"Dashboard":null}}`); r.StatusCode != http.StatusOK {
		t.Fatalf("reset: %d", r.StatusCode)
	}
	if got := read(ts2.URL); len(got) != 1 || got["Activate — {price}"] != "Activer — {price}" {
		t.Fatalf("reset must preserve other keys: %v", got)
	}
}
