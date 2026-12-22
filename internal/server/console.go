package server

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"nabugate/internal/adminstore"
	"nabugate/internal/nabupay"
	"nabugate/internal/policy"
	"nabugate/internal/provider"
	"nabugate/internal/usage"
)

const consoleCookie = "nabugate_console"

// mountConsoleAPI adds the console's own endpoints under /api/.
//
// These are separate from /v1/*: the gateway API is authenticated by a project
// key, while the console is authenticated by a human logging in. Sharing one
// credential for both is what made the console world-readable before — the SPA
// shell was served to anyone, and the only thing standing between a visitor and
// the gateway was them not knowing the admin key.
func (s *Server) mountConsoleAPI(mux *http.ServeMux) {
	if s.admin == nil {
		return
	}

	mux.HandleFunc("GET /api/status", s.consoleStatus)
	mux.HandleFunc("POST /api/setup", s.consoleSetup)
	mux.HandleFunc("POST /api/login", s.consoleLogin)
	mux.HandleFunc("POST /api/signup", s.consoleSignup)
	mux.HandleFunc("POST /api/auth/continue", s.consoleContinue)
	mux.HandleFunc("POST /api/auth/check", s.consoleCheckEmail)
	mux.HandleFunc("POST /api/auth/register", s.consoleRegister)

	mux.HandleFunc("POST /api/logout", s.consoleLogout)

	// Single sign-on with a Nabu account, restricted to an explicit admin
	// allow-list. Browser redirects rather than JSON: the browser is handed to
	// NabuAuth and comes back with a code.
	mux.HandleFunc("GET /api/nabu/status", s.consoleNabuStatus)
	mux.HandleFunc("GET /api/nabu", s.consoleNabuStart)
	mux.HandleFunc("GET /api/nabu/callback", s.consoleNabuCallback)
	mux.HandleFunc("GET /admin/api/nabu/callback", s.consoleNabuCallback)

	mux.Handle("GET /api/tokens", s.consoleAuth(s.listTokens))
	mux.Handle("GET /api/me", s.consoleAuth(s.getMe))
	mux.Handle("POST /api/me/recharge", s.consoleAuth(s.rechargeMe))
	mux.Handle("POST /api/me/payments/settle", s.consoleAuth(s.settleMyPayments))
	mux.Handle("GET /api/me/usage", s.consoleAuth(s.accountUsage))
	s.mountStudioGateway(mux)
	mux.Handle("GET /api/studio/projects", s.consoleAuth(s.studioProjects))
	mux.Handle("PUT /api/studio/projects/{name}", s.consoleAuth(s.updateStudioProject))
	mux.Handle("PUT /api/studio/projects/{name}/team", s.consoleAuth(s.assignStudioProjectTeam))
	mux.Handle("GET /api/studio/teams", s.consoleAuth(s.studioTeams))
	mux.Handle("POST /api/studio/teams", s.consoleAuth(s.createStudioTeam))
	mux.Handle("POST /api/studio/teams/{id}/invite", s.consoleAuth(s.inviteStudioTeam))
	mux.Handle("POST /api/studio/teams/{id}/accept", s.consoleAuth(s.acceptStudioTeam))
	mux.Handle("POST /api/studio/teams/{id}/remove", s.consoleAuth(s.removeStudioTeamMember))
	mux.Handle("DELETE /api/studio/teams/{id}", s.consoleAuth(s.deleteStudioTeam))
	mux.Handle("GET /api/studio/catalog", s.consoleAuth(s.studioCatalog))
	mux.Handle("POST /api/studio/catalog", s.consoleAuth(s.submitStudioListing))
	mux.Handle("POST /api/studio/catalog/{id}/review", s.consoleAuth(requireAdmin(s.reviewStudioListing)))
	mux.Handle("DELETE /api/studio/catalog/{id}", s.consoleAuth(s.withdrawStudioListing))

	mux.Handle("POST /api/me/password", s.consoleAuth(s.changeMyPassword))
	mux.Handle("GET /api/requests", s.consoleAuth(s.recentRequests))
	mux.Handle("POST /api/tokens", s.consoleAuth(s.createToken))
	mux.Handle("DELETE /api/tokens/{name}", s.consoleAuth(s.deleteToken))
	mux.Handle("PATCH /api/tokens/{name}", s.consoleAuth(s.patchToken))

	mux.Handle("GET /api/overview", s.consoleAuth(s.consoleOverview))
	mux.Handle("GET /api/usage", s.consoleAuth(s.consoleUsage))
	mux.Handle("GET /api/usage/export", s.consoleAuth(requireAdmin(s.exportUsage)))
	mux.Handle("GET /api/qwen/monitor", s.consoleAuth(requireAdmin(s.qwenMonitor)))
	mux.Handle("GET /api/qwen/requests", s.consoleAuth(requireAdmin(s.qwenRequests)))
	mux.Handle("GET /api/qwen/requests/{id}", s.consoleAuth(requireAdmin(s.qwenRequestDetail)))
	mux.Handle("POST /api/usage/reset", s.consoleAuth(requireAdmin(s.resetUsage)))

	mux.Handle("GET /api/admins", s.consoleAuth(requireAdmin(s.listAdmins)))
	mux.Handle("GET /api/users", s.consoleAuth(requireAdmin(s.listUsers)))
	mux.Handle("POST /api/users/recharge", s.consoleAuth(requireAdmin(s.adminRechargeUser)))
	mux.Handle("POST /api/admins", s.consoleAuth(requireAdmin(s.createAdmin)))

	// The provider catalogue: what exists, what is wired up here, whose key
	// pays for it. See providers.go.
	mux.Handle("GET /api/providers", s.consoleAuth(s.listProviders))
	mux.Handle("PUT /api/providers/{name}/key", s.consoleAuth(s.saveProviderKey))
	mux.Handle("DELETE /api/providers/{name}/key", s.consoleAuth(s.deleteProviderKey))
	mux.Handle("POST /api/providers/{name}/request", s.consoleAuth(s.requestProvider))
	// Subscriptions: buying the right to spend the gateway's keys. See plans.go.
	mux.Handle("GET /api/aliases", s.consoleAuth(s.listAliases))
	mux.Handle("PUT /api/aliases/{alias}", s.consoleAuth(requireAdmin(s.saveAliasSetting)))
	// How long visitors stay on the public pages, and the demo's spend today.
	mux.Handle("GET /api/engagement", s.consoleAuth(requireAdmin(s.engagementReport)))

	mux.Handle("GET /api/plans", s.consoleAuth(s.listPlans))
	mux.Handle("POST /api/plans/{id}/subscribe", s.consoleAuth(s.subscribe))
	mux.Handle("DELETE /api/subscription", s.consoleAuth(s.cancelSubscription))
	mux.Handle("POST /api/subscriptions", s.consoleAuth(requireAdmin(s.adminSetSubscription)))

	mux.Handle("GET /api/provider-requests", s.consoleAuth(requireAdmin(s.listProviderRequests)))
	mux.Handle("POST /api/provider-requests/decide", s.consoleAuth(requireAdmin(s.decideProviderRequest)))

	mux.Handle("GET /api/agents", s.consoleAuth(requireAdmin(s.listAgents)))
	mux.Handle("POST /api/agents", s.consoleAuth(requireAdmin(s.saveAgent)))
	mux.Handle("PATCH /api/agents/{name}", s.consoleAuth(requireAdmin(s.saveAgent)))
	mux.Handle("DELETE /api/agents/{name}", s.consoleAuth(requireAdmin(s.deleteAgent)))
	mux.Handle("POST /api/agents/{name}/test", s.consoleAuth(requireAdmin(s.testAgent)))
	mux.Handle("GET /api/presets", s.consoleAuth(s.listPresets))
	mux.Handle("POST /api/templates/{name}/test", s.consoleAuth(requireAdmin(s.testTemplate)))
	mux.Handle("GET /api/flows", s.consoleAuth(requireAdmin(s.listFlows)))
	mux.Handle("POST /api/flows", s.consoleAuth(requireAdmin(s.saveFlow)))
	mux.Handle("PATCH /api/flows/{name}", s.consoleAuth(requireAdmin(s.saveFlow)))
	mux.Handle("DELETE /api/flows/{name}", s.consoleAuth(requireAdmin(s.deleteFlow)))
	mux.Handle("POST /api/flows/{name}/test", s.consoleAuth(requireAdmin(s.testFlow)))
}

