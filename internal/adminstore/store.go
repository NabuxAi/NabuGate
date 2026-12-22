// Package adminstore holds the gateway's mutable state: admin accounts, the
// project tokens minted from the console, and usage counters that survive a
// restart.
//
// A JSON file on a volume, not a database. The gateway is otherwise a static
// binary reading a baked config, and everything here fits in memory and is
// written a few times a minute — a database would be a second thing to deploy,
// back up and fail. Writes are atomic (temp file + rename) so a crash mid-write
// leaves the previous state rather than a truncated one.
//
// Tokens declared in config.yaml keep working exactly as before; these are
// merged on top, so the console is additive rather than a migration.
package adminstore

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"nabugate/internal/policy"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrBadCredentials = errors.New("invalid username or password")
	ErrNoSession      = errors.New("no valid session")
	ErrTokenNotFound  = errors.New("token not found")
	ErrNameTaken      = errors.New("that name is taken or was used by an earlier key — pick another")
)

// pbkdf2 cost. 600k SHA-256 iterations is the OWASP figure; it costs a few
// hundred milliseconds per login, which is unnoticeable for a console and
// expensive at scale for anyone who steals the file.
const (
	pbkdfIterations = 600_000
	pbkdfKeyLen     = 32
	saltLen         = 16
)

// SessionTTL is how long a console login lasts.
const SessionTTL = 12 * time.Hour

// Admin is a console account. The password is never stored, only its PBKDF2
// derivation and the salt it used.
type Admin struct {
	Username  string    `json:"username"`
	Salt      string    `json:"salt"`
	Hash      string    `json:"hash"`
	CreatedAt time.Time `json:"created_at"`
}

// Token is a project key minted from the console.

