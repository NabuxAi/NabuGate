// Package provider defines the common request/response shapes used across all
// upstream LLM providers and the Adapter interface each provider implements.
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Message is a single chat message in the unified (OpenAI-style) format.
type Message struct {
	Role    string `json:"role"`    // "system" | "user" | "assistant"
	Content string `json:"content"` // plain text content
}

// ChatRequest is the provider-agnostic chat request. Model is the *upstream*
// model name (already resolved from an alias by the router).
type ChatRequest struct {
	Model       string
	Messages    []Message
	Temperature *float64
	TopP        *float64
	MaxTokens   *int
	Stop        json.RawMessage // OpenAI "stop": string or []string

	// ParamStyle is the target's parameter dialect ("" or "reasoning"); see
	// config.Target.ParamStyle. Set by the router per attempt, because two
	// rungs of one fallback chain can speak different dialects.
	ParamStyle string

	// Raw is the original OpenAI-style request body, field by field. OpenAI-wire
	// adapters forward it verbatim (overriding only model/stream) so any
	// parameter — tools, tool_choice, response_format, seed, penalties, … —
	// passes through untouched. Non-OpenAI adapters (Anthropic, Gemini) translate
	// the typed fields above instead.
	Raw map[string]json.RawMessage
}

// Usage captures token accounting returned by the upstream provider.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
	// CacheReadInput and CacheCreationInput are Anthropic's cache-token
	// directions, which its invoices bill at rates of their own. They are read
	// for metering (usage.Price can rate them) but never summed into
	// PromptTokens, so the token counts a caller sees stay the wire counts.
	CacheReadInput     int `json:"-"`
	CacheCreationInput int `json:"-"`
	// Credits are a vendor's own billing unit when it bills in credits rather
	// than tokens (Gamma). Never on the wire: a client reads tokens here.
	Credits int `json:"-"`
	// Estimated marks counts the gateway itself produced — the
	// four-bytes-per-token fallback taken when an upstream reported no usage
	// at all — so the guess is distinguishable from a vendor's number
	// everywhere the Usage travels. Never on the wire: a client reads tokens.
	Estimated bool `json:"-"`
}

// EstimateTokens is the gateway's count of a text's tokens when the vendor
// reported none: four bytes to a token, rounded up. It is only reached when an
// upstream said nothing at all, so a vendor that reports real usage is never
// affected — and a call that reported nothing is still billed for something
// rather than for nothing.
func EstimateTokens(bytes int) int {
	return (bytes + 3) / 4
}

// ChatResponse is the normalized response returned by every adapter.
type ChatResponse struct {
	Content      string
	ToolCalls    json.RawMessage // raw OpenAI tool_calls array, if the model called tools
	FinishReason string          // normalized: "stop" | "length" | "tool_calls"
	Usage        Usage
}

// Adapter converts the unified request into a provider's native API call and
// normalizes the response back. One Adapter instance maps to one configured
// provider (e.g. "openai", "groq", "anthropic").
type Adapter interface {
	// Name returns the configured provider name.
	Name() string
	// Chat performs a single non-streaming chat completion.
	Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
}

// DeltaFunc receives incremental text chunks during a streaming completion.
type DeltaFunc func(delta string) error

// StreamAdapter is implemented by providers that can stream chat completions.
// onDelta is called for each text chunk; the returned Usage carries final token
// accounting when the provider reports it.
type StreamAdapter interface {
	ChatStream(ctx context.Context, req ChatRequest, onDelta DeltaFunc) (Usage, error)
}

// ToolDeltaFunc receives one streamed tool_calls delta exactly as the
// upstream sent it: the OpenAI array of {index, id?, type?, function:{name?,
// arguments}} fragments, which the client reassembles by index.
type ToolDeltaFunc func(raw json.RawMessage) error

type toolDeltaCtxKey struct{}

// WithToolDeltas asks the stream adapters to hand tool-call deltas to fn. It
// rides the context rather than DeltaFunc because only OpenAI-wire adapters
// can produce them and only a caller that sent tools wants them; every other
// stream keeps its text-only callback untouched.
func WithToolDeltas(ctx context.Context, fn ToolDeltaFunc) context.Context {
	return context.WithValue(ctx, toolDeltaCtxKey{}, fn)
}

// ToolDeltas returns the sink installed by WithToolDeltas, or nil.
func ToolDeltas(ctx context.Context) ToolDeltaFunc {
	fn, _ := ctx.Value(toolDeltaCtxKey{}).(ToolDeltaFunc)
	return fn
}