// consoleAuth gates a console endpoint on a live login session.
func (s *Server) consoleAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(consoleCookie)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "sign in to the console first")
			return
		}
		info, valid := s.admin.ValidSession(c.Value)
		if !valid {
			writeError(w, http.StatusUnauthorized, "sign in to the console first")
			return
		}
		ctx := context.WithValue(r.Context(), consoleEmailCtxKey{}, info.Email)
		ctx = context.WithValue(ctx, consoleAdminCtxKey{}, info.IsAdmin)
		next(w, r.WithContext(ctx))
	})
}

// consoleStatus tells the SPA whether to show a login form or first-run setup,
// without revealing anything to an unauthenticated visitor beyond that.
func (s *Server) consoleStatus(w http.ResponseWriter, r *http.Request) {
	authed := false
	var info adminstore.SessionInfo
	if c, err := r.Cookie(consoleCookie); err == nil {
		info, authed = s.admin.ValidSession(c.Value)
	}
	body := map[string]any{
		"needs_setup":   s.admin.NeedsSetup(),
		"authenticated": authed,
		"is_admin":      info.IsAdmin,
		// Whether a top-up can be started at all. The panel used to state in
		// three places that "the payment gateway is not connected yet", and
		// kept saying so after it was.
		"payments_enabled": s.pay.Configured(),
	}
	// Asked only of a signed-in visitor: the method list is for the buy
	// screen, and an anonymous page load should not be a call to the bridge.
	if authed && s.pay.Configured() {
		ctx := r.Context()
		bridge, cache := s.pay, &s.gateways
		if isIranRequest(r) {
			ctx = context.WithValue(ctx, paymentCountryCtxKey{}, "IR")
			if b, name := s.bridgeFor(r); name == bridgeIran {
				bridge, cache = b, &s.iranPay.gateways
			}
			// The payer on a .ir host is quoted in toman, at the rate of the
			// bridge that will charge them; no rate, no toman figure.
			body["payment_locale"] = "fa"
			body["payment_currency"] = "IRT"
			if rate, ok := s.tomanRate(ctx, bridge); ok {
				body["usd_toman"] = rate
			}
		}
		list, healthy := s.paymentGatewaysFrom(ctx, bridge, cache)
		if list == nil {
			list = []nabupay.Gateway{}
		}
		body["payment_gateways"] = list
		body["payments_healthy"] = healthy
	}
	writeJSON(w, http.StatusOK, body)
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// consoleSetup creates the first admin. Allowed without authentication exactly
// once — there is nobody to authorise it — and refused forever after, so it
// cannot be used to add a second account from outside.
func (s *Server) consoleSetup(w http.ResponseWriter, r *http.Request) {
	if !s.admin.NeedsSetup() {
		writeError(w, http.StatusForbidden, "an admin already exists; sign in instead")
		return
	}
	var c credentials
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := s.admin.CreateAdmin(c.Username, c.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.startConsoleSession(w, r, c.Username, c.Password)
}

func (s *Server) consoleLogin(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	s.startConsoleSession(w, r, c.Username, c.Password)
}

func (s *Server) startConsoleSession(w http.ResponseWriter, r *http.Request, user, pass string) {
	// Guessing this password is what gets an attacker the whole gateway, so the
	// endpoint is rate-limited per username and source address. See throttle.go.
	key := loginKey(user, r)
	if s.logins.blocked(key) {
		writeError(w, http.StatusTooManyRequests, "too many failed sign-in attempts; try again later")
		return
	}

	token, expiry, err := s.admin.Authenticate(user, pass)
	if err != nil {
		// Fallback to user login
		token, expiry, err = s.admin.AuthenticateUser(user, pass)
		if err != nil {
			s.logins.fail(key)
			s.log.Warn("console sign-in failed", "username", user, "ip", clientIP(r))
			writeError(w, http.StatusUnauthorized, "invalid username or password")
			return
		}
	}
	s.logins.reset(key)

	http.SetCookie(w, browserCookie(r, http.Cookie{
		Name:  consoleCookie,
		Value: token,
		// HttpOnly so no script on the page can read it. SameSite=Lax, matching
		// the session issued on the NabuAuth callback: the cookie is host-only
		// (no Domain), so the Iran mirror stores it for gate.nabuxai.ir.
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  expiry,
		MaxAge:   int(time.Until(expiry).Seconds()),
	}))
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true})
}

