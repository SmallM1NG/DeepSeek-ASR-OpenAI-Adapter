package audio

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"strconv"
	"time"

	"deepseek-asr-openai-adapter/internal/deepseek"
)

type Format string

const (
	WAV     Format = "wav"
	OggOpus Format = "ogg_opus"
	// FFmpeg's mono libopus wrapper accepts 500–256000 bps. The config uses whole kbps.
	MinOpusKbps = 1
	MaxOpusKbps = 256
)

// OpusEncoder is shared by the startup probe and all chunks of a recording.
type OpusEncoder struct {
	FFmpeg      string
	BitrateKbps int
	VBR         bool
}

var ErrOpus = errors.New("Ogg Opus encoding failed")

// Check probes the actual encoder and muxer with the selected settings.
func (e OpusEncoder) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := e.encode(ctx, make([]byte, DefaultSampleRate*2/50))
	return err
}

// Only feed normalized PCM to the encoder. Each output is a complete Ogg
// stream, so retries and independently scheduled chunks need no shared state.
func (e OpusEncoder) encode(ctx context.Context, pcm []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if e.FFmpeg == "" || e.BitrateKbps < MinOpusKbps || e.BitrateKbps > MaxOpusKbps {
		return nil, ErrOpus
	}
	vbr := "off"
	if e.VBR {
		vbr = "on"
	}
	cmd := exec.CommandContext(ctx, e.FFmpeg, "-nostdin", "-v", "error", "-xerror",
		"-f", "s16le", "-ar", strconv.Itoa(DefaultSampleRate), "-ac", "1", "-i", "pipe:0",
		"-map_metadata", "-1", "-c:a", "libopus", "-application", "voip",
		"-b:a", strconv.Itoa(e.BitrateKbps)+"k", "-vbr", vbr, "-threads", "1", "-f", "ogg", "pipe:1")
	cmd.Stdin = bytes.NewReader(pcm)
	cmd.WaitDelay = time.Second
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil, ErrOpus
	}
	data, err := io.ReadAll(io.LimitReader(out, deepseek.ASRMaxBytes+1))
	if err != nil || len(data) > deepseek.ASRMaxBytes {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// The first Ogg page holds the Opus identification header.
	if err != nil || waitErr != nil || len(data) > deepseek.ASRMaxBytes || len(data) < 47 ||
		string(data[:4]) != "OggS" || string(data[28:36]) != "OpusHead" || data[37] != 1 {
		return nil, ErrOpus
	}
	return data, nil
}