// ImageRequest is a provider-agnostic image generation request.
type ImageRequest struct {
	Model       string
	Prompt      string
	N           int    // number of images (default 1)
	AspectRatio string // e.g. "16:9" (best-effort; not all providers honor it)
	Size        string // e.g. "1024x1024" (OpenAI-style)
	Quality     string // OpenAI's low/medium/high/auto; other vendors ignore it
	// What the picture must not contain. Wan takes it as a parameter; a model
	// without one ignores it, so say it in the prompt too where it matters.
	NegativePrompt string
	// Images are input pictures: the one to edit, or character and style
	// references. Each is an https:// URL or a data:image/(png|jpeg|webp);base64
	// URI, already validated by the server. Empty means plain text-to-image.
	// Only an ImageInputAdapter may be handed a request that carries any: a
	// text-only model would ignore them and answer with an unrelated picture.
	Images []string
}

// ImageResponse carries one or more base64-encoded PNG images.
type ImageResponse struct {
	Images []string // base64 PNG data (no data: prefix)
	// Usage is the tokens a token-billed image call spent (OpenRouter's chat
	// route to Gemini and GPT image models). Zero for per-picture vendors.
	Usage Usage
	// CostUSD is what the vendor itself said the call cost, when it says
	// (OpenRouter's usage.cost); CostReported tells that apart from a free
	// call. A reported cost is the call's list price: it is what the gateway
	// was charged, which no price table can know better.
	CostUSD      float64
	CostReported bool
}

// ImageAdapter is implemented by providers that can generate images.
type ImageAdapter interface {
	Image(ctx context.Context, req ImageRequest) (ImageResponse, error)
}

// ImageInputAdapter marks image adapters that can take input pictures
// (ImageRequest.Images) for editing or as references. It is asked per model
// because one vendor key serves text-only and image-in models side by side.
// The router never hands an edit to a rung that does not say yes: falling
// through to a text-to-image model or a stock photo would answer an edit with
// an unrelated picture, which is worse than an error.
type ImageInputAdapter interface {
	AcceptsInputImages(model string) bool
}

// VideoRequest is a provider-agnostic video generation request. Shape fields
// are the caller's wishes; each adapter maps them onto the canvases, tiers and
// durations its vendor actually offers.
type VideoRequest struct {
	Model          string
	Prompt         string
	NegativePrompt string
	// ImageURL is the first frame, an https:// URL or a data:image/...;base64
	// URI. Set, the request is image-to-video.
	ImageURL string
	// ImageModel is the model that serves the request when it carries a first
	// frame; Model is then the text-to-video one. Set by the router from the
	// alias's image_model, because the two are not always siblings by name
	// (nabu-video-fast pairs wan2.1-t2v-turbo with wan2.2-i2v-flash).
	ImageModel  string
	Size        string  // e.g. "1280x720" (OpenAI-style), or a tier such as "1080p"
	AspectRatio string  // e.g. "16:9"
	Resolution  string  // e.g. "720P" | "1080P"; empty lets Size decide
	Seconds     float64 // requested length; 0 is the vendor's shortest
}

// VideoJob is a video task the vendor accepted. Video takes tens of seconds to
// minutes, so creation only starts it; VideoStatus follows it.
type VideoJob struct {
	TaskID     string
	Model      string // the upstream model the task runs on
	Resolution string // the tier asked for, e.g. "720P"
	Seconds    int    // the duration asked for
}

// Video task states, as VideoStatus.State reports them.
const (
	VideoProcessing = "processing"
	VideoSucceeded  = "succeeded"
	VideoFailed     = "failed"
)

// VideoStatus is where a video task stands. On success URL is the finished
// file and Seconds/Resolution are what the vendor bills for.
type VideoStatus struct {
	State      string
	URL        string
	Message    string  // why it failed
	Seconds    float64 // length of the video produced
	Resolution string  // tier produced, e.g. "1080P"; empty if not reported
}

// VideoAdapter is implemented by providers that generate video. Both calls are
// short: CreateVideo submits the task, VideoStatus asks about it once.
type VideoAdapter interface {
	CreateVideo(ctx context.Context, req VideoRequest) (VideoJob, error)
	VideoStatus(ctx context.Context, taskID string) (VideoStatus, error)
}

// ErrInvalidVideoRequest marks a video request the vendor refused as malformed
// (a 400), as opposed to an outage. It is the caller's to fix, so it is not
// worth a fallback and is answered as a 400.
var ErrInvalidVideoRequest = errors.New("invalid video request")

// SpeechRequest is a provider-agnostic text-to-speech request.
type SpeechRequest struct {
	Model  string
	Input  string
	Voice  string
	Format string // requested container, e.g. "mp3" | "wav" (best-effort)
}

// SpeechResponse carries a ready-to-play audio file.
type SpeechResponse struct {
	Audio       []byte
	ContentType string // e.g. "audio/wav" | "audio/mpeg"
}