func (s *Server) consoleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(consoleCookie); err == nil {
		_ = s.admin.EndSession(c.Value)
	}
	http.SetCookie(w, browserCookie(r, http.Cookie{
		Name: consoleCookie, Value: "",
		HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1,
	}))
	w.WriteHeader(http.StatusNoContent)
}

// ─────────────────────────── admin accounts ─────────────────────────────────

// listAdmins returns the console account usernames (never hashes).
func (s *Server) listAdmins(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"admins": s.admin.Usernames()})
}

// createAdmin adds another console account. Unlike consoleSetup (first-run and
// unauthenticated), this requires an existing signed-in admin (consoleAuth).
func (s *Server) createAdmin(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := s.admin.CreateAdmin(c.Username, c.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"username": strings.ToLower(strings.TrimSpace(c.Username)),
	})
}

// ─────────────────────────── sub-agents ─────────────────────────────────────

// listAgents surfaces every sub-agent — baked (config/YAML, read-only) and
// console-managed (editable) — with the fields the editor needs.
func (s *Server) listAgents(w http.ResponseWriter, _ *http.Request) {
	managed := map[string]bool{}
	if s.admin != nil {
		for _, rec := range s.admin.Agents() {
			managed[rec.Name] = true
		}
	}
	type agentInfo struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Model       string   `json:"model"`
		System      string   `json:"system"`
		Temperature *float64 `json:"temperature,omitempty"`
		MaxTokens   *int     `json:"max_tokens,omitempty"`
		Editable    bool     `json:"editable"`
	}
	out := make([]agentInfo, 0)
	if s.agents != nil {
		for _, name := range s.agents.Names() {
			if a, ok := s.agents.Lookup(name); ok {
				out = append(out, agentInfo{
					Name: a.Name, Description: a.Description, Model: a.Model,
					System: a.System, Temperature: a.Temperature, MaxTokens: a.MaxTokens,
					Editable: managed[a.Name],
				})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": out})
}

type agentRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Model       string   `json:"model"`
	System      string   `json:"system"`
	Temperature *float64 `json:"temperature"`
	MaxTokens   *int     `json:"max_tokens"`
}

// saveAgent creates (POST) or updates (PATCH) a console-managed sub-agent and
// registers it live, so it is callable immediately. Baked agents are read-only;
// creating one under a baked name shadows it with the managed definition.
func (s *Server) saveAgent(w http.ResponseWriter, r *http.Request) {
	var req agentRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if name := r.PathValue("name"); name != "" {
		req.Name = name // PATCH takes the name from the path
	}
	rec := adminstore.AgentRecord{
		Name: req.Name, Description: req.Description, Model: req.Model,
		System: req.System, Temperature: req.Temperature, MaxTokens: req.MaxTokens,
	}
	if err := s.admin.SaveAgent(rec); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.loadManagedAgents()
	writeJSON(w, http.StatusOK, map[string]any{"agent": rec})
}

// deleteAgent removes a console-managed sub-agent. Baked agents cannot be
// deleted here — edit their YAML in the repo.
func (s *Server) deleteAgent(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	managed := false
	for _, rec := range s.admin.Agents() {
		if rec.Name == name {
			managed = true
			break
		}
	}
	if !managed {
		writeError(w, http.StatusBadRequest, "this agent is defined in config; edit its YAML in the repo")
		return
	}
	if err := s.admin.DeleteAgent(name); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.agents != nil {
		s.agents.Remove(name)
	}
	w.WriteHeader(http.StatusNoContent)
}

// testAgent runs one message through the agent and returns its reply, so an
// admin can preview an agent from the console without a gateway token.
func (s *Server) testAgent(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	ag, ok := s.agents.Lookup(name)
	if !ok {
		writeError(w, http.StatusNotFound, "unknown agent")
		return
	}
	var body struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if strings.TrimSpace(body.Message) == "" {
		writeError(w, http.StatusBadRequest, "message is required")
		return
	}
	req := provider.ChatRequest{Messages: []provider.Message{{Role: "user", Content: body.Message}}}
	applyAgentToChat(ag, &req)
	result, err := s.router.Chat(r.Context(), ag.Model, req)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"content":  result.Response.Content,
		"provider": result.Provider,
		"model":    result.Model,
	})
}

