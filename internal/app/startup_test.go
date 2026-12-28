package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"deepseek-asr-openai-adapter/internal/config"
	"deepseek-asr-openai-adapter/internal/eventlog"
	"deepseek-asr-openai-adapter/internal/ffmpeg"
	"deepseek-asr-openai-adapter/internal/i18n"
	"deepseek-asr-openai-adapter/internal/identity"
)

func testListener(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var terminal bytes.Buffer
	old := log.Writer()
	flags := log.Flags()
	log.SetFlags(0)
	log.SetOutput(&terminal)
	t.Cleanup(func() { log.SetOutput(old); log.SetFlags(flags) })
	return &terminal
}

func TestFirstRunCheck(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(key, dir)
	}
	path := filepath.Join(dir, "config.yaml")
	terminal := captureLogs(t)
	t.Setenv("PATH", dir) // no external FFmpeg, native WAV must remain available
	for _, flag := range []string{"--help", "--version"} {
		if err := command([]string{"--config", path, flag}, io.Discard); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s should not create files", flag)
		}
	}
	ln := testListener(t)
	addr := ln.Addr().String()
	ln.Close()
	if err := command([]string{"--config", path, "--check", "--listen", addr}, io.Discard); err != nil {
		t.Fatal(err)
	}
	check := terminal.String()
	for _, want := range []string{
		"OK     [START]  Config", "Created a default", "WARN   [CHECK]  FFmpeg",
		"OK     [CHECK]  Self-check", "Local checks complete",
	} {
		if !strings.Contains(check, want) {
			t.Errorf("missing %q in local check: %s", want, check)
		}
	}
	if strings.Contains(check, "http://") || strings.Contains(check, "⣿") || strings.Contains(check, "[READY]") || strings.Contains(check, "\x1b") {
		t.Fatalf("local self-check must be plain text and must not advertise a running server: %s", check)
	}
	got, err := config.Load(path)
	if err != nil || got.Listen != "127.0.0.1:8000" || got.Language != i18n.English || got.Auth.Mode != "passthrough" {
		t.Fatalf("bad defaults or persisted --listen override: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "stats.json")); err != nil {
		t.Fatal(err)
	}
	logs, err := filepath.Glob(filepath.Join(dir, "data", "logs", identity.Slug+"-*.log"))
	if err != nil || len(logs) == 0 {
		t.Fatal("missing daily log")
	}
	data, err := os.ReadFile(logs[len(logs)-1])
	if err != nil || !bytes.Contains(data, []byte("Local checks complete")) {
		t.Fatal("local check not recorded in log")
	}
	if bytes.Contains(data, []byte("========")) {
		t.Fatal("console divider in daily log")
	}
	if bytes.Contains(data, []byte("[ASR]")) {
		t.Fatal("provider limits in daily log")
	}
	bound, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal("--check did not release the address:", err)
	}
	bound.Close()
}

