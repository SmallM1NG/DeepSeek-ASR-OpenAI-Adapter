// Package usage reports progress and aggregate estimates without retaining
// request headers, filenames, audio, or transcripts.
package usage

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"deepseek-asr-openai-adapter/internal/eventlog"
	"deepseek-asr-openai-adapter/internal/i18n"
)

const separator = "  ·  "

type Session struct {
	log   *log.Logger
	rate  float64
	lang  i18n.Language
	seq   atomic.Uint64
	mu    sync.Mutex
	total totals

	statsPath string
	previous  snapshot
}

type totals struct {
	success, failed int64
	elapsed, audio  time.Duration
	seconds         int64
}

func New(logger *log.Logger, priceCNYPerHour float64, lang i18n.Language) *Session {
	return &Session{log: logger, rate: priceCNYPerHour, lang: lang}
}

type contextKey struct{}

type Request struct {
	session   *Session
	scope     string
	started   time.Time
	chunks    int
	mu        sync.Mutex
	completed int
	audio     time.Duration
	seconds   int64
}

func (s *Session) Begin(ctx context.Context) (context.Context, *Request) {
	r := &Request{session: s, scope: eventlog.Request(s.seq.Add(1)), started: time.Now()}
	r.log(eventlog.Info, i18n.UsageReceived, "POST /v1/audio/transcriptions")
	return context.WithValue(ctx, contextKey{}, r), r
}

func (s *Session) row(level eventlog.Level, label i18n.Message, text string) eventlog.Line {
	return eventlog.Row(level, s.lang.Text(label), text)
}

func (r *Request) log(level eventlog.Level, label i18n.Message, text string) {
	s := r.session
	eventlog.Print(s.log, r.scope, s.row(level, label, text))
}

// Progress logs a localized message with the request ID. Arguments must not
// contain client-supplied strings or raw errors.
func (r *Request) Progress(level eventlog.Level, label, msg i18n.Message, args ...any) {
	r.log(level, label, r.session.lang.Format(msg, args...))
}

func From(ctx context.Context) *Request {
	r, _ := ctx.Value(contextKey{}).(*Request)
	return r
}

// Scope identifies the request even when an event has a separate log destination.
func Scope(ctx context.Context) string {
	if r := From(ctx); r != nil {
		return r.scope
	}
	return "HTTP"
}

func Elapsed(d time.Duration) string {
	if d < time.Millisecond {
		return "<1 ms"
	}
	d = d.Round(time.Millisecond)
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%g s", float64(d.Milliseconds())/1000)
	}
	clock := fmt.Sprintf("%02d:%02d:%02d", d/time.Hour, d/time.Minute%60, d/time.Second%60)
	if ms := d.Milliseconds() % 1000; ms != 0 {
		clock += fmt.Sprintf(".%03d", ms)
	}
	return clock
}

func (r *Request) Uploaded(bytes int64, format string) {
	var size string
	switch {
	case bytes >= 1<<20:
		size = fmt.Sprintf("%.1f MiB", float64(bytes)/(1<<20))
	case bytes >= 1<<10:
		size = fmt.Sprintf("%.1f KiB", float64(bytes)/(1<<10))
	default:
		size = fmt.Sprintf("%d B", bytes)
	}
	r.log(eventlog.OK, i18n.UsageUploaded, format+separator+size)
}

func (r *Request) DirectOpus() {
	r.log(eventlog.Info, i18n.LogEncoding, r.session.lang.Text(i18n.OpusDirect))
}

// Prepared runs before any recognition workers are started.
func (r *Request) Prepared(duration time.Duration, chunks int, elapsed time.Duration) {
	r.chunks = chunks
	lang := r.session.lang
	text := lang.Format(i18n.UsageAudio, duration.Seconds(), Elapsed(elapsed))
	if chunks > 1 {
		text += separator + lang.Format(i18n.UsageChunks, chunks)
	}
	r.log(eventlog.OK, i18n.UsagePrepared, text)
}

func (r *Request) Retry(index, status, attempt int, delay time.Duration) {
	lang := r.session.lang
	text := fmt.Sprintf("HTTP %d", status)
	switch status {
	case 429:
		text += " " + lang.Text(i18n.UsageRateLimited)
	case 503:
		text += " " + lang.Text(i18n.UsageUnavailable)
	}
	if r.chunks > 1 {
		text = lang.Format(i18n.UsageChunk, index) + separator + text
	}
	r.log(eventlog.Warn, i18n.UsageRetry, text+separator+lang.Format(i18n.UsageRetryDelay, Elapsed(delay), attempt))
}

// Confirm is called once per successful ASR response, even if another chunk
// subsequently fails. Estimate each individual call in whole seconds.
func (r *Request) Confirm(index int, audio, elapsed time.Duration) {
	// Serialize the count and its log line: workers may finish in any order.
	r.mu.Lock()
	defer r.mu.Unlock()
	r.completed++
	r.audio += audio
	r.seconds += max(1, int64((audio+time.Second-1)/time.Second))
	lang := r.session.lang
	text := lang.Format(i18n.UsageUpstream, audio.Seconds(), Elapsed(elapsed))
	if r.chunks > 1 {
		progress := fmt.Sprintf("%d/%d", r.completed, r.chunks)
		text = progress + separator + lang.Format(i18n.UsageChunk, index) + separator + text
		r.log(eventlog.OK, i18n.UsageChunkDone, text)
	} else {
		r.log(eventlog.OK, i18n.UsageConfirmed, text)
	}
}