// ─────────────────────────── tokens ─────────────────────────────────────────

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) {
	isAdmin, _ := r.Context().Value(consoleAdminCtxKey{}).(bool)
	email, _ := r.Context().Value(consoleEmailCtxKey{}).(string)

	allTokens := s.admin.Tokens()
	if isAdmin {
		writeJSON(w, http.StatusOK, map[string]any{"tokens": allTokens})
		return
	}

	var userTokens []adminstore.Token
	for _, t := range allTokens {
		if strings.EqualFold(t.Owner, email) {
			userTokens = append(userTokens, t)
		}
	}
	if userTokens == nil {
		userTokens = []adminstore.Token{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": userTokens})
}

type tokenRequest struct {
	Name           string   `json:"name"`
	Allow          []string `json:"allow"`
	RateLimit      int      `json:"rate_limit"`
	AllowedOrigins []string `json:"allowed_origins"`
	Providers      []string `json:"providers"`
	Disabled       *bool    `json:"disabled"`
	RoutingProfile *string  `json:"routing_profile"`
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request) {
	var req tokenRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	owner := ""
	if sessionEmail, ok := r.Context().Value(consoleEmailCtxKey{}).(string); ok {
		owner = sessionEmail
	}

	// A config project's name would share its usage bucket and debits.
	for _, p := range s.policy.Projects() {
		if strings.EqualFold(p, strings.TrimSpace(req.Name)) {
			writeError(w, http.StatusConflict, adminstore.ErrNameTaken.Error())
			return
		}
	}
	profile := "balanced"
	if req.RoutingProfile != nil {
		profile = *req.RoutingProfile
	}
	t, secret, err := s.admin.NewToken(req.Name, cleanList(req.Allow), req.RateLimit, cleanList(req.AllowedOrigins), owner, cleanList(req.Providers), profile)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, adminstore.ErrNameTaken) {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}

	t.Hash = ""
	w.Header().Set("Cache-Control", "no-store")
	// The secret appears in this response and nowhere else, ever: only its hash
	// is stored, so it cannot be shown again and must be copied now.
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":  t,
		"secret": secret,
		"note":   "Copy this now — it is stored only as a hash and cannot be shown again.",
	})
}

