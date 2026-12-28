package openai

import (
	"context"
	"errors"
	"net/http"

	"deepseek-asr-openai-adapter/internal/audio"
	"deepseek-asr-openai-adapter/internal/deepseek"
	"deepseek-asr-openai-adapter/internal/i18n"
)

type apiError struct {
	status  int
	message i18n.Message
	args    []any
	Type    string  `json:"type"`
	Param   *string `json:"param"`
	Code    string  `json:"code"`
}

type errorBody struct {
	Message string `json:"message"`
	apiError
}

// For local accounting only. The response has already been attempted.
var responseWriteFailed = serverError(500, "response_write_failed", i18n.HTTPResponseWriteFailed)

func (h *handler) writeError(w http.ResponseWriter, problem *apiError) {
	if problem.status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	body := errorBody{Message: h.lang.Format(problem.message, problem.args...), apiError: *problem}
	writeJSON(w, problem.status, map[string]any{"error": body})
}

// Log only built-in explanations. Param can contain arbitrary client input.
// Do not include the local authentication settings in the API response.
func (h *handler) logReason(problem *apiError) string {
	switch problem.message {
	case i18n.HTTPInvalidBearerToken:
		key := "DeepSeek API Key"
		if h.auth.Mode == "fixed" {
			key = "adapter_key"
		}
		return h.lang.Format(i18n.LogClientKey, key)
	case i18n.HTTPMissingField, i18n.HTTPMethodNotAllowed, i18n.HTTPModelNotFound:
		// Only fixed field names, methods and the adapter's own model ID.
		return h.lang.Format(problem.message, problem.args...)
	default:
		return h.lang.Text(problem.message)
	}
}

func invalid(status int, code string, message i18n.Message, param string, args ...any) *apiError {
	e := &apiError{status: status, Type: "invalid_request_error", message: message, args: args, Code: code}
	if param != "" {
		e.Param = &param
	}
	return e
}

func serverError(status int, code string, message i18n.Message) *apiError {
	return &apiError{status: status, Type: "server_error", Code: code, message: message}
}

func internalError() *apiError {
	return serverError(500, "internal_error", i18n.HTTPInternalError)
}

func busy(message i18n.Message) *apiError {
	return &apiError{status: 429, Type: "rate_limit_error", Code: "rate_limit_exceeded", message: message}
}

func fileTooLarge() *apiError {
	return invalid(413, "file_too_large", i18n.HTTPFileTooLarge, "file")
}

func keyError(err error, fixed bool) *apiError {
	var upstream *deepseek.Error
	if errors.As(err, &upstream) {
		switch upstream.Status {
		case 401, 402, 403, 429, 503:
			return mapError(err, fixed)
		case 408, 504:
			return serverError(504, "timeout", i18n.HTTPKeyCheckTimeout)
		}
	}
	return serverError(502, "key_check_failed", i18n.HTTPKeyCheckFailed)
}

// Only expose known error categories. Raw upstream responses, FFmpeg stderr
// and local file paths must never end up in a caller's error message.
func mapError(err error, fixed bool) *apiError {
	var upstream *deepseek.Error
	switch {
	case errors.Is(err, audio.ErrTooLong):
		return invalid(413, "audio_too_long", i18n.HTTPAudioTooLong, "file")
	case errors.Is(err, audio.ErrInvalid):
		return invalid(400, "invalid_audio", i18n.HTTPInvalidAudio, "file")
	case errors.Is(err, audio.ErrOpus):
		return serverError(503, "audio_encoding_failed", i18n.OpusFailed)
	case errors.Is(err, audio.ErrUnavailable):
		return serverError(503, "ffmpeg_unavailable", i18n.HTTPFFmpegUnavailable)
	case errors.Is(err, context.DeadlineExceeded):
		return serverError(504, "timeout", i18n.HTTPProcessingTimeout)
	case !errors.As(err, &upstream):
		return internalError()
	}
	switch upstream.Status {
	case 400, 413:
		return invalid(upstream.Status, "invalid_audio", i18n.HTTPAudioRejected, "file")
	case 401, 403:
		if fixed {
			return serverError(502, "upstream_auth_error", i18n.HTTPUpstreamAuthError)
		}
		return invalid(upstream.Status, "invalid_api_key", i18n.HTTPKeyRejected, "")
	case 402:
		return invalid(402, "insufficient_quota", i18n.HTTPInsufficientQuota, "")
	case 408, 504:
		return serverError(504, "timeout", i18n.HTTPTranscriptionTimeout)
	case 429:
		return busy(i18n.HTTPRateLimited)
	case 503:
		return serverError(503, "service_unavailable", i18n.HTTPServiceUnavailable)
	default:
		return serverError(502, "upstream_error", i18n.HTTPUpstreamError)
	}
}
