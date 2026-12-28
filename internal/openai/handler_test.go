package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"deepseek-asr-openai-adapter/internal/audio"
	"deepseek-asr-openai-adapter/internal/config"
	"deepseek-asr-openai-adapter/internal/deepseek"
	"deepseek-asr-openai-adapter/internal/i18n"
	"deepseek-asr-openai-adapter/internal/usage"
)

const endpoint = "/v1/audio/transcriptions"

func settings() config.Config {
	return config.Config{Auth: config.Auth{Mode: "passthrough"}, MaxUploadMB: 1, MaxConcurrentRequests: 1}
}

func upload(t *testing.T, data []byte, fields ...string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	if data != nil {
		file, err := form.CreateFormFile("file", "../untrusted.mp3")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < len(fields); i += 2 {
		if err := form.WriteField(fields[i], fields[i+1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", endpoint, &buf)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer client-key")
	return req
}

func checkStatus(t *testing.T, h http.Handler, req *http.Request, want int) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("got %d, want %d: %s", w.Code, want, w.Body)
	}
	if challenge := w.Header().Get("WWW-Authenticate"); (want == 401 && challenge != "Bearer") || (want != 401 && challenge != "") {
		t.Errorf("HTTP %d: unexpected WWW-Authenticate %q", want, challenge)
	}
	if want >= 400 {
		var result struct{ Error errorBody }
		if json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Error.Type == "" || result.Error.Message == "" || result.Error.Code == "" {
			t.Fatalf("malformed error: %s", w.Body)
		}
		if strings.Contains(w.Body.String(), "secret") {
			t.Fatalf("leaked sensitive error: %s", w.Body)
		}
	}
	return w
}

func TestUploadAndCleanup(t *testing.T) {
	for _, fixed := range []bool{true, false} {
		cfg := settings()
		cfg.Language = i18n.Japanese
		wantKey := "client-key"
		if fixed {
			cfg.Auth = config.Auth{Mode: "fixed", AdapterKey: "client-key", DeepSeekAPIKey: "upstream-secret"}
			wantKey = cfg.Auth.DeepSeekAPIKey
		}
		var path string
		h := New(cfg, func(ctx context.Context, key, p string) (string, error) {
			path = p
			data, err := os.ReadFile(path)
			if err != nil || key != wantKey || string(data) != "audio" || strings.Contains(path, "untrusted.mp3") {
				t.Fatal("incorrect key, file contents or path")
			}
			return "你好！", nil
		}, nil)
		for _, format := range []string{"json", "text"} {
			req := upload(t, []byte("audio"), "model", "deepseek-asr", "response_format", format, "language", "zh", "prompt", "", "temperature", "0", "stream", "false")
			w := checkStatus(t, h, req, 200)
			if format == "text" {
				if w.Body.String() != "你好！" || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
					t.Fatalf("not plain text: %s", w.Body)
				}
			} else if strings.TrimSpace(w.Body.String()) != `{"text":"你好！"}` {
				t.Fatalf("not transcription JSON: %s", w.Body)
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("temporary file not cleaned up")
			}
		}
	}
}

func TestTranscriptWithoutUsage(t *testing.T) {
	const text = "第一行\n第二行\r\x1b[31m\u2028结束"
	cfg := settings()
	cfg.Language = i18n.Chinese
	var out bytes.Buffer
	h := NewWithSession(cfg, func(context.Context, string, string) (string, error) {
		return text, nil
	}, nil, nil, log.New(&out, "", 0))
	for _, format := range []string{"json", "text"} {
		out.Reset()
		req := upload(t, []byte("private upload"), "model", "deepseek-asr", "response_format", format)
		w := checkStatus(t, h, req, 200)
		got := w.Body.String()
		if format == "json" {
			var result struct{ Text string }
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			got = result.Text
		}
		if got != text {
			t.Errorf("logging changed the %s response", format)
		}
		if strings.Count(out.String(), "\n") != 1 || !strings.HasSuffix(out.String(), `[HTTP]   转写正文    第一行\n第二行\r\x1b[31m\u2028结束`+"\n") {
			t.Errorf("expected a single escaped transcript row: %q", out.String())
		}
	}
}

type failedResponse struct {
	http.ResponseWriter
	writes int
	short  bool
}

func (w *failedResponse) Write(p []byte) (int, error) {
	w.writes++
	if w.short {
		return len(p) / 2, nil
	}
	return 0, errors.New("private write error")
}

