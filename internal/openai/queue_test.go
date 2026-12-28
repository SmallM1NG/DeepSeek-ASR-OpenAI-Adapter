package openai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"deepseek-asr-openai-adapter/internal/config"
	"deepseek-asr-openai-adapter/internal/i18n"
	"deepseek-asr-openai-adapter/internal/usage"
)

type queueObserver func([]byte)

func (f queueObserver) Write(p []byte) (int, error) {
	f(p)
	return len(p), nil
}

func serveAsync(h http.Handler, req *http.Request) <-chan *httptest.ResponseRecorder {
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		done <- w
	}()
	return done
}

func awaitQueue[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(3 * time.Second):
		t.Fatal("request did not make progress")
		var zero T
		return zero
	}
}

func checkBusy(t *testing.T, h http.Handler, req *http.Request, want string) {
	t.Helper()
	w := checkStatus(t, h, req, 429)
	var result struct{ Error errorBody }
	if json.Unmarshal(w.Body.Bytes(), &result) != nil || w.Header().Get("Retry-After") != "2" ||
		result.Error.Type != "rate_limit_error" || result.Error.Code != "rate_limit_exceeded" || result.Error.Message != want {
		t.Fatalf("unexpected local rate limit response: %v %s", w.Header(), w.Body)
	}
}

func TestQueueFIFOAndCancellation(t *testing.T) {
	cfg := settings()
	cfg.MaxQueuedRequests, cfg.QueueTimeoutSeconds = 2, 10
	cfg.Language = i18n.Chinese
	var out bytes.Buffer
	joined := make(chan struct{}, 3)
	logger := log.New(queueObserver(func(p []byte) {
		out.Write(p)
		if bytes.Contains(p, []byte("队列位置")) {
			joined <- struct{}{}
		}
	}), "", 0)
	entered, resume := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(resume) })
	defer release()
	calls := make(chan string, 4)
	h := NewWithSession(cfg, func(ctx context.Context, key, path string) (string, error) {
		calls <- key
		return "private text", nil
	}, func(ctx context.Context, key string) error {
		close(entered)
		<-resume
		return nil
	}, usage.New(logger, 0, cfg.Language))
	get := func(path string) *http.Request {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Authorization", "Bearer private-key")
		return r
	}
	// Hold the only processing slot with a key check, not an upload.
	active := serveAsync(h, get("/v1/key/check"))
	awaitQueue(t, entered)
	checkBusy(t, h, get("/v1/key/check"), cfg.Language.Text(i18n.HTTPAtCapacity))

	var read atomic.Bool
	makeUpload := func(key string) *http.Request {
		r := upload(t, []byte("private audio"), "model", "deepseek-asr")
		r.Header.Set("Authorization", "Bearer "+key)
		r.Body = io.NopCloser(io.TeeReader(r.Body, queueObserver(func([]byte) { read.Store(true) })))
		return r
	}
	first := serveAsync(h, makeUpload("private-first"))
	awaitQueue(t, joined)
	ctx, cancel := context.WithCancel(context.Background())
	canceled := serveAsync(h, makeUpload("private-canceled").WithContext(ctx))
	awaitQueue(t, joined)
	checkBusy(t, h, makeUpload("private-overflow"), cfg.Language.Text(i18n.HTTPQueueFull))
	checkStatus(t, h, httptest.NewRequest("POST", endpoint, nil), 401)
	checkStatus(t, h, get("/health"), 200)
	checkStatus(t, h, get("/v1/models"), 200)
	cancel()
	if w := awaitQueue(t, canceled); w.Body.Len() != 0 {
		t.Fatalf("wrote to a disconnected client: %s", w.Body)
	}
	second := serveAsync(h, makeUpload("private-second"))
	awaitQueue(t, joined)
	if read.Load() {
		t.Fatal("read an upload before admission")
	}
	release()
	for _, done := range []<-chan *httptest.ResponseRecorder{active, first, second} {
		if w := awaitQueue(t, done); w.Code != 200 {
			t.Fatalf("request failed: %d %s", w.Code, w.Body)
		}
	}
	if len(calls) != 2 || <-calls != "private-first" || <-calls != "private-second" {
		t.Fatal("expected only the two live uploads, in FIFO order")
	}
	for _, want := range []string{
		"INFO   [#0001]  等待处理", "INFO   [#0001]  开始处理    排队耗时", "队列位置 2/2  ·  最长等待 10 s",
		"WARN   [#0002]  请求排队    排队时请求已取消", "WARN   [#0002]  请求取消    HTTP 499 client_disconnected", "转写队列已满",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing log entry %q", want)
		}
	}
	if strings.Contains(out.String(), "private") || strings.Contains(out.String(), "untrusted.mp3") {
		t.Error("queue log contained private data")
	}
}

