package deepseek

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptrace"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer req.Body.Close()
	}
	return f(req)
}

type trackedBody struct {
	io.Reader
	closed bool
}

func (b *trackedBody) Close() error {
	b.closed = true
	return nil
}

func checkError(t *testing.T, err error, status int) {
	t.Helper()
	var upstream *Error
	if !errors.As(err, &upstream) || upstream.Status != status {
		t.Fatalf("got %v, want *Error with status %d", err, status)
	}
	for e := err; e != nil; e = errors.Unwrap(e) {
		if strings.Contains(e.Error(), "secret") {
			t.Fatalf("error exposed sensitive data: %v", e)
		}
	}
}

func responseClient(t *testing.T, status int, data string) *Client {
	t.Helper()
	c := New(0)
	r := strings.NewReader(data)
	body := &trackedBody{Reader: r}
	calls := 0
	c.httpClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		if calls > 1 {
			t.Fatal("followed redirect or retried request")
		}
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Location": {"https://example.org/"}},
			Body:       body,
		}, nil
	})
	t.Cleanup(func() {
		if !body.closed || len(data)-r.Len() > maxResponseBytes+1 {
			t.Errorf("closed %v, bytes read %d", body.closed, len(data)-r.Len())
		}
	})
	return c
}

func TestCheckKeyRequest(t *testing.T) {
	c := New(0)
	c.httpClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.URL.String() != "https://api.deepseek.com/user/balance" || req.Body != nil {
			t.Fatal("expected a bodyless GET to the balance endpoint")
		}
		if req.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatal("missing or incorrect bearer token")
		}
		data := `{"is_available":true,"balance_infos":[{"currency":"CNY","total_balance":"1.00"}]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	if err := c.CheckKey(context.Background(), "test-key"); err != nil {
		t.Fatal(err)
	}
}

func TestCheckKeyResponses(t *testing.T) {
	const available = `{"is_available":true}`
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		wantErr int
	}{
		{"available", 200, available, 0},
		{"unavailable", 200, `{"is_available":false,"balance_infos":[{"total_balance":"secret-balance"}]}`, 402},
		{"missing", 200, `{"message":"secret"}`, 502},
		{"null", 200, `{"is_available":null}`, 502},
		{"wrong type", 200, `{"is_available":"true"}`, 502},
		{"empty", 204, "", 502},
		{"truncated", 200, `{"is_available":false`, 502},
		{"trailing data", 200, available + `{}`, 502},
		{"oversize", 200, available + strings.Repeat(" ", maxResponseBytes), 502},
		{"redirect", 302, available, 302},
		{"unauthorized", 401, `{"message":"secret"}`, 401},
		{"rate limited", 429, available, 429},
		{"busy", 503, "secret", 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := responseClient(t, tc.status, tc.body)
			err := c.CheckKey(context.Background(), "secret-key")
			if tc.wantErr != 0 {
				checkError(t, err, tc.wantErr)
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestASRFileLimitExcludesMultipartFraming(t *testing.T) {
	file := make([]byte, (8<<20)+1)
	c := responseClient(t, 200, `{"text":"ok"}`)
	_, err := c.Transcribe(context.Background(), "key", file)
	checkError(t, err, 413)
	if _, err := c.Transcribe(context.Background(), "key", file[:8<<20]); err != nil {
		t.Fatal(err)
	}
}

func TestUploadDeadlineEndsAfterWrite(t *testing.T) {
	if ASRUploadTimeout != 10*time.Minute {
		t.Fatal("unexpected ASR upload deadline")
	}
	stalled, stop := withUploadTimeout(context.Background(), 10*time.Millisecond)
	defer stop()
	select {
	case <-stalled.Done():
		if !errors.Is(context.Cause(stalled), context.DeadlineExceeded) {
			t.Fatal(context.Cause(stalled))
		}
	case <-time.After(time.Second):
		t.Fatal("stalled upload not canceled")
	}
	ctx, done := withUploadTimeout(context.Background(), 40*time.Millisecond)
	defer done()
	httptrace.ContextClientTrace(ctx).WroteRequest(httptrace.WroteRequestInfo{})
	select {
	case <-ctx.Done():
		t.Fatal("upload timer canceled recognition after upload completed")
	case <-time.After(80 * time.Millisecond):
	}
}

func TestTranscribeRequest(t *testing.T) {
	wav := []byte("RIFF\x00\x00\x00\x00WAVE\r\n\xff")
	c := New(0)
	c.httpClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != "POST" || req.URL.String() != "https://api.deepseek.com/v1/tools/asr" {
			t.Fatalf("unexpected destination: %s %s", req.Method, req.URL)
		}
		if req.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatal("missing or incorrect bearer token")
		}
		body, err := io.ReadAll(req.Body)
		if err != nil || int64(len(body)) != req.ContentLength {
			t.Fatalf("body length %d, Content-Length %d, error %v", len(body), req.ContentLength, err)
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		reader, err := req.MultipartReader()
		if err != nil {
			t.Fatal(err)
		}
		file, err := reader.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		if file.FormName() != "file" || !strings.HasSuffix(file.FileName(), ".wav") || file.Header.Get("Content-Type") != "audio/wav" {
			t.Fatalf("unexpected part: %v", file.Header)
		}
		if data, err := io.ReadAll(file); err != nil || !bytes.Equal(data, wav) {
			t.Fatalf("audio mismatch, error %v", err)
		}
		if _, err := reader.NextPart(); err != io.EOF {
			t.Fatalf("expected exactly one part, got %v", err)
		}
		bodyJSON := `{"request_id":"abc","text":" 你好！\n","duration_ms":3200}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(bodyJSON))}, nil
	})
	want := Result{Text: " 你好！\n", DurationMS: 3200}
	if result, err := c.Transcribe(context.Background(), "test-key", wav); err != nil || result != want {
		t.Fatalf("Transcribe = %+v, %v", result, err)
	}
}

