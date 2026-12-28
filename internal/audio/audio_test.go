package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"deepseek-asr-openai-adapter/internal/deepseek"
)

const (
	bytesPerSecond = 16000 * 2
	chunkBytes     = 120 * bytesPerSecond
)

func makeWAV(pcm []byte) []byte { return wavFromPCM(pcm, 16000) }

// Only small test fixtures need every WAV materialized at once.
func prepareAll(ctx context.Context, path, ffmpeg string, maxSeconds int) ([][]byte, error) {
	b, err := PrepareBatch(ctx, path, ffmpeg, maxSeconds, Output{})
	if err != nil {
		return nil, err
	}
	defer b.Close()
	wavs := make([][]byte, b.Len())
	for i := range wavs {
		if wavs[i], err = b.Read(i); err != nil {
			return nil, err
		}
	}
	return wavs, nil
}

func upload(t *testing.T, b []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "upload")
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func checkWAV(t *testing.T, b []byte) []byte {
	t.Helper()
	return checkWAVRate(t, b, 16000)
}

func checkWAVRate(t *testing.T, b []byte, rate int) []byte {
	t.Helper()
	le := binary.LittleEndian
	if len(b) <= 44 || len(b)%2 != 0 || len(b) > deepseek.ASRMaxBytes || len(b)-44 > deepseek.ASRMaxSeconds*rate*2 ||
		string(b[:4]) != "RIFF" || int(le.Uint32(b[4:])) != len(b)-8 ||
		string(b[8:16]) != "WAVEfmt " || le.Uint32(b[16:]) != 16 ||
		le.Uint16(b[20:]) != 1 || le.Uint16(b[22:]) != 1 ||
		le.Uint32(b[24:]) != uint32(rate) || le.Uint32(b[28:]) != uint32(rate*2) ||
		le.Uint16(b[32:]) != 2 || le.Uint16(b[34:]) != 16 ||
		string(b[36:40]) != "data" || int(le.Uint32(b[40:])) != len(b)-44 {
		t.Fatalf("invalid %d Hz mono PCM16 WAV (%d bytes)", rate, len(b))
	}
	return b[44:]
}

func TestNativeWAV(t *testing.T) {
	pcm := bytes.Repeat([]byte{1, 2}, 120*16000)
	wav := makeWAV(pcm)
	// Insert an odd-length metadata chunk and its pad byte before the data.
	wav = append(append(wav[:36:36], "JUNK\x03\x00\x00\x00abc\x00"...), wav[36:]...)
	wav = append(wav, "LIST\x10\x00\x00\x00INFOINAM\x04\x00\x00\x00data"...)
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	path := upload(t, wav)
	chunks, err := prepareAll(context.Background(), path, "missing-ffmpeg", 120)
	if err != nil || len(chunks) != 1 || !bytes.Equal(checkWAV(t, chunks[0]), pcm) {
		t.Fatalf("expected a single, unchanged chunk at 120 s, got %d (%v)", len(chunks), err)
	}
	if _, err := PrepareBatch(context.Background(), path, "missing-ffmpeg", 119, Output{}); !errors.Is(err, ErrTooLong) {
		t.Fatalf("expected duration error, got %v", err)
	}
}

func TestNativeWAVMultipleData(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		ffmpeg = "missing-ffmpeg"
	}
	first := makeWAV(make([]byte, bytesPerSecond))
	second := makeWAV(bytes.Repeat([]byte{1, 2}, 16000))[36:]
	for _, metadata := range [][]byte{
		nil,
		[]byte("LIST\x04\x00\x00\x00INFO"),
		bytes.Repeat([]byte("JUNK\x00\x00\x00\x00"), 126), // Second data is beyond the scan budget.
	} {
		wav := bytes.Join([][]byte{first, metadata, second}, nil)
		binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
		path := upload(t, wav)
		for _, tc := range []struct {
			decoder   string
			max, rate int
		}{
			{"", 1, 16000}, {ffmpeg, 2, 16000}, {ffmpeg, 1, 8000},
		} {
			b, err := PrepareBatch(context.Background(), path, tc.decoder, tc.max, Output{WAVSampleRateHz: tc.rate})
			if b != nil {
				defer b.Close()
				t.Errorf("%d metadata bytes, %d Hz, max %ds: accepted %v of two data chunks", len(metadata), tc.rate, tc.max, b.Duration())
			} else if !errors.Is(err, ErrInvalid) {
				t.Errorf("%d metadata bytes, %d Hz, max %ds: want invalid WAV, got %v", len(metadata), tc.rate, tc.max, err)
			}
		}
	}
}