func TestQueueDisabledAndTimeout(t *testing.T) {
	for _, maxQueued := range []config.Integer{0, 1} {
		cfg := settings()
		cfg.LogRequests, cfg.Language = true, i18n.Russian
		cfg.MaxQueuedRequests, cfg.QueueTimeoutSeconds = maxQueued, 1
		h := NewWithSession(cfg, nil, nil, nil).(*handler)
		if h.session != nil {
			t.Fatal("explicit nil session must disable logging")
		}
		if ok, _ := h.requests.acquire(context.Background(), false); !ok {
			t.Fatal("could not hold processing slot")
		}
		r := upload(t, []byte("audio"), "model", "deepseek-asr")
		r.Body = io.NopCloser(io.TeeReader(r.Body, queueObserver(func([]byte) { t.Error("read rejected upload") })))
		if maxQueued == 0 {
			checkBusy(t, h, r, cfg.Language.Text(i18n.HTTPAtCapacity))
		} else {
			start := time.Now()
			checkBusy(t, h, r, cfg.Language.Text(i18n.HTTPQueueTimeout))
			if time.Since(start) < time.Second {
				t.Error("wait ended before configured timeout")
			}
		}
		h.requests.release()
		if h.requests.waiting.Len() != 0 || h.requests.available != 1 {
			t.Error("leaked queue entry or processing slot")
		}
	}
}

func TestBusyDoesNotWaitForUpload(t *testing.T) {
	// net/http normally drains small unread HTTP/1 bodies before sending a
	// response. An already rejected caller must not have to finish uploading.
	h := New(settings(), nil, nil).(*handler)
	if ok, _ := h.requests.acquire(context.Background(), false); !ok {
		t.Fatal("could not hold processing slot")
	}
	defer h.requests.release()
	server := httptest.NewServer(h)
	defer server.Close()
	conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(conn, "POST "+endpoint+" HTTP/1.1\r\nHost: test\r\nAuthorization: Bearer test-key\r\nContent-Length: 200\r\n\r\nx"); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 429 || resp.Header.Get("Retry-After") != "2" || !resp.Close {
		t.Fatalf("expected immediate rejection on a non-reusable connection: %s %v", resp.Status, resp.Header)
	}
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.ReadByte(); err != io.EOF {
		t.Fatalf("rejected connection did not close cleanly: %v", err)
	}
}

func TestQueueHandoffRace(t *testing.T) {
	for _, timeout := range []time.Duration{0, time.Minute} {
		q := requestQueue{maxQueued: 1, timeout: timeout} // One slot held by an earlier caller.
		ctx, cancel := context.WithCancel(context.Background())
		// Hand off during the join log, before the waiter can observe its grant.
		logger := log.New(queueObserver(func(p []byte) {
			if bytes.Contains(p, []byte("Position 1/1")) {
				q.release()
				if ok, _ := q.acquire(context.Background(), false); ok {
					t.Fatal("new arrival stole a reserved slot")
				}
				if timeout > 0 {
					cancel()
				}
			}
		}), "", 0)
		ctx, _ = usage.New(logger, 0, i18n.English).Begin(ctx)
		ok, problem := q.acquire(ctx, true)
		cancel()
		if ok || q.available != 1 || q.waiting.Len() != 0 || (problem != nil) != (timeout == 0) {
			t.Fatalf("handoff race: admitted=%t available=%d waiting=%d error=%v", ok, q.available, q.waiting.Len(), problem)
		}
	}
}

func TestCancelDuringUploadSkipsTranscription(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := upload(t, []byte("audio"), "model", "deepseek-asr").WithContext(ctx)
	r.Body = io.NopCloser(io.TeeReader(r.Body, queueObserver(func([]byte) { cancel() })))
	h := New(settings(), nil, nil).(*handler)
	h.ServeHTTP(httptest.NewRecorder(), r)
	if h.requests.available != 1 {
		t.Fatal("canceled upload retained a processing slot")
	}
}
