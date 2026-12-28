package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"deepseek-asr-openai-adapter/internal/i18n"
	"deepseek-asr-openai-adapter/internal/usage"
)

func TestUploadTimeout(t *testing.T) {
	// A real HTTP/1 read deadline also cancels the request context. The
	// client can still receive a response, and must not get an implicit 200.
	var events bytes.Buffer
	s := usage.New(log.New(&events, "", 0), 0, i18n.English)
	h := NewWithSession(settings(), func(context.Context, string, string) (string, error) {
		t.Error("transcribed an incomplete upload")
		return "", nil
	}, nil, s)
	server := httptest.NewUnstartedServer(h)
	server.Config.ReadTimeout = 250 * time.Millisecond
	server.Start()
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	form := upload(t, []byte("audio"), "model", modelID)
	rd, wr := io.Pipe()
	defer wr.Close()
	req, err := http.NewRequest("POST", server.URL+endpoint, rd)
	if err != nil {
		t.Fatal(err)
	}
	req.Header, req.ContentLength = form.Header, form.ContentLength
	go io.CopyN(wr, form.Body, form.ContentLength/2) // Pause midway, keeping the write end open.
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var result struct{ Error errorBody }
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil || resp.StatusCode != 408 || result.Error.Code != "upload_timeout" {
		t.Fatalf("expected an upload timeout, got HTTP %d, %+v, %v", resp.StatusCode, result, err)
	}
	server.Close()
	if !strings.Contains(events.String(), "HTTP 408 upload_timeout") || strings.Contains(events.String(), "client_disconnected") {
		t.Fatal(events.String())
	}
}

func TestUploadRequiresCompleteBody(t *testing.T) {
	h := New(settings(), func(context.Context, string, string) (string, error) {
		t.Error("started recognition before validating the HTTP body")
		return "", nil
	}, nil)
	for _, tc := range []struct {
		tail io.Reader
		want int
	}{
		{iotest.ErrReader(io.ErrUnexpectedEOF), 400},
		{iotest.ErrReader(context.DeadlineExceeded), 408},
		{strings.NewReader(strings.Repeat("x", 2<<20)), 413},
	} {
		req := upload(t, []byte("audio"), "model", modelID)
		req.ContentLength = -1
		req.Body = io.NopCloser(io.MultiReader(req.Body, tc.tail))
		checkStatus(t, h, req, tc.want)
	}
}

func TestChunkedUploadCancellation(t *testing.T) {
	// The final MIME boundary and HTTP end-of-body can arrive separately.
	// Only reading through HTTP EOF enables Go's HTTP/1 disconnect monitor.
	started, canceled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	h := New(settings(), func(ctx context.Context, key, path string) (string, error) {
		close(started)
		select {
		case <-ctx.Done():
			close(canceled)
		case <-release:
		}
		return "", ctx.Err()
	}, nil)
	server := httptest.NewServer(h)
	defer server.Close()
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rd, wr := io.Pipe()
	defer wr.Close()
	req, err := http.NewRequestWithContext(ctx, "POST", server.URL+endpoint, rd)
	if err != nil {
		t.Fatal(err)
	}
	form := upload(t, []byte("audio"), "model", modelID)
	req.Header = form.Header
	done := make(chan error, 1)
	go func() {
		resp, err := server.Client().Do(req)
		if resp != nil {
			resp.Body.Close()
		}
		done <- err
	}()
	if _, err := io.Copy(wr, form.Body); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
		t.Fatal("transcription started before HTTP end-of-body")
	case <-time.After(100 * time.Millisecond):
	}
	if err := wr.Close(); err != nil {
		t.Fatal(err)
	}
	awaitQueue(t, started)
	cancel()
	if err := awaitQueue(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("client cancellation: %v", err)
	}
	awaitQueue(t, canceled)
}