func TestNoTranscriptOnFailure(t *testing.T) {
	var out bytes.Buffer
	for _, format := range []string{"json", "text"} {
		for _, failure := range []string{"transcribe", "cancel", "write", "short write"} {
			req := upload(t, []byte("audio"), "model", "deepseek-asr", "response_format", format)
			ctx, cancel := context.WithCancel(req.Context())
			var events bytes.Buffer
			session := usage.New(log.New(&events, "", 0), 0.39, i18n.English)
			h := NewWithSession(settings(), func(ctx context.Context, key, path string) (string, error) {
				switch failure {
				case "transcribe":
					return "partial", audio.ErrInvalid
				case "cancel":
					cancel()
				case "write", "short write":
					usage.From(ctx).Confirm(1, time.Second, time.Millisecond)
				}
				return "private result", nil
			}, nil, session, log.New(&out, "", 0))
			var w http.ResponseWriter = httptest.NewRecorder()
			broken := &failedResponse{ResponseWriter: w, short: failure == "short write"}
			if failure == "write" || broken.short {
				w = broken
			}
			h.ServeHTTP(w, req.WithContext(ctx))
			cancel()
			if out.Len() != 0 {
				t.Fatalf("unexpected transcript after %s failure (%s)", failure, format)
			}
			if w == broken && (broken.writes != 1 || !strings.Contains(events.String(), "response_write_failed") ||
				!strings.Contains(events.String(), "0 OK / 1 failed") || !strings.Contains(events.String(), "0.000108") || strings.Contains(events.String(), "private")) {
				t.Errorf("%s (%s): expected one write, failed request and retained estimate: %s", format, failure, events.String())
			}
		}
	}
}

func TestProcessingDeadlineAndTempDir(t *testing.T) {
	cfg := settings()
	cfg.TempDir, cfg.ProcessingTimeoutSeconds = t.TempDir(), 1
	h := New(cfg, func(ctx context.Context, key, path string) (string, error) {
		if filepath.Dir(path) != cfg.TempDir || !strings.HasPrefix(filepath.Base(path), "upload-") {
			t.Fatal("wrong upload location")
		}
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > time.Second {
			t.Fatal("configured deadline missing")
		}
		<-ctx.Done()
		return "late answer", nil
	}, nil)
	w := checkStatus(t, h, upload(t, []byte("audio"), "model", "deepseek-asr"), 504)
	if w.Header().Get("X-Should-Retry") != "false" || strings.Contains(w.Body.String(), "late answer") {
		t.Fatal("unsafe timeout response")
	}
	if files, err := os.ReadDir(cfg.TempDir); err != nil || len(files) != 0 {
		t.Fatalf("upload left after timeout: %v", err)
	}
}

