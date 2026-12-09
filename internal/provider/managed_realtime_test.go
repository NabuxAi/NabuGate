package provider

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestManagedRealtimeEndpoints(t *testing.T) {
	for _, tc := range []struct{ provider, model, protocol, endpoint, header string }{
		{"llmapi","gemini-3.8-live","gemini","wss://api.llmapi.ai/ws/google.ai.generativelanguage.v1beta.GenerativeService.BidiGenerateContent","x-goog-api-key"},
		{"speko","gemini-3.8-live","gemini","wss://router.speko.dev/v1/bidi","Authorization"},
		{"speko","gpt-live-1","gpt-live","wss://router.speko.dev/v1/live","Authorization"},
		{"speko","grok-voice-3.0","openai-realtime","wss://router.speko.dev/v1/realtime?model=grok-voice-3.0","Authorization"},
		{"zabio","gemini-3.8-live","openai-realtime","wss://api.zabio.ai/v1/realtime?model=gemini-3.8-live","Authorization"},
	} {
		t.Run(tc.provider+"/"+tc.model,func(t *testing.T){
			c,err:=ManagedRealtime(tc.provider,tc.model,"test-secret","session-unique")
			if err!=nil { t.Fatal(err) }
			if c.Protocol!=tc.protocol || c.URL!=tc.endpoint || !strings.Contains(c.Headers.Get(tc.header),"test-secret") { t.Fatalf("unexpected connection metadata") }
			if strings.Contains(c.URL,"test-secret") { t.Fatal("credential leaked into URL") }
			if tc.provider=="speko" && c.Headers.Get("Idempotency-Key")!="session-unique" { t.Fatal("missing idempotency header") }
		})
	}
}
func TestManagedRealtimeRejectsInvalidRequests(t *testing.T) {
	for _, tc := range []struct{ provider, model, key, id string }{
		{"llmapi","gemini-3.8-live","","session"},
		{"llmapi","gpt-live-1","test-secret","session"},
		{"speko","gemini-3.8-live","test-secret",""},
		{"speko","gemini-3.8-live","test-secret\r\n","bad\n"},
		{"zabio","unlisted","test-secret","session"},
		{"unknown","gemini-3.8-live","test-secret","session"},
	} {
		if _,err:=ManagedRealtime(tc.provider,tc.model,tc.key,tc.id);err==nil { t.Fatalf("accepted invalid request for %s",tc.provider) }
	}
}
func TestManagedGeminiSetupPinsModel(t *testing.T) {
	c,err:=ManagedRealtime("llmapi","gemini-3.8-live","test-secret","session")
	if err!=nil { t.Fatal(err) }
	b,err:=c.GeminiSetupFrame(json.RawMessage(`{"model":"models/other","tools":[{"functionDeclarations":[{"name":"lookup"}]}],"generationConfig":{"responseModalities":["AUDIO"]}}`))
	if err!=nil { t.Fatal(err) }
	var out struct{ Setup map[string]json.RawMessage `json:"setup"` }
	if err:=json.Unmarshal(b,&out);err!=nil { t.Fatal(err) }
	if string(out.Setup["model"])!=`"models/gemini-3.8-live"` || !strings.Contains(string(out.Setup["tools"]),"lookup") { t.Fatal("setup not pinned or tools lost") }
	if _,err:=c.GeminiSetupFrame(json.RawMessage("null"));err==nil { t.Fatal("null setup accepted") }
	z,_:=ManagedRealtime("zabio","gemini-3.8-live","test-secret","session")
	if _,err:=z.GeminiSetupFrame(json.RawMessage("{}"));err==nil { t.Fatal("wrong protocol accepted") }
}
