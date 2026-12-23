// Package policy implements per-API-key access control for NabuGate: which
// aliases a key may use (allow-list with glob support) and an optional
// per-key request rate limit (token bucket, requests per minute).
package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

// KeyConfig is the rich form of an API key in the config file.
type KeyConfig struct {
	Key string `yaml:"key"`
	// KeySHA256 names the key by its SHA-256 in hex instead of by value, for a
	// project whose own deployment generated the secret. The gateway can then
	// recognise it without the secret ever being copied from one deployment to
	// the other. Only for long random keys: a hash of a guessable one can be
	// turned back.
	KeySHA256      string   `yaml:"key_sha256"`
	Project        string   `yaml:"project"`
	Allow          []string `yaml:"allow"`      // alias globs; "*" (or empty) allows all
	RateLimit      int      `yaml:"rate_limit"` // requests per minute; 0 = unlimited
	Providers      []string `yaml:"providers"`
	RoutingProfile string   `yaml:"routing_profile"`
}

// Policy is the resolved access policy attached to a key.
type Policy struct {
	Admin          bool // full-access simple api_key: may see every project's usage
	Project        string
	Allow          []string
	RateLimit      int
	Providers      []string
	RoutingProfile string
}

// Allows reports whether the policy permits the given alias. An empty allow-list
// or a "*" entry permits everything; otherwise each entry is matched as a glob.
func (p Policy) Allows(alias string) bool {
	if len(p.Allow) == 0 {
		return true
	}
	for _, pattern := range p.Allow {
		if matchAlias(pattern, alias) {
			return true
		}
	}
	return false
}

// matchAlias matches one allow-list pattern against an alias. "*" (or "**")
// permits everything. A pattern ending in "/*" or "/**" grants a whole
// passthrough-provider namespace: "parspack/*" matches "parspack/openai/gpt-5.5"
// too, which path.Match alone would miss because its "*" does not cross the "/"
// separator (provider model IDs like "openai/gpt-5.5" are themselves nested).
// Every other pattern keeps path.Match glob semantics, so flat aliases such as
// "nabu-*" behave exactly as before.
func matchAlias(pattern, alias string) bool {
	if pattern == "*" || pattern == "**" {
		return true
	}
	if prefix, ok := strings.CutSuffix(pattern, "/**"); ok {
		return alias == prefix || strings.HasPrefix(alias, prefix+"/")
	}
	if prefix, ok := strings.CutSuffix(pattern, "/*"); ok {
		return alias == prefix || strings.HasPrefix(alias, prefix+"/")
	}
	if ok, err := path.Match(pattern, alias); err == nil && ok {
		return true
	}
	return false
}

// Enforcer resolves keys to policies and enforces per-key rate limits.
type Enforcer struct {
	policies map[string]Policy
	hashed   map[string]Policy // the same for keys known by their SHA-256 only

	mu      sync.Mutex
	buckets map[string]*bucket
	now     func() time.Time
}

// New builds an Enforcer. simpleKeys (the legacy `api_keys` list) get full
// access with no rate limit; richKeys (the `keys` list) carry explicit policies
// and override a simple key with the same value.
func New(simpleKeys []string, richKeys []KeyConfig) *Enforcer {
	policies := make(map[string]Policy)
	hashed := make(map[string]Policy)
	for _, k := range simpleKeys {
		if k != "" {
			policies[k] = Policy{Admin: true, Allow: []string{"*"}}
		}
	}
	for _, k := range richKeys {
		hash := strings.ToLower(strings.TrimSpace(k.KeySHA256))
		if k.Key == "" && hash == "" {
			continue
		}
		// Providers is copied so a config key's provider list is the same gate a
		// console token already had. Leaving it off made `providers: ["openai"]`
		// a comment: the ElevenLabs proxy (and every other provider check)
		// treated the key as unrestricted.
		pol := Policy{
			Project:        k.Project,
			Allow:          k.Allow,
			RateLimit:      k.RateLimit,
			Providers:      append([]string(nil), k.Providers...),
			RoutingProfile: k.RoutingProfile,
		}
		if k.Key != "" {
			policies[k.Key] = pol
		}
		if hash != "" {
			hashed[hash] = pol
		}
	}
	return &Enforcer{
		policies: policies,
		hashed:   hashed,
		buckets:  make(map[string]*bucket),
		now:      time.Now,
	}
}

// Enabled reports whether any keys are configured. When false, the gateway runs
// in open (dev) mode with no auth.
func (e *Enforcer) Enabled() bool { return len(e.policies)+len(e.hashed) > 0 }

// Lookup returns the policy for a key.
func (e *Enforcer) Lookup(key string) (Policy, bool) {
	if p, ok := e.policies[key]; ok {
		return p, true
	}
	if key == "" || len(e.hashed) == 0 {
		return Policy{}, false
	}
	sum := sha256.Sum256([]byte(key))
	p, ok := e.hashed[hex.EncodeToString(sum[:])]
	return p, ok
}

// RateOK consumes one token for the key, returning false if the per-minute rate
// limit is exceeded. Keys with RateLimit <= 0 are always allowed.
func (e *Enforcer) RateOK(key string) bool {
	pol, ok := e.Lookup(key)
	if !ok || pol.RateLimit <= 0 {
		return true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	b := e.buckets[key]
	if b == nil {
		capacity := float64(pol.RateLimit)
		b = &bucket{tokens: capacity, capacity: capacity, refill: capacity / 60.0, last: e.now()}
		e.buckets[key] = b
	}
	return b.allow(e.now())
}

// RateOKLimit is RateOK for a key the enforcer was not configured with — a
// console-minted token, whose limit lives in the admin store. The bucket is
// keyed apart from config keys, so the two can never share one.
func (e *Enforcer) RateOKLimit(key string, limit int) bool {
	if limit <= 0 {
		return true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	id := "console:" + key
	b := e.buckets[id]
	if b == nil || b.capacity != float64(limit) {
		capacity := float64(limit)
		b = &bucket{tokens: capacity, capacity: capacity, refill: capacity / 60.0, last: e.now()}
		e.buckets[id] = b
	}
	return b.allow(e.now())
}

// bucket is a simple token bucket refilling at refill tokens/second.
type bucket struct {
	tokens   float64
	capacity float64
	refill   float64
	last     time.Time
}

func (b *bucket) allow(now time.Time) bool {
	elapsed := now.Sub(b.last).Seconds()
	b.last = now
	b.tokens += elapsed * b.refill
	if b.tokens > b.capacity {
		b.tokens = b.capacity
	}
	if b.tokens >= 1 {
		b.tokens--
		return true
	}
	return false
}

// Projects returns the project names of the configured rich keys, sorted.
//
// Names only, never the keys themselves: those live in the deployment's
// environment, and a console that displayed them would be a console worth
// stealing.
func (e *Enforcer) Projects() []string {
	e.mu.Lock()
	defer e.mu.Unlock()

	seen := make(map[string]struct{}, len(e.policies)+len(e.hashed))
	out := make([]string, 0, len(e.policies)+len(e.hashed))
	for _, policies := range []map[string]Policy{e.policies, e.hashed} {
		for _, p := range policies {
			if p.Project == "" {
				continue
			}
			if _, dup := seen[p.Project]; dup {
				continue
			}
			seen[p.Project] = struct{}{}
			out = append(out, p.Project)
		}
	}
	sort.Strings(out)
	return out
}
