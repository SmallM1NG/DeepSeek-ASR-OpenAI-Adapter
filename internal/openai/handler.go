// Package openai implements the OpenAI-compatible HTTP surface. It never
// forwards a client's headers, file name or model selection to DeepSeek.
package openai

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"deepseek-asr-openai-adapter/internal/config"
	"deepseek-asr-openai-adapter/internal/eventlog"
	"deepseek-asr-openai-adapter/internal/i18n"
	"deepseek-asr-openai-adapter/internal/usage"
)

type Transcribe func(ctx context.Context, key, path string) (string, error)
type CheckKey func(ctx context.Context, key string) error

const (
	transcriptions = "/v1/audio/transcriptions"
	modelID        = "deepseek-asr"
)

type handler struct {
	auth              config.Auth
	lang              i18n.Language
	maxBytes          int64
	tempDir           string
	processingTimeout time.Duration
	requests          requestQueue
	transcribe        Transcribe
	checkKey          CheckKey
	session           *usage.Session
	transcripts       []*log.Logger
}

func New(cfg config.Config, transcribe Transcribe, checkKey CheckKey) http.Handler {
	var session *usage.Session
	if cfg.LogRequests {
		session = usage.New(log.Default(), cfg.PriceCNYPerHour, cfg.Language)
	}
	return NewWithSession(cfg, transcribe, checkKey, session)
}

// NewWithSession uses the caller's usage session and separate, opt-in transcript
// destinations. A nil session disables request statistics, not transcript output.
func NewWithSession(cfg config.Config, transcribe Transcribe, checkKey CheckKey, session *usage.Session, transcripts ...*log.Logger) http.Handler {
	return &handler{
		auth: cfg.Auth, lang: cfg.Language, maxBytes: int64(cfg.MaxUploadMB) << 20,
		tempDir: cfg.TempDir, processingTimeout: cfg.ProcessingTimeout(),
		requests: requestQueue{
			available: int(cfg.MaxConcurrentRequests),
			maxQueued: int(cfg.MaxQueuedRequests),
			timeout:   time.Duration(cfg.QueueTimeoutSeconds) * time.Second,
		},
		transcribe: transcribe, checkKey: checkKey, session: session, transcripts: transcripts,
	}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	started := time.Now()
	var request *usage.Request
	if h.session != nil && r.Method == http.MethodPost && r.URL.Path == transcriptions {
		ctx, trace := h.session.Begin(r.Context())
		request = trace
		r = r.WithContext(ctx)
	}
	problem := h.serve(w, r)
	status, code, reason := http.StatusOK, "", ""
	// A body read deadline also cancels the context. The connection may
	// still be writable; returning without a response would imply HTTP 200.
	if r.Context().Err() != nil && (problem == nil || problem.status != http.StatusRequestTimeout) {
		status, code = 499, "client_disconnected"
	} else if problem != nil {
		status, code = problem.status, problem.Code
		if problem != responseWriteFailed {
			h.writeError(w, problem)
		}
		if h.session != nil {
			reason = h.logReason(problem)
		}
	}
	if request != nil {
		request.FinishWithReason(status, code, reason)
	} else if h.session != nil {
		// Successful probes are frequent in containers. Keep failures visible.
		if r.URL.Path == "/health" && status == http.StatusOK {
			return
		}
		// Never log arbitrary paths, methods or queries: some clients put keys there.
		label := h.lang.Text(i18n.HTTPOtherRequest)
		switch r.URL.Path {
		case "/health", "/v1/models", "/v1/key/check", transcriptions:
			label = r.URL.Path
			if r.Method == http.MethodGet || r.Method == http.MethodPost {
				label = r.Method + " " + label
			}
		}
		h.session.HTTP(label, status, code, reason, time.Since(started))
	}
}