// SpeechAdapter is implemented by providers that can synthesize speech.
type SpeechAdapter interface {
	Speech(ctx context.Context, req SpeechRequest) (SpeechResponse, error)
}

// TranscriptionRequest is a provider-agnostic speech-to-text request.
//
// The audio travels as bytes rather than a path or a URL because the gateway
// never touches the caller's filesystem and upstreams take a multipart upload.
type TranscriptionRequest struct {
	Model    string
	Audio    []byte
	Filename string // upstreams sniff the container from the extension
	// Language as ISO-639-1. Empty asks the model to detect it, which is the
	// right default for a caller indexing someone else's archive.
	Language    string
	Prompt      string // optional bias: names, jargon, spellings
	Temperature *float64
	// Granularities requests timestamps, e.g. ["segment"] or ["word"]. Segment
	// timestamps are what turns a transcript into a citable source, so a caller
	// that wants them must be able to ask.
	Granularities []string
}

// TranscriptionSegment is one timed slice of speech.
type TranscriptionSegment struct {
	ID    int     `json:"id"`
	Start float64 `json:"start"` // seconds
	End   float64 `json:"end"`   // seconds
	Text  string  `json:"text"`
}

// TranscriptionWord is one timed word. Several providers already return these
// and they are not interchangeable with segments: a caller checking that a
// specific word was spoken at a specific moment - a spoken challenge, a
// pronunciation drill, a caption aligned to a syllable - needs the word's own
// boundaries, and the sentence it sits in cannot supply them.
type TranscriptionWord struct {
	Word  string  `json:"word"`
	Start float64 `json:"start"` // seconds
	End   float64 `json:"end"`   // seconds
}

// TranscriptionResponse is the normalized result. Duration, Segments and Words
// are zero when the upstream returned a plain-text format. Words is populated
// only when the caller asked for word granularity and the upstream honoured it.
type TranscriptionResponse struct {
	Text     string
	Language string
	Duration float64
	Segments []TranscriptionSegment
	Words    []TranscriptionWord
	Usage    Usage
}

// TranscriptionAdapter is implemented by providers that can transcribe audio.
type TranscriptionAdapter interface {
	Transcribe(ctx context.Context, req TranscriptionRequest) (TranscriptionResponse, error)
}

// UntimedTranscriber is implemented by a TranscriptionAdapter that knows some of
// its models answer with bare text however the request is worded. The router
// tries those last when the caller asked for timestamps.
type UntimedTranscriber interface {
	TranscribesUntimed(model string) bool
}

// EmbeddingRequest is a provider-agnostic text embedding request.
type EmbeddingRequest struct {
	Model string
	Input []string
	// Dimensions is the OpenAI-wire "dimensions" parameter: the requested
	// vector width, for models that can emit more than one. Nil means "provider
	// default". Callers that index vectors depend on this — a store with a
	// fixed-width column cannot accept whatever width the default happens to be.
	Dimensions *int
}

// EmbeddingResponse carries one vector per input (same order).
type EmbeddingResponse struct {
	Embeddings [][]float64
	Usage      Usage
}

// EmbeddingAdapter is implemented by providers that can embed text.
type EmbeddingAdapter interface {
	Embed(ctx context.Context, req EmbeddingRequest) (EmbeddingResponse, error)
}

// DecisionRequest is a provider-agnostic structured decision request (TypeSafe / System One / Decisions).
type DecisionRequest struct {
	Model     string          `json:"model"`
	State     json.RawMessage `json:"state"`
	Questions json.RawMessage `json:"questions"`
	// Temperature is the calibration temperature for the local decision
	// engine: option logits are divided by it before the constrained softmax
	// (T > 1 flattens an overconfident distribution). Never sent upstream.
	Temperature *float64 `json:"-"`
	// Engine picks how the alias is served: "" or "auto" prefer a native
	// decision provider, "local" forces the logprob engine, "native" only
	// accepts providers that speak a decisions API. Gateway-internal.
	Engine string `json:"-"`
}

// DecisionResponse is the normalized structured decision response.
type DecisionResponse struct {
	Model   string          `json:"model"`
	Answers json.RawMessage `json:"answers"`
	Usage   Usage           `json:"usage"`
}

// DecisionAdapter is implemented by providers that can evaluate structured decisions.
type DecisionAdapter interface {
	Decide(ctx context.Context, req DecisionRequest) (DecisionResponse, error)
}

// ModelLister is implemented by providers that can enumerate their available
// models (the OpenAI-wire GET /v1/models endpoint). Aggregator providers such
// as Parspack, OpenRouter, Groq and Dahl expose dozens of models this way, so
// the gateway can discover and surface a provider's whole catalogue live —
// without a hand-written alias per model.
type ModelLister interface {
	ListModels(ctx context.Context) ([]string, error)
}

