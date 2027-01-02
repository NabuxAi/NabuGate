package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func metaFixture(t *testing.T, handler http.HandlerFunc) *MetaMediaClient {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fake-test-key" {
			t.Error("missing test authorization")
		}
		handler(w, r)
	}))
	t.Cleanup(s.Close)
	c := NewMetaMediaClient("fake-test-key")
	c.baseURL = s.URL
	return c
}

func TestMetaImageGenerationAndEdit(t *testing.T) {
	png := base64.StdEncoding.EncodeToString([]byte{137, 80, 78, 71, 13, 10, 26, 10, 1})
	n := 0
	c := metaFixture(t, func(w http.ResponseWriter, r *http.Request) {
		n++
		var body map[string]any
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		if body["model"] != MetaImageModel || body["output_format"] != "png" || body["response_format"] != "b64_json" || body["safety_identifier"] != "hashed-id" || body["size"] != "1024x1536" {
			t.Errorf("wrong body: %v", body)
		}
		if n == 1 && r.URL.Path != "/images/generations" {
			t.Error(r.URL.Path)
		}
		if n == 2 && (r.URL.Path != "/images/edits" || len(body["images"].([]any)) != 1) {
			t.Errorf("bad edit: %v", body)
		}
		fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, png)
	})
	req := ImageRequest{Prompt: "A ceramic vase", Size: "1024x1536", N: 1}
	got, err := c.GenerateImage(context.Background(), req, "hashed-id")
	if err != nil || len(got.Images) != 1 || got.Images[0] != png {
		t.Fatalf("%+v %v", got, err)
	}
	req.Images = []string{"data:image/png;base64," + png}
	got, err = c.GenerateImage(context.Background(), req, "hashed-id")
	if err != nil || len(got.Images) != 1 || n != 2 {
		t.Fatalf("%+v calls=%d %v", got, n, err)
	}
	req.Size = "16x9"
	if _, err = c.GenerateImage(context.Background(), req, "hashed-id"); err == nil || n != 2 {
		t.Fatal("invalid image sent")
	}
}

func TestMetaVideoJobAndContent(t *testing.T) {
	n := 0
	polls := 0
	c := metaFixture(t, func(w http.ResponseWriter, r *http.Request) {
		n++
		switch r.URL.Path {
		case "/videos":
			var b map[string]any
			json.NewDecoder(r.Body).Decode(&b)
			if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || b["model"] != MetaVideoModel || b["duration"] != float64(10) || b["ratio"] != "9:16" || b["resolution"] != "720p" || b["safety_identifier"] != "hashed-id" {
				t.Errorf("bad body %v", b)
			}
			if !strings.Contains(b["prompt"].(string), "@Image1") || len(b["reference_images"].([]any)) != 1 {
				t.Error("reference missing")
			}
			fmt.Fprint(w, `{"id":"video_abc123","status":"queued","seconds":"10"}`)
		case "/videos/video_abc123":
			polls++
			status := "in_progress"
			if polls == 2 {
				status = "completed"
			}
			fmt.Fprintf(w, `{"id":"video_abc123","status":%q,"seconds":"10"}`, status)
		case "/videos/video_abc123/content":
			w.Header().Set("Content-Type", "video/mp4")
			w.Write([]byte{0, 0, 0, 12, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'})
		default:
			t.Error("unexpected path", r.URL.Path)
		}
	})
	job, err := c.CreateVideo(context.Background(), VideoRequest{Prompt: "A vase turns", ImageURL: "https://example.com/vase.png", AspectRatio: "9:16", Seconds: 10}, "hashed-id")
	if err != nil || job.Seconds != 10 || job.TaskID != "video_abc123" {
		t.Fatalf("%+v %v", job, err)
	}
	for _, want := range []string{VideoProcessing, VideoSucceeded} {
		got, err := c.VideoStatus(context.Background(), job.TaskID)
		if err != nil || got.State != want || got.URL != "" {
			t.Fatalf("%+v %v", got, err)
		}
		if want == VideoSucceeded && got.Seconds != 10 {
			t.Fatal(got)
		}
	}
	b, err := c.DownloadVideo(context.Background(), job.TaskID)
	if err != nil || len(b) != 12 || n != 4 {
		t.Fatalf("bytes=%d calls=%d err=%v", len(b), n, err)
	}
	if _, err := c.CreateVideo(context.Background(), VideoRequest{Prompt: "x", Resolution: "1080p", Seconds: 10}, ""); err == nil {
		t.Fatal("1080p accepted")
	}
	if _, err := c.CreateVideo(context.Background(), VideoRequest{Prompt: "x", Seconds: 31}, ""); err == nil {
		t.Fatal("31s accepted")
	}
	if _, err := c.DownloadVideo(context.Background(), "../foreign"); err == nil || n != 4 {
		t.Fatal("unsafe id accepted")
	}
}

func TestMetaNoRetryOrRedirect(t *testing.T) {
	calls := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("redirect followed"); w.WriteHeader(200) }))
	defer target.Close()
	c := metaFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	})
	if _, err := c.CreateVideo(context.Background(), VideoRequest{Prompt: "test", Seconds: 5}, ""); err == nil || calls != 1 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}
func TestMetaFailedVideoNeverDownloads(t *testing.T) {
	c := metaFixture(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"id":"video_abc","status":"failed","error":{"code":"content_policy_violation","message":"private prompt"}}`)
	})
	got, err := c.VideoStatus(context.Background(), "video_abc")
	if err != nil || got.State != VideoFailed || strings.Contains(got.Message, "private prompt") {
		t.Fatal(got, err)
	}
}