func (h *handler) serve(w http.ResponseWriter, r *http.Request) *apiError {
	var method string
	switch r.URL.Path {
	case "/health", "/v1/models", "/v1/key/check":
		method = http.MethodGet
	case transcriptions:
		method = http.MethodPost
	default:
		return invalid(404, "not_found", i18n.HTTPUnknownEndpoint, "")
	}
	if r.Method != method {
		w.Header().Set("Allow", method)
		return invalid(405, "method_not_allowed", i18n.HTTPMethodNotAllowed, "", method)
	}
	if r.URL.Path == "/health" {
		return writeJSON(w, 200, map[string]string{"status": "ok"})
	}
	key := h.upstreamKey(r)
	if key == "" {
		return invalid(401, "invalid_api_key", i18n.HTTPInvalidBearerToken, "")
	}
	if r.URL.Path == "/v1/models" {
		return writeJSON(w, 200, map[string]any{"object": "list", "data": []map[string]any{
			{"id": modelID, "object": "model", "created": 0, "owned_by": "deepseek"},
		}})
	}
	if admitted, problem := h.requests.acquire(r.Context(), r.URL.Path == transcriptions); !admitted {
		if problem != nil {
			w.Header().Set("Retry-After", "2")
			if r.ProtoMajor == 1 && r.ContentLength != 0 {
				// Do not let net/http wait for an unread upload to reuse the
				// connection or drain it during cleanup after the rejection.
				w.Header().Set("Connection", "close")
				_ = http.NewResponseController(w).SetReadDeadline(time.Now())
			}
		}
		return problem
	}
	defer h.requests.release()
	if r.Context().Err() != nil {
		return nil
	}
	if r.URL.Path == "/v1/key/check" {
		w.Header().Set("X-Should-Retry", "false")
		if err := h.checkKey(r.Context(), key); err != nil {
			return keyError(err, h.auth.Mode == "fixed")
		}
		return writeJSON(w, 200, map[string]bool{"available": true})
	}
	return h.transcription(w, r, key)
}

func (h *handler) upstreamKey(r *http.Request) string {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return ""
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || !config.ValidKey(token) {
		return ""
	}
	if h.auth.Mode == "passthrough" {
		return token
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(h.auth.AdapterKey)) == 1 {
		return h.auth.DeepSeekAPIKey
	}
	return ""
}

func (h *handler) transcription(w http.ResponseWriter, r *http.Request, key string) *apiError {
	// File bytes go straight to a private temporary file, even when multipart
	// puts model or response_format after the audio. Never trust the filename.
	r.Body = http.MaxBytesReader(w, r.Body, h.maxBytes+(1<<20))
	reader, err := r.MultipartReader()
	if err != nil {
		return invalid(400, "invalid_multipart", i18n.HTTPExpectedMultipart, "")
	}
	file, err := os.CreateTemp(h.tempDir, "upload-*")
	if err != nil {
		return internalError()
	}
	defer os.Remove(file.Name())
	format, problem := readForm(reader, file, h.maxBytes)
	if problem == nil {
		// A final MIME boundary can precede the HTTP end of a chunked body.
		// Reach EOF through MaxBytesReader before starting billable work so
		// net/http can detect a disconnect during transcription or retries.
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			problem = uploadError(err)
		}
	}
	if req := usage.From(r.Context()); req != nil && problem == nil {
		if info, err := file.Stat(); err == nil {
			req.Uploaded(info.Size(), mediaLabel(file, h.lang))
		}
	}
	closeErr := file.Close()
	if problem != nil {
		return problem
	}
	if closeErr != nil {
		return internalError()
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.processingTimeout)
	defer cancel()
	if ctx.Err() != nil {
		return nil
	}
	text, err := h.transcribe(ctx, key, file.Name())
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		// The adapter already retries individual rejected chunks. A second
		// full upload by the SDK could bill successful chunks again.
		w.Header().Set("X-Should-Retry", "false")
		return mapError(err, h.auth.Mode == "fixed")
	}
	if format == "text" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if n, err := io.WriteString(w, text); err != nil || n != len(text) {
			return responseWriteFailed
		}
	} else if problem := writeJSON(w, 200, map[string]string{"text": text}); problem != nil {
		return problem
	}
	if r.Context().Err() == nil && len(h.transcripts) > 0 {
		row := eventlog.Row(eventlog.OK, h.lang.Text(i18n.UsageTranscript), text)
		scope := usage.Scope(r.Context())
		for _, dst := range h.transcripts {
			eventlog.Print(dst, scope, row)
		}
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, data any) *apiError {
	body, err := json.Marshal(data)
	if err != nil {
		return internalError()
	}
	body = append(body, '\n')
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if n, err := w.Write(body); err != nil || n != len(body) {
		return responseWriteFailed
	}
	return nil
}
