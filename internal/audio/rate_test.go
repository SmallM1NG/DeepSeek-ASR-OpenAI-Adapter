package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

func TestWAVRateBoundaries(t *testing.T) {
	for _, hz := range []int{8000, 16000, 22050, 24000, 32000, 44100, 48000} {
		t.Run(strconv.Itoa(hz), func(t *testing.T) {
			ctx := context.Background()
			output := Output{WAVSampleRateHz: hz}
			limit := min(120*hz*2, (8<<20)-44)
			// Leave a lone quiet window ten seconds before the effective cap.
			pcm := make([]byte, limit+2)
			for i := 0; i < len(pcm); i += 2 {
				binary.LittleEndian.PutUint16(pcm[i:], uint16(i/2+1))
			}
			pause := limit - 10*hz*2
			clear(pcm[pause : pause+hz/5])
			for _, extra := range []int{0, 2} {
				source := pcm[:limit+extra]
				path := upload(t, wavFromPCM(source, hz))
				// No decoder is available. Matching files must still take the direct path.
				batch, err := PrepareBatch(ctx, path, "", 121, output)
				if err != nil {
					t.Fatal(err)
				}
				defer batch.Close()
				if batch.Len() != 1+extra/2 {
					t.Fatalf("%d bytes: unexpected chunk count %d", len(source), batch.Len())
				}
				var total time.Duration
				offset := 0
				for i := 0; i < batch.Len(); i++ {
					wav, err := batch.Read(i)
					if err != nil {
						t.Fatal(err)
					}
					part := checkWAVRate(t, wav, hz)
					if !bytes.HasPrefix(source[offset:], part) {
						t.Fatalf("changed PCM at offset %d", offset)
					}
					offset += len(part)
					if i == 0 && extra > 0 && (offset < pause || offset >= pause+hz/5) {
						t.Fatalf("missed pause at %d: cut at %d", pause, offset)
					}
					total += batch.ChunkDuration(i)
					if total != time.Duration(offset/2)*time.Second/time.Duration(hz) {
						t.Fatalf("timestamp %v disagrees with sample count %d", total, offset/2)
					}
				}
				if offset != len(source) || total != batch.Duration() {
					t.Fatalf("lost samples: %d of %d, duration %v vs %v", offset, len(source), total, batch.Duration())
				}
				t.Logf("%d bytes including header, %v: %d chunk(s)", len(source)+44, total, batch.Len())
			}
			path := upload(t, wavFromPCM(make([]byte, 2*hz+2), hz))
			if b, err := PrepareBatch(ctx, path, "", 1, output); b != nil || !errors.Is(err, ErrTooLong) {
				t.Fatalf("one sample over the duration limit: %v", err)
			}
		})
	}
}

func TestWAVRateConversion(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	path := upload(t, makeWAV(bytes.Repeat([]byte{1, 2}, 16000)))
	if b, err := PrepareBatch(ctx, path, "", 1, Output{WAVSampleRateHz: 8000}); b != nil || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("mismatched input requires a decoder, got %v", err)
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg not installed")
	}
	for _, hz := range []int{8000, 22050, 24000, 32000, 44100, 48000} {
		b, err := PrepareBatch(ctx, path, ffmpeg, 1, Output{WAVSampleRateHz: hz})
		if err != nil {
			t.Fatalf("%d Hz: %v", hz, err)
		}
		defer b.Close()
		wav, err := b.Read(0)
		if err != nil || len(checkWAVRate(t, wav, hz)) != hz*2 || b.Duration() != time.Second {
			t.Fatalf("%d Hz: expected 1 s, got %v (%v)", hz, b.Duration(), err)
		}
	}
}