func TestTranscribeDuration(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  int64
	}{
		{"1", 1},
		{"120000", 120000},
		{"0", 0},
		{"-1", 0},
		{"120001", 0},
		{"9223372036854775808", 0},
		{"1.5", 0},
		{"null", 0},
		{`"3200"`, 0},
		{`{}`, 0},
	} {
		t.Run(tc.value, func(t *testing.T) {
			c := responseClient(t, 200, `{"text":"ok","duration_ms":`+tc.value+`}`)
			got, err := c.Transcribe(context.Background(), "test-key", nil)
			if err != nil || got != (Result{Text: "ok", DurationMS: tc.want}) {
				t.Fatalf("Transcribe = %+v, %v; want text ok with duration %d", got, err, tc.want)
			}
		})
	}
}

func TestTranscribeResponses(t *testing.T) {
	const empty = `{"text":""}`
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		wantErr int
	}{
		{"empty text", 200, empty, 0},
		{"missing text", 200, `{"message":"secret"}`, 502},
		{"null text", 200, `{"text":null}`, 502},
		{"wrong type", 200, `{"text":10}`, 502},
		{"truncated", 200, `{"text":"secret"`, 502},
		{"trailing data", 200, empty + `{}`, 502},
		{"oversize", 200, empty + strings.Repeat(" ", maxResponseBytes), 502},
		{"redirect", 302, "secret", 302},
		{"unauthorized", 401, "secret", 401},
		{"rate limited", 429, "secret", 429},
		{"busy", 503, "secret", 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := responseClient(t, tc.status, tc.body)
			result, err := c.Transcribe(context.Background(), "secret-key", []byte("secret-audio"))
			if tc.wantErr != 0 {
				checkError(t, err, tc.wantErr)
			} else if err != nil {
				t.Fatal(err)
			}
			if result != (Result{}) {
				t.Fatalf("unexpected result %+v", result)
			}
		})
	}
}

func TestTransportErrors(t *testing.T) {
	c := New(0)
	failure := errors.New("secret transport error")
	c.httpClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, failure
	})
	_, err := c.Transcribe(context.Background(), "secret-key", nil)
	checkError(t, err, 502)
	checkError(t, c.CheckKey(context.Background(), "secret-key"), 502)

	body := &trackedBody{Reader: iotest.ErrReader(failure)}
	c.httpClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: body}, nil
	})
	_, err = c.Transcribe(context.Background(), "secret-key", nil)
	checkError(t, err, 502)
	if !body.closed {
		t.Fatal("response body not closed after read error")
	}
}

func TestCancellationAndTimeout(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	c := New(0)
	c.httpClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		cancel(errors.New("secret cancel cause"))
		if req.Context().Err() == nil {
			t.Fatal("cancellation did not reach request")
		}
		return nil, context.Cause(req.Context())
	})
	_, err := c.Transcribe(ctx, "key", nil)
	checkError(t, err, 502)
	if !errors.Is(err, context.Canceled) {
		t.Fatal("missing cancellation signal")
	}
	c.httpClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("sent a request after cancellation")
		return nil, nil
	})
	_, err = c.Transcribe(ctx, "key", nil)
	checkError(t, err, 502)
	checkError(t, c.CheckKey(ctx, "key"), 502)

	c = New(10 * time.Millisecond)
	c.httpClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-time.After(time.Second):
			t.Fatal("request did not time out")
			return nil, nil
		}
	})
	_, err = c.Transcribe(context.Background(), "key", nil)
	checkError(t, err, 504)
	checkError(t, c.CheckKey(context.Background(), "key"), 504)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("missing timeout signal")
	}
}
