package transcription

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"deepseek-asr-openai-adapter/internal/config"
	"deepseek-asr-openai-adapter/internal/deepseek"
	"deepseek-asr-openai-adapter/internal/i18n"
	"deepseek-asr-openai-adapter/internal/usage"
)

// Stand in for a decoder that produces more than one chunk, then hangs. The
// request deadline must kill it without sending or leaving partial audio.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "-nostdin" {
		_, _ = os.Stdout.Write(make([]byte, 32002))
		time.Sleep(15 * time.Second)
		return
	}
	os.Exit(m.Run())
}

func TestPreprocessDeadline(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "upload")
	if err := os.WriteFile(path, []byte("run test decoder"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, outerFirst := range []bool{false, true} {
		cfg := config.Config{FFmpegPath: exe, TempDir: t.TempDir(), PreprocessTimeoutSeconds: 1, ChunkSeconds: 1}
		outerBudget := 5 * time.Second
		if outerFirst {
			outerBudget = 100 * time.Millisecond
			cfg.PreprocessTimeoutSeconds = 10
		}
		tr := New(cfg, func(context.Context, string, []byte) (deepseek.Result, error) {
			t.Error("sent partial audio after a timeout")
			return deepseek.Result{}, nil
		})
		ctx, cancel := context.WithTimeout(context.Background(), outerBudget)
		text, err := tr.Transcribe(ctx, "unused", path)
		expired := ctx.Err() != nil
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) || expired != outerFirst || text != "" {
			t.Fatalf("outer first %t: expired=%t, error=%v", outerFirst, expired, err)
		}
		if files, err := os.ReadDir(cfg.TempDir); err != nil || len(files) != 0 {
			t.Fatalf("incomplete spool cleanup: %v, %v", files, err)
		}
	}
}

type testChunks [][]byte

func (c testChunks) Len() int { return len(c) }
func (c testChunks) ChunkDuration(i int) time.Duration {
	// The synthetic WAV fixtures below use 16 kHz mono PCM16.
	return time.Duration(max(0, len(c[i])-44)) * time.Second / 32000
}
func (c testChunks) Read(i int) ([]byte, error) { return c[i], nil }

type unreadableChunk struct{ testChunks }

func (unreadableChunk) Read(int) ([]byte, error) { return nil, errors.New("read failed") }

func TestReadFailureReleasesASRSlot(t *testing.T) {
	var calls atomic.Int32
	tr := New(config.Config{MaxParallelChunks: 1000}, func(ctx context.Context, key string, wav []byte) (deepseek.Result, error) {
		calls.Add(1)
		return deepseek.Result{}, nil
	})
	if cap(tr.slots) != 50 {
		t.Fatal("ASR account limit not enforced")
	}
	if _, err := tr.batch(context.Background(), "key", unreadableChunk{testChunks{{1}}}); err == nil || len(tr.slots) != 0 || calls.Load() != 0 {
		t.Fatalf("read failure: err=%v, in use=%d, calls=%d", err, len(tr.slots), calls.Load())
	}
}

func TestBatchOrderAndGlobalLimit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var active, peak atomic.Int32
	ready := make(chan struct{})
	tr := New(config.Config{MaxParallelChunks: 2}, func(ctx context.Context, key string, wav []byte) (deepseek.Result, error) {
		n := active.Add(1)
		defer active.Add(-1)
		for old := peak.Load(); old < n && !peak.CompareAndSwap(old, n); old = peak.Load() {
		}
		if string(wav) == "第一" {
			select {
			case <-ready:
			case <-ctx.Done():
				return deepseek.Result{}, ctx.Err()
			}
		}
		if string(wav) == "second" {
			close(ready)
		}
		return deepseek.Result{Text: string(wav)}, nil
	})
	result := make(chan string, 1)
	go func() {
		text, _ := tr.batch(ctx, "key", testChunks{[]byte("第一"), []byte("段。"), []byte(" "), []byte("接下来")})
		result <- text
	}()
	text, err := tr.batch(ctx, "key", testChunks{[]byte("first"), []byte("second"), []byte("third")})
	if other := <-result; err != nil || text != "first second third" || other != "第一段。接下来" || peak.Load() > 2 {
		t.Fatalf("batches: %q, %q, peak %d, err %v", text, other, peak.Load(), err)
	}
}

func TestFailureCancelsOtherChunks(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	started := make(chan struct{})
	failure := &deepseek.Error{Status: 401}
	tr := New(config.Config{MaxParallelChunks: 2, MaxRetries: 2}, func(ctx context.Context, key string, wav []byte) (deepseek.Result, error) {
		if wav[0] == 1 {
			close(started)
			<-ctx.Done()
			return deepseek.Result{}, ctx.Err()
		}
		<-started
		return deepseek.Result{}, failure
	})
	text, err := tr.batch(ctx, "key", testChunks{{1}, {2}})
	if !errors.Is(err, failure) || text != "" || ctx.Err() != nil {
		t.Fatalf("want original error and no partial results, got %q, %v", text, err)
	}
}

func TestRetriesOnlyRejectedChunk(t *testing.T) {
	for _, status := range []int{429, 503, 504, 502} {
		var calls [2]atomic.Int32
		tr := New(config.Config{MaxParallelChunks: 2, MaxRetries: 1}, func(ctx context.Context, key string, wav []byte) (deepseek.Result, error) {
			if calls[wav[0]].Add(1) == 1 && wav[0] == 1 {
				return deepseek.Result{}, &deepseek.Error{Status: status}
			}
			return deepseek.Result{Text: "ok"}, nil
		})
		text, err := tr.batch(context.Background(), "key", testChunks{{0}, {1}})
		if status == 429 || status == 503 {
			if err != nil || text != "ok ok" || calls[0].Load() != 1 || calls[1].Load() != 2 {
				t.Errorf("status %d: retry failed: %q, %v", status, text, err)
			}
		} else if err == nil || text != "" || calls[1].Load() != 1 {
			t.Errorf("status %d: should fail without retry", status)
		}
	}
}

func TestUsageAfterRetry(t *testing.T) {
	var output bytes.Buffer
	session := usage.New(log.New(&output, "", 0), 0.78, i18n.Chinese)
	ctx, req := session.Begin(context.Background())
	req.Prepared(3*time.Second, 2, time.Millisecond)
	var attempts atomic.Int32
	tr := New(config.Config{MaxParallelChunks: 2, MaxRetries: 1}, func(ctx context.Context, key string, wav []byte) (deepseek.Result, error) {
		if len(wav) == 32044 {
			if attempts.Add(1) == 1 {
				return deepseek.Result{}, &deepseek.Error{Status: 503}
			}
			return deepseek.Result{Text: "secret", DurationMS: 1300}, nil
		}
		return deepseek.Result{Text: "secret"}, nil // use local duration for second chunk
	})
	_, err := tr.batch(ctx, "secret", testChunks{make([]byte, 32044), make([]byte, 64044)})
	if err != nil {
		t.Fatal(err)
	}
	req.Finish(200, "")
	got := output.String()
	for _, want := range []string{"WARN   [#0001]  上游重试", "HTTP 503 服务暂不可用", "500 ms 后第 1 次重试", "识别 3.300 秒 → 计费 4 秒  ·  预估 ¥0.000867"} {
		if !strings.Contains(got, want) || strings.Contains(got, "secret") {
			t.Fatalf("unsafe or incorrect log: %s", got)
		}
	}
}