// HTTP logs a non-transcription endpoint without changing transcription totals.
// Use a fixed endpoint label, adapter code and localized reason, never request
// data, arbitrary paths or raw errors.
func (s *Session) HTTP(label string, status int, code, reason string, elapsed time.Duration) {
	eventlog.Print(s.log, "HTTP", s.result(label, status, code, reason, elapsed)...)
}

func (s *Session) result(endpoint string, status int, code, reason string, elapsed time.Duration) []eventlog.Line {
	level, label := eventlog.OK, i18n.UsageSucceeded
	switch {
	case status >= 500:
		level, label = eventlog.Error, i18n.UsageFailed
	case status == 499:
		level, label = eventlog.Warn, i18n.UsageCanceled
		if reason == "" {
			reason = s.lang.Text(i18n.UsageClientCanceled)
		}
	case status >= 400:
		level, label = eventlog.Warn, i18n.UsageFailed
	case endpoint == "":
		label = i18n.UsageTranscribed
	}
	text := fmt.Sprintf("HTTP %d", status)
	if code != "" {
		text += " " + code
	}
	if endpoint != "" {
		text = endpoint + separator + text + separator + Elapsed(elapsed)
	} else {
		text += separator + s.lang.Format(i18n.UsageRequestTime, Elapsed(elapsed))
	}
	lines := []eventlog.Line{s.row(level, label, text)}
	if status >= 400 && reason != "" {
		lines = append(lines, s.row(level, i18n.UsageReason, reason))
	}
	return lines
}

// Finish runs once, after all recognition workers have returned.
func (r *Request) Finish(status int, code string) {
	r.FinishWithReason(status, code, "")
}

// FinishWithReason accepts only adapter-defined codes and localized reasons,
// never raw errors or client-supplied strings.
func (r *Request) FinishWithReason(status int, code, reason string) {
	elapsed := time.Since(r.started)
	s := r.session
	lines := s.result("", status, code, reason, elapsed)
	if r.seconds > 0 {
		// The estimate belongs to the request result, not a separate payment.
		level, label := eventlog.OK, i18n.UsageBilling
		text := s.lang.Format(i18n.UsageEstimate, r.audio.Seconds(), r.seconds)
		if status != 200 {
			level, label = eventlog.Warn, i18n.UsagePartial
			text = s.lang.Format(i18n.UsageCounted, r.completed) + separator + text
		}
		lines = append(lines, s.row(level, label, text+separator+s.estimate(s.cost(r.seconds), 6)))
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	t := &s.total
	if status == 200 {
		t.success++
	} else {
		t.failed++
	}
	t.elapsed += elapsed
	t.audio += r.audio
	t.seconds += r.seconds
	current := snapshot{Success: t.success, Failed: t.failed,
		Elapsed: t.elapsed, Audio: t.audio, Seconds: t.seconds, Cost: s.cost(t.seconds)}
	lines = append(lines, s.summary(i18n.UsageSession, current))
	if s.statsPath != "" {
		history, err := s.persist(current)
		if history.Version != "" {
			lines = append(lines, s.summary(i18n.UsageHistory, history))
		}
		if err != nil {
			lines = append(lines, s.row(eventlog.Warn, i18n.UsageStorage, s.lang.Text(i18n.UsageSaveFailed)).In(eventlog.Stats))
		}
	}
	eventlog.Print(s.log, r.scope, lines...)
}

func (s *Session) counts(h snapshot) string {
	n := h.Success + h.Failed
	if n == 0 {
		return s.lang.Text(i18n.UsageEmpty)
	}
	avg := Elapsed(h.Elapsed / time.Duration(n))
	if h.Failed == 0 {
		return s.lang.Format(i18n.UsageAllOK, h.Success, avg)
	}
	return s.lang.Format(i18n.UsageCounts, h.Success, h.Failed, avg)
}

func (s *Session) summary(label i18n.Message, h snapshot) eventlog.Line {
	text := s.counts(h)
	if h.Seconds > 0 {
		text += separator + s.audioCost(h)
	}
	return s.row(eventlog.Info, label, text).In(eventlog.Stats)
}

func (s *Session) audioCost(h snapshot) string {
	d := h.Audio.Round(time.Millisecond)
	var duration string
	if d >= time.Minute {
		duration = Elapsed(d.Round(time.Second))
	} else {
		duration = s.lang.Format(i18n.UsageDuration, float64(d.Milliseconds())/1000)
	}
	return s.lang.Format(i18n.UsageTotal, duration) + separator + s.estimate(h.Cost, 4)
}

// Round only the display, never the values used for totals or persistence.
func (s *Session) estimate(cny float64, decimals int) string {
	if cny > 0 && cny < 0.000001 {
		return s.lang.Format(i18n.UsageBelow, "0.000001")
	}
	// Keep sub-fen totals comparable to the first few individual requests.
	if cny > 0 && cny < 0.01 {
		decimals = 6
	}
	return s.lang.Format(i18n.UsageCost, strconv.FormatFloat(cny, 'f', decimals, 64))
}

func (s *Session) cost(seconds int64) float64 {
	return float64(seconds) * s.rate / 3600
}