func TestQuietCutsPreserveSamples(t *testing.T) {
	pcm := make([]byte, 231*bytesPerSecond+2)
	for i := 0; i < len(pcm); i += 2 {
		binary.LittleEndian.PutUint16(pcm[i:], uint16(i/2))
	}
	pauses := []int{106, 211}
	for _, start := range pauses {
		clear(pcm[start*bytesPerSecond : (start+1)*bytesPerSecond])
	}
	chunks, err := prepareAll(context.Background(), upload(t, makeWAV(pcm)), "missing-ffmpeg", 0)
	if err != nil || len(chunks) != 3 {
		t.Fatalf("expected 3 chunks, got %d (%v)", len(chunks), err)
	}
	offset := 0
	for i, wav := range chunks {
		part := checkWAV(t, wav)
		if !bytes.HasPrefix(pcm[offset:], part) {
			t.Fatalf("chunk %d differs from source at offset %d", i, offset)
		}
		offset += len(part)
		if i < len(pauses) && offset/bytesPerSecond != pauses[i] {
			t.Fatalf("cut %d outside silence at %.3f s", i, float64(offset)/bytesPerSecond)
		}
	}
	if offset != len(pcm) {
		t.Fatalf("decoded %d bytes, want %d", offset, len(pcm))
	}
}

func TestSplitReadLimit(t *testing.T) {
	const limit = 121 * bytesPerSecond
	r := bytes.NewReader(make([]byte, limit+1234))
	batch := Batch{rate: 16000}
	defer batch.Close()
	if err := batch.split(context.Background(), r, limit); !errors.Is(err, ErrTooLong) || r.Len() != 1233 {
		t.Fatalf("expected duration error and one byte of lookahead, got %d unread (%v)", r.Len(), err)
	}
}

func TestPrepareErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := PrepareBatch(ctx, "", "", 0, Output{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	for _, b := range [][]byte{nil, makeWAV(nil), makeWAV([]byte{1})} {
		if _, err := PrepareBatch(context.Background(), upload(t, b), "missing-ffmpeg", 0, Output{}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("expected invalid input, got %v", err)
		}
	}
	path := upload(t, []byte("not audio"))
	if _, err := PrepareBatch(context.Background(), path, "", 0, Output{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("a failed startup probe must not silently fall back to PATH: %v", err)
	}
	if _, err := PrepareBatch(context.Background(), path, path+"-absent", 0, Output{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected missing FFmpeg, got %v", err)
	}
}

// Audio-only FFmpeg can read containers that it cannot write. Allow a full
// build to create fixtures without using it to decode the uploads under test.
func fixtureFFmpeg(decoder string) string {
	if path := os.Getenv("ASR_FFMPEG_FIXTURES"); path != "" {
		return path
	}
	return decoder
}

func TestFFmpeg(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// An 8 kHz input needs resampling, even on the WAV path.
	lowRate := func(samples int) string {
		wav := makeWAV(bytes.Repeat([]byte{0, 16}, samples))
		binary.LittleEndian.PutUint32(wav[24:], 8000)
		binary.LittleEndian.PutUint32(wav[28:], 16000)
		return upload(t, wav)
	}
	src := lowRate(8000)
	chunks, err := prepareAll(ctx, src, ffmpeg, 1)
	if err != nil || len(chunks) != 1 || len(checkWAV(t, chunks[0])) != 32000 {
		t.Fatalf("resampling failed: %d chunks (%v)", len(chunks), err)
	}
	if batch, err := PrepareBatch(ctx, lowRate(8001), ffmpeg, 1, Output{}); !errors.Is(err, ErrTooLong) || batch != nil {
		t.Fatalf("expected no batch for one extra input sample, got %v", err)
	}
	t.Run("overflow after spill", func(t *testing.T) {
		path := lowRate(121*8000 + 1)
		dir := t.TempDir()
		useSpoolDir(t, dir)
		if b, err := PrepareBatch(ctx, path, ffmpeg, 121, Output{}); b != nil || !errors.Is(err, ErrTooLong) {
			t.Fatalf("expected the entire batch to be rejected: %v", err)
		}
		checkFiles(t, dir, 0)
	})
	// A concat manifest pointing at a valid sibling file must not be followed.
	manifest := filepath.Join(filepath.Dir(src), "manifest")
	if err := os.WriteFile(manifest, []byte("ffconcat version 1.0\nfile 'upload'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{manifest, upload(t, []byte("invalid media"))} {
		if _, err := PrepareBatch(ctx, path, ffmpeg, 0, Output{}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("expected rejection of %q, got %v", path, err)
		}
	}
	// FFmpeg's ipod muxer writes M4A for audio-only input.
	for _, format := range []string{"flac", "mp3", "mp4", "ipod", "webm", "ogg"} {
		t.Run(format, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "encoded audio")
			cmd := exec.CommandContext(ctx, fixtureFFmpeg(ffmpeg), "-nostdin", "-v", "error", "-i", src,
				"-ar", "48000", "-ac", "2", "-f", format, path)
			if log, err := cmd.CombinedOutput(); err != nil {
				if os.Getenv("ASR_FFMPEG_FIXTURES") != "" {
					t.Fatalf("fixture generator failed for %s: %v: %s", format, err, log)
				}
				t.Skipf("cannot create %s fixture: %v: %s", format, err, log)
			}
			chunks, err := prepareAll(ctx, path, ffmpeg, 2)
			if err != nil || len(chunks) != 1 || len(checkWAV(t, chunks[0])) < 31000 {
				t.Fatalf("%s decode failed: %d chunks (%v)", format, len(chunks), err)
			}
		})
	}
}
