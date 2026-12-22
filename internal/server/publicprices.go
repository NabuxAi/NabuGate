package server

import (
	"net/http"

	"nabugate/internal/adminstore"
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
//     our own machine is metered; in a price list it reads as a promise.
func (s *Server) handlePublicPrices(w http.ResponseWriter, r *http.Request) {
	prices := make([]publicPrice, 0)
	for _, info := range s.router.Routes() {
		if info.Kind != "models" {
			continue
		}
		view := s.aliasView(info, adminstore.AliasSetting{})
		if c, ok := s.firstOpenCoordinate(view); ok && c.Priced && c.Price.Input > 0 && c.Price.Output > 0 {
			prices = append(prices, publicPrice{Model: view.Alias, Input: c.Price.Input, Output: c.Price.Output})
		}
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, prices)
}

// firstOpenCoordinate is where a new account's request to this alias goes
// first: the first coordinate in trying order that needs no approval.
func (s *Server) firstOpenCoordinate(view aliasView) (aliasCoordinate, bool) {
	for _, rung := range view.Rungs {
		for _, c := range rung.Coordinates {
			if s.providers[c.Provider].Access != "request" {
				return c, true
			}
		}
	}
	return aliasCoordinate{}, false
}
