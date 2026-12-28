package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"
)

func useSpoolDir(t *testing.T, dir string) {
	t.Helper()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, dir)
	}
}

func checkFiles(t *testing.T, dir string, want int) {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != want {
		t.Fatalf("expected %d temporary files; found %v (%v)", want, files, err)
	}
}

func TestBatchStorageAndReads(t *testing.T) {
	for _, tc := range []struct {
		name  string
		extra int
		files int
	}{
		{"exactly one chunk", 0, 0},
		{"one sample over", 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pcm := make([]byte, chunkBytes+tc.extra)
			pcm[0], pcm[len(pcm)-1] = 1, 2
			path := upload(t, makeWAV(pcm))
			dir := t.TempDir()
			useSpoolDir(t, dir)
			b, err := PrepareBatch(context.Background(), path, "", 0, Output{})
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			checkFiles(t, dir, tc.files)
			if b.Len() != 1+tc.files || b.Duration() != time.Duration(len(pcm))*time.Second/bytesPerSecond {
				t.Fatalf("unexpected batch: %d chunks, %v", b.Len(), b.Duration())
			}
			if b.spool != nil && runtime.GOOS != "windows" {
				if info, err := b.spool.Stat(); err != nil || info.Mode().Perm()&0077 != 0 {
					t.Fatal("PCM spool is not private")
				}
			}
			for _, i := range []int{-1, b.Len()} {
				if _, err := b.Read(i); !errors.Is(err, os.ErrInvalid) {
					t.Fatalf("index %d: %v", i, err)
				}
			}
			var wg sync.WaitGroup
			for n := 0; n < 4; n++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for i := b.Len() - 1; i >= 0; i-- {
						wav, err := b.Read(i)
						if err != nil {
							t.Error(err)
							return
						}
						end := int(b.parts[i].pcmEnd)
						if !bytes.Equal(wav[44:], pcm[end-len(wav)+44:end]) {
							t.Errorf("inconsistent sample data for chunk %d", i)
						}
						wav[44]++ // Read must not alias another caller's bytes.
					}
				}()
			}
			wg.Wait()
			if err := b.Close(); err != nil {
				t.Fatal(err)
			}
			checkFiles(t, dir, 0)
			if _, err := b.Read(0); !errors.Is(err, os.ErrClosed) {
				t.Fatalf("read after close: %v", err)
			}
		})
	}
}

func TestLongBatch(t *testing.T) {
	// Extend an empty WAV on disk without allocating an hour of samples.
	const seconds = 3601
	const n = seconds * bytesPerSecond
	header := makeWAV(nil)
	binary.LittleEndian.PutUint32(header[4:], n+36)
	binary.LittleEndian.PutUint32(header[40:], n)
	path := upload(t, header)
	if err := os.Truncate(path, int64(len(header)+n)); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	useSpoolDir(t, dir)
	for _, limit := range []int{0, -1, 3600} {
		if b, err := PrepareBatch(context.Background(), path, "", limit, Output{}); b != nil || !errors.Is(err, ErrTooLong) {
			t.Fatalf("expected duration error at %d, got %v", limit, err)
		}
	}
	checkFiles(t, dir, 0)
	b, err := PrepareBatch(context.Background(), path, "", seconds, Output{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if b.Duration() != seconds*time.Second || b.Len() <= 30 || b.single != nil || b.spool == nil {
		t.Fatalf("unexpected long batch: %d chunks, %v", b.Len(), b.Duration())
	}
	if info, err := b.spool.Stat(); err != nil || info.Size() != n {
		t.Fatal("expected a single complete PCM spool")
	}
	for _, i := range []int{b.Len() - 1, 0} {
		wav, err := b.Read(i)
		if err != nil {
			t.Fatal(err)
		}
		checkWAV(t, wav)
	}
}

// Cancel at a real chunk boundary rather than racing a timer with disk I/O.
type cancelAfterSpill struct {
	context.Context
	dir    string
	cancel context.CancelFunc
}

func (c cancelAfterSpill) Err() error {
	if files, _ := os.ReadDir(c.dir); len(files) > 0 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestBatchCleanupOnFailure(t *testing.T) {
	input := upload(t, makeWAV(make([]byte, chunkBytes+2)))
	odd := upload(t, makeWAV(make([]byte, chunkBytes+1)))
	dir := t.TempDir()
	useSpoolDir(t, dir)
	if b, err := PrepareBatch(context.Background(), odd, "", 0, Output{}); b != nil || !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected no batch for malformed last sample, got %v", err)
	}
	checkFiles(t, dir, 0)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if b, err := PrepareBatch(cancelAfterSpill{ctx, dir, cancel}, input, "", 0, Output{}); b != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("expected no batch on cancellation, got %v", err)
	}
	checkFiles(t, dir, 0)
	if int64(math.MaxInt) > math.MaxInt64/int64(time.Second) {
		if b, err := PrepareBatch(context.Background(), input, "", math.MaxInt, Output{}); b != nil || !errors.Is(err, ErrTooLong) {
			t.Fatalf("expected duration overflow protection, got %v", err)
		}
	}
	useSpoolDir(t, input) // A regular file cannot host a temporary file.
	if b, err := PrepareBatch(context.Background(), input, "", 0, Output{}); b != nil || err != errSpool {
		t.Fatalf("expected a sanitized storage error, got %v", err)
	}
}
