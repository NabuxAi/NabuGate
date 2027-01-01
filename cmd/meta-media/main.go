// meta-media is an internal developer tool, not an HTTP gateway service.
// Run only in an authorized, supported location with an adult operator and
// a properly provisioned Meta Standard API account. Never expose this as a
// customer-facing raw API or use it to bypass restrictions.
package main

import (
	"context"
	"encoding/base64"
	"flag"
	"fmt"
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
	approved := flag.Bool("confirm-eligible-and-cost", false, "confirm permitted first-party adult use and list-price spend")
	flag.Parse()
	if !*approved || strings.TrimSpace(*prompt) == "" || *out == "" {
		return fmt.Errorf("prompt, new output path and -confirm-eligible-and-cost are required")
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
		if *seconds < 4 || *seconds > 30 {
			return fmt.Errorf("video requires 4–30 seconds")
		}
		job, err := c.CreateVideo(ctx, provider.VideoRequest{Prompt: *prompt, AspectRatio: *ratio, Resolution: "720p", Seconds: float64(*seconds), ImageURL: *reference}, "")
		if err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "Video submitted. Save this job ID for internal recovery:", job.TaskID)
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(15 * time.Second):
			}
			status, err := c.VideoStatus(ctx, job.TaskID)
			if err != nil {
				return err
			}
			switch status.State {
			case provider.VideoFailed:
				return fmt.Errorf("%s", status.Message)
			case provider.VideoSucceeded:
				data, err = c.DownloadVideo(ctx, job.TaskID)
				if err != nil {
					return err
				}
			}
			if status.State == provider.VideoSucceeded {
				break
			}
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
