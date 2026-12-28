// Package audio normalizes recordings into independent WAV or Ogg Opus files.
package audio

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"time"

	"deepseek-asr-openai-adapter/internal/deepseek"
)

const (
	DefaultSampleRate         = 16000
	DefaultMaxDurationSeconds = 3600
)

// Output's zero value selects mono PCM16 WAV at 16 kHz. Opus always takes
// 16 kHz PCM, regardless of the WAV preference retained in the config.
type Output struct {
	WAVSampleRateHz    int
	Opus               *OpusEncoder
	TrackIndex         int
	PassthroughOggOpus bool
	TempDir            string
	Split              SplitOptions
}

// SearchStart and SearchEnd are offsets backwards from the effective chunk
// limit. A positive Seconds with both offsets zero selects exact cuts.
type SplitOptions struct {
	Seconds, SearchStart, SearchEnd int
}

const (
	DefaultSearchStart = 20
	DefaultSearchEnd   = 5
)

func (s SplitOptions) normalized() SplitOptions {
	if s == (SplitOptions{}) {
		return SplitOptions{deepseek.ASRMaxSeconds, DefaultSearchStart, DefaultSearchEnd}
	}
	return s
}

func (o Output) SampleRate() int {
	if o.Opus != nil || o.WAVSampleRateHz == 0 {
		return DefaultSampleRate
	}
	return o.WAVSampleRateHz
}

func ValidWAVRate(hz int) bool {
	switch hz {
	case 8000, 16000, 22050, 24000, 32000, 44100, 48000:
		return true
	}
	return false
}

var (
	ErrTooLong     = errors.New("audio exceeds duration limit")
	ErrInvalid     = errors.New("invalid or unsupported audio")
	ErrUnavailable = errors.New("ffmpeg unavailable")
)

// PrepareBatch validates the full local upload, including the decoder's exit
// status, before making any chunks available.
// The caller must close the batch.
func PrepareBatch(ctx context.Context, path, ffmpeg string, maxSeconds int, output Output) (*Batch, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if maxSeconds <= 0 {
		maxSeconds = DefaultMaxDurationSeconds
	}
	if int64(maxSeconds) > math.MaxInt64/int64(time.Second) {
		return nil, ErrTooLong
	}
	rate := output.SampleRate()
	split := output.Split.normalized()
	if !ValidWAVRate(rate) || output.TrackIndex < 0 || output.TrackIndex > math.MaxInt32 ||
		split.Seconds < 1 || split.Seconds > deepseek.ASRMaxSeconds || split.SearchStart < 0 ||
		split.SearchStart > deepseek.ASRMaxSeconds || split.SearchEnd < 0 ||
		(split.SearchEnd >= split.SearchStart && split.SearchEnd != 0) {
		return nil, ErrInvalid
	}
	limit := int64(maxSeconds) * int64(rate*2)

	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, ErrInvalid
	}
	// Never trust the uploaded name or content type. Only a verified, complete
	// first-track file may bypass both the decoder and the selected encoder.
	if output.PassthroughOggOpus && output.TrackIndex == 0 && info.Size() <= deepseek.ASRMaxBytes {
		if direct, err := directOpus(ctx, f, info.Size(), maxSeconds, split.Seconds); direct != nil || err != nil {
			return direct, err
		}
	}
	pcm, err := nativePCM(f, info.Size(), rate)
	if err != nil {
		return nil, err
	}
	b := &Batch{rate: rate, opusEncoder: output.Opus, tempDir: output.TempDir, cuts: split}
	if pcm != nil && output.TrackIndex == 0 {
		if pcm.Size() > limit {
			return nil, ErrTooLong
		}
		err = b.split(ctx, pcm, pcm.Size())
		if err == nil && b.pcmSize() != pcm.Size() {
			err = ErrInvalid // The file was truncated after validating its header.
		}
	} else if ffmpeg == "" {
		err = ErrUnavailable
	} else {
		err = b.transcode(ctx, path, ffmpeg, limit, output.TrackIndex)
	}
	if canceled := ctx.Err(); canceled != nil {
		err = canceled
	}
	if err != nil {
		_ = b.Close()
		if output.Opus != nil && errors.Is(err, ErrUnavailable) {
			return nil, ErrOpus // Changing the input WAV cannot replace the encoder.
		}
		return nil, err
	}
	return b, nil
}

