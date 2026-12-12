package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCloudflareImageReturnsTheBase64Picture(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = w.Write([]byte(`{"result":{"image":"aGVsbG8="},"success":true,"errors":[]}`))
	}))
	defer srv.Close()

	a := NewCloudflareImageAdapter("cloudflare-image", srv.URL+"/accounts/abc/ai/run/", "tok")
	resp, err := a.Image(context.Background(), ImageRequest{Model: "@cf/black-forest-labs/flux-1-schnell", Prompt: "a QR menu on a cafe table", NegativePrompt: "text"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Images) != 1 || resp.Images[0] != "aGVsbG8=" {
		t.Fatalf("images = %v", resp.Images)
	}
	if gotPath != "/accounts/abc/ai/run/@cf/black-forest-labs/flux-1-schnell" {
		t.Errorf("path = %q", gotPath)
	}
	if gotAuth != "Bearer tok" {
		t.Errorf("auth = %q", gotAuth)
	}
	if p, _ := gotBody["prompt"].(string); !strings.Contains(p, "Avoid: text") {
		t.Errorf("prompt = %q", p)
	}
	if gotBody["steps"] != float64(8) {
		t.Errorf("steps = %v", gotBody["steps"])
	}
}

func TestCloudflareImageReportsTheUpstreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"result":null,"success":false,"errors":[{"code":10000,"message":"Authentication error"}]}`))
	}))
	defer srv.Close()

	_, err := NewCloudflareImageAdapter("cloudflare-image", srv.URL, "bad").Image(context.Background(), ImageRequest{Model: "@cf/x", Prompt: "p"})
	if err == nil || !strings.Contains(err.Error(), "Authentication error") {
		t.Fatalf("err = %v", err)
	}
}

func TestCloudflareImageRefusesAMissingAccountID(t *testing.T) {
	_, err := NewCloudflareImageAdapter("cloudflare-image", "https://api.cloudflare.com/client/v4/accounts//ai/run", "tok").Image(context.Background(), ImageRequest{Model: "@cf/x", Prompt: "p"})
	if err == nil || !strings.Contains(err.Error(), "account id") {
		t.Fatalf("err = %v", err)
	}
}
