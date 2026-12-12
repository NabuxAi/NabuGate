// Command gateway starts the NabuGate AI/LLM gateway.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"nabugate/internal/adminstore"
	"nabugate/internal/memory"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"nabugate/internal/config"
	"nabugate/internal/mcp"
	"nabugate/internal/nabupay"
	"nabugate/internal/photos"
	"nabugate/internal/policy"
	"nabugate/internal/preset"
	"nabugate/internal/router"
	"nabugate/internal/server"
	"nabugate/internal/usage"
	"nabugate/web"
)

// defaultPayGateway is the gateway used when NABUPAY_GATEWAY is unset. It must
// be one the bridge can actually start a hosted checkout with.
const defaultPayGateway = "aqayepardakht"

// defaultMCPTokenEnv is where the MCP token is read from when mcp.token_env is
// blank. The value is never in the config file, only the name of the variable
// carrying it — the same rule every provider key here follows.
const defaultMCPTokenEnv = "NABUGATE_MCP_TOKEN"

// liveRelayFrom reads the relay flag and the vendor keys the relay dials with.
// The keys are the same env vars the chat adapters already use. An empty key
// leaves that side of the relay answering 503; it is never written into the
// config file.
func liveRelayFrom(cfg *config.Config) server.LiveRelay {
	r := server.LiveRelay{
		Enabled:     cfg.LiveRelay.Enabled,
		MaxSession:  time.Duration(cfg.LiveRelay.MaxMinutes) * time.Minute,
		MaxSessions: cfg.LiveRelay.MaxSessionsPerKey,
	}
	if p, ok := cfg.Providers["openai"]; ok {
		r.OpenAIBase = p.BaseURL
		if p.APIKeyEnv != "" {
			r.OpenAIKey = os.Getenv(p.APIKeyEnv)
		}
	}
	if p, ok := cfg.Providers["gemini"]; ok {
		r.GeminiBase = p.BaseURL
		if p.APIKeyEnv != "" {
			r.GeminiKey = os.Getenv(p.APIKeyEnv)
		}
	}
	return r
}