func (s *Server) deleteToken(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !s.canEditToken(r, name) {
		writeError(w, http.StatusForbidden, "not authorized to edit this token")
		return
	}
	// An admin may remove any key; anyone else gets a delete that carries the
	// ownership check inside it, so nothing can change between deciding and
	// doing.
	isAdmin, _ := r.Context().Value(consoleAdminCtxKey{}).(bool)
	email, _ := r.Context().Value(consoleEmailCtxKey{}).(string)
	var err error
	if isAdmin {
		err = s.admin.DeleteToken(name)
	} else {
		err = s.admin.DeleteTokenForOwner(email, name)
	}
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) patchToken(w http.ResponseWriter, r *http.Request) {
	var req tokenRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	name := r.PathValue("name")
	if !s.canEditToken(r, name) {
		writeError(w, http.StatusForbidden, "not authorized to edit this token")
		return
	}

	if req.RoutingProfile != nil {
		if _, err := policy.RoutingProfile(*req.RoutingProfile); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.admin.SetRoutingProfile(name, *req.RoutingProfile); err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
	}
	if req.Disabled != nil {
		if err := s.admin.SetTokenDisabled(name, *req.Disabled); err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
	}
	if req.AllowedOrigins != nil {
		if err := s.admin.SetOrigins(name, cleanList(req.AllowedOrigins)); err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
	}
	if req.Providers != nil {
		if err := s.admin.SetProviders(name, cleanList(req.Providers)); err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ─────────────────────────── usage ──────────────────────────────────────────

// consoleUsage reports the persisted per-project counters.
//
// These are the real numbers, and they survive a restart — the in-memory
// tracker behind /v1/usage resets to zero on every redeploy, which made the
// console look like nothing had ever run.
// consoleUsage reports accumulated usage. An administrator sees the whole
// deployment; anyone else sees only the projects their own keys own.
//
// It used to answer with everything to every signed-in caller, so anyone who
// signed up through the public form could read every other customer's project
// names, request counts and spend. The per-model and per-provider breakdowns
// are deployment-wide totals that cannot be attributed to one owner, so they
// are simply not offered to a non-admin rather than being filtered into
// something that looks like their own.
func (s *Server) consoleUsage(w http.ResponseWriter, r *http.Request) {
	isAdmin, _ := r.Context().Value(consoleAdminCtxKey{}).(bool)
	if !isAdmin {
		email, _ := r.Context().Value(consoleEmailCtxKey{}).(string)
		writeJSON(w, http.StatusOK, map[string]any{
			"by_project":  s.admin.UsageForOwner(email),
			"by_model":    map[string]adminstore.Counters{},
			"by_provider": map[string]adminstore.Counters{},
			"scoped":      true,
		})
		return
	}

	byProj, byModel, byProv := s.admin.Usage()
	writeJSON(w, http.StatusOK, map[string]any{
		"by_project":  byProj,
		"by_model":    byModel,
		"by_provider": byProv,
	})
}

// exportUsage streams the deployment's per-model usage as CSV, for a
// spreadsheet or a join against the price list.
//
// Rows come from the same persisted counters consoleUsage serves, so they
// survive a restart and carry both sides of the money: cost_usd is what left
// caller balances, provider_cost_usd is what the vendors charged the gateway.
// The identity column is the model's list-price name (usage.Identity) — the
// by_model key is the raw upstream name, while the in-memory tracker keys
// "provider/model", and the identity is the join key that maps a row back to
// one entry in the config's pricing block.
func (s *Server) exportUsage(w http.ResponseWriter, r *http.Request) {
	_, byModel, _ := s.admin.Usage()

	names := make([]string, 0, len(byModel))
	for name := range byModel {
		names = append(names, name)
	}
	sort.Strings(names)

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="usage-export.csv"`)
	w.WriteHeader(http.StatusOK)

	out := csv.NewWriter(w)
	_ = out.Write([]string{
		"model", "identity", "requests",
		"prompt_tokens", "completion_tokens",
		"cost_usd", "provider_cost_usd",
		"unpriced_requests", "estimated_requests", "failed_requests",
		"audio_seconds", "images", "characters",
	})
	for _, name := range names {
		c := byModel[name]
		_ = out.Write([]string{
			name,
			usage.Identity(name),
			strconv.FormatInt(c.Requests, 10),
			strconv.FormatInt(c.PromptTokens, 10),
			strconv.FormatInt(c.CompletionTokens, 10),
			strconv.FormatFloat(c.CostUSD, 'f', 6, 64),
			strconv.FormatFloat(c.ProviderCostUSD, 'f', 6, 64),
			strconv.FormatInt(c.UnpricedRequests, 10),
			strconv.FormatInt(c.EstimatedRequests, 10),
			strconv.FormatInt(c.FailedRequests, 10),
			strconv.FormatFloat(c.AudioSeconds, 'f', -1, 64),
			strconv.FormatInt(c.Images, 10),
			strconv.FormatInt(c.Characters, 10),
		})
	}
	out.Flush()
}

func (s *Server) resetUsage(w http.ResponseWriter, r *http.Request) {
	if err := s.admin.ResetUsage(r.URL.Query().Get("project")); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ─────────────────────────── origin filtering ───────────────────────────────

// originAllowed reports whether a request may use a token, given the token's
// origin allow-list.
//
// Empty list means anywhere. Otherwise the request's Origin is matched, falling
// back to Referer: a browser sets both itself and a page cannot forge them for
// another site, which is what makes this worth checking for a key that ships
// inside a web app. It is not a defence against a non-browser client, which can
// send any header it likes — that is what the key itself is for.
func originAllowed(allowed []string, r *http.Request) bool {
	if len(allowed) == 0 {
		return true
	}

	host := requestOriginHost(r)
	if host == "" {
		// No Origin and no Referer: not a browser. A token that named specific
		// origins was meant for one, so refuse rather than assume.
		return false
	}

	for _, pattern := range allowed {
		if matchOrigin(strings.ToLower(strings.TrimSpace(pattern)), host) {
			return true
		}
	}
	return false
}

func requestOriginHost(r *http.Request) string {
	for _, raw := range []string{r.Header.Get("Origin"), r.Header.Get("Referer")} {
		if raw == "" || raw == "null" {
			continue
		}
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			return strings.ToLower(u.Hostname())
		}
	}
	return ""
}

// matchOrigin supports an exact host or a leading "*." wildcard, which covers
// "every subdomain of ours" without permitting a lookalike like
// "evil-example.com" that a bare substring match would let through.
func matchOrigin(pattern, host string) bool {
	if pattern == "*" {
		return true
	}
	if suffix, ok := strings.CutPrefix(pattern, "*."); ok {
		return host == suffix || strings.HasSuffix(host, "."+suffix)
	}
	return host == pattern
}

func cleanList(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// consoleOverview reports what the gateway is actually running: which providers
// came up, which aliases and agents exist, and the config-declared keys.
//
// The console used to render all of this from a mock file, so it described a
// gateway that did not exist — providers that were never keyed, aliases that had
// been renamed. Everything here is read from the live router.

// accountView is what /api/me answers with. It exists so the handler cannot
// answer with adminstore.User, whose Salt and Hash fields carry json tags and
// were therefore being serialised straight to the browser — a password hash and
// its salt handed to every signed-in page, and to anything that could read one
// response. Listing the fields here means a field added to the stored user is
// not published by default; it has to be named.
type accountView struct {
	Email    string               `json:"email"`
	Name     string               `json:"name"`
	Balance  float64              `json:"balance"`
	Payments []adminstore.Payment `json:"payments,omitempty"`
}

func (s *Server) getMe(w http.ResponseWriter, r *http.Request) {
	email, _ := r.Context().Value(consoleEmailCtxKey{}).(string)
	user := s.admin.GetUser(email)
	if user == nil {
		user = &adminstore.User{Email: email}
	}
	writeJSON(w, http.StatusOK, accountView{
		Email:    user.Email,
		Name:     user.Name,
		Balance:  user.Balance,
		Payments: user.Payments,
	})
}

// changeMyPassword changes the caller's own password. The current one is
// required: a stolen session cookie should not be enough to lock the owner out
// of their own account, which is exactly what a change that only needed the
// cookie would allow.
func (s *Server) changeMyPassword(w http.ResponseWriter, r *http.Request) {
	email, _ := r.Context().Value(consoleEmailCtxKey{}).(string)
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := s.admin.ChangeUserPassword(email, req.Current, req.New); err != nil {
		// One sentence for a wrong current password and for a new one that is
		// too short would be unhelpful, but neither reveals anything the caller
		// does not already know: they are signed in as this account.
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// rechargeMe starts a real payment and hands back where to send the payer.
//
// It used to add the requested number to the balance and answer "paid" without
// any money moving, which made the panel's top-up button a way to give yourself
// credit. Now it raises an invoice on the NabuPay bridge, records it as pending
// against this account, and returns the gateway's checkout URL. The balance
// does not move until the gateway says it did — see settleMyPayment.
func (s *Server) rechargeMe(w http.ResponseWriter, r *http.Request) {
	email, _ := r.Context().Value(consoleEmailCtxKey{}).(string)

	var req struct {
		Amount  float64 `json:"amount"`
		Gateway string  `json:"gateway"`
		// Plan is "pay the difference and activate": the amount is computed
		// here from the plan's price and the balance, and the plan is bought
		// the moment the payment is credited.
		Plan string `json:"plan"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeErrorCode(w, http.StatusBadRequest, "amount_out_of_range", "invalid amount",
			map[string]any{"min_usd": minTopUpUSD, "max_usd": maxTopUpUSD})
		return
	}
	if !s.pay.Configured() {
		// 501 rather than 500: nothing is broken, the deployment simply has no
		// gateway, and the panel renders that as a sentence instead of an error.
		writeErrorCode(w, http.StatusNotImplemented, "payments_disabled", nabupay.ErrNotConfigured.Error(), nil)
		return
	}

	amount := roundCents(req.Amount)
	description := fmt.Sprintf("NabuGate wallet top-up for %s", email)
	planID := ""
	if strings.TrimSpace(req.Plan) != "" {
		plan, ok := s.planByID(req.Plan)
		if !ok {
			writeErrorCode(w, http.StatusNotFound, "no_such_plan", "no such plan", nil)
			return
		}
		if len(plan.Providers) == 0 || plan.PriceUSD <= 0 {
			writeErrorCode(w, http.StatusServiceUnavailable, "plan_unavailable", "that plan is not available right now", nil)
			return
		}
		var balance float64
		if u := s.admin.GetUser(email); u != nil {
			balance = u.Balance
		}
		// Rounded up to the cent, so the credited amount always covers the
		// price; floored at the minimum top-up, whose remainder stays in the
		// wallet for the metered calls the plan exists for.
		amount = math.Max(math.Ceil((plan.PriceUSD-balance)*100)/100, minTopUpUSD)
		planID = plan.ID
		description = fmt.Sprintf("NabuGate plan %s for %s", plan.ID, email)
	}
	if amount < minTopUpUSD || amount > maxTopUpUSD {
		writeErrorCode(w, http.StatusBadRequest, "amount_out_of_range",
			fmt.Sprintf("a top-up must be between $%.0f and $%.0f", minTopUpUSD, maxTopUpUSD),
			map[string]any{"min_usd": minTopUpUSD, "max_usd": maxTopUpUSD})
		return
	}
	// Deliberately NOT defaulted to s.payGateway any more. Naming a gateway
	// here sent the payer straight to it, so one gateway being down was payment
	// being down: Aqayepardakht answering -15 reached the payer as a dead end
	// rather than as "pick another". Left empty, the bridge returns NabuPay's
	// own checkout, which shows the invoice and the gateways that are actually
	// working. A caller that really does want one can still pass it.

	bridge, bridgeName := s.bridgeFor(r)
	opts := nabupay.StartOptions{
		AmountUSD:   amount,
		Gateway:     strings.TrimSpace(req.Gateway),
		Description: description,
		// The payer returns to the panel, which then asks us to settle. The
		// query the gateway appends is not read: only the invoice number is,
		// and only to ask the bridge what really happened.
		CallbackURL: s.publicURL(r) + "/panel/account",
	}
	// From a .ir host: Persian checkout, priced in toman (payflow_iran.go).
	s.iranCheckout(r, bridge, email, &opts)
	checkout, err := bridge.Start(r.Context(), opts)
	if err != nil {
		s.log.Warn("payment bridge refused a checkout", "account", email, "amount", amount, "error", err)
		code := "gateway_refused"
		if !strings.Contains(err.Error(), "refused the request") && !strings.Contains(err.Error(), "could not start") {
			code = "bridge_unreachable"
		}
		writeErrorCode(w, http.StatusBadGateway, code, err.Error(), nil)
		return
	}

	// Recorded before the payer leaves, which is what binds this invoice to
	// this account. Settling later cannot then take the payer's word for whose
	// invoice it is.
	if err := s.admin.StartPaymentVia(email, amount, checkout.Invoice, planID, bridgeName); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.log.Info("checkout started", "account", email, "invoice", checkout.Invoice, "amount", amount, "plan", planID)

	res := map[string]any{
		"invoice":      checkout.Invoice,
		"checkout_url": checkout.URL,
		"amount":       amount,
	}
	if opts.AmountToman > 0 {
		res["amount_toman"] = opts.AmountToman
	}
	writeJSON(w, http.StatusOK, res)
}

// settleMyPayments finishes whatever this account left pending at the gateway.
//
// Called by the panel when a payer returns. Nothing that arrives with them is
// read: not the query string the gateway appended, not an invoice number. The
// invoices to ask about are the ones this account started before it left,
// which is the only version of the question that cannot be pointed at somebody
// else's payment.
//
// Safe to call repeatedly — the return page is one a payer can refresh — and
// each invoice is credited once.
func (s *Server) settleMyPayments(w http.ResponseWriter, r *http.Request) {
	email, _ := r.Context().Value(consoleEmailCtxKey{}).(string)

	if !s.pay.Configured() {
		writeError(w, http.StatusNotImplemented, nabupay.ErrNotConfigured.Error())
		return
	}

	// Abandoned checkouts past the point a bank would still confirm are closed
	// first, so they stop taking places in the bounded list below.
	if n := s.admin.ExpireStalePayments(email, time.Now()); n > 0 {
		s.log.Info("stale invoices expired", "account", email, "count", n)
	}

	// Bounded: somebody who started several checkouts and abandoned them should
	// not turn one page load into an unbounded run of calls to the bridge.
	pending := s.admin.PendingPayments(email, 20)

	type result struct {
		Invoice string  `json:"invoice"`
		Paid    bool    `json:"paid"`
		Amount  float64 `json:"amount"`
		Status  string  `json:"status"`
		PlanID  string  `json:"plan_id,omitempty"`
	}
	out := make([]result, 0, len(pending))
	var balance float64
	credited := false
	failed := 0
	var subscribed map[string]any

	for _, p := range pending {
		bridge := s.bridgeNamed(p.Bridge)
		if bridge == nil {
			// Raised on a bridge this deployment no longer has. No other
			// bridge knows the invoice; it stays pending until it expires.
			s.log.Warn("invoice's payment bridge is not configured", "invoice", p.ID, "bridge", p.Bridge)
			continue
		}
		v, err := bridge.Verify(r.Context(), p.ID)
		if err != nil {
			// One unreachable invoice must not hide the others, and it is not
			// a failed payment — the bridge simply did not answer.
			s.log.Warn("could not confirm a payment", "invoice", p.ID, "error", err)
			continue
		}
		if !v.Paid {
			status := "pending"
			if v.Final() {
				// The bridge says this one cannot be paid any more. Closing it
				// is what keeps it from being asked about on every visit and
				// from pushing a real payment out of the list.
				if err := s.admin.FailPayment(email, p.ID); err == nil {
					status = "failed"
					failed++
				}
			}
			out = append(out, result{Invoice: p.ID, Paid: false, Amount: p.Amount, Status: status, PlanID: p.PlanID})
			continue
		}
		b, settled, err := s.admin.SettleVerified(email, p.ID, v.AmountUSD, v.Gateway)
		switch {
		case errors.Is(err, adminstore.ErrPaymentUnderpaid):
			s.log.Error("gateway collected less than the invoice; not credited",
				"account", email, "invoice", p.ID, "invoiced", p.Amount, "paid", v.AmountUSD)
			out = append(out, result{Invoice: p.ID, Paid: false, Amount: p.Amount, Status: "underpaid", PlanID: p.PlanID})
			continue
		case err != nil && !errors.Is(err, adminstore.ErrPaymentAlreadySettled):
			s.log.Error("confirmed payment could not be credited", "invoice", p.ID, "error", err)
			continue
		}
		balance, credited = b, true
		s.log.Info("wallet credited", "account", email, "invoice", p.ID, "amount", p.Amount, "gateway", v.Gateway, "balance", b)
		out = append(out, result{Invoice: p.ID, Paid: true, Amount: p.Amount, Status: "success", PlanID: p.PlanID})

		// The top-up was raised to buy a plan: buy it now, in the same visit.
		// The switch was the buyer's choice when they paid for it.
		if settled.PlanID != "" && err == nil {
			plan, ok := s.planByID(settled.PlanID)
			if !ok {
				s.log.Warn("paid-for plan no longer exists; credit kept", "account", email, "plan", settled.PlanID)
				continue
			}
			sub, err := s.buyPlan(email, plan, true, "invoice:"+p.ID)
			if err != nil {
				s.log.Error("plan paid for but not activated; credit kept", "account", email, "plan", plan.ID, "error", err)
				continue
			}
			s.log.Info("subscribed", "owner", email, "plan", plan.ID, "price", plan.PriceUSD, "until", sub.ExpiresAt, "via", p.ID)
			subscribed = map[string]any{"plan_id": sub.PlanID, "name": sub.Name, "expires_at": sub.ExpiresAt}
			if u := s.admin.GetUser(email); u != nil {
				balance = u.Balance
			}
		}
	}

	res := map[string]any{"payments": out, "credited": credited, "failed": failed}
	if credited {
		res["balance"] = balance
	}
	if subscribed != nil {
		res["subscribed"] = subscribed
	}
	writeJSON(w, http.StatusOK, res)
}

// publicURL is the base the payer's browser reached us on, so the gateway sends
// them back to the same host they started from — including the Iran mirror,
// whose proxy keeps the upstream Host as gate.nabuxai.com and puts the
// browser's host in X-Forwarded-Host.
func (s *Server) publicURL(r *http.Request) string {
	return publicBase(r)
}

func (s *Server) consoleOverview(w http.ResponseWriter, r *http.Request) {
	type providerInfo struct {
		Name        string `json:"name"`
		Passthrough bool   `json:"passthrough"`
	}

	providers := make([]providerInfo, 0)
	for _, name := range s.router.ProviderNames() {
		providers = append(providers, providerInfo{Name: name, Passthrough: s.router.IsPassthrough(name)})
	}

	isAdmin, _ := r.Context().Value(consoleAdminCtxKey{}).(bool)
	email, _ := r.Context().Value(consoleEmailCtxKey{}).(string)

	allowedProviders := make(map[string]bool)
	if !isAdmin {
		for _, t := range s.admin.Tokens() {
			if strings.EqualFold(t.Owner, email) {
				for _, p := range t.Providers {
					allowedProviders[p] = true
				}
			}
		}
	}

	aliases := make([]map[string]any, 0)
	for _, a := range s.router.AliasInfos() {
		if !isAdmin && len(allowedProviders) > 0 && a.Owner != "agent" && a.Owner != "flow" {
			if !allowedProviders[a.Owner] {
				continue
			}
		}
		aliases = append(aliases, map[string]any{"id": a.ID, "owner": a.Owner})
	}

	// Config-declared keys are listed by project name only. Their secrets live
	// in the deployment's environment and the gateway never sees them in a form
	// worth showing — and a console that displayed keys would be a console worth
	// stealing.
	// Scoped exactly as /api/usage is. Closing the leak there and leaving it
	// open here would have moved the door rather than shut it: this is the same
	// per-project spend, and the panel's own dashboard reads it from here.
	//
	// config_keys names the projects declared in the deployment's config, which
	// is the operator's inventory rather than any one customer's, so a
	// non-admin gets an empty list instead of a filtered one.
	usageByProject := map[string]adminstore.Counters{}
	configKeys := []string{}
	if isAdmin {
		usageByProject, _, _ = s.admin.Usage()
		configKeys = s.policy.Projects()
	} else {
		usageByProject = s.admin.UsageForOwner(email)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"providers":   providers,
		"aliases":     aliases,
		"agents":      s.agents.Names(),
		"config_keys": configKeys,
		"usage":       usageByProject,
	})
}