func directOpus(ctx context.Context, f *os.File, size int64, maxSeconds, chunkSeconds int) (*Batch, error) {
	var magic [4]byte
	if _, err := f.ReadAt(magic[:], 0); err != nil || string(magic[:]) != "OggS" {
		return nil, nil
	}
	data := make([]byte, size)
	if _, err := f.ReadAt(data, 0); err != nil {
		return nil, errSpool
	}
	samples, ok := opusSamples(data)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !ok || samples <= 0 {
		return nil, nil
	}
	const clock = 48000 // Ogg Opus granule positions always use a 48 kHz clock.
	if samples > int64(maxSeconds)*clock {
		return nil, ErrTooLong
	}
	if samples > int64(chunkSeconds)*clock {
		return nil, nil // Decode and split rather than cutting compressed bytes.
	}
	return &Batch{rate: clock, single: data, direct: true, parts: []part{{end: size, pcmEnd: samples * 2}}}, nil
}

func (b *Batch) transcode(ctx context.Context, path, ffmpeg string, limit int64, track int) error {
	// Keep the upload seekable (MP4 can have its index at EOF). Only allow
	// self-contained media demuxers, never playlists/concat. MOV external
	// track references (enable_drefs) are disabled by default.
	cmd := exec.CommandContext(ctx, ffmpeg,
		"-nostdin", "-v", "error", "-xerror", "-threads", "1",
		"-protocol_whitelist", "file",
		"-format_whitelist", "wav,mp3,mov,mp4,m4a,3gp,3g2,mj2,matroska,webm,ogg,flac,aac,amr",
		"-i", "file:"+path, "-map", "0:a:"+strconv.Itoa(track),
		"-ac", "1", "-ar", strconv.Itoa(b.rate), "-c:a", "pcm_s16le", "-f", "s16le", "pipe:1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	err = b.split(ctx, out, limit)
	if err != nil {
		// In particular, do not drain an unbounded decoder after hitting limit.
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if err != nil {
		return err
	}
	if waitErr != nil {
		return ErrInvalid
	}
	return nil
}

// Read one byte beyond each boundary to distinguish an exact fit from an
// overshoot. Count actual decoded bytes, not untrusted timestamps or metadata.
func (b *Batch) split(ctx context.Context, r io.Reader, remaining int64) error {
	// Cap whole samples, including the 44-byte header in the WAV size budget.
	cuts := b.cuts.normalized()
	maxSamples := min(cuts.Seconds*b.rate, (deepseek.ASRMaxBytes-wavHeaderBytes)/2)
	chunkBytes := int64(maxSamples * 2)
	buf := make([]byte, min(remaining, chunkBytes)+1)
	var kept int
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := io.ReadFull(r, buf[kept:min(remaining, chunkBytes)+1])
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return err
		}
		n += kept
		if int64(n) > remaining {
			return ErrTooLong
		}
		if int64(n) <= chunkBytes {
			if n == 0 || n%2 != 0 {
				return ErrInvalid
			}
			return b.appendPCM(ctx, buf[:n], true)
		}
		cut := cuts.quietCut(buf[:chunkBytes], b.rate)
		if err := b.appendPCM(ctx, buf[:cut], false); err != nil {
			return err
		}
		kept = copy(buf, buf[cut:n])
		remaining -= int64(cut)
	}
}

// If the search range does not fit even one window, use the actual cap.
// Work in samples: at 22050 Hz a 100 ms window has an odd number of samples.
// Prefer later windows on ties. Sum of squares compares RMS without sqrt.
func (s SplitOptions) quietCut(pcm []byte, rate int) int {
	limit, window := len(pcm)/2, rate/10
	start := limit - s.SearchStart*rate
	if start <= 0 {
		return limit * 2 // The requested search reaches or precedes the chunk start.
	}
	// A byte-limited cap can leave a fractional second before the search.
	start = max(start, rate)
	best, cut := int64(math.MaxInt64), limit
	for end := limit - s.SearchEnd*rate; end-window >= start; end -= window {
		var energy int64
		for i := end - window; i < end; i++ {
			s := int64(int16(binary.LittleEndian.Uint16(pcm[2*i:])))
			energy += s * s
		}
		if energy < best {
			best, cut = energy, end-window/2
		}
	}
	return cut * 2
}