func TestStartupSections(t *testing.T) {
	dir := t.TempDir()
	terminal := captureLogs(t)
	t.Setenv("PATH", dir)
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese, i18n.Japanese, i18n.Korean, i18n.Russian} {
		terminal.Reset()
		path := filepath.Join(dir, "settings.yaml")
		text := "language: " + string(lang) + `
log_to_file: false
persist_stats: false
max_queued_requests: 0
max_upload_mb: 42
upstream_timeout_seconds: 75
wav_sample_rate_hz: 22050
temp_dir: custom temp/audio
passthrough_ogg_opus: true
chunk_seconds: 44
silence_search_start_seconds: 8
silence_search_end_seconds: 2
preprocess_timeout_seconds: 61
processing_timeout_seconds: 301
`
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		ln := testListener(t)
		addr := ln.Addr().String()
		ln.Close()
		if err := command([]string{"--config", path, "--listen", addr, "--check"}, io.Discard); err != nil {
			t.Fatal(err)
		}
		remaining := terminal.String()
		if entries, err := os.ReadDir(filepath.Join(dir, "custom temp", "audio")); err != nil || len(entries) != 0 {
			t.Fatalf("self-check failed to create or clean configured temp root: %v", err)
		}
		if strings.Contains(remaining, "========") || strings.Contains(remaining, "[ASR]") {
			t.Fatalf("%s: unexpected startup sections:\n%s", lang, remaining)
		}
		for _, want := range []string{
			"[START]  Adapter", addr, lang.Text(i18n.Passthrough),
			"[CHECK]  FFmpeg", "22050", lang.Text(i18n.LogEncoding), "WAV  ·  PCM16 / 22050 Hz / 1 ch  ·  352.8 kbps", "42 MiB", lang.Text(i18n.LogDuration),
			lang.Format(i18n.Seconds, 44), lang.Format(i18n.SearchRange, 8, 2), lang.Format(i18n.Seconds, 61), lang.Format(i18n.Seconds, 301),
			lang.Text(i18n.QueueOff), lang.Format(i18n.Seconds, 75), lang.Text(i18n.StatsMemory), lang.Text(i18n.CheckReady),
		} {
			var found bool
			_, remaining, found = strings.Cut(remaining, want)
			if !found {
				t.Fatalf("%s: missing or out of order %q:\n%s", lang, want, terminal.String())
			}
		}
	}
}

func TestFFmpegStartupLabels(t *testing.T) {
	for _, tc := range []struct {
		version       string
		build, source i18n.Message
		panel         string
	}{
		{"9.1-full_build-www.gyan.dev", i18n.FFmpegFull, i18n.FFmpegAdjacent, "9.1  ·  完整版  ·  主程序同目录"},
		{"9.1", i18n.FFmpegLite, i18n.FFmpegConfigured, "9.1  ·  Lite 版  ·  指定路径"},
		{"8.0.1-full_build", i18n.FFmpegFull, i18n.FFmpegSystem, "8.0.1  ·  完整版  ·  系统 PATH"},
	} {
		var details bytes.Buffer
		r := startupReport{details: log.New(&details, "", 0)}
		r.logFFmpeg(ffmpeg.Info{Path: "test-decoder", Version: tc.version, Build: tc.build, Source: tc.source}, i18n.Chinese)
		if len(r.fields) != 1 || r.fields[0].Label != "FFmpeg" || r.fields[0].Text != tc.panel {
			t.Errorf("unexpected FFmpeg summary for %q: %+v", tc.version, r.fields)
		}
		_, suffix, _ := strings.Cut(tc.panel, "  ·  ")
		if !strings.Contains(details.String(), tc.version+"  ·  "+suffix) || !strings.Contains(details.String(), "test-decoder") {
			t.Errorf("incomplete FFmpeg diagnostics: %s", details.String())
		}
	}
}

