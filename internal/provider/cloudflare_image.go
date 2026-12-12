package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// CloudflareImageAdapter serves text-to-image from Cloudflare Workers AI
// (FLUX.1 schnell and its siblings). Workers AI's chat models ride the openai
// adapter on /ai/v1, but its image models only exist on the native
// /ai/run/<model> endpoint, which takes {prompt, steps} and answers
// {"result":{"image":"<base64>"},"success":true}. The account id is part of the
// URL, so base_url is templated from ${CLOUDFLARE_ACCOUNT_ID} in the config,
// the same way the chat provider's is. Auth is a Bearer API token.
//
// Workers AI has a free daily allowance (10,000 neurons), which covers well
// over a hundred FLUX schnell pictures a day; that is why it sits first on
// nabu-flux.
type CloudflareImageAdapter struct {
	name    string
	baseURL string
	apiKey  string
}

// NewCloudflareImageAdapter builds the adapter. baseURL is the account's
// /ai/run root, e.g. https://api.cloudflare.com/client/v4/accounts/<id>/ai/run.
func NewCloudflareImageAdapter(name, baseURL, apiKey string) *CloudflareImageAdapter {
	return &CloudflareImageAdapter{name: name, baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey}
}

func (a *CloudflareImageAdapter) Name() string { return a.name }

// Chat is unsupported here: Workers AI chat goes through the "cloudflare"
// openai provider. Only image aliases are routed to this one.
func (a *CloudflareImageAdapter) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	return ChatResponse{}, fmt.Errorf("%s: chat is not supported by the Cloudflare image provider", a.name)
}

// cloudflareMaxPrompt is FLUX schnell's prompt limit on Workers AI.
const cloudflareMaxPrompt = 2048

type cloudflareImageResponse struct {
	Result struct {
		Image string `json:"image"`
	} `json:"result"`
	Success bool `json:"success"`
	Errors  []struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
}

// Image implements ImageAdapter. Workers AI returns one picture per call, so N
// pictures are N calls. FLUX schnell draws square (1024x1024); Size and
// AspectRatio are not honoured, and callers crop.
func (a *CloudflareImageAdapter) Image(ctx context.Context, req ImageRequest) (ImageResponse, error) {
	if a.baseURL == "" || strings.Contains(a.baseURL, "/accounts//") {
		return ImageResponse{}, fmt.Errorf("%s: account id is not set", a.name)
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		return ImageResponse{}, fmt.Errorf("%s: no model", a.name)
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return ImageResponse{}, fmt.Errorf("%s: empty prompt", a.name)
	}
	if neg := strings.TrimSpace(req.NegativePrompt); neg != "" {
		prompt += ". Avoid: " + neg
	}
	if r := []rune(prompt); len(r) > cloudflareMaxPrompt {
		prompt = string(r[:cloudflareMaxPrompt])
	}
	n := req.N
	if n <= 0 {
		n = 1
	}
	if n > 4 {
		n = 4
	}
	body, _ := json.Marshal(map[string]any{"prompt": prompt, "steps": 8})
	out := ImageResponse{}
	for i := 0; i < n; i++ {
		b64, err := a.run(ctx, model, body)
		if err != nil {
			return ImageResponse{}, err
		}
		out.Images = append(out.Images, b64)
	}
	return out, nil
}

func (a *CloudflareImageAdapter) run(ctx context.Context, model string, body []byte) (string, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/"+strings.TrimLeft(model, "/"), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Authorization", "Bearer "+a.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := sharedHTTPClient.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var parsed cloudflareImageResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("%s: invalid response (status %d): %s", a.name, resp.StatusCode, truncate(raw))
	}
	if resp.StatusCode >= 400 || !parsed.Success || parsed.Result.Image == "" {
		msg := http.StatusText(resp.StatusCode)
		if len(parsed.Errors) > 0 {
			msg = parsed.Errors[0].Message
		}
		return "", fmt.Errorf("%s: upstream error (status %d): %s", a.name, resp.StatusCode, msg)
	}
	return parsed.Result.Image, nil
}
