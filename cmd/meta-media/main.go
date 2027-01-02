// meta-media is an internal developer tool, not an HTTP gateway service.
// Run only in an authorized, supported location with an adult operator and
// a properly provisioned Meta Standard API account. Never expose this as a
// customer-facing raw API or use it to bypass restrictions.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"nabugate/internal/provider"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	kind := flag.String("kind", "image", "image or video")
	prompt := flag.String("prompt", "", "original media prompt")
	out := flag.String("out", "", "new output file (.png or .mp4)")
	ratio := flag.String("ratio", "9:16", "image/video aspect ratio")
	size := flag.String("size", "", "image size WxH (optional)")
	seconds := flag.Int("seconds", 5, "video duration, 4–30 seconds")
	reference := flag.String("reference", "", "optional authorized HTTPS or data:image URL")
	referenceFile := flag.String("reference-file", "", "optional local PNG reference (maximum 10 MiB)")
	resumeJob := flag.String("resume-job", "", "existing authorized video job ID; GET only, never create")
	approved := flag.Bool("confirm-eligible-and-cost", false, "confirm permitted first-party adult use and list-price spend")
	flag.Parse()
	if !*approved || *out == "" {
		return fmt.Errorf("new output path and -confirm-eligible-and-cost are required")
	}
	if *resumeJob != "" {
		if *kind != "video" || *prompt != "" || *reference != "" || *referenceFile != "" || *size != "" {
			return fmt.Errorf("resume requires -kind video without a prompt or reference")
		}
	} else if strings.TrimSpace(*prompt) == "" {
		return fmt.Errorf("prompt is required for a new generation")
	}
	if *kind != "image" && *kind != "video" {
		return fmt.Errorf("kind must be image or video")
	}
	if (*kind == "image" && !strings.HasSuffix(strings.ToLower(*out), ".png")) || (*kind == "video" && !strings.HasSuffix(strings.ToLower(*out), ".mp4")) {
		return fmt.Errorf("output extension must match the requested media")
	}
	if _, err := os.Lstat(*out); !os.IsNotExist(err) {
		return fmt.Errorf("output path already exists or cannot be inspected")
	}
	if *reference != "" && !strings.HasPrefix(*reference, "https://") && !strings.HasPrefix(*reference, "data:image/") {
		return fmt.Errorf("reference must be an authorized HTTPS or image data URL")
	}
	if *referenceFile != "" {
		if *reference != "" {
			return fmt.Errorf("choose either -reference or -reference-file")
		}
		url, err := localPNGReference(*referenceFile)
		if err != nil {
			return err
		}
		*reference = url
	}
	key := strings.TrimSpace(os.Getenv("META_MODEL_API_KEY"))
	if key == "" {
		return fmt.Errorf("META_MODEL_API_KEY is not configured")
	}
	c := provider.NewMetaMediaClient(key)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	var data []byte
	if *kind == "image" {
		req := provider.ImageRequest{Prompt: *prompt, Size: *size, AspectRatio: *ratio, N: 1}
		if *reference != "" {
			req.Images = []string{*reference}
		}
		result, err := c.GenerateImage(ctx, req, "")
		if err != nil {
			return err
		}
		data, err = base64.StdEncoding.DecodeString(result.Images[0])
		if err != nil {
			return err
		}
	} else {
		if *resumeJob == "" && (*seconds < 4 || *seconds > 30) {
			return fmt.Errorf("video requires 4–30 seconds")
		}
		var err error
		data, err = fetchVideo(ctx, c, *resumeJob, provider.VideoRequest{Prompt: *prompt, AspectRatio: *ratio, Resolution: "720p", Seconds: float64(*seconds), ImageURL: *reference}, 15*time.Second, os.Stderr)
		if err != nil {
			return err
		}
	}
	f, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	fmt.Println("Saved", *out)
	return nil
}

// Load a local synthetic image without exposing its base64 data on the command
// line or uploading it to a public host.
func localPNGReference(path string) (string, error) {
	const maxReference = 10 << 20
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxReference+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxReference || !bytes.HasPrefix(data, []byte{137, 80, 78, 71, 13, 10, 26, 10}) {
		return "", fmt.Errorf("reference file must be PNG and at most 10 MiB")
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data), nil
}

type videoClient interface {
	CreateVideo(context.Context, provider.VideoRequest, string) (provider.VideoJob, error)
	VideoStatus(context.Context, string) (provider.VideoStatus, error)
	DownloadVideo(context.Context, string) ([]byte, error)
}

// Recovery deliberately never calls CreateVideo when a job ID is supplied.
// After a known job ID, all errors carry the same ID so an operator can
// resume. After an ambiguous create failure, inspect the provider account
// instead of issuing another billable POST.
func fetchVideo(ctx context.Context, c videoClient, id string, req provider.VideoRequest, pollInterval time.Duration, log io.Writer) ([]byte, error) {
	if id == "" {
		job, err := c.CreateVideo(ctx, req, "")
		if err != nil {
			return nil, fmt.Errorf("create failed; verify provider job history before submitting again: %w", err)
		}
		id = job.TaskID
		fmt.Fprintln(log, "Video submitted. Save this job ID for internal recovery:", id)
	}
	for {
		status, err := c.VideoStatus(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("video status failed; resume existing job %s: %w", id, err)
		}
		switch status.State {
		case provider.VideoFailed:
			return nil, fmt.Errorf("%s", status.Message)
		case provider.VideoSucceeded:
			data, err := c.DownloadVideo(ctx, id)
			if err != nil {
				return nil, fmt.Errorf("download failed; resume existing job %s: %w", id, err)
			}
			return data, nil
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("poll ended; resume existing job %s: %w", id, ctx.Err())
		case <-time.After(pollInterval):
		}
	}
}