func TestCompactStartup(t *testing.T) {
	terminal := captureLogs(t)
	t.Setenv("PATH", t.TempDir())
	addr := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8000}
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese, i18n.Japanese, i18n.Korean, i18n.Russian} {
		terminal.Reset()
		cfg, err := config.Load(filepath.Join("..", "..", "config.example.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		cfg.DataDir, cfg.Language = t.TempDir(), lang
		cfg.FFmpegPath = ""
		cfg.Auth = config.Auth{Mode: "fixed", AdapterKey: "local-secret", DeepSeekAPIKey: "upstream-secret", CheckOnStart: true}
		report, finish := startLogging(cfg, "long-config-path", false, true)
		report.logAccess(cfg, addr, false)
		if err := report.checkAudio(context.Background(), &cfg); err != nil {
			finish(err)
			t.Fatal(err)
		}
		report.logRequestLimits(cfg)
		report.startUsage(cfg)
		before := terminal.Len()
		eventlog.Summary(terminal, identity.Name, identity.Version, "windows/amd64", lang.Format(i18n.Serving, addr), report.fields...)
		text := terminal.String()
		eventlog.Log(eventlog.Warn, "AUTH", "warning", "visible")
		finish(nil)
		t.Logf("%s:%s", lang, text)
		stamp, warning, _ := strings.Cut(text[:before], "  ")
		wavOnly := lang.Format(i18n.FFmpegWAVOnly, lang.Text(i18n.FFmpegNotFound), 16000)
		if _, err := time.Parse(time.TimeOnly, stamp); err != nil || warning != "WARN   [CHECK]  FFmpeg      "+wavOnly+"\n" || cfg.FFmpegPath != "" {
			t.Fatalf("expected only the native WAV fallback warning before the summary: %q", text[:before])
		}
		summary := text[before:]
		for _, want := range []string{identity.Name, "[READY]", "http://127.0.0.1:8000/v1", "adapter_key", "WAV  ·  PCM16", "16 kHz", lang.Text(i18n.LogCapacity), lang.Text(i18n.LogRate), "0.39"} {
			if !strings.Contains(summary, want) {
				t.Errorf("missing %q", want)
			}
		}
		if !strings.HasPrefix(summary, "========") || !strings.HasSuffix(summary, "========\n") || !strings.Contains(summary, "⣿") {
			t.Fatalf("missing terminal artwork or dividers: %s", summary)
		}
		for _, unwanted := range []string{"secret", "[START]", "[STATS]", "long-config-path", lang.Text(i18n.UsageHistory), "\x1b"} {
			if strings.Contains(terminal.String(), unwanted) {
				t.Errorf("unexpected %q", unwanted)
			}
		}
		if !strings.Contains(terminal.String(), "visible") {
			t.Fatal("warning lost")
		}
		daily := dailyLogText(t, cfg.DataDir)
		if strings.Contains(daily, "========") || strings.Contains(daily, "⣿") || strings.Contains(daily, "secret") {
			t.Fatal("terminal artwork or credentials in daily log")
		}
		for _, want := range []string{"[START]", "long-config-path", "[CHECK]", wavOnly, "[LIMIT]", "[STATS]", lang.Format(i18n.Rate, cfg.PriceCNYPerHour), "visible"} {
			if !strings.Contains(daily, want) {
				t.Errorf("log lost %q", want)
			}
		}
	}
}

func TestStartupFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	terminal := captureLogs(t)
	ln := testListener(t) // Stop startup before serving, without contacting DeepSeek.
	if err := os.WriteFile(path, []byte("language: zh-CN\n"), 0600); err != nil {
		t.Fatal(err)
	}
	err := command([]string{"--config", path, "--listen", ln.Addr().String()}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "占用") {
		t.Fatalf("unexpected startup result: %v", err)
	}
	logFailure(log.Default(), err)
	logs, err := filepath.Glob(filepath.Join(filepath.Dir(path), "data", "logs", identity.Slug+"-*.log"))
	if err != nil || len(logs) == 0 {
		t.Fatalf("expected a daily log, got %v, %v", logs, err)
	}
	var stored strings.Builder
	for _, name := range logs {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		stored.Write(b)
	}
	file := stored.String()
	for _, text := range []string{terminal.String(), file} {
		for _, want := range []string{"INFO   [START]  Adapter", identity.Name + " " + identity.Version, "配置文件", "保留 7 天", "ERROR  [EXIT]", "占用"} {
			if !strings.Contains(text, want) {
				t.Fatalf("missing %q in %s", want, text)
			}
		}
		if strings.Count(text, "[EXIT]") != 1 || strings.Contains(text, "[READY]") || strings.Contains(text, "\x1b") {
			t.Fatal(text)
		}
	}
}