type consoleEmailCtxKey struct{}

type consoleAdminCtxKey struct{}

func (s *Server) canEditToken(r *http.Request, name string) bool {
	isAdmin, _ := r.Context().Value(consoleAdminCtxKey{}).(bool)
	if isAdmin {
		return true
	}
	email, _ := r.Context().Value(consoleEmailCtxKey{}).(string)
	if email == "" {
		return false
	}
	for _, t := range s.admin.Tokens() {
		if strings.EqualFold(t.Name, name) {
			return strings.EqualFold(t.Owner, email)
		}
	}
	return false
}

func requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		isAdmin, _ := r.Context().Value(consoleAdminCtxKey{}).(bool)
		if !isAdmin {
			writeError(w, http.StatusForbidden, "only admins can do this")
			return
		}
		next(w, r)
	}
}

// consoleContinue is sign-in and sign-up as one step: the form asks for an
// email and a password and this decides which it was.
//
//   - An administrator's username, or an account with a password: sign in.
//   - No account with that address: answer new_account, and the form asks for
//     the password once more; sent again with create, the account is made and
//     signed in. Creating on the first press would turn a typo in a returning
//     user's address into a second, empty account.
//   - An account with no password (made through NabuAuth or Google): answer
//     use_sso, since letting whoever typed the address set its password would
//     hand them the account.
func (s *Server) consoleContinue(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Create   bool   `json:"create"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	c.Username = strings.TrimSpace(c.Username)
	if !strings.Contains(c.Username, "@") {
		// Not an email: only an administrator's username can be meant.
		s.startConsoleSession(w, r, c.Username, c.Password)
		return
	}
	switch s.admin.AccountState(c.Username) {
	case "sso":
		writeErrorCode(w, http.StatusConflict, "use_sso",
			"this account signs in with Nabu or Google; use that button", nil)
	case "none":
		if !c.Create {
			writeJSON(w, http.StatusOK, map[string]any{"authenticated": false, "new_account": true})
			return
		}
		if err := s.admin.SignupUser(c.Username, c.Password); err != nil {
			code := "signup_failed"
			switch {
			case errors.Is(err, adminstore.ErrInvalidEmail):
				code = "invalid_email"
			case errors.Is(err, adminstore.ErrShortPassword):
				code = "short_password"
			}
			writeErrorCode(w, http.StatusBadRequest, code, err.Error(), nil)
			return
		}
		s.log.Info("account created", "account", strings.ToLower(c.Username))
		s.startConsoleSession(w, r, c.Username, c.Password)
	default:
		s.startConsoleSession(w, r, c.Username, c.Password)
	}
}

func (s *Server) consoleSignup(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := s.admin.SignupUser(c.Username, c.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.startConsoleSession(w, r, c.Username, c.Password)
}

func (s *Server) listUsers(w http.ResponseWriter, _ *http.Request) {
	if s.admin == nil {
		writeJSON(w, http.StatusOK, map[string]any{"users": []any{}})
		return
	}
	// Projected through accountView for the same reason /api/me is: ListUsers
	// hands back the stored records, whose Salt and Hash are tagged for JSON.
	// Being an administrator is a reason to see who holds an account and what
	// they have spent, not a reason to be handed everyone's password hash.
	users := s.admin.ListUsers()
	view := make([]accountView, 0, len(users))
	for _, u := range users {
		view = append(view, accountView{
			Email:    u.Email,
			Name:     u.Name,
			Balance:  u.Balance,
			Payments: u.Payments,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": view})
}

func (s *Server) adminRechargeUser(w http.ResponseWriter, r *http.Request) {
	by, _ := r.Context().Value(consoleEmailCtxKey{}).(string)
	var body struct {
		Email  string  `json:"email"`
		Amount float64 `json:"amount"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if s.admin == nil {
		writeError(w, http.StatusInternalServerError, "no admin store")
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	amount := roundCents(body.Amount)
	// A typo in the address used to create a fresh account holding the money,
	// and a negative or zero amount was accepted and answered "ok".
	if s.admin.GetUser(email) == nil {
		writeError(w, http.StatusNotFound, "no account with that email")
		return
	}
	if amount <= 0 || amount > 100000 {
		writeError(w, http.StatusBadRequest, "amount must be a positive number of dollars")
		return
	}
	balance := s.admin.AddPayment(email, amount, "success", "manual-"+fmt.Sprint(time.Now().UnixNano()))
	s.log.Info("wallet credited by admin", "account", email, "amount", amount, "by", by, "balance", balance)
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "balance": balance})
}