type Payment struct {
	ID string `json:"id"`
	// Bridge names the NabuPay instance that raised the invoice: "" for the
	// main one (NABUPAY_URL), "ir" for the Iranian one (NABUPAY_IR_URL). Each
	// keeps its own invoices, so settling must ask the one that issued it.
	Bridge    string    `json:"bridge,omitempty"`
	Amount    float64   `json:"amount"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	// Kind says what the row is: "topup" (money in through the bridge),
	// "plan" (a plan bought from the balance, a negative amount), "plan-credit"
	// (credit a plan bundles), "admin" (an operator's top-up). Rows written
	// before it existed carry none and are top-ups or legacy statuses.
	Kind string `json:"kind,omitempty"`
	// PlanID on a pending top-up is the plan to buy the moment it is credited:
	// "pay the difference and activate" is one action for the buyer.
	PlanID string `json:"plan_id,omitempty"`
	// PaidUSD is what the bridge said was collected, when it said.
	PaidUSD float64 `json:"paid_usd,omitempty"`
	// Gateway is the method the payer used, when the bridge said.
	Gateway string `json:"gateway,omitempty"`
}

type User struct {
	Email string `json:"email"`
	Salt  string `json:"salt"`
	Hash  string `json:"hash"`

	Balance float64 `json:"balance"`
	Name    string  `json:"name"`
	// FirstName, LastName and Mobile are what the email-first sign-up form
	// asks for. Name stays the display name (first and last together) so
	// everything that already reads it keeps working.
	FirstName string    `json:"first_name,omitempty"`
	LastName  string    `json:"last_name,omitempty"`
	Mobile    string    `json:"mobile,omitempty"`
	Payments  []Payment `json:"payments,omitempty"`

	// ProviderKeys are the user's own upstream credentials, sealed. Never
	// serialize a User straight to an API response: build a projection that
	// carries the prefix and nothing else. Handlers today all do — accountView
	// in console.go is the pattern — and this field is why they must keep to it.
	ProviderKeys map[string][]StoredKey `json:"provider_keys,omitempty"`

	// Subscription is what lets this user spend the gateway's own vendor keys,
	// and at what rate. A pointer because most users have never bought one, and
	// an empty struct in every record would be a lie about its dates.
	Subscription *Subscription `json:"subscription,omitempty"`
}

type Token struct {
	Name      string   `json:"name"`   // the project name usage is attributed to
	Prefix    string   `json:"prefix"` // first characters, so the console can identify it
	Hash      string   `json:"hash"`   // SHA-256 of the token; the token itself is shown once
	Allow     []string `json:"allow"`  // alias globs
	RateLimit int      `json:"rate_limit"`

	// AllowedOrigins restricts where a request may come from. Empty means
	// anywhere. Matched against the request's Origin header, falling back to
	// Referer — a browser sets those and cannot forge them cross-site, which is
	// what makes this useful for a key embedded in a web app.
	AllowedOrigins []string `json:"allowed_origins"`
	Owner          string   `json:"owner,omitempty"`
	Providers      []string `json:"providers,omitempty"`
	RoutingProfile string   `json:"routing_profile,omitempty"`

	Workspace        string  `json:"workspace,omitempty"`
	StudioTeamID     string  `json:"studio_team_id,omitempty"`
	DailyBudgetUSD   float64 `json:"daily_budget_usd,omitempty"`
	MonthlyBudgetUSD float64 `json:"monthly_budget_usd,omitempty"`

	Disabled  bool      `json:"disabled"`
	CreatedAt time.Time `json:"created_at"`
	LastUsed  time.Time `json:"last_used,omitempty"`
}

// Counters is the persisted usage for one project.
type Counters struct {
	Requests         int64 `json:"requests"`
	PromptTokens     int64 `json:"prompt_tokens"`
	CompletionTokens int64 `json:"completion_tokens"`
	// CostUSD is what callers were charged: what left their balances.
	CostUSD float64 `json:"cost_usd"`
	// ProviderCostUSD is what the vendors charged the gateway for the same calls,
	// at list price. It is below CostUSD by a plan's markup, and zero for calls
	// served on the caller's own vendor key, which the gateway did not pay for.
	// Counters written before it existed carry none.
	ProviderCostUSD float64 `json:"provider_cost_usd"`
	Denied          int64   `json:"denied"`

	// The honesty counters, added additively the same way ProviderCostUSD was:
	// state files written before them carry none, and a consumer of the old
	// shape keeps decoding. Unpriced = calls on a model with no price in the
	// config (metered at nothing on purpose, now visibly). Estimated = calls
	// whose token counts are the gateway's own guess. Failed = vendor work on
	// requests that never completed — real vendor cost, no caller charge.
	UnpricedRequests  int64 `json:"unpriced_requests"`
	EstimatedRequests int64 `json:"estimated_requests"`
	FailedRequests    int64 `json:"failed_requests"`

	// The physical units a non-token call consumed, in the unit its vendor
	// bills: seconds of audio, images made, characters spoken.
	AudioSeconds float64 `json:"audio_seconds"`
	Images       int64   `json:"images"`
	Characters   int64   `json:"characters"`
}

// UsageEntry is one metered call's share of the counters.
type UsageEntry struct {
	// Requests is how many requests the call adds: one, or none for a further
	// usage report on a live session that has already been counted.
	Requests         int64
	PromptTokens     int64
	CompletionTokens int64
	CostUSD          float64
	ProviderCostUSD  float64
	// Unpriced marks a call on a model with no price in the config; Estimated
	// marks token counts the gateway guessed; Failed marks work the vendor did
	// on a request that never completed. Each lands in its own counter so a
	// metered-at-nothing call never reads as a free month.
	Unpriced  bool
	Estimated bool
	Failed    bool
	// The physical units the call consumed, in its vendor's billing unit.
	AudioSeconds float64
	Images       int
	Characters   int
}

func (c *Counters) add(e UsageEntry) {
	c.Requests += e.Requests
	c.PromptTokens += e.PromptTokens
	c.CompletionTokens += e.CompletionTokens
	c.CostUSD += e.CostUSD
	c.ProviderCostUSD += e.ProviderCostUSD
	if e.Unpriced {
		c.UnpricedRequests++
	}
	if e.Estimated {
		c.EstimatedRequests++
	}
	if e.Failed {
		c.FailedRequests++
	}
	c.AudioSeconds += e.AudioSeconds
	c.Images += int64(e.Images)
	c.Characters += int64(e.Characters)
}

// AgentRecord is a console-managed sub-agent, persisted so it survives a
// restart. Agents declared in config/YAML are separate and not stored here; the
// server merges both into the live registry at startup.
type AgentRecord struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Model       string    `json:"model"` // underlying chat alias or "<provider>/<model>"
	System      string    `json:"system"`
	Temperature *float64  `json:"temperature,omitempty"`
	MaxTokens   *int      `json:"max_tokens,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at,omitempty"`
}

// FlowRecord is a console-managed flow, persisted so it survives a restart.
// Flows declared in config/YAML are separate and not stored here; the server
// merges both into the live registry at startup, the same way agents are.
type FlowRecord struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Steps       []FlowStepRecord `json:"steps"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at,omitempty"`
}

// FlowStepRecord is one link as the console stores it.
type FlowStepRecord struct {
	Agent    string `json:"agent"`
	Label    string `json:"label,omitempty"`
	Input    string `json:"input,omitempty"`
	Optional bool   `json:"optional,omitempty"`
}

type state struct {
	Admins       []Admin             `json:"admins"`
	Tokens       []Token             `json:"tokens"`
	Agents       []AgentRecord       `json:"agents"`
	Flows        []FlowRecord        `json:"flows"`
	Usage        map[string]Counters `json:"usage"`
	UsageByModel map[string]Counters `json:"usage_by_model,omitempty"`
	UsageByProv  map[string]Counters `json:"usage_by_prov,omitempty"`
	// OwnerByModel and OwnerByDay are each customer's spend split by model
	// and by UTC day, keyed by owner email. They are what lets a customer see
	// where their credit went, which per-key totals alone cannot answer.
	OwnerByModel map[string]map[string]Counters `json:"owner_by_model,omitempty"`
	OwnerByDay   map[string]map[string]Counters `json:"owner_by_day,omitempty"`
	// Indexed by token hash, not display name: a deleted name can never pass
	// private usage or budget history to a new owner.
	ProjectBudgetDays  map[string]map[string]float64 `json:"project_budget_days,omitempty"`
	ProjectBudgetSince string                        `json:"project_budget_since,omitempty"`
	StudioTeams        []StudioTeam                  `json:"studio_teams,omitempty"`
	StudioListings     []StudioListing               `json:"studio_listings,omitempty"`
	Sessions           map[string]time.Time          `json:"sessions"`
	UserSessions       map[string]SessionInfo        `json:"user_sessions"`
	Users              map[string]*User              `json:"users,omitempty"` // token hash -> expiry
	// ProviderRequests are asks to spend the gateway's own upstream credential.
	// See provideraccess.go — a grant is additive and never removes access.
	ProviderRequests []ProviderRequest `json:"provider_requests,omitempty"`
	// AliasSettings are what an administrator chose per alias in the console;
	// see aliassettings.go.
	AliasSettings map[string]AliasSetting `json:"alias_settings,omitempty"`
	// Engagement is the public pages' time-on-page counters per UTC day and
	// page; see engagement.go.
	Engagement map[string]map[string]*EngagementDay `json:"engagement,omitempty"`
}