func TestLocalCheckIsOffline(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	text := "language: zh-CN\ntemp_dir: scratch\nlog_to_file: false\nlog_requests: false\nauth: {mode: fixed, adapter_key: client-secret, deepseek_api_key: upstream-secret}\n"
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = balanceTransport(func(*http.Request) (*http.Response, error) {
		t.Error("local check contacted an upstream service")
		return nil, errors.New("offline")
	})
	terminal := captureLogs(t)
	t.Setenv("PATH", dir)
	ln := testListener(t)
	args := []string{"--config", path, "--check", "--listen", ln.Addr().String()}
	if err := command(args, io.Discard); err == nil || !strings.Contains(err.Error(), "占用") {
		t.Fatalf("expected an occupied port error, got %v", err)
	}
	ln.Close()
	if err := command(args, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := command(append(args, "--check-key"), io.Discard); err == nil {
		t.Fatal("mutually exclusive checks were accepted")
	}
	if strings.Contains(terminal.String(), "secret") || !strings.Contains(terminal.String(), "本地自检完成") {
		t.Fatal("unexpected private data or missing localized check message")
	}
	if _, err := os.Stat(filepath.Join(dir, "data")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("disabled logging and statistics wrote data")
	}
}

func TestTrackRequiresFFmpeg(t *testing.T) {
	terminal := captureLogs(t)
	t.Setenv("PATH", t.TempDir())
	cfg := config.Config{Language: i18n.Chinese, AudioTrackIndex: 1, TempDir: t.TempDir()}
	report := startupReport{details: log.New(terminal, "", 0)}
	if err := report.checkAudio(context.Background(), &cfg); err == nil || !strings.Contains(err.Error(), "audio_track_index") {
		t.Fatalf("expected missing FFmpeg error, got %v", err)
	}
}

func TestOpusRequiresFFmpeg(t *testing.T) {
	terminal := captureLogs(t)
	t.Setenv("PATH", t.TempDir())
	cfg := config.Config{Language: i18n.Chinese, UpstreamAudioFormat: "ogg_opus"}
	report := startupReport{details: log.Default()}
	if err := report.checkAudio(context.Background(), &cfg); err == nil || !strings.Contains(err.Error(), "libopus") {
		t.Fatalf("expected an actionable encoder error, got %v", err)
	}
	if strings.Contains(terminal.String(), "仅支持") || strings.Contains(terminal.String(), "[READY]") {
		t.Fatal("unexpected WAV fallback:", terminal.String())
	}
}

type faultyTerminal struct {
	attempts *bytes.Buffer
	err      error
}

func (w faultyTerminal) Write(p []byte) (int, error) {
	w.attempts.Write(p)
	if w.err != nil {
		return 0, w.err
	}
	return len(p) / 2, nil
}

func TestDailyLogSurvivesTerminalFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{{"error", io.ErrClosedPipe}, {"short write", nil}} {
		t.Run(tc.name, func(t *testing.T) {
			attempts := captureLogs(t)
			log.SetOutput(faultyTerminal{attempts, tc.err})
			cfg := config.Config{DataDir: t.TempDir(), LogToFile: true, LogRetentionDays: 7,
				LogRequests: true, Language: i18n.English}
			report, finish := startLogging(cfg, "local-config", false, true)
			_, req := report.startUsage(cfg).Begin(context.Background())
			req.Finish(200, "")
			finish(nil)
			daily := dailyLogText(t, cfg.DataDir)
			for _, entry := range []string{"[#0001]  Received", "[#0001]  Completed", "[STATS]  This run    1 OK"} {
				consoleCount, fileCount := strings.Count(attempts.String(), entry), strings.Count(daily, entry)
				if consoleCount != 1 || fileCount != 1 {
					t.Errorf("%q: got %d console attempts and %d file copies; want one each", entry, consoleCount, fileCount)
				}
			}
		})
	}
}

