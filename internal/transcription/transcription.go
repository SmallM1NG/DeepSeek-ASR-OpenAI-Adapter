// Package transcription turns a local upload into a single, ordered transcript.
package transcription

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"deepseek-asr-openai-adapter/internal/audio"
	"deepseek-asr-openai-adapter/internal/config"
	"deepseek-asr-openai-adapter/internal/deepseek"
	"deepseek-asr-openai-adapter/internal/usage"
)

type Recognize func(ctx context.Context, key string, file []byte) (deepseek.Result, error)

type Transcriber struct {
	ffmpeg            string
	output            audio.Output
	maxSeconds        int
	preprocessTimeout time.Duration
	retries           int
	slots             chan struct{}
	recognize         Recognize
}

func New(cfg config.Config, recognize Recognize) *Transcriber {
	return &Transcriber{
		ffmpeg: cfg.FFmpegPath, output: cfg.AudioOutput(), maxSeconds: int(cfg.MaxDurationSeconds),
		preprocessTimeout: cfg.PreprocessTimeout(),
		retries:           int(cfg.MaxRetries),
		slots:             make(chan struct{}, min(deepseek.ASRMaxConcurrent, max(1, cfg.MaxParallelChunks))),
		recognize:         recognize,
	}
}

func (t *Transcriber) Transcribe(ctx context.Context, key, path string) (string, error) {
	started := time.Now()
	decodeCtx, cancel := context.WithTimeout(ctx, t.preprocessTimeout)
	chunks, err := audio.PrepareBatch(decodeCtx, path, t.ffmpeg, t.maxSeconds, t.output)
	cancel()
	if err != nil {
		return "", err
	}
	defer chunks.Close()
	if req := usage.From(ctx); req != nil {
		if chunks.DirectOpus() {
			req.DirectOpus()
		}
		req.Prepared(chunks.Duration(), chunks.Len(), time.Since(started))
	}
	return t.batch(ctx, key, chunks)
}

type chunkSource interface {
	Len() int
	ChunkDuration(int) time.Duration
	Read(int) ([]byte, error)
}

func (t *Transcriber) batch(ctx context.Context, key string, chunks chunkSource) (string, error) {
	if chunks.Len() == 1 {
		return t.transcribeChunk(ctx, key, chunks, 0)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	texts := make([]string, chunks.Len())
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(len(texts), cap(t.slots)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				i := int(next.Add(1) - 1)
				if i >= len(texts) {
					return
				}
				text, err := t.transcribeChunk(ctx, key, chunks, i)
				if err != nil {
					cancel(err) // Keep the first failure; never return a partial transcript.
					return
				}
				texts[i] = text
			}
		}()
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return "", err
	}
	return join(texts), nil
}

func (t *Transcriber) transcribeChunk(ctx context.Context, key string, chunks chunkSource, i int) (string, error) {
	req := usage.From(ctx)
	for attempt := 0; ; attempt++ {
		// Shared across all uploads; don't occupy a slot during retry backoff.
		select {
		case t.slots <- struct{}{}:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		if err := ctx.Err(); err != nil {
			<-t.slots
			return "", err
		}
		// Read only after admission: queued chunks should consume no file buffers.
		chunk, err := chunks.Read(i)
		if err != nil {
			<-t.slots
			return "", err
		}
		started := time.Now()
		result, err := t.recognize(ctx, key, chunk)
		<-t.slots
		if err == nil {
			if req != nil {
				duration := time.Duration(result.DurationMS) * time.Millisecond
				if duration == 0 {
					duration = chunks.ChunkDuration(i)
				}
				req.Confirm(i+1, duration, time.Since(started))
			}
			return result.Text, nil
		}
		var upstream *deepseek.Error
		if attempt >= t.retries || !errors.As(err, &upstream) ||
			(upstream.Status != http.StatusTooManyRequests && upstream.Status != http.StatusServiceUnavailable) {
			return "", err
		}
		// Bound the delay even for very large user-configured retry counts.
		delay := 500 * time.Millisecond << min(attempt, 6)
		if req != nil {
			req.Retry(i+1, upstream.Status, attempt+1, delay)
		}
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}

// Preserve word separation in space-delimited languages without inserting
// artificial spaces into Chinese or Japanese text.
func join(texts []string) string {
	var out strings.Builder
	var last rune
	for _, text := range texts {
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		first, _ := utf8.DecodeRuneInString(text)
		if out.Len() > 0 && !unicode.IsPunct(first) && !unspaced(first) && !unspaced(last) {
			out.WriteByte(' ')
		}
		out.WriteString(text)
		last, _ = utf8.DecodeLastRuneInString(text)
	}
	return out.String()
}

func unspaced(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai) || strings.ContainsRune("，。？！；：、", r)
}
