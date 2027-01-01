package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// MetaMediaClient is the transport for Meta's Standard Muse media models.
// Intentionally not registered as a public gateway provider: Meta's terms
// restrict standalone API resale and access through gateways, and require
// eligible adult end users and supported jurisdictions. Use only within an
// authorized first-party product after those checks, or in offline tests.
type MetaMediaClient struct {
	baseURL, apiKey string
	client          *http.Client
}

const (
	MetaImageModel        = "muse-image-2.0"
	MetaVideoModel        = "muse-video-2.0"
	MetaImageUSD          = 0.01
	MetaVideoUSDPerSecond = 0.08
	metaMediaBase         = "https://api.meta.ai/v1"
	metaResponseLimit     = 128 << 20
)

func NewMetaMediaClient(apiKey string) *MetaMediaClient {
	c := *sharedHTTPClient
	// Never forward a bearer credential on any redirect (including a
	// subdomain). The documented content endpoint returns the MP4.
	c.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	return &MetaMediaClient{baseURL: metaMediaBase, apiKey: apiKey, client: &c}
}

var metaVideoID = regexp.MustCompile(`^video_[A-Za-z0-9_-]{1,200}$`)

func (a *MetaMediaClient) call(ctx context.Context, method, path string, body any) ([]byte, string, error) {
	if strings.TrimSpace(a.apiKey) == "" {
		return nil, "", fmt.Errorf("Meta media API key is not configured")
	}
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, "", err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.baseURL+path, reader)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Avoid echoing prompts, source URLs, or identifiers in errors.
		return nil, "", fmt.Errorf("Meta media: upstream HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > metaResponseLimit {
		return nil, "", fmt.Errorf("Meta media response exceeds size limit")
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, metaResponseLimit+1))
	if err != nil {
		return nil, "", err
	}
	if len(raw) > metaResponseLimit {
		return nil, "", fmt.Errorf("Meta media response exceeds size limit")
	}
	return raw, resp.Header.Get("Content-Type"), nil
}

func metaSafety(body map[string]any, safetyID string) error {
	// The caller must derive this from its authorized internal user ID,
	// never an email or name. No identifier is necessary in personal tests.
	if len(safetyID) > 64 {
		return fmt.Errorf("Meta safety identifier exceeds 64 characters")
	}
	if safetyID != "" {
		body["safety_identifier"] = safetyID
	}
	return nil
}

func metaPrompt(prompt, negative string) string {
	prompt = strings.TrimSpace(prompt)
	if negative = strings.TrimSpace(negative); negative != "" {
		prompt += "\nAvoid: " + negative
	}
	return prompt
}

// GenerateImage supports text-to-image and existing ImageRequest references.
// The gateway contract is base64 PNG, so explicitly request PNG, not Meta's
// default WebP. Input data URLs may be passed through; no gateway fetch.
func (a *MetaMediaClient) GenerateImage(ctx context.Context, req ImageRequest, safetyID string) (ImageResponse, error) {
	if req.Model != "" && req.Model != MetaImageModel {
		return ImageResponse{}, fmt.Errorf("unsupported Meta image model")
	}
	if strings.TrimSpace(req.Prompt) == "" || req.N < 0 || req.N > 10 || len(req.Images) > 10 {
		return ImageResponse{}, fmt.Errorf("invalid Meta image request")
	}
	n := req.N
	if n == 0 {
		n = 1
	}
	body := map[string]any{"model": MetaImageModel, "prompt": metaPrompt(req.Prompt, req.NegativePrompt), "n": n, "output_format": "png", "response_format": "b64_json"}
	if req.Size != "" {
		body["size"] = req.Size
	} else if w, h, ok := splitDims(req.AspectRatio, ":"); ok {
		ratio := float64(w) / float64(h)
		if ratio < 0.25 || ratio > 4 {
			return ImageResponse{}, fmt.Errorf("Meta image aspect ratio must be between 1:4 and 4:1")
		}
		// Use roughly 1 megapixel without violating the documented range.
		body["size"] = fmt.Sprintf("%dx%d", int(math.Round(1024*math.Sqrt(ratio))), int(math.Round(1024/math.Sqrt(ratio))))
	}
	if size, ok := body["size"].(string); ok && size != "auto" {
		w, h, ok := splitDims(size, "x")
		if !ok || w > 8192 || h > 8192 || w*4 < h || h*4 < w || ((w+15)/16*16)*((h+15)/16*16) > 4608000 || ((w+15)/16*16)*((h+15)/16*16) < 262144 {
			return ImageResponse{}, fmt.Errorf("invalid Meta image size")
		}
	}
	if err := metaSafety(body, safetyID); err != nil {
		return ImageResponse{}, err
	}
	path := "/images/generations"
	if len(req.Images) > 0 {
		path = "/images/edits"
		refs := make([]map[string]string, 0, len(req.Images))
		for _, img := range req.Images {
			refs = append(refs, map[string]string{"image_url": img})
		}
		body["images"] = refs
	}
	raw, _, err := a.call(ctx, http.MethodPost, path, body)
	if err != nil {
		return ImageResponse{}, err
	}
	var parsed openAIImageResponse
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.Error != nil {
		return ImageResponse{}, fmt.Errorf("invalid Meta image response")
	}
	var result ImageResponse
	for _, data := range parsed.Data {
		if len(result.Images) == n {
			break
		}
		decoded, err := base64.StdEncoding.DecodeString(data.B64JSON)
		if err != nil || !bytes.HasPrefix(decoded, []byte{137, 80, 78, 71, 13, 10, 26, 10}) {
			return ImageResponse{}, fmt.Errorf("Meta image response is not base64 PNG")
		}
		result.Images = append(result.Images, data.B64JSON)
	}
	if len(result.Images) == 0 {
		return ImageResponse{}, fmt.Errorf("Meta returned no images")
	}
	return result, nil
}