func TestInteractiveRequestLogsMatchDailyFile(t *testing.T) {
	terminal := captureLogs(t)
	cfg := config.Config{DataDir: t.TempDir(), LogToFile: true, LogRetentionDays: 7,
		LogRequests: true, PersistStats: true, PriceCNYPerHour: 0.39, Language: i18n.English}
	report, finish := startLogging(cfg, "local-config", false, true)
	s := report.startUsage(cfg)
	_, req := s.Begin(context.Background())
	req.Uploaded(1536, "WAV")
	req.Prepared(1728*time.Millisecond, 1, 5*time.Millisecond)
	req.Confirm(1, 1728*time.Millisecond, 350*time.Millisecond)
	req.Finish(200, "")
	finish(nil)
	console := terminal.String()
	full := dailyLogText(t, cfg.DataDir)
	if strings.Contains(console, "[START]") || !strings.Contains(full, "INFO   [START]  Config") {
		t.Fatal("startup details should remain file-only on interactive terminals")
	}
	if strings.Count(console, "\n") != 8 || strings.Count(console, "INFO   [STATS]") != 2 {
		t.Fatalf("expected request progress, result and totals: %s", console)
	}
	for _, entry := range []string{
		"INFO   [#0001]  Received    POST /v1/audio/transcriptions",
		"OK     [#0001]  Uploaded    WAV  ·  1.5 KiB",
		"OK     [#0001]  Prepared    1.728 s  ·  preprocessing 5 ms",
		"OK     [#0001]  Recognized  1.728 s  ·  upstream 350 ms",
		"OK     [#0001]  Completed", "OK     [#0001]  This call",
	} {
		if strings.Count(console, entry) != 1 || strings.Count(full, entry) != 1 {
			t.Errorf("expected %q once in both destinations", entry)
		}
	}
	if strings.Contains(full, "\x1b") || !strings.HasSuffix(full, console) {
		t.Fatal("request logs differ between the console and daily log:", full)
	}
}

func dailyLogText(t *testing.T, dataDir string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dataDir, "logs", "*.log"))
	if err != nil || len(files) == 0 {
		t.Fatalf("missing log file: %v", err)
	}
	var daily strings.Builder
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		daily.Write(data)
	}
	return daily.String()
}

func TestTranscriptDestinations(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		show, save, toFile      bool
		consoleCount, fileCount int
	}{
		{"off", false, false, true, 0, 0},
		{"console", true, false, true, 1, 0},
		{"file", false, true, true, 0, 1},
		{"both", true, true, true, 1, 1},
		{"file disabled", false, true, false, 0, 0},
		{"console without file", true, true, false, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			terminal := captureLogs(t)
			for _, compact := range []bool{true, false} {
				terminal.Reset()
				cfg := config.Config{DataDir: t.TempDir(), LogRetentionDays: 7, LogToFile: tc.toFile,
					ShowTranscription: tc.show, LogTranscription: tc.save}
				report, finish := startLogging(cfg, "local-config", false, compact)
				for _, dst := range report.transcripts {
					dst.Print("private result")
				}
				finish(nil)
				var daily string
				if tc.toFile {
					daily = dailyLogText(t, cfg.DataDir)
				} else if _, err := os.Stat(filepath.Join(cfg.DataDir, "logs")); !os.IsNotExist(err) {
					t.Fatal("disabled file logging must not create logs")
				}
				if strings.Count(terminal.String(), "private result") != tc.consoleCount || strings.Count(daily, "private result") != tc.fileCount {
					t.Errorf("incorrect transcript destinations (compact=%t)", compact)
				}
			}
		})
	}
}

func TestStorageFailureFallsBack(t *testing.T) {
	terminal := captureLogs(t)
	dir := t.TempDir()
	blocked := filepath.Join(dir, "blocked")
	if err := os.WriteFile(blocked, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{DataDir: blocked, LogToFile: true, LogRetentionDays: 30, LogRequests: true, PersistStats: true, LogTranscription: true}
	report, finish := startLogging(cfg, filepath.Join(dir, "config.yaml"), false, true)
	defer finish(nil)
	if len(report.transcripts) != 0 {
		t.Fatal("file-only transcripts must not fall back to the console")
	}
	s := report.startUsage(cfg)
	_, req := s.Begin(context.Background())
	req.Confirm(1, time.Second, time.Millisecond)
	req.Finish(200, "")
	if !strings.Contains(terminal.String(), "WARN   [LOG]") || !strings.Contains(terminal.String(), "[STATS]  This run    1 OK") || strings.Contains(terminal.String(), "private") {
		t.Fatal(terminal.String())
	}
	if data, err := os.ReadFile(blocked); err != nil || string(data) != "private" {
		t.Fatal("storage fallback changed an unrelated file")
	}
}
