package audio

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"testing"
	"time"
)

func TestOpusNoSilentFallback(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	encoder := OpusEncoder{FFmpeg: "unused", BitrateKbps: 32}
	if err := encoder.Check(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled probe: %v", err)
	}
	path := upload(t, makeWAV(make([]byte, bytesPerSecond)))
	other := upload(t, wavFromPCM(make([]byte, 96000), 48000))
	for _, ffmpeg := range []string{"", path + "-missing"} {
		encoder.FFmpeg = ffmpeg
		for _, input := range []string{path, other} {
			if b, err := PrepareBatch(context.Background(), input, ffmpeg, 1, Output{Opus: &encoder, WAVSampleRateHz: 48000}); b != nil || !errors.Is(err, ErrOpus) {
				t.Fatalf("missing encoder: got batch %v, error %v", b != nil, err)
			}
		}
	}
}

func opusTestEncoder(t *testing.T, ctx context.Context) OpusEncoder {
	t.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg not installed")
	}
	encoders, err := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-encoders").Output()
	if err != nil || !bytes.Contains(encoders, []byte("libopus")) {
		t.Skip("libopus unavailable")
	}
	return OpusEncoder{FFmpeg: ffmpeg, BitrateKbps: 32}
}

func TestOpusRateControl(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	encoder := opusTestEncoder(t, ctx)
	// Silence makes VBR easy to distinguish from CBR independently of the container overhead.
	path := upload(t, makeWAV(make([]byte, 5*bytesPerSecond)))
	encode := func(kbps int, vbr bool) int {
		t.Helper()
		encoder.BitrateKbps, encoder.VBR = kbps, vbr
		if err := encoder.Check(ctx); err != nil {
			t.Fatal(err)
		}
		b, err := PrepareBatch(ctx, path, encoder.FFmpeg, 5, Output{Opus: &encoder, WAVSampleRateHz: 48000})
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
		file, err := b.Read(0)
		if err != nil || b.ChunkDuration(0) != 5*time.Second {
			t.Fatalf("duration changed: %v, %v", b.ChunkDuration(0), err)
		}
		t.Logf("%d kbps, VBR=%t: %d bytes", kbps, vbr, len(file))
		return len(file)
	}
	low, high, variable := encode(16, false), encode(48, false), encode(48, true)
	if low < 10000 || low > 11500 || high < 30000 || high > 32000 || variable >= high/2 {
		t.Fatalf("unexpected encoded sizes: %d, %d, %d", low, high, variable)
	}
}

func TestOggOpusRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	encoder := opusTestEncoder(t, ctx)
	ffmpeg := encoder.FFmpeg
	if err := encoder.Check(ctx); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{chunkBytes, chunkBytes + bytesPerSecond} {
		pcm := make([]byte, size)
		for i := range pcm {
			pcm[i] = byte(i * 31)
		}
		b, err := PrepareBatch(ctx, upload(t, makeWAV(pcm)), ffmpeg, 121, Output{Opus: &encoder, WAVSampleRateHz: 48000})
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
		if b.Len() != (size+chunkBytes-1)/chunkBytes || b.Duration() != time.Duration(size)*time.Second/bytesPerSecond {
			t.Fatalf("unexpected duration or chunk count: %v, %d", b.Duration(), b.Len())
		}
		total := 0
		var duration time.Duration
		for i := 0; i < b.Len(); i++ {
			data, err := b.Read(i)
			if err != nil || !bytes.HasPrefix(data, []byte("OggS")) || !bytes.Contains(data, []byte("OpusHead")) {
				t.Fatalf("not Ogg Opus: %v", err)
			}
			again, err := b.Read(i)
			if err != nil || !bytes.Equal(again, data) {
				t.Fatal("retry changed a chunk")
			}
			// Decode each independent stream. Count samples, not padded Opus frames.
			cmd := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-i", "pipe:0", "-ar", "16000", "-ac", "1", "-f", "s16le", "pipe:1")
			cmd.Stdin = bytes.NewReader(data)
			decoded, err := cmd.Output()
			if err != nil || time.Duration(len(decoded))*time.Second/bytesPerSecond != b.ChunkDuration(i) {
				t.Fatalf("chunk %d: decoded %d bytes, want %v, err %v", i, len(decoded), b.ChunkDuration(i), err)
			}
			total += len(data)
			duration += b.ChunkDuration(i)
		}
		if duration != b.Duration() || total < size/9 || total > size/7 {
			t.Fatalf("unexpected duration or CBR size: %v, %d bytes", duration, total)
		}
		t.Logf("%v: WAV %d bytes, Ogg Opus %d bytes, %.1f%% saved", duration, size+44*b.Len(), total, 100*(1-float64(total)/float64(size+44*b.Len())))
	}
}