type metaJob struct {
	ID      string     `json:"id"`
	Status  string     `json:"status"`
	Seconds flexNumber `json:"seconds"`
	Error   *struct {
		Code string `json:"code"`
	} `json:"error"`
}

// CreateVideo submits one asynchronous JSON request, no retries on create.
// The existing request's ImageURL becomes a reference image; native video
// continuation/edit inputs are deliberately omitted here (different metering).
func (a *MetaMediaClient) CreateVideo(ctx context.Context, req VideoRequest, safetyID string) (VideoJob, error) {
	if req.Model != "" && req.Model != MetaVideoModel {
		return VideoJob{}, fmt.Errorf("unsupported Meta video model")
	}
	if requestedTier(req) != "720P" {
		return VideoJob{}, fmt.Errorf("%w: Meta video supports 720p only", ErrInvalidVideoRequest)
	}
	seconds := req.Seconds
	if seconds == 0 {
		seconds = 5
	}
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 4 || seconds > 30 || seconds != math.Trunc(seconds) {
		return VideoJob{}, fmt.Errorf("%w: Meta video requires 4–30 whole seconds", ErrInvalidVideoRequest)
	}
	ratio := strings.TrimSpace(req.AspectRatio)
	if ratio == "" {
		ratio = videoAspect(req, wanVideoCanvases["720P"])
	}
	switch ratio {
	case "16:9", "9:16", "4:3", "3:4", "1:1", "21:9":
	default:
		return VideoJob{}, fmt.Errorf("%w: unsupported Meta video aspect ratio", ErrInvalidVideoRequest)
	}
	prompt := strings.TrimSpace(req.Prompt)
	body := map[string]any{"model": MetaVideoModel, "duration": int(seconds), "resolution": "720p", "ratio": ratio}
	if req.ImageURL != "" {
		body["reference_images"] = []map[string]string{{"image_url": req.ImageURL}}
		prompt = "Start from @Image1. " + prompt
	}
	if prompt == "" {
		return VideoJob{}, fmt.Errorf("%w: prompt is required", ErrInvalidVideoRequest)
	}
	body["prompt"] = metaPrompt(prompt, req.NegativePrompt)
	if err := metaSafety(body, safetyID); err != nil {
		return VideoJob{}, err
	}
	raw, _, err := a.call(ctx, http.MethodPost, "/videos", body)
	if err != nil {
		return VideoJob{}, err
	}
	var job metaJob
	if json.Unmarshal(raw, &job) != nil || !metaVideoID.MatchString(job.ID) || job.Error != nil || (job.Status != "queued" && job.Status != "in_progress" && job.Status != "completed") {
		return VideoJob{}, fmt.Errorf("Meta did not accept the video job")
	}
	return VideoJob{TaskID: job.ID, Model: MetaVideoModel, Resolution: "720P", Seconds: int(seconds)}, nil
}

// VideoStatus returns status only, never a purported public or signed URL.
// Meta's actual MP4 requires a bearer-authenticated download. The caller
// must associate the upstream job ID with the initiating user before exposing
// poll/download operations and persist billing and content on completion.
func (a *MetaMediaClient) VideoStatus(ctx context.Context, id string) (VideoStatus, error) {
	if !metaVideoID.MatchString(id) {
		return VideoStatus{}, fmt.Errorf("invalid Meta video job id")
	}
	raw, _, err := a.call(ctx, http.MethodGet, "/videos/"+url.PathEscape(id), nil)
	if err != nil {
		return VideoStatus{}, err
	}
	var job metaJob
	if json.Unmarshal(raw, &job) != nil || job.ID != id {
		return VideoStatus{}, fmt.Errorf("invalid Meta video job response")
	}
	switch job.Status {
	case "queued", "in_progress":
		return VideoStatus{State: VideoProcessing}, nil
	case "completed":
		if job.Seconds < 4 || job.Seconds > 30 || job.Error != nil {
			return VideoStatus{}, fmt.Errorf("invalid Meta completed video")
		}
		return VideoStatus{State: VideoSucceeded, Seconds: float64(job.Seconds), Resolution: "720P"}, nil
	case "failed":
		msg := "Meta video failed"
		if job.Error != nil && job.Error.Code == "content_policy_violation" {
			msg = "Meta video refused by content policy"
		}
		return VideoStatus{State: VideoFailed, Message: msg}, nil
	default:
		return VideoStatus{}, fmt.Errorf("unknown Meta video state")
	}
}

// DownloadVideo downloads the authenticated MP4. Never return the upstream
// credential, raw job URL, or cross-user media to the caller.
func (a *MetaMediaClient) DownloadVideo(ctx context.Context, id string) ([]byte, error) {
	if !metaVideoID.MatchString(id) {
		return nil, fmt.Errorf("invalid Meta video job id")
	}
	raw, mime, err := a.call(ctx, http.MethodGet, "/videos/"+url.PathEscape(id)+"/content", nil)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(mime, "video/mp4") || len(raw) < 12 || string(raw[4:8]) != "ftyp" {
		return nil, fmt.Errorf("Meta video content is not MP4")
	}
	return raw, nil
}
