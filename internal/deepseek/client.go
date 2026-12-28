// Package deepseek checks account availability and transcribes WAV or Ogg Opus recordings.
package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"time"
)

const (
	asrURL           = "https://api.deepseek.com/v1/tools/asr"
	balanceURL       = "https://api.deepseek.com/user/balance"
	maxResponseBytes = 1 << 20
)

// Error reports the HTTP status, or 502/504 for local failures. Only safe
// context errors may be unwrapped, never transport errors or upstream data.
type Error struct {
	Status int
	cause  error
}

func (e *Error) Error() string {
	return fmt.Sprintf("DeepSeek request failed (status %d)", e.Status)
}

func (e *Error) Unwrap() error { return e.cause }

func requestError(ctx context.Context, err error) *Error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		err = ctxErr
	}
	var netErr net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return &Error{Status: http.StatusBadGateway, cause: context.Canceled}
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return &Error{Status: http.StatusGatewayTimeout, cause: context.DeadlineExceeded}
	default:
		return &Error{Status: http.StatusBadGateway}
	}
}

// Client is safe for concurrent use. Each call supplies its own API key.
type Client struct {
	httpClient *http.Client
}

// New sets a per-attempt timeout covering both upload and response reading.
func New(timeout time.Duration) *Client {
	return &Client{httpClient: &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

// CheckKey reports status 402 when the account has no available balance.
// Balance amounts are neither decoded nor returned.
func (c *Client) CheckKey(ctx context.Context, apiKey string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, balanceURL, nil)
	if err != nil {
		return requestError(ctx, err)
	}
	var response struct {
		Available *bool `json:"is_available"`
	}
	if err := c.doJSON(req, apiKey, &response); err != nil {
		return err
	}
	if response.Available == nil {
		return &Error{Status: http.StatusBadGateway}
	}
	if !*response.Available {
		return &Error{Status: http.StatusPaymentRequired}
	}
	return nil
}

// Result contains the transcript and the reported duration, or zero if unknown.
type Result struct {
	Text       string
	DurationMS int64
}

// Transcribe makes one attempt and leaves all retry decisions to the caller.
func (c *Client) Transcribe(ctx context.Context, apiKey string, file []byte) (Result, error) {
	// The limit applies to the audio file, not the multipart framing.
	if len(file) > ASRMaxBytes {
		return Result{}, &Error{Status: http.StatusRequestEntityTooLarge}
	}
	if c.httpClient.Timeout == 0 || c.httpClient.Timeout > ASRUploadTimeout {
		var stop func()
		ctx, stop = withUploadTimeout(ctx, ASRUploadTimeout)
		defer stop()
	}
	req, err := newASRRequest(ctx, file)
	if err != nil {
		return Result{}, requestError(ctx, err)
	}
	var response struct {
		Text       *string         `json:"text"`
		DurationMS json.RawMessage `json:"duration_ms"`
	}
	if err := c.doJSON(req, apiKey, &response); err != nil {
		if errors.Is(context.Cause(ctx), context.DeadlineExceeded) {
			return Result{}, &Error{Status: http.StatusGatewayTimeout, cause: context.DeadlineExceeded}
		}
		return Result{}, err
	}
	if response.Text == nil {
		return Result{}, &Error{Status: http.StatusBadGateway}
	}

	// Invalid optional metadata must not discard a valid transcript.
	var duration int64
	if json.Unmarshal(response.DurationMS, &duration) != nil || duration < 1 || duration > ASRMaxSeconds*1000 {
		duration = 0
	}
	return Result{Text: *response.Text, DurationMS: duration}, nil
}

// Stop the upload timer once the transport has written the whole request.
// The separate client timeout still covers recognition and reading the response.
func withUploadTimeout(ctx context.Context, limit time.Duration) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	timer := time.AfterFunc(limit, func() { cancel(context.DeadlineExceeded) })
	trace := &httptrace.ClientTrace{WroteRequest: func(httptrace.WroteRequestInfo) { timer.Stop() }}
	return httptrace.WithClientTrace(ctx, trace), func() {
		timer.Stop()
		cancel(nil)
	}
}

func (c *Client) doJSON(req *http.Request, apiKey string, out any) error {
	ctx := req.Context()
	if err := ctx.Err(); err != nil {
		return requestError(ctx, err)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return requestError(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &Error{Status: resp.StatusCode}
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return requestError(ctx, err)
	}
	if len(data) > maxResponseBytes || json.Unmarshal(data, out) != nil {
		return &Error{Status: http.StatusBadGateway}
	}
	return nil
}

func newASRRequest(ctx context.Context, file []byte) (*http.Request, error) {
	// These bytes come from our muxers or a validated Ogg Opus upload. Never
	// reuse the original upload's name or client-provided content type.
	name, mediaType := "audio.wav", "audio/wav"
	if bytes.HasPrefix(file, []byte("OggS")) {
		name, mediaType = "audio.ogg", "audio/ogg"
	}
	// Buffer only the multipart framing, not a second copy of the audio.
	var framing bytes.Buffer
	form := multipart.NewWriter(&framing)
	_, err := form.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="` + name + `"`},
		"Content-Type":        {mediaType},
	})
	if err != nil {
		return nil, err
	}
	split := framing.Len()
	if err := form.Close(); err != nil {
		return nil, err
	}
	body := io.MultiReader(
		bytes.NewReader(framing.Bytes()[:split]),
		bytes.NewReader(file),
		bytes.NewReader(framing.Bytes()[split:]),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, asrURL, body)
	if err != nil {
		return nil, err
	}
	req.ContentLength = int64(framing.Len()) + int64(len(file))
	req.Header.Set("Content-Type", form.FormDataContentType())
	return req, nil
}