// Store is the persisted gateway state.
type Store struct {
	path     string
	localeMu sync.Mutex

	// secret seals stored provider credentials. Empty means this deployment
	// declines to store them at all; see secrets.go for why that is a refusal
	// rather than a fallback.
	secret []byte

	mu    sync.RWMutex
	st    state
	dirty bool
}

// Open loads the state file, creating an empty one if it does not exist.
func Open(path string) (*Store, error) {
	s := &Store{path: path, secret: DeriveSecret(os.Getenv("NABUGATE_SECRET_KEY")), st: state{
		Usage:        map[string]Counters{},
		UsageByModel: map[string]Counters{},
		UsageByProv:  map[string]Counters{},
		Sessions:     map[string]time.Time{},
		UserSessions: map[string]SessionInfo{},
		Users:        map[string]*User{},
	}}
	s.st.ProjectBudgetSince = time.Now().UTC().Format("2006-01-02")
	if err := lockStateFile(path); err != nil {
		return nil, err
	}

	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("adminstore: create dir: %w", err)
		}
		return s, s.flush()
	case err != nil:
		return nil, fmt.Errorf("adminstore: read %s: %w", path, err)
	}

	if err := json.Unmarshal(raw, &s.st); err != nil {
		return nil, fmt.Errorf("adminstore: parse %s: %w", path, err)
	}
	if s.st.Usage == nil {
		s.st.Usage = map[string]Counters{}
	}
	if s.st.UsageByModel == nil {
		s.st.UsageByModel = map[string]Counters{}
	}
	if s.st.UsageByProv == nil {
		s.st.UsageByProv = map[string]Counters{}
	}
	if s.st.Sessions == nil {
		s.st.Sessions = map[string]time.Time{}
	}
	if s.st.UserSessions == nil {
		s.st.UserSessions = map[string]SessionInfo{}
	}
	if s.st.Users == nil {
		s.st.Users = map[string]*User{}
	}
	s.purgeExpiredLocked()
	return s, nil
}

// flush writes the state atomically: a temp file in the same directory, then a
// rename. A crash mid-write leaves the previous file intact rather than a
// half-written one.
func (s *Store) flush() error {
	raw, err := json.MarshalIndent(s.st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	// Synced before the rename: this file is the wallet, and a rename that
	// reaches the disk ahead of the data it names is an empty wallet after a
	// power cut.
	if _, err := f.Write(raw); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// save writes the state now. dirty is cleared only once the write landed: a
// failed write must leave the change pending, so the periodic Persist retries
// it instead of believing it is on disk.
func (s *Store) save() error {
	if err := s.flush(); err != nil {
		s.dirty = true
		return err
	}
	s.dirty = false
	return nil
}

// ─────────────────────────── admin accounts ────────────────────────────────

// NeedsSetup reports whether no admin exists yet, so the console can offer to
// create the first one instead of a login it can never satisfy.
func (s *Store) NeedsSetup() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.st.Admins) == 0
}

// CreateAdmin adds a console account. The first one may be created without
// authentication (there is nobody to authorise it); the handler enforces that.
func (s *Store) CreateAdmin(username, password string) error {
	username = strings.TrimSpace(strings.ToLower(username))
	if username == "" {
		return errors.New("username is required")
	}
	if len([]rune(password)) < 10 {
		return errors.New("password must be at least 10 characters")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.st.Admins {
		if a.Username == username {
			return errors.New("that username already exists")
		}
	}

	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, pbkdfIterations, pbkdfKeyLen)
	if err != nil {
		return err
	}

	s.st.Admins = append(s.st.Admins, Admin{
		Username:  username,
		Salt:      base64.RawStdEncoding.EncodeToString(salt),
		Hash:      base64.RawStdEncoding.EncodeToString(key),
		CreatedAt: time.Now().UTC(),
	})
	return s.save()
}

// Usernames returns the console account usernames, sorted, so the console can
// list who has admin access. Passwords/hashes are never exposed.
func (s *Store) Usernames() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	names := make([]string, 0, len(s.st.Admins))
	for _, a := range s.st.Admins {
		names = append(names, a.Username)
	}
	sort.Strings(names)
	return names
}

// ─────────────────────────── sub-agents ─────────────────────────────────────

