package server

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"nabugate/web"
)

type localeSource struct {
	Text  string   `json:"text"`
	Files []string `json:"files"`
}
type localeManifest struct {
	Languages []string                     `json:"languages"`
	Sources   []localeSource               `json:"sources"`
	Native    map[string]map[string]string `json:"native"`
	Coverage  map[string]int               `json:"coverage"`
}

var catalogOnce sync.Once
var catalog localeManifest
var catalogRaw []byte
var catalogSources map[string]bool
var catalogLanguages map[string]bool
var localeVariables = regexp.MustCompile(`\{\w+\}`)

func localizationCatalog() bool {
	catalogOnce.Do(func() {
		assets, ok := web.Assets()
		if !ok {
			return
		}
		data, err := fs.ReadFile(assets, "i18n/catalog.json")
		if err != nil || json.Unmarshal(data, &catalog) != nil || len(catalog.Sources) == 0 {
			return
		}
		catalogRaw = data
		catalogSources = map[string]bool{}
		catalogLanguages = map[string]bool{}
		for _, item := range catalog.Sources {
			catalogSources[item.Text] = true
		}
		for _, lang := range catalog.Languages {
			catalogLanguages[lang] = true
		}
	})
	return len(catalogRaw) > 0
}

func sameLocaleVariables(a, b string) bool {
	x := localeVariables.FindAllString(a, -1)
	y := localeVariables.FindAllString(b, -1)
	if len(x) != len(y) {
		return false
	}
	sort.Strings(x)
	sort.Strings(y)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

func validLocaleText(source, value string) bool {
	return catalogSources[source] && utf8.ValidString(value) && strings.TrimSpace(value) != "" &&
		len(value) <= max(4096, len(source)*5) && len(value) <= 32768 && sameLocaleVariables(source, value)
}

func (s *Server) mountLocalization(mux *http.ServeMux) {
	if s.admin == nil {
		return
	}
	mux.HandleFunc("GET /api/public/localization/{lang}", s.publicLocale)
	mux.Handle("GET /api/admin/localization/catalog", s.consoleAuth(requireAdmin(s.localeCatalog)))
	mux.Handle("GET /api/admin/localization/{lang}", s.consoleAuth(requireAdmin(s.adminLocale)))
	mux.Handle("PUT /api/admin/localization/{lang}", s.consoleAuth(requireAdmin(s.updateLocale)))
}

func (s *Server) localeCatalog(w http.ResponseWriter, r *http.Request) {
	if !localizationCatalog() {
		writeError(w, http.StatusServiceUnavailable, "localization catalog unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(catalogRaw)
}

func localeLanguage(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !localizationCatalog() {
		writeError(w, http.StatusServiceUnavailable, "localization catalog unavailable")
		return "", false
	}
	lang := r.PathValue("lang")
	if !catalogLanguages[lang] {
		writeError(w, http.StatusNotFound, "unknown locale")
		return "", false
	}
	return lang, true
}

func filterLocale(values map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range values {
		if validLocaleText(k, v) {
			out[k] = v
		}
	}
	return out
}

func (s *Server) publicLocale(w http.ResponseWriter, r *http.Request) {
	lang, ok := localeLanguage(w, r)
	if !ok {
		return
	}
	values, err := s.admin.LocaleOverrides(lang)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read locale")
		return
	}
	// Only validated static copy is public. No account state or audit metadata.
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, map[string]any{"translations": filterLocale(values)})
}

func (s *Server) adminLocale(w http.ResponseWriter, r *http.Request) {
	lang, ok := localeLanguage(w, r)
	if !ok {
		return
	}
	values, err := s.admin.LocaleOverrides(lang)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read locale")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"translations": filterLocale(values)})
}

func (s *Server) updateLocale(w http.ResponseWriter, r *http.Request) {
	lang, ok := localeLanguage(w, r)
	if !ok {
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "JSON required")
		return
	}
	var body struct {
		Updates map[string]*string `json:"updates"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	d.DisallowUnknownFields()
	if d.Decode(&body) != nil || d.Decode(new(any)) != io.EOF || len(body.Updates) == 0 || len(body.Updates) > len(catalogSources) {
		writeError(w, http.StatusBadRequest, "invalid translation batch")
		return
	}
	for source, value := range body.Updates {
		if !catalogSources[source] || (value != nil && !validLocaleText(source, *value)) {
			writeError(w, http.StatusBadRequest, "unknown source or invalid translation placeholders")
			return
		}
	}
	values, err := s.admin.PatchLocaleOverrides(lang, body.Updates)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not save locale")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"translations": filterLocale(values)})
}