func TestRoutesAndAuth(t *testing.T) {
	cfg := settings()
	cfg.Auth = config.Auth{Mode: "fixed", AdapterKey: "client-key", DeepSeekAPIKey: "upstream-secret"}
	h := New(cfg, nil, nil)
	checkStatus(t, h, httptest.NewRequest("GET", "/health", nil), 200)
	checkStatus(t, h, httptest.NewRequest("GET", endpoint, nil), 405)
	checkStatus(t, h, httptest.NewRequest("POST", "/v1/audio/translations", nil), 404)
	for _, value := range []string{"", "Basic client-key", "Bearer ", "Bearer upstream-secret", "Bearer client-key other"} {
		req := httptest.NewRequest("POST", endpoint, nil)
		req.Header.Set("Authorization", value)
		checkStatus(t, h, req, 401)
	}
	req := httptest.NewRequest("GET", "/v1/models", nil)
	checkStatus(t, h, req, 401)
	req.Header.Set("Authorization", "bearer client-key")
	w := checkStatus(t, h, req, 200)
	var models struct {
		Data []struct {
			ID    string `json:"id"`
			Owner string `json:"owned_by"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &models); err != nil || len(models.Data) != 1 ||
		models.Data[0].ID != "deepseek-asr" || models.Data[0].Owner != "deepseek" {
		t.Fatal("unexpected model list or ownership:", w.Body)
	}
	req.Header.Add("Authorization", "Bearer client-key")
	checkStatus(t, h, req, 401)
}

func TestLocalizedErrors(t *testing.T) {
	// Both a missing token and an upstream rejection report invalid_api_key.
	rejectKey := func(context.Context, string, string) (string, error) {
		return "secret partial transcript", &deepseek.Error{Status: 401}
	}
	for _, tc := range []struct {
		lang    i18n.Language
		req     *http.Request
		status  int
		code    string
		param   any
		message string
	}{
		{"", httptest.NewRequest("GET", "/v1/models", nil), 401, "invalid_api_key", nil, "Missing or invalid Bearer token."},
		{i18n.English, upload(t, nil, "model", "deepseek-asr"), 400, "missing_required_parameter", "file", "Missing required field: file."},
		{i18n.Chinese, httptest.NewRequest("POST", endpoint, nil), 401, "invalid_api_key", nil, "缺少 Bearer 令牌或令牌无效。"},
		{i18n.Chinese, upload(t, []byte("audio"), "model", "whisper-1"), 404, "model_not_found", "model", "请将模型名称设为 deepseek-asr。"},
		{i18n.Chinese, upload(t, []byte("audio"), "model", "deepseek-asr"), 401, "invalid_api_key", nil, "DeepSeek 拒绝了提供的 API 密钥。"},
		{i18n.Japanese, httptest.NewRequest("GET", endpoint, nil), 405, "method_not_allowed", nil, "このエンドポイントには POST メソッドを使用してください。"},
		{i18n.Korean, upload(t, []byte("audio"), "language", "zh"), 400, "missing_required_parameter", "model", "필수 필드가 누락되었습니다: model."},
		{i18n.Russian, upload(t, []byte("audio"), "model", "deepseek-asr", "response_format", "srt"), 400, "unsupported_value", "response_format", "Поддерживаются только форматы json и text."},
		{"unknown", httptest.NewRequest("POST", "/health", nil), 405, "method_not_allowed", nil, "Use GET for this endpoint."},
	} {
		cfg := settings()
		cfg.Language = tc.lang
		w := checkStatus(t, New(cfg, rejectKey, nil), tc.req, tc.status)
		var result map[string]map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"message": tc.message, "type": "invalid_request_error", "param": tc.param, "code": tc.code}
		if len(result) != 1 || !maps.Equal(result["error"], want) {
			t.Errorf("language %q: got %s, want error %v", tc.lang, w.Body, want)
		}
	}
}

func TestRejectedUploads(t *testing.T) {
	h := New(settings(), nil, nil)
	data := []byte("audio")
	for _, tc := range []struct {
		status int
		req    *http.Request
	}{
		{400, upload(t, nil, "model", "deepseek-asr")},
		{400, upload(t, data)},
		{400, upload(t, []byte{}, "model", "deepseek-asr")},
		{400, upload(t, data, "model", "deepseek-asr", "model", "deepseek-asr")},
		{400, upload(t, data, "model", "deepseek-asr", "file", "other")},
		{404, upload(t, data, "model", "nonexistent")},
		{400, upload(t, data, "model", "deepseek-asr", "response_format", "srt")},
		{400, upload(t, data, "model", "deepseek-asr", "stream", "true")},
		{400, upload(t, data, "model", "deepseek-asr", "timestamp_granularities[]", "word")},
		{400, upload(t, data, "model", strings.Repeat("a", maxFieldSize+1))},
		{413, upload(t, make([]byte, 1<<20+1), "model", "deepseek-asr")},
	} {
		checkStatus(t, h, tc.req, tc.status)
	}
	bad := httptest.NewRequest("POST", endpoint, strings.NewReader("invalid"))
	bad.Header.Set("Authorization", "Bearer test")
	checkStatus(t, h, bad, 400)
}

func TestSafeErrorMappingAndCleanup(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
	}{
		{audio.ErrInvalid, 400}, {audio.ErrTooLong, 413}, {audio.ErrUnavailable, 503},
		{context.DeadlineExceeded, 504}, {errors.New("secret filesystem details"), 500},
		{&deepseek.Error{Status: 401}, 401}, {&deepseek.Error{Status: 429}, 429},
		{&deepseek.Error{Status: 503}, 503}, {&deepseek.Error{Status: 408}, 504},
		{&deepseek.Error{Status: 302}, 502},
	} {
		var path string
		h := New(settings(), func(ctx context.Context, key, p string) (string, error) {
			path = p
			return "secret partial transcript", tc.err
		}, nil)
		w := checkStatus(t, h, upload(t, []byte("audio"), "model", "deepseek-asr"), tc.status)
		if w.Header().Get("X-Should-Retry") != "false" {
			t.Fatal("SDK should not retry complete uploads after processing")
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("temporary file not cleaned up on error")
		}
	}
	if mapError(&deepseek.Error{Status: 401}, true).status != 502 {
		t.Fatal("fixed upstream credential failure should not be attributed to the caller")
	}
}

func TestRejectsWhenBusy(t *testing.T) {
	var h http.Handler
	h = New(settings(), func(ctx context.Context, key, path string) (string, error) {
		checkStatus(t, h, upload(t, []byte("audio"), "model", "deepseek-asr"), 429)
		return "", nil
	}, nil)
	checkStatus(t, h, upload(t, []byte("audio"), "model", "deepseek-asr"), 200)
}

func TestKeyCheck(t *testing.T) {
	for _, fixed := range []bool{false, true} {
		cfg := settings()
		wantKey := "client-key"
		if fixed {
			cfg.Auth = config.Auth{Mode: "fixed", AdapterKey: "client-key", DeepSeekAPIKey: "upstream-secret"}
			wantKey = cfg.Auth.DeepSeekAPIKey
		}
		var failure error
		calls := 0
		h := New(cfg, nil, func(ctx context.Context, key string) error {
			calls++
			if key != wantKey {
				t.Error("incorrect key forwarded")
			}
			return failure
		})
		req := httptest.NewRequest("GET", "/v1/key/check", nil)
		checkStatus(t, h, req, 401)
		if calls != 0 {
			t.Fatal("checked a missing credential")
		}
		req.Header.Set("Authorization", "Bearer client-key")
		w := checkStatus(t, h, req, 200)
		if strings.TrimSpace(w.Body.String()) != `{"available":true}` || calls != 1 {
			t.Fatalf("expected only an availability flag: %s", w.Body)
		}
		for _, status := range []int{401, 402, 403, 429, 502, 503, 504} {
			failure = &deepseek.Error{Status: status}
			want := status
			if fixed && (status == 401 || status == 403) {
				want = 502
			}
			checkStatus(t, h, req, want)
		}
	}
}

func TestTerminalLogs(t *testing.T) {
	var out bytes.Buffer
	flags := log.Flags()
	log.SetFlags(0)
	defer log.SetFlags(flags)
	old := log.Writer()
	log.SetOutput(&out)
	defer log.SetOutput(old)
	cfg := settings()
	cfg.Language = i18n.Chinese
	cfg.PriceCNYPerHour, cfg.LogRequests = 0.39, true
	transcribe := func(ctx context.Context, key, path string) (string, error) {
		if req := usage.From(ctx); req != nil {
			req.Prepared(time.Second, 1, time.Millisecond)
			req.Confirm(1, time.Second, 3*time.Millisecond)
		}
		return "private transcript", nil
	}
	h := New(cfg, transcribe, nil)
	req := upload(t, []byte("private upload"), "model", "deepseek-asr", "prompt", "private prompt")
	req.URL.RawQuery = "key=private"
	checkStatus(t, h, req, 200)
	checkStatus(t, h, httptest.NewRequest("GET", "/private-path?private", nil), 404)
	checkStatus(t, h, httptest.NewRequest("POST", endpoint, nil), 401)
	for _, want := range []string{
		"INFO   [#0001]  收到请求", "上传完成", "其他格式  ·  14 B", "其他请求", "转写完成    HTTP 200  ·  耗时", "¥0.000108",
		"WARN   [#0002]  请求失败", "HTTP 401 invalid_api_key", "失败原因", "客户端请填写 DeepSeek API Key", "成功 1 / 失败 1",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, value := range []string{"private", "client-key", "untrusted.mp3"} {
		if strings.Contains(out.String(), value) {
			t.Errorf("private data logged: %s", value)
		}
	}
	out.Reset()
	checkStatus(t, h, httptest.NewRequest("GET", "/health?private", nil), 200)
	if out.Len() != 0 {
		t.Fatal("a successful probe should not occupy the log")
	}
	checkStatus(t, h, httptest.NewRequest("POST", "/health?private", nil), 405)
	checkStatus(t, h, httptest.NewRequest("private-method", "/v1/models", nil), 405)
	checkStatus(t, h, upload(t, []byte("private audio"), "private-field", "private value"), 400)
	checkStatus(t, h, upload(t, []byte("private audio"), "model", "private-model"), 404)
	for _, want := range []string{"WARN   [HTTP]", "POST /health", "HTTP 405 method_not_allowed", "HTTP 400 unsupported_parameter", "不支持此参数", "请将模型名称设为 deepseek-asr。"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s: %s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "private") {
		t.Fatal("untrusted request data in failure explanation")
	}
	out.Reset()
	fixed := cfg
	fixed.Auth = config.Auth{Mode: "fixed", AdapterKey: "private-client", DeepSeekAPIKey: "private-upstream"}
	w := checkStatus(t, New(fixed, nil, nil), upload(t, []byte("private audio")), 401)
	if !strings.Contains(out.String(), "客户端请填写 adapter_key") || strings.Contains(w.Body.String(), "adapter_key") || strings.Contains(out.String(), "private") {
		t.Fatalf("expected a local-only key hint: log=%s response=%s", out.String(), w.Body)
	}
	out.Reset()
	cfg.Language = ""
	h = New(cfg, transcribe, nil)
	checkStatus(t, h, upload(t, []byte("audio"), "model", "deepseek-asr"), 200)
	checkStatus(t, h, httptest.NewRequest("GET", "/unknown", nil), 404)
	if !strings.Contains(out.String(), "Other format") || !strings.Contains(out.String(), "Other request") {
		t.Errorf("expected English log labels by default: %s", out.String())
	}
	out.Reset()
	cfg.LogRequests = false
	checkStatus(t, New(cfg, transcribe, nil), upload(t, []byte("audio"), "model", "deepseek-asr"), 200)
	if out.Len() != 0 {
		t.Error("logging should be disabled")
	}
}