// Agents returns the console-managed sub-agents (a copy, safe to mutate).
func (s *Store) Agents() []AgentRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]AgentRecord, len(s.st.Agents))
	copy(out, s.st.Agents)
	return out
}

// SaveAgent creates or replaces a console-managed agent by name (upsert),
// preserving the original CreatedAt on edit.
func (s *Store) SaveAgent(rec AgentRecord) error {
	rec.Name = strings.TrimSpace(rec.Name)
	if rec.Name == "" {
		return errors.New("agent name is required")
	}
	if strings.TrimSpace(rec.Model) == "" {
		return errors.New("agent model is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	for i := range s.st.Agents {
		if s.st.Agents[i].Name == rec.Name {
			rec.CreatedAt = s.st.Agents[i].CreatedAt
			rec.UpdatedAt = now
			s.st.Agents[i] = rec
			return s.save()
		}
	}
	rec.CreatedAt = now
	s.st.Agents = append(s.st.Agents, rec)
	return s.save()
}

// DeleteAgent removes a console-managed agent by name. Unknown name is a no-op.
func (s *Store) DeleteAgent(name string) error {
	name = strings.TrimSpace(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.st.Agents {
		if s.st.Agents[i].Name == name {
			s.st.Agents = append(s.st.Agents[:i], s.st.Agents[i+1:]...)
			return s.save()
		}
	}
	return nil
}

func (s *Store) Flows() []FlowRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]FlowRecord, len(s.st.Flows))
	copy(out, s.st.Flows)
	return out
}