// ToolCapableAdapter marks adapters whose Chat speaks the OpenAI tool wire
// format end to end: a "tools" array goes out with the request and a
// "tool_calls" array comes back parsed in ChatResponse.ToolCalls. The agent
// tool loop can only run on such providers; adapters that translate into a
// different native schema (Anthropic, Gemini) do not implement it, so the
// server can refuse a tool-bearing agent routed there with a clear error
// instead of silently dropping the tools.
type ToolCapableAdapter interface {
	SupportsTools() bool
}

// ResponsesAdapter is implemented by OpenAI-wire providers that expose the
// Responses API (POST /v1/responses). The gateway proxies the request body
// verbatim (only "model" is rewritten to the resolved upstream model) and
// streams the upstream response — JSON or SSE — straight back to the caller,
// so it never has to parse the Responses schema. The caller MUST close the
// returned response body.
type ResponsesAdapter interface {
	Responses(ctx context.Context, body []byte) (*http.Response, error)
}

// userAgent is the product User-Agent sent on every outbound provider request.
// Go's net/http default ("Go-http-client/1.1") is treated as a bot signature by
// some upstream WAFs (e.g. Parspack AI Studio), which then answer with a 403
// block page instead of the API response, so we always identify as the gateway.
const userAgent = "NabuGate/1.0"

// userAgentTransport injects userAgent on any request that does not already set
// a User-Agent, then delegates to base. It wraps the transport of both shared
// clients so every adapter/endpoint (chat, stream, image, speech, embeddings)
// is covered in one place.
type userAgentTransport struct {
	base http.RoundTripper
}

func (t *userAgentTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get("User-Agent") == "" {
		// Clone before mutating: a RoundTripper must not modify the caller's request.
		req = req.Clone(req.Context())
		req.Header.Set("User-Agent", userAgent)
	}
	return t.base.RoundTrip(req)
}

// sharedHTTPClient is reused by all adapters for non-streaming calls; each call
// is also bounded by the request context, so the client timeout is a generous
// safety net.
var sharedHTTPClient = &http.Client{
	Timeout:   120 * time.Second,
	Transport: &userAgentTransport{base: http.DefaultTransport},
}

// transcribeHTTPClient is used for speech-to-text, which is the one capability
// whose work is measured in minutes rather than seconds. A ten-minute recording
// on a CPU engine runs well past the shared client's two-minute cap, and the
// failure looks like an upstream error ("context deadline exceeded while
// awaiting headers") rather than what it is — our own clock running out while
// the engine was still working.
//
// The upload is bounded by the request context, so this is a safety net for a
// dead upstream, not a work budget.
var transcribeHTTPClient = &http.Client{
	Timeout:   45 * time.Minute,
	Transport: &userAgentTransport{base: http.DefaultTransport},
}

// streamHTTPClient is used for SSE streaming. It deliberately has NO
// whole-request timeout: http.Client.Timeout also covers reading the response
// body, so a fixed cap would sever a long-running stream mid-generation.
// Streaming is instead bounded by the request context (client disconnect or
// server shutdown), while ResponseHeaderTimeout still caps a dead upstream that
// never sends the first byte.
var streamHTTPClient = newStreamClient()

func newStreamClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = 120 * time.Second
	return &http.Client{Transport: &userAgentTransport{base: tr}}
}

// isTransient reports whether an upstream HTTP status is worth retrying.
func isTransient(status int) bool {
	return status == http.StatusTooManyRequests || status >= 500
}

// postJSON sends a JSON POST and retries transient failures (network errors,
// 429, 5xx) with exponential backoff, bounded by ctx. It returns the final
// status code and response body. The body is fixed across attempts, so it is
// safe to replay.
func postJSON(ctx context.Context, url string, headers map[string]string, body []byte, name string) (int, []byte, error) {
	const maxAttempts = 3
	backoff := 200 * time.Millisecond
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return 0, nil, ctx.Err()
			case <-time.After(backoff):
			}
			backoff *= 2
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return 0, nil, err
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := sharedHTTPClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if isTransient(resp.StatusCode) {
			lastErr = fmt.Errorf("%s: transient upstream status %d", name, resp.StatusCode)
			continue
		}
		return resp.StatusCode, raw, nil
	}
	return 0, nil, lastErr
}

// stopToSlice normalizes an OpenAI "stop" value (string or []string) to a slice,
// used by the non-OpenAI adapters.
func stopToSlice(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var arr []string
	if json.Unmarshal(raw, &arr) == nil {
		return arr
	}
	var s string
	if json.Unmarshal(raw, &s) == nil && s != "" {
		return []string{s}
	}
	return nil
}
