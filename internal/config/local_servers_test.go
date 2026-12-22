package config

import (
	"os"
	"regexp"
	"testing"
)

// The compose files stopped running whisper and llama.cpp on 2026-12-22, so
// nothing may lean on them alone: with both base URLs blank, nabu-tiny (chat
// titles, triage) and every transcription alias that names whisper must still
// reach a hosted provider.
func TestAliasesSurviveWithoutTheLocalServers(t *testing.T) {
	t.Setenv("LLAMACPP_BASE_URL", "")
	t.Setenv("WHISPER_BASE_URL", "")
	for _, key := range []string{"GEMINI_API_KEY", "GEMINI_API_KEY_2", "OPENAI_API_KEY", "GROQ_API_KEY", "PARSPACK_API_KEY"} {
		t.Setenv(key, "test-key")
	}
	cfg, err := Load("../../config.default.yaml")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	adapters, _ := cfg.BuildAdapters()
	for _, local := range []string{"llamacpp", "whisper"} {
		if _, built := adapters[local]; built {
			t.Errorf("%s has no base URL and must not be built", local)
		}
	}

	check := func(kind, alias string, chain []Target) {
		usesLocal, reachable := false, false
		for _, rung := range chain {
			if rung.Provider == "llamacpp" || rung.Provider == "whisper" {
				usesLocal = true
			}
			if _, built := adapters[rung.Provider]; built {
				reachable = true
			}
		}
		if usesLocal && !reachable {
			t.Errorf("%s alias %q has no provider left without the local servers", kind, alias)
		}
	}
	for alias, r := range cfg.Models {
		check("chat", alias, append([]Target{r.Primary}, r.Fallback...))
	}
	for alias, r := range cfg.Transcription {
		check("transcription", alias, append([]Target{r.Primary}, r.Fallback...))
	}
}

// A base URL that defaults to a compose service must name a service the same
// file starts; otherwise every request walks into a name that does not resolve.
func TestComposeDefaultsPointAtServicesThatExist(t *testing.T) {
	defaultURL := regexp.MustCompile(`\$\{[A-Z0-9_]+_BASE_URL:?-http://([a-z0-9-]+):\d+`)
	for _, path := range []string{"../../docker-compose.yml", "../../docker-compose.coolify.yml"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for _, m := range defaultURL.FindAllStringSubmatch(string(raw), -1) {
			if !regexp.MustCompile(`(?m)^  ` + m[1] + `:$`).Match(raw) {
				t.Errorf("%s: a base URL defaults to %q, which the file does not start", path, m[1])
			}
		}
	}
}