func main() {
	configPath := flag.String("config", envOr("NABU_CONFIG", "config.yaml"),
		"path to the YAML config file (ignored when the NABU_CONFIG_YAML env var holds the config inline)")
	selfTest := flag.Bool("selftest", false,
		"ask every advertised chat and embedding alias to do one small real request, report which answer, and exit")
	selfTestAll := flag.Bool("selftest-all", false,
		"as -selftest, and also exercise image and audio aliases (these cost money per call)")
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Resolve(*configPath)
	if err != nil {
		log.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	// Before the server starts: this answers "does the thing consumers depend
	// on actually work", which /healthz does not. Exits non-zero on any failure
	// so it can gate a deploy rather than be read and forgotten.
	if *selfTest || *selfTestAll {
		os.Exit(runSelfTest(cfg, *selfTestAll))
	}

	// Routerah publishes a complete public price catalogue separately from
	// /v1/models. Do not turn on a gateway-paid provider without its rates:
	// an unpriced request would otherwise charge a customer $0 while spending
	// the upstream account's money. An absent key keeps it disabled as usual.
	var routerahRates map[string]usage.Price
	if p, ok := cfg.Providers["routerah"]; ok && p.Enabled &&
		strings.TrimSpace(os.Getenv(p.APIKeyEnv)) != "" {
		rates, err := fetchRouterahRates(p.ModelsURL)
		if err != nil {
			log.Error("routerah disabled: price catalog could not be loaded", "error", err)
			p.Enabled = false
			cfg.Providers["routerah"] = p
		} else {
			routerahRates = rates
			log.Info("routerah catalogue prices loaded", "count", len(rates))
		}
	}

	adapters, warnings := cfg.BuildAdapters()
	for _, w := range warnings {
		log.Warn(w)
	}
	if len(adapters) == 0 {
		log.Error("no providers available; set provider API keys and try again")
		os.Exit(1)
	}

	passthrough := cfg.Passthroughs(adapters)
	r := router.New(adapters, cfg.Models, cfg.Images, cfg.Audio, cfg.Embeddings, cfg.Transcription, passthrough, log)
	// Bring your own key: a request may carry its own upstream credentials, and
	// the router builds an adapter for them through the same factory the
	// gateway's own providers came from.
	r.SetCallerAdapter(cfg.CallerAdapter)
	r.SetRegistry(cfg.Registry)
	r.SetLive(cfg.Live)
	r.SetDecisions(cfg.Decisions)
	r.SetVideos(cfg.Videos)
	// Checked before the first call, because no call would ever report it: a
	// live alias with no per-minute price connects fine and bills nothing. The
	// alias is refused alone; everything else keeps serving.
	liveProblems := cfg.LiveProblems()
	for alias, reason := range liveProblems {
		log.Error("live alias refused", "alias", alias, "reason", reason)
	}
	r.SetLiveProblems(liveProblems)
	r.SetVoices(cfg.Voices)
	// An unpriced route is the same mistake for every other capability, except
	// that it is not refused: the call is served and metered at nothing while the
	// vendor bills the gateway. Said at start-up, because nothing else would say it.
	for route, aliases := range cfg.UnpricedRoutes() {
		log.Warn("unpriced route: calls served here are billed at nothing", "route", route, "aliases", strings.Join(aliases, ","))
	}
	enforcer := policy.New(cfg.Server.APIKeys, cfg.Server.Keys)
	tracker := usage.New(cfg.Pricing)
	if routerahRates != nil {
		tracker.SetProviderPrices("routerah", routerahRates)
		// Keep catalog prices current without rebuilding the gateway or
		// interrupting traffic. Failed refreshes retain the last good rates.
		modelsURL := cfg.Providers["routerah"].ModelsURL
		go func() {
			ticker := time.NewTicker(15 * time.Minute)
			defer ticker.Stop()
			for range ticker.C {
				rates, err := fetchRouterahRates(modelsURL)
				if err != nil {
					log.Warn("routerah price refresh failed; keeping last good rates", "error", err)
					continue
				}
				tracker.SetProviderPrices("routerah", rates)
				log.Info("routerah catalogue prices refreshed", "count", len(rates))
			}
		}()
	}
	agents, agentWarnings := cfg.BuildAgents()
	for _, w := range agentWarnings {
		log.Warn(w)
	}
	flows, flowWarnings := cfg.BuildFlows()
	for _, w := range flowWarnings {
		log.Warn(w)
	}
	presets, presetWarnings := preset.Load(cfg.SkillsDir, cfg.TemplatesDir)
	for _, w := range presetWarnings {
		log.Warn(w)
	}
	srv := server.New(r, enforcer, tracker, agents, log).WithFlows(flows).WithPresets(presets).WithRemoteMCP(cfg.RemoteMCP)
	// What the config knows about providers the router never sees: the ones
	// with no key set, and whether spending the gateway's key on them needs
	// approval. The console catalogue is built from this.
	srv.SetProviderMetas(cfg.ProviderMetas())
	srv.SetPlans(cfg.Plans)
	// Browser origins allowed to call the gateway. Empty — the default — sends
	// no CORS headers at all, so a deployment that names none is unchanged.
	srv.SetCORSOrigins(cfg.Server.CORSOrigins)
	srv.SetLiveRelay(liveRelayFrom(cfg))

	// Real payments, through the NabuPay bridge NabuDesk exposes. The gateways
	// themselves are configured there; NabuGate owns the wallet and so decides
	// when a balance moves, but never handles merchant credentials.
	//
	// Unset means no gateway: the panel says top-ups are unavailable, which is
	// the honest answer and the one that was missing while the button simply
	// added to the balance.
	payClient := nabupay.New(
		os.Getenv("NABUPAY_URL"),
		envOr("NABUPAY_APP_ID", "gate"),
		os.Getenv("NABUPAY_SECRET"),
	)
	// Not zarinpal. ZarinpalGateway extends LarapayGateway, which implements
	// PaymentGateway but NOT HostedCheckout — and the bridge refuses anything
	// that is not a HostedCheckout with "cannot start a payment for an invoice".
	// So this default produced a 422 on the first top-up of any deployment that
	// did not override it.
	srv = srv.WithPayments(payClient, envOr("NABUPAY_GATEWAY", defaultPayGateway))
	if payClient.Configured() {
		log.Info("payments enabled", "bridge", os.Getenv("NABUPAY_URL"),
			"default_gateway", envOr("NABUPAY_GATEWAY", defaultPayGateway))
	} else {
		log.Info("payments disabled (NABUPAY_URL or NABUPAY_SECRET not set): the panel will say top-ups are unavailable")
	}

	// The Iranian NabuPay (pay.nabuxai.ir): optional. When set, a payer who
	// opened a .ir host is invoiced there, so the hosted checkout and the
	// bank methods it lists (the AccountCity bank relay among them) are the
	// Iranian instance's. Signed with NABUPAY_IR_SECRET, or NABUPAY_SECRET
	// when that is unset.
	irPay := nabupay.New(
		os.Getenv("NABUPAY_IR_URL"),
		envOr("NABUPAY_APP_ID", "gate"),
		envOr("NABUPAY_IR_SECRET", os.Getenv("NABUPAY_SECRET")),
	)
	srv = srv.WithIranPayments(irPay)
	if irPay.Configured() {
		log.Info("iranian payment bridge enabled", "bridge", os.Getenv("NABUPAY_IR_URL"))
	}

	// Console state: accounts, console-minted project tokens, and usage that
	// survives a restart. Mount a volume at NABU_STATE_DIR to keep it — without
	// one the file lives in the container and every redeploy loses the admin
	// account and the tokens minted from the console.
	stateDir := os.Getenv("NABU_STATE_DIR")
	if stateDir == "" {
		stateDir = "/data"
	}

	// Live sessions are signalled now and billed later, from usage reported
	// while the call runs. On the state volume, so a redeploy mid-call does not
	// turn the rest of its minutes into "unknown live session" — unbilled.
	if err := srv.SetLiveStateFile(filepath.Join(stateDir, "live-sessions.json")); err != nil {
		log.Warn("live session registry is memory-only", "error", err)
	}

	// Video jobs are started now and billed when a poll first sees them done.
	// On the state volume, so a redeploy mid-render neither strands the job
	// nor bills it a second time.
	if err := srv.SetVideoStateFile(filepath.Join(stateDir, "video-jobs.json")); err != nil {
		log.Warn("video job registry is memory-only", "error", err)
	}

	// Conversation memory: a project sends conversation_id and the gateway
	// replays that conversation's history. Same volume as the console state.
	if mem, err := memory.Open(filepath.Join(stateDir, "conversations")); err != nil {
		log.Warn("conversation memory unavailable", "error", err)
	} else {
		srv.SetMemory(mem)
		log.Info("conversation memory enabled", "dir", filepath.Join(stateDir, "conversations"))
	}
	adminState, err := adminstore.Open(filepath.Join(stateDir, "console.json"))
	if errors.Is(err, adminstore.ErrStoreLocked) {
		// Fatal, unlike every other store error below: a second instance on the
		// same state file is two wallets that overwrite each other, and serving
		// traffic from it would bill into the one that loses.
		log.Error("another instance holds the console state; stop it before starting this one", "dir", stateDir)
		os.Exit(1)
	}
	if err != nil {
		adminState = nil
		// Not fatal: the gateway's own routing does not depend on it, and
		// refusing to serve traffic because a console cannot start would be the
		// wrong trade.
		log.Warn("console state unavailable; admin console disabled", "error", err)
	} else {
		srv.SetAdminStore(adminState)
		if err := srv.SetRequestHistory(stateDir); err != nil {
			log.Error("persistent request history unavailable; refusing to start without audit storage", "error", err)
			os.Exit(1)
		}

		if adminState.NeedsSetup() {
			log.Info("admin console has no account yet; create one at /admin/")
		}
		// Usage is accumulated in memory and flushed here, because a disk write
		// per request would cost more than a cheap completion does.
		go func() {
			t := time.NewTicker(30 * time.Second)
			defer t.Stop()
			for range t.C {
				if err := adminState.Persist(); err != nil {
					log.Warn("persist console usage", "error", err)
				}
			}
		}()
	}

	// Stock-photo proxy (Pexels): enabled purely by PEXELS_API_KEY, so photos
	// ride the same gateway key/policy as every other capability.
	if photoClient := photos.New(os.Getenv("PEXELS_API_KEY"), os.Getenv("PEXELS_BASE_URL")); photoClient != nil {
		srv.WithPhotos(photoClient)
		log.Info("photo proxy enabled (pexels)")
	} else {
		log.Info("photo proxy disabled (PEXELS_API_KEY not set)")
	}

	if !enforcer.Enabled() {
		// A gateway that holds provider secrets and spends money must not come up
		// open by accident (e.g. NABU_API_KEY left unset). Fail closed unless the
		// operator explicitly opts into an unauthenticated gateway.
		if os.Getenv("NABU_ALLOW_NO_AUTH") == "" {
			log.Error("refusing to start with authentication disabled: no api keys configured " +
				"(set NABU_API_KEY, or server.api_keys in your config; " +
				"set NABU_ALLOW_NO_AUTH=1 to run an open gateway for local dev)")
			os.Exit(1)
		}
		log.Warn("authentication is DISABLED (NABU_ALLOW_NO_AUTH set): the gateway is open to anyone who can reach it")
	}

	providerNames := make([]string, 0, len(adapters))
	for name := range adapters {
		providerNames = append(providerNames, name)
	}
	passthroughNames := make([]string, 0, len(passthrough))
	for name := range passthrough {
		passthroughNames = append(passthroughNames, name)
	}
	log.Info("nabugate starting",
		"port", cfg.Server.Port,
		"providers", providerNames,
		"aliases", r.Aliases(),
		"passthrough", passthroughNames,
		"agents", agents.Names(),
	)
	if _, ok := web.Assets(); ok {
		log.Info("admin console available", "path", "/admin/")
	}

	// The MCP endpoint: a read-only view of this gateway for AI clients, on its
	// own path behind its own token. Disabled without a token, and said so out
	// loud — a 404 on /mcp with nothing in the log is a support conversation.
	//
	// Deliberately NOT the fail-closed treatment the gateway key gets above.
	// An absent MCP token must not take the gateway down; disabled-and-said-so
	// is the right trade, and open-with-no-token never is.
	mcpToken := ""
	if cfg.MCP.Enabled {
		tokenEnv := cfg.MCP.TokenEnv
		if tokenEnv == "" {
			tokenEnv = defaultMCPTokenEnv
		}

		mcpToken = os.Getenv(tokenEnv)
		if mcpToken == "" {
			log.Warn("mcp disabled: its token variable is unset", "var", tokenEnv)
		}
	} else {
		// Said out loud for the same reason the branch above is. Config often
		// arrives inline through NABU_CONFIG_YAML on this deployment, and an
		// inline config that predates this block leaves mcp.enabled false — so
		// an operator can set the token, get a 404 on /mcp, and find nothing
		// anywhere explaining why.
		log.Warn("mcp disabled: this deployment's config has no `mcp: {enabled: true}` block",
			"var", defaultMCPTokenEnv)
	}

	mcpServer := mcp.New("nabugate", mcp.Version, cfg.MCP.Path, mcpToken, log)
	mcp.Register(mcpServer, r, tracker, agents, srv.Requests())
	srv = srv.WithMCP(mcpServer)

	if mcpServer.Enabled() {
		log.Info("mcp endpoint enabled", "path", mcpServer.Path())
	}

	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// Bound how long a client may take to send its request body (slow-loris);
		// intentionally no WriteTimeout, which would sever long SSE streams.
		ReadTimeout: 60 * time.Second,
	}
	// Graceful shutdown. Without it, SIGTERM killed the process outright — which
	// cut in-flight streams and, once usage became persistent, dropped up to a
	// full flush interval of counters on every redeploy. That is exactly the
	// "the numbers are not real" symptom the console had.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server stopped", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	log.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Warn("shutdown", "error", err)
	}
	if adminState != nil {
		// Last write, after the listener has stopped, so nothing is still
		// incrementing the counters we are about to persist.
		if err := adminState.Persist(); err != nil {
			log.Warn("persist console usage on shutdown", "error", err)
		}
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
