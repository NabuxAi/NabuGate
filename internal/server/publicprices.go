package server

import (
	"net/http"
	"strings"

	"nabugate/internal/adminstore"
	"nabugate/internal/usage"
)

// publicPrice is one chat model's price as a visitor may read it before signing
// up: the name to call it by and what a million tokens cost, in USD.
type publicPrice struct {
	Model  string  `json:"model"`
	Input  float64 `json:"input"`
	Output float64 `json:"output"`
}

// handlePublicPrices — GET /api/public/prices. The home page's price table.
//
// It is read from the table requests are billed from, through the same view the
// console shows (aliasView), so the page cannot advertise a price the gateway
// does not charge. What it leaves out is deliberate:
//
//   - the providers behind an alias, which are routing and not for the public;
//   - a provider held back for approval (access: request), because a new account
//     cannot be served there and a plan's markup applies to it;
//   - an alias priced at nothing or not priced at all. Zero is how a model on
//     our own machine is metered; in a price list it reads as a promise;
//   - an alias that names a model and is answered here by another one. Without
//     Anthropic's key claude-opus-5-5 falls back to Sonnet: the call is billed
//     as Sonnet, and listing it would sell Sonnet under Opus's name.
func (s *Server) handlePublicPrices(w http.ResponseWriter, r *http.Request) {
	prices := make([]publicPrice, 0)
	for _, info := range s.router.Routes() {
		if info.Kind != "models" {
			continue
		}
		view := s.aliasView(info, adminstore.AliasSetting{})
		rung, c, ok := s.firstOpenCoordinate(view)
		if ok && answersToItsName(view, rung) && c.Priced && c.Price.Input > 0 && c.Price.Output > 0 {
			prices = append(prices, publicPrice{Model: view.Alias, Input: c.Price.Input, Output: c.Price.Output})
		}
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, prices)
}

// firstOpenCoordinate is where a new account's request to this alias goes
// first: the first coordinate in trying order that needs no approval, and the
// key of the rung it stands on.
func (s *Server) firstOpenCoordinate(view aliasView) (string, aliasCoordinate, bool) {
	for _, rung := range view.Rungs {
		for _, c := range rung.Coordinates {
			if s.providers[c.Provider].Access != "request" {
				return rung.Key, c, true
			}
		}
	}
	return "", aliasCoordinate{}, false
}

// answersToItsName reports whether the rung that answers is the model the alias
// is named after. An alias is named after its configured first model when it
// spells it, whole (claude-opus-5-5) or in part (nabu-claude-haiku): the whole
// name asks for that model, a part for any model of that line. A name that
// spells no model (nabu-fast) promises none, and any rung answers to it.
func answersToItsName(view aliasView, rung string) bool {
	name := strings.TrimPrefix(strings.ToLower(view.Alias), "nabu-")
	named, answering := usage.Identity(view.ConfigPrimary), usage.Identity(rung)
	if named == name {
		return answering == name
	}
	return !strings.HasPrefix(named, name) || strings.HasPrefix(answering, name)
}
