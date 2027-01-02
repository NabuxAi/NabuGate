package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nabugate/internal/provider"
)

type fakeVideo struct {
	creates, statuses, downloads int
	failStatus, failDownload     bool
}

func (f *fakeVideo) CreateVideo(_ context.Context, _ provider.VideoRequest, _ string) (provider.VideoJob, error) {
	f.creates++
	return provider.VideoJob{TaskID: "video_mock"}, nil
}
func (f *fakeVideo) VideoStatus(_ context.Context, id string) (provider.VideoStatus, error) {
	if id != "video_mock" {
		panic("wrong job")
	}
	f.statuses++
	if f.failStatus {
		f.failStatus = false
		return provider.VideoStatus{}, errors.New("temporary status error")
	}
	return provider.VideoStatus{State: provider.VideoSucceeded}, nil
}
func (f *fakeVideo) DownloadVideo(_ context.Context, id string) ([]byte, error) {
	if id != "video_mock" {
		panic("wrong job")
	}
	f.downloads++
	if f.failDownload {
		f.failDownload = false
		return nil, errors.New("temporary download error")
	}
	return []byte("mock video"), nil
}

func TestMetaResumeExistingJob(t *testing.T) {
	f := &fakeVideo{failStatus: true, failDownload: true}
	var log bytes.Buffer
	req := provider.VideoRequest{Prompt: "synthetic original"}
	_, err := fetchVideo(context.Background(), f, "", req, 0, &log)
	if err == nil || !strings.Contains(err.Error(), "video_mock") || !strings.Contains(log.String(), "video_mock") {
		t.Fatalf("job ID not recoverable: %v %s", err, log.String())
	}
	_, err = fetchVideo(context.Background(), f, "video_mock", req, 0, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "video_mock") {
		t.Fatalf("download recovery missing: %v", err)
	}
	data, err := fetchVideo(context.Background(), f, "video_mock", req, 0, io.Discard)
	if err != nil || string(data) != "mock video" || f.creates != 1 || f.statuses != 3 || f.downloads != 2 {
		t.Fatalf("unexpected recovery: %+v, %s, %v", f, data, err)
	}
}
func TestMetaLocalPNGReference(t *testing.T) {
	path := filepath.Join(t.TempDir(), "synthetic.png")
	if err := os.WriteFile(path, []byte{137, 80, 78, 71, 13, 10, 26, 10}, 0600); err != nil {
		t.Fatal(err)
	}
	url, err := localPNGReference(path)
	if err != nil || url != "data:image/png;base64,iVBORw0KGgo=" {
		t.Fatalf("unexpected data URL: %s %v", url, err)
	}
	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := localPNGReference(path); err == nil {
		t.Fatal("non-PNG accepted")
	}
}
