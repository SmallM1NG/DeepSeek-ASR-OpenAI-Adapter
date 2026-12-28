package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os/exec"
	"testing"
	"time"
)

func TestCustomChunkCuts(t *testing.T) {
	pcm := bytes.Repeat([]byte{1, 2}, 7*16000+1)
	// The first of the two pauses is inside the custom search range. The
	// second is too close to the cap, and must not win a tie.
	for _, start := range []int{2, 3} {
		clear(pcm[start*bytesPerSecond : start*bytesPerSecond+bytesPerSecond/10])
	}
	path := upload(t, makeWAV(pcm))
	for _, tc := range []struct {
		cuts  SplitOptions
		first time.Duration
	}{
		{SplitOptions{4, 2, 1}, 2050 * time.Millisecond},
		{SplitOptions{4, 1, 0}, 3050 * time.Millisecond},
		{SplitOptions{4, 0, 0}, 4 * time.Second},
		{SplitOptions{4, 4, 0}, 4 * time.Second},
		{SplitOptions{1, 20, 5}, time.Second},
	} {
		dir := t.TempDir()
		batch, err := PrepareBatch(context.Background(), path, "", 8, Output{TempDir: dir, Split: tc.cuts})
		if err != nil {
			t.Fatal(err)
		}
		defer batch.Close()
		checkFiles(t, dir, 1)
		if batch.ChunkDuration(0) != tc.first {
			t.Fatalf("%+v: first cut %v", tc.cuts, batch.ChunkDuration(0))
		}
		var all []byte
		for i := 0; i < batch.Len(); i++ {
			part, err := batch.Read(i)
			if err != nil || batch.ChunkDuration(i) > time.Duration(tc.cuts.Seconds)*time.Second {
				t.Fatalf("chunk %d: %v", i, err)
			}
			all = append(all, checkWAV(t, part)...)
		}
		if !bytes.Equal(all, pcm) {
			t.Fatal("custom cuts changed original samples")
		}
		if err := batch.Close(); err != nil {
			t.Fatal(err)
		}
		checkFiles(t, dir, 0)
	}
}

// Make the earliest search window the quietest, without wrapping PCM16.
func risingPCM(n int) []byte {
	pcm := make([]byte, n)
	for i := 0; i < n; i += 2 {
		binary.LittleEndian.PutUint16(pcm[i:], uint16(i/512))
	}
	return pcm
}

func TestShortChunksUseExactCuts(t *testing.T) {
	const size = 60 * bytesPerSecond
	for name, pcm := range map[string][]byte{"silence": make([]byte, size), "rising": risingPCM(size)} {
		path := upload(t, makeWAV(pcm))
		for _, seconds := range []int{1, 6, 10, 20} {
			t.Run(fmt.Sprintf("%s/%ds", name, seconds), func(t *testing.T) {
				cuts := SplitOptions{seconds, DefaultSearchStart, DefaultSearchEnd}
				b, err := PrepareBatch(context.Background(), path, "", 60, Output{Split: cuts})
				if err != nil {
					t.Fatal(err)
				}
				defer b.Close()
				if b.Len() != 60/seconds {
					t.Fatalf("got %d chunks, first %v; want %d exact cuts", b.Len(), b.ChunkDuration(0), 60/seconds)
				}
				width := seconds * bytesPerSecond
				for i := 0; i < b.Len(); i++ {
					wav, err := b.Read(i)
					if err != nil || b.ChunkDuration(i) != time.Duration(seconds)*time.Second ||
						!bytes.Equal(checkWAV(t, wav), pcm[i*width:(i+1)*width]) {
						t.Fatalf("chunk %d has wrong duration or samples: %v", i, err)
					}
				}
			})
		}
	}
}

func TestQuietCutEffectiveLimit(t *testing.T) {
	const rate = 48000
	pcm := risingPCM((8 << 20) - wavHeaderBytes) // 87.38 s, not the configured 120 s.
	if got := (SplitOptions{120, 88, 0}).quietCut(pcm, rate); got != len(pcm) {
		t.Errorf("search extends beyond byte cap: got %d, want %d", got, len(pcm))
	}
	if got := (SplitOptions{120, 87, 0}).quietCut(pcm, rate); got < 2*rate || got >= len(pcm) {
		t.Errorf("search inside byte cap should still cut after at least one second: got %d bytes", got)
	}
	if got := (SplitOptions{21, 20, 5}).quietCut(pcm[:21*2*rate], rate); got != 2*rate+rate/10 {
		t.Errorf("valid default search should cut at 1.05 s: got %d bytes", got)
	}
}

func TestTrackSelection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg not installed")
	}
	// Two lossless audio streams with distinct PCM; no platform codec fixtures.
	first, second := make([]byte, bytesPerSecond), bytes.Repeat([]byte{1, 2}, 16000)
	cmd := exec.CommandContext(ctx, fixtureFFmpeg(ffmpeg), "-v", "error", "-i", upload(t, makeWAV(first)), "-i", upload(t, makeWAV(second)), "-map", "0:a:0", "-map", "1:a:0", "-c:a", "pcm_s16le", "-f", "matroska", "pipe:1")
	data, err := cmd.Output()
	if err != nil {
		t.Fatalf("cannot generate Matroska fixture (set ASR_FFMPEG_FIXTURES to a full FFmpeg): %v", err)
	}
	path := upload(t, data)
	for track, want := range [][]byte{first, second} {
		b, err := PrepareBatch(ctx, path, ffmpeg, 2, Output{TrackIndex: track})
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
		file, err := b.Read(0)
		if err != nil || !bytes.Equal(checkWAV(t, file), want) {
			t.Fatalf("track %d mismatch: %v", track, err)
		}
	}
	for _, input := range []string{path, upload(t, makeWAV(first))} {
		if b, err := PrepareBatch(ctx, input, ffmpeg, 2, Output{TrackIndex: 2}); b != nil || !errors.Is(err, ErrInvalid) {
			t.Fatalf("missing track must not fall back: %v", err)
		}
	}
}

func TestOpusDirectAndFallback(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	encoder := opusTestEncoder(t, ctx)
	data, err := encoder.encode(ctx, make([]byte, 2*bytesPerSecond))
	if err != nil {
		t.Fatal(err)
	}
	path := upload(t, data)
	direct := Output{PassthroughOggOpus: true}
	for _, out := range []Output{direct, {PassthroughOggOpus: true, Opus: &OpusEncoder{FFmpeg: "not-invoked"}}} {
		b, err := PrepareBatch(ctx, path, "", 2, out)
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
		got, err := b.Read(0)
		if err != nil || !b.DirectOpus() || b.Len() != 1 || b.Duration() != 2*time.Second || !bytes.Equal(got, data) {
			t.Fatalf("changed eligible Opus: %v", err)
		}
	}
	if b, err := PrepareBatch(ctx, path, "", 1, direct); b != nil || !errors.Is(err, ErrTooLong) {
		t.Fatalf("bypassed recording limit: %v", err)
	}
	for _, out := range []Output{{}, {PassthroughOggOpus: true, TrackIndex: 1}} {
		if b, err := PrepareBatch(ctx, path, "", 2, out); b != nil || !errors.Is(err, ErrUnavailable) {
			t.Fatalf("unexpected decoder bypass: %v", err)
		}
	}
	direct.Split.Seconds = 1
	b, err := PrepareBatch(ctx, path, encoder.FFmpeg, 2, direct)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	file, err := b.Read(0)
	if err != nil || b.DirectOpus() || b.Len() != 2 || len(checkWAV(t, file)) != bytesPerSecond {
		t.Fatalf("wrong fallback: %v", err)
	}
}