// SaveFlow creates or replaces a console-managed flow by name (upsert),
// preserving the original CreatedAt on edit.
//
// A flow with no steps is refused here rather than at render time: an empty
// chain is not a chain that does nothing, it is a model name that answers 502
// to whoever calls it next.
func (s *Store) SaveFlow(rec FlowRecord) error {
	rec.Name = strings.TrimSpace(rec.Name)
	if rec.Name == "" {
		return errors.New("flow name is required")
	}
	if len(rec.Steps) == 0 {
		return errors.New("a flow needs at least one step")
	}
	for i := range rec.Steps {
		rec.Steps[i].Agent = strings.TrimSpace(rec.Steps[i].Agent)
		if rec.Steps[i].Agent == "" {
			return fmt.Errorf("step %d names no agent", i+1)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	for i := range s.st.Flows {
		if s.st.Flows[i].Name == rec.Name {
			rec.CreatedAt = s.st.Flows[i].CreatedAt
			rec.UpdatedAt = now
			s.st.Flows[i] = rec
			return s.save()
		}
	}
	rec.CreatedAt = now
	s.st.Flows = append(s.st.Flows, rec)
	return s.save()
}

// DeleteFlow removes a console-managed flow by name. Unknown name is a no-op.
func (s *Store) DeleteFlow(name string) error {
	name = strings.TrimSpace(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.st.Flows {
		if s.st.Flows[i].Name == name {
			s.st.Flows = append(s.st.Flows[:i], s.st.Flows[i+1:]...)
			return s.save()
		}
	}
	return nil
}

// Authenticate verifies a console login and returns a session token.
//
// A missing account and a wrong password return the same error, and the missing
// case still runs a derivation, so neither the message nor the response time
// distinguishes them.
func (s *Store) Authenticate(username, password string) (string, time.Time, error) {
	username = strings.TrimSpace(strings.ToLower(username))

	s.mu.Lock()
	defer s.mu.Unlock()

	var found *Admin
	for i := range s.st.Admins {
		if s.st.Admins[i].Username == username {
			found = &s.st.Admins[i]
			break
		}
	}

	salt, hash := make([]byte, saltLen), make([]byte, pbkdfKeyLen)
	if found != nil {
		salt, _ = base64.RawStdEncoding.DecodeString(found.Salt)
		hash, _ = base64.RawStdEncoding.DecodeString(found.Hash)
	}

	key, err := pbkdf2.Key(sha256.New, password, salt, pbkdfIterations, pbkdfKeyLen)
	if err != nil {
		return "", time.Time{}, err
	}
	if found == nil || subtle.ConstantTimeCompare(key, hash) != 1 {
		return "", time.Time{}, ErrBadCredentials
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	expiry := time.Now().Add(SessionTTL)

	s.purgeExpiredLocked()
	s.st.UserSessions[hashString(token)] = SessionInfo{
		Expiry:  expiry,
		Email:   username,
		IsAdmin: true,
	}
	return token, expiry, s.save()
}

// NewSession issues a console session without a password check.
//
// Used by the single sign-on callback, where NabuAuth has already established
// who the person is and the caller has already checked they are allowed in.
// Nothing here re-authorises: keep that decision at the call site.
func (s *Store) NewSession(email string, isAdmin bool) (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	expiry := time.Now().Add(SessionTTL)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.purgeExpiredLocked()
	s.st.UserSessions[hashString(token)] = SessionInfo{
		Expiry:  expiry,
		Email:   email,
		IsAdmin: isAdmin,
	}
	return token, expiry, s.save()
}

// ValidSession reports whether a console session token is live and returns info.
func (s *Store) ValidSession(token string) (SessionInfo, bool) {
	if token == "" {
		return SessionInfo{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	info, ok := s.st.UserSessions[hashString(token)]
	if ok && time.Now().Before(info.Expiry) {
		return info, true
	}
	// Fallback for old sessions
	exp, okOld := s.st.Sessions[hashString(token)]
	if okOld && time.Now().Before(exp) {
		return SessionInfo{Expiry: exp, Email: "admin", IsAdmin: true}, true
	}
	return SessionInfo{}, false
}

func (s *Store) EndSession(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.st.Sessions, hashString(token))
	delete(s.st.UserSessions, hashString(token))
	return s.save()
}

func (s *Store) purgeExpiredLocked() {
	now := time.Now()
	for h, exp := range s.st.Sessions {
		if now.After(exp) {
			delete(s.st.Sessions, h)
		}
	}
	for h, info := range s.st.UserSessions {
		if now.After(info.Expiry) {
			delete(s.st.UserSessions, h)
		}
	}
}

// ─────────────────────────── project tokens ────────────────────────────────

// NewToken mints a project key. The secret is returned once and never stored;
// only its SHA-256 and a short prefix are kept, so the file cannot be used to
// impersonate a project.
func (s *Store) NewToken(name string, allow []string, rateLimit int, origins []string, owner string, providers []string, profiles ...string) (Token, string, error) {
	profile := ""
	if len(profiles) > 0 {
		profile = profiles[0]
	}
	profile, err := policy.RoutingProfile(profile)
	if err != nil {
		return Token{}, "", err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return Token{}, "", errors.New("a project name is required")
	}
	if len(allow) == 0 {
		return Token{}, "", errors.New("an allow-list is required — a key that reaches everything is an admin key")
	}

	// Usage and debits are keyed by this name. A name in parentheses is the
	// gateway's own bucket ("(admin)", "(flow-test)"), and a name that already
	// has history belongs to a deleted key or a config project: a new key on
	// it would inherit that history and be debited for traffic not its own.
	if strings.HasPrefix(name, "(") {
		return Token{}, "", ErrNameTaken
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.st.Tokens {
		if strings.EqualFold(t.Name, name) {
			return Token{}, "", ErrNameTaken
		}
	}
	for used := range s.st.Usage {
		if strings.EqualFold(used, name) {
			return Token{}, "", ErrNameTaken
		}
	}

	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return Token{}, "", err
	}
	secret := "ng-" + hex.EncodeToString(raw)

	t := Token{
		Name:           name,
		Prefix:         secret[:9],
		Hash:           hashString(secret),
		Allow:          allow,
		RateLimit:      rateLimit,
		AllowedOrigins: origins,
		Owner:          owner,
		Providers:      providers,
		RoutingProfile: profile,
		CreatedAt:      time.Now().UTC(),
	}
	s.st.Tokens = append(s.st.Tokens, t)
	return t, secret, s.save()
}

// Tokens returns the stored tokens, newest first. Hashes are cleared: nothing
// outside this package needs them, and shipping them to a browser would be a
// needless way to leak an offline-crackable value.
// TokensForOwner returns only the keys belonging to one person.
//
// Owner-scoped rather than filtered by the caller, for the same reason the CRM
// puts the tenant in the query: a list that is fetched whole and narrowed
// afterwards is one forgotten branch away from showing somebody else's keys.
// The hash is cleared here as it is in Tokens() — a key is shown once, at
// creation, and never again.
func (s *Store) TokensForOwner(owner string) []Token {
	owner = strings.ToLower(strings.TrimSpace(owner))
	if owner == "" {
		// No owner means no keys, never "all keys". An empty string is what an
		// unauthenticated caller looks like.
		return []Token{}
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	out := []Token{}
	for _, t := range s.st.Tokens {
		if strings.ToLower(t.Owner) != owner {
			continue
		}
		t.Hash = ""
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// UsageForOwner sums what this person's keys have spent, per project.
//
// Usage is recorded against a project name, and a key's Name is that project,
// so the owner's projects are the join. A key that was deleted keeps its usage
// row, which stays out of this total — the figure answers "what are my current
// keys costing", which is the question the panel asks.
// ownerDays is how many days of per-day spend are kept per customer.
const ownerDays = 90

func (s *Store) recordOwnerLocked(owner, model string, e UsageEntry) {
	if s.st.OwnerByModel == nil {
		s.st.OwnerByModel = map[string]map[string]Counters{}
	}
	if s.st.OwnerByDay == nil {
		s.st.OwnerByDay = map[string]map[string]Counters{}
	}
	byModel := s.st.OwnerByModel[owner]
	if byModel == nil {
		byModel = map[string]Counters{}
		s.st.OwnerByModel[owner] = byModel
	}
	c := byModel[model]
	c.add(e)
	byModel[model] = c

	byDay := s.st.OwnerByDay[owner]
	if byDay == nil {
		byDay = map[string]Counters{}
		s.st.OwnerByDay[owner] = byDay
	}
	now := time.Now().UTC()
	day := now.Format("2006-01-02")
	d := byDay[day]
	d.add(e)
	byDay[day] = d
	if len(byDay) > ownerDays {
		cutoff := now.AddDate(0, 0, -ownerDays).Format("2006-01-02")
		for k := range byDay {
			if k < cutoff {
				delete(byDay, k)
			}
		}
	}
}

// OwnerBreakdown returns a customer's spend per model and per UTC day (the
// last `days` days, oldest first, days without traffic omitted).
func (s *Store) OwnerBreakdown(owner string, days int) (map[string]Counters, []DayCounters) {
	owner = strings.ToLower(strings.TrimSpace(owner))
	s.mu.RLock()
	defer s.mu.RUnlock()
	byModel := make(map[string]Counters, len(s.st.OwnerByModel[owner]))
	for k, v := range s.st.OwnerByModel[owner] {
		byModel[k] = v
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -days+1).Format("2006-01-02")
	var out []DayCounters
	for day, c := range s.st.OwnerByDay[owner] {
		if day >= cutoff {
			out = append(out, DayCounters{Date: day, Counters: c})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return byModel, out
}

// DayCounters is one day of a customer's spend.
type DayCounters struct {
	Date string
	Counters
}

func (s *Store) UsageForOwner(owner string) map[string]Counters {
	out := map[string]Counters{}
	for _, t := range s.TokensForOwner(owner) {
		s.mu.RLock()
		c, ok := s.st.Usage[t.Name]
		s.mu.RUnlock()
		if ok {
			out[t.Name] = c
		}
	}
	return out
}

// DeleteTokenForOwner removes a key only when it belongs to this person.
//
// Ownership is part of the delete rather than checked before it, so a race
// between the check and the delete cannot remove somebody else's key.
func (s *Store) DeleteTokenForOwner(owner, name string) error {
	owner = strings.ToLower(strings.TrimSpace(owner))
	if owner == "" {
		return ErrTokenNotFound
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for i, t := range s.st.Tokens {
		// Matched case-insensitively, as DeleteToken does — the two must agree
		// on what counts as the same key or one can delete what the other cannot
		// find.
		if !strings.EqualFold(t.Name, name) {
			continue
		}
		if strings.ToLower(t.Owner) != owner {
			// Same answer as a key that does not exist. Telling them apart says
			// "this key is somebody else's", which is a fact worth not giving.
			return ErrTokenNotFound
		}
		delete(s.st.ProjectBudgetDays, t.Hash)
		s.st.Tokens = append(s.st.Tokens[:i], s.st.Tokens[i+1:]...)
		return s.save()
	}
	return ErrTokenNotFound
}

// HasTokens reports whether any console token exists. A deployment with
// console tokens is one that charges for calls, and must not fall back to the
// open, unauthenticated mode a keyless development checkout runs in.
func (s *Store) HasTokens() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.st.Tokens) > 0
}

func (s *Store) Tokens() []Token {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]Token, len(s.st.Tokens))
	copy(out, s.st.Tokens)
	for i := range out {
		out[i].Hash = ""
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// Lookup resolves a presented secret to its token.
func (s *Store) Lookup(secret string) (Token, bool) {
	if secret == "" {
		return Token{}, false
	}
	h := hashString(secret)

	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.st.Tokens {
		if subtle.ConstantTimeCompare([]byte(t.Hash), []byte(h)) == 1 {
			if t.Disabled {
				return Token{}, false
			}
			return t, true
		}
	}
	return Token{}, false
}

func (s *Store) SetTokenDisabled(name string, disabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.st.Tokens {
		if strings.EqualFold(s.st.Tokens[i].Name, name) {
			s.st.Tokens[i].Disabled = disabled
			return s.save()
		}
	}
	return ErrTokenNotFound
}

func (s *Store) DeleteToken(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.st.Tokens {
		if strings.EqualFold(s.st.Tokens[i].Name, name) {
			delete(s.st.ProjectBudgetDays, s.st.Tokens[i].Hash)
			s.st.Tokens = append(s.st.Tokens[:i], s.st.Tokens[i+1:]...)
			return s.save()
		}
	}
	return ErrTokenNotFound
}

// SetOrigins replaces a token's origin allow-list.
func (s *Store) SetOrigins(name string, origins []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.st.Tokens {
		if strings.EqualFold(s.st.Tokens[i].Name, name) {
			s.st.Tokens[i].AllowedOrigins = origins
			return s.save()
		}
	}
	return ErrTokenNotFound
}

// ─────────────────────────── usage ─────────────────────────────────────────

// RecordUsage accumulates one call against a project. Kept in memory and
// flushed by Persist, because a disk write per request would dominate the cost
// of a cheap completion.
func (s *Store) RecordUsage(project, prov, model string, e UsageEntry) {
	if project == "" {
		project = "(admin)"
	}
	cost := e.CostUSD
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.st.Usage[project]
	c.add(e)
	s.st.Usage[project] = c

	cm := s.st.UsageByModel[model]
	cm.add(e)
	s.st.UsageByModel[model] = cm

	cp := s.st.UsageByProv[prov]
	cp.add(e)
	s.st.UsageByProv[prov] = cp

	// Deduct from the owner's balance if the project corresponds to a token.
	// Matched the same way the token is looked up everywhere else (case-
	// insensitively); an exact compare here would let a key named with a
	// different case than its usage record run unmetered.
	exhausted := false
	budgetReached := false
	for i := range s.st.Tokens {
		t := &s.st.Tokens[i]
		if !strings.EqualFold(t.Name, project) {
			continue
		}
		t.LastUsed = time.Now().UTC()
		if t.Owner != "" {
			budgetReached = s.recordProjectBudgetLocked(*t, cost, t.LastUsed)
			s.recordOwnerLocked(strings.ToLower(t.Owner), model, e)
			if u, ok := s.st.Users[strings.ToLower(t.Owner)]; ok {
				before := u.Balance
				u.Balance -= cost
				exhausted = before > 0 && u.Balance <= 0
			}
		}
		break
	}
	s.dirty = true
	// Debits normally ride the periodic flush; a disk write per request would
	// dominate a cheap completion. The one debit worth paying for is the one
	// that empties the account: lose it to a crash and the next boot serves the
	// customer again on money already spent.
	if exhausted || budgetReached {
		if err := s.save(); err != nil {
			log.Printf("adminstore: persist exhausted balance or project budget for %s: %v", project, err)
		}
	}
}

// RecordDenied counts a request refused by policy or origin, which is what
// makes a misconfigured caller visible instead of merely absent.
func (s *Store) RecordDenied(project string) {
	if project == "" {
		project = "(unknown)"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.st.Usage[project]
	c.Denied++
	s.st.Usage[project] = c
	s.dirty = true
}

// Usage returns the persisted counters per project.
func (s *Store) Usage() (map[string]Counters, map[string]Counters, map[string]Counters) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]Counters, len(s.st.Usage))
	for k, v := range s.st.Usage {
		out[k] = v
	}
	outM := make(map[string]Counters, len(s.st.UsageByModel))
	for k, v := range s.st.UsageByModel {
		outM[k] = v
	}
	outP := make(map[string]Counters, len(s.st.UsageByProv))
	for k, v := range s.st.UsageByProv {
		outP[k] = v
	}
	return out, outM, outP
}

// ResetUsage clears the counters for one project, or all of them when name is
// empty.
func (s *Store) ResetUsage(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == "" {
		s.st.Usage = map[string]Counters{}
		s.st.UsageByModel = map[string]Counters{}
		s.st.UsageByProv = map[string]Counters{}
	} else {
		delete(s.st.Usage, name)
	}
	return s.save()
}

// Persist writes accumulated usage if anything changed. Call it periodically.
func (s *Store) Persist() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.dirty {
		return nil
	}
	return s.save()
}

func hashString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// SetProviders replaces a token's provider allow-list.
func (s *Store) SetProviders(name string, providers []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.st.Tokens {
		if strings.EqualFold(s.st.Tokens[i].Name, name) {
			s.st.Tokens[i].Providers = providers
			return s.save()
		}
	}
	return ErrTokenNotFound
}

func (s *Store) SetRoutingProfile(name, raw string) error {
	profile, err := policy.RoutingProfile(raw)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.st.Tokens {
		if strings.EqualFold(s.st.Tokens[i].Name, name) {
			s.st.Tokens[i].RoutingProfile = profile
			return s.save()
		}
	}
	return ErrTokenNotFound
}

type SessionInfo struct {
	Expiry  time.Time `json:"expiry"`
	Email   string    `json:"email"`
	IsAdmin bool      `json:"is_admin"`
}

func (s *Store) GetUser(email string) *User {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.st.Users == nil {
		return nil
	}
	u := s.st.Users[strings.ToLower(email)]
	if u == nil {
		return nil
	}
	cpy := *u
	return &cpy
}

func (s *Store) AddPayment(email string, amount float64, status string, id string) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.st.Users == nil {
		s.st.Users = make(map[string]*User)
	}
	email = strings.ToLower(email)
	u := s.st.Users[email]
	if u == nil {
		u = &User{Email: email}
		s.st.Users[email] = u
	}
	// Anything not explicitly a failure moves the balance. This read
	// `status == "success"` and nothing else, so the admin screen's manual
	// top-up — which passes "admin-recharge" — recorded a payment row and
	// credited nothing: the operator saw "ok", the customer saw no money.
	if status != "failed" && status != "pending" {
		u.Balance += amount
	}
	kind := ""
	if strings.HasPrefix(id, "manual-") {
		kind = "admin"
	}
	u.Payments = append(u.Payments, Payment{
		ID:        id,
		Amount:    amount,
		Status:    status,
		CreatedAt: time.Now(),
		Kind:      kind,
	})
	if err := s.save(); err != nil {
		log.Printf("adminstore: persist payment %s for %s: %v", id, email, err)
	}
	return u.Balance
}

// Account rules the sign-in form states, enforced here because the form is
// not the only client: a password the hint calls too short was accepted.
var (
	ErrInvalidEmail  = errors.New("enter a valid email address")
	ErrShortPassword = errors.New("the password must be at least 10 characters")
)

// ValidEmail is a sanity check, not RFC 5322: one @, something before it, a
// dot after it, no spaces.
func ValidEmail(email string) bool {
	at := strings.IndexByte(email, '@')
	return at > 0 && at == strings.LastIndexByte(email, '@') &&
		strings.Contains(email[at+1:], ".") && !strings.ContainsAny(email, " \t\r\n") &&
		!strings.HasSuffix(email, ".")
}

func (s *Store) SignupUser(email, password string) error {
	return s.RegisterUser(Registration{Email: email, Password: password})
}

// ChangeUserPassword replaces a user's password, proving the current one first.
//
// Every session and every stored credential survives except the password
// itself: an account holder changing their password on their own machine is a
// routine act, not a compromise, and signing them out of their other tabs would
// train them not to do it. An operator who needs the other behaviour revokes
// sessions explicitly.
func (s *Store) ChangeUserPassword(email, current, next string) error {
	email = strings.TrimSpace(strings.ToLower(email))
	if len(next) < 8 {
		return errors.New("the new password must be at least 8 characters")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	found := s.st.Users[email]
	if found == nil || found.Salt == "" || found.Hash == "" {
		// An account signed in through single sign-on has no stored password to
		// replace, and saying so is more useful than "wrong password" — the
		// caller would otherwise keep trying passwords that cannot exist.
		return errors.New("this account has no password to change")
	}

	salt, _ := base64.RawStdEncoding.DecodeString(found.Salt)
	storedHash, _ := base64.RawStdEncoding.DecodeString(found.Hash)
	key, err := pbkdf2.Key(sha256.New, current, salt, pbkdfIterations, pbkdfKeyLen)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(key, storedHash) != 1 {
		return ErrBadCredentials
	}

	// A fresh salt, not the old one: reusing it would leave the two hashes
	// comparable, so anyone holding a copy of the old record could tell whether
	// the password had actually changed.
	newSalt := make([]byte, saltLen)
	if _, err := rand.Read(newSalt); err != nil {
		return err
	}
	newHash, err := pbkdf2.Key(sha256.New, next, newSalt, pbkdfIterations, pbkdfKeyLen)
	if err != nil {
		return err
	}
	found.Salt = base64.RawStdEncoding.EncodeToString(newSalt)
	found.Hash = base64.RawStdEncoding.EncodeToString(newHash)
	return s.save()
}

// EnsureUser returns whether email holds an account, creating one with no
// password when it does not. A sign-in through NabuAuth proves the address,
// and the account is what carries a balance, a plan and keys: a session
// without one left the person signed in to a panel that could do nothing.
func (s *Store) EnsureUser(email, name string) (created bool, err error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if !ValidEmail(email) {
		return false, ErrInvalidEmail
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.st.Users == nil {
		s.st.Users = make(map[string]*User)
	}
	if u := s.st.Users[email]; u != nil {
		if u.Name == "" && name != "" {
			u.Name = name
			return false, s.save()
		}
		return false, nil
	}
	s.st.Users[email] = &User{Email: email, Name: name}
	return true, s.save()
}

// AccountState says what a sign-in with this address can do: "none" (no
// account yet), "password" (sign in with it), or "sso" (an account with no
// password, made through NabuAuth or by a payment, reached only that way —
// letting a password be set on it by whoever typed the address would hand the
// account to them).
func (s *Store) AccountState(email string) string {
	email = strings.TrimSpace(strings.ToLower(email))
	s.mu.RLock()
	defer s.mu.RUnlock()
	u := s.st.Users[email]
	for _, a := range s.st.Admins {
		if strings.EqualFold(a.Username, email) {
			return "password"
		}
	}
	switch {
	case u == nil:
		return "none"
	case u.Hash == "" || u.Salt == "":
		return "sso"
	default:
		return "password"
	}
}

func (s *Store) AuthenticateUser(email, password string) (string, time.Time, error) {
	email = strings.TrimSpace(strings.ToLower(email))

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.st.Users == nil {
		return "", time.Time{}, ErrBadCredentials
	}
	found := s.st.Users[email]
	if found == nil || found.Salt == "" || found.Hash == "" {
		return "", time.Time{}, ErrBadCredentials
	}

	salt, _ := base64.RawStdEncoding.DecodeString(found.Salt)
	storedHash, _ := base64.RawStdEncoding.DecodeString(found.Hash)

	key, err := pbkdf2.Key(sha256.New, password, salt, pbkdfIterations, pbkdfKeyLen)
	if err != nil {
		return "", time.Time{}, err
	}
	if subtle.ConstantTimeCompare(key, storedHash) != 1 {
		return "", time.Time{}, ErrBadCredentials
	}

	tok := make([]byte, 32)
	rand.Read(tok)
	token := hex.EncodeToString(tok)
	expiry := time.Now().Add(SessionTTL)

	if s.st.UserSessions == nil {
		s.st.UserSessions = make(map[string]SessionInfo)
	}
	// Keyed by the hash, as Authenticate and NewSession already were, and as
	// ValidSession has always read. Stored raw, this did two things at once: no
	// account that signed in through this path could stay signed in, because
	// the lookup hashed a token the write had not; and the live session token
	// itself was written to the state file, so a copy of that file was a set of
	// working sessions rather than a set of useless hashes.
	s.st.UserSessions[hashString(token)] = SessionInfo{
		Expiry:  expiry,
		Email:   email,
		IsAdmin: false,
	}
	s.save()
	return token, expiry, nil
}

// ListUsers returns a list of all registered users
func (s *Store) ListUsers() []User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []User
	for _, u := range s.st.Users {
		out = append(out, *u)
	}
	return out
}
