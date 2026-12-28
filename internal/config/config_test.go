package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"deepseek-asr-openai-adapter/internal/i18n"
)

func loadText(t *testing.T, dir, contents string) (Config, error) {
	t.Helper()
	path := filepath.Join(dir, "test.yaml")
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestExampleAndDefaults(t *testing.T) {
	sample, err := Load("../../config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	want := defaults()
	want.DataDir = filepath.Join("..", "..", "data")
	if sample != want || sample.Language != i18n.English || sample.Listen != "127.0.0.1:8000" || sample.Auth.Mode != "passthrough" {
		t.Fatalf("sample does not match safe defaults: %v", err)
	}
}

func TestFirstRunMatchesExample(t *testing.T) {
	generated, err := defaultYAML()
	if err != nil {
		t.Fatal(err)
	}
	example, err := os.ReadFile("../../config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if string(generated) != strings.ReplaceAll(string(example), "\r\n", "\n") {
		t.Fatal("config.example.yaml differs from the first-run template")
	}
	text := string(generated)
	if !strings.Contains(text, `ffmpeg_path: ""`) || strings.Contains(text, "\nffmpeg:") {
		t.Fatal("the template must show only the new ffmpeg_path setting")
	}
	for i, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "#") && !strings.HasPrefix(strings.TrimSpace(line), "#") {
			t.Errorf("line %d: move the comment above the setting", i+1)
		}
	}
}

func TestTranscriptSettings(t *testing.T) {
	for _, tc := range []struct {
		yaml      string
		show, log bool
	}{
		{"log_requests: true", false, false},
		{"show_transcription: true", true, false},
		{"log_transcription: true", false, true},
		{"show_transcription: true\nlog_transcription: true\nlog_requests: false", true, true},
	} {
		cfg, err := loadText(t, t.TempDir(), tc.yaml)
		if err != nil || cfg.ShowTranscription != tc.show || cfg.LogTranscription != tc.log {
			t.Errorf("%q: show=%t log=%t err=%v", tc.yaml, cfg.ShowTranscription, cfg.LogTranscription, err)
		}
	}
}

func TestEnsureAndLoad(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested")
	path := filepath.Join(dir, "settings.yaml")
	if created, err := Ensure(path); !created || err != nil {
		t.Fatalf("create: %v %v", created, err)
	}
	want := defaults()
	want.DataDir = filepath.Join(dir, "data")
	got, err := Load(path)
	if err != nil || got != want || got.Auth.AdapterKey != "" || got.Auth.DeepSeekAPIKey != "" {
		t.Fatalf("wrong first-run defaults: %v", err)
	}
	for _, text := range []string{"", "bad: [", "language: zh-CN\nlog_to_file: false"} {
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		created, err := Ensure(path)
		data, readErr := os.ReadFile(path)
		if created || err != nil || readErr != nil || string(data) != text {
			t.Fatal("existing config was changed")
		}
	}
}

func TestUpstreamAudioFormat(t *testing.T) {
	dir := t.TempDir()
	for text, want := range map[string]string{"{}": "wav", "upstream_audio_format: wav": "wav", "upstream_audio_format: ogg_opus": "ogg_opus"} {
		cfg, err := loadText(t, dir, text)
		if err != nil || string(cfg.UpstreamAudioFormat) != want || cfg.WAVSampleRateHz != 16000 || cfg.OpusBitrateKbps != 32 || cfg.OpusVBR {
			t.Fatalf("%s: format = %s, err = %v", text, cfg.UpstreamAudioFormat, err)
		}
	}
}

func TestWAVSampleRate(t *testing.T) {
	dir := t.TempDir()
	for _, rate := range []int{8000, 16000, 22050, 24000, 32000, 44100, 48000} {
		cfg, err := loadText(t, dir, "wav_sample_rate_hz: "+strconv.Itoa(rate))
		if err != nil || cfg.AudioOutput().SampleRate() != rate || cfg.AudioOutput().Opus != nil {
			t.Fatalf("rate %d: %v", rate, err)
		}
	}
	cfg, err := loadText(t, dir, "upstream_audio_format: ogg_opus\nwav_sample_rate_hz: 48000")
	if err != nil || cfg.AudioOutput().SampleRate() != 16000 || cfg.AudioOutput().Opus == nil {
		t.Fatalf("WAV rate changed Opus: %v", err)
	}
}

func TestOpusSettings(t *testing.T) {
	dir := t.TempDir()
	for _, rate := range []string{"1", "48", "256"} {
		cfg, err := loadText(t, dir, "upstream_audio_format: ogg_opus\nopus_bitrate_kbps: "+rate+"\nopus_vbr: true")
		if err != nil {
			t.Fatal(err)
		}
		encoder := cfg.AudioOutput().Opus
		if encoder == nil || !encoder.VBR || strconv.Itoa(encoder.BitrateKbps) != rate {
			t.Fatalf("unexpected encoder for %s kbps: %+v", rate, encoder)
		}
	}
	cfg, err := loadText(t, dir, "opus_vbr: true\nopus_bitrate_kbps: 24")
	if err != nil || cfg.AudioOutput().Opus != nil {
		t.Fatal("Opus settings must not switch WAV to Opus")
	}
}

func TestStorageAndQueue(t *testing.T) {
	dir := t.TempDir()
	cfg, err := loadText(t, dir, "{}")
	if err != nil || !cfg.LogToFile || cfg.LogRetentionDays != 7 || !cfg.PersistStats || cfg.MaxQueuedRequests != 8 || cfg.QueueTimeoutSeconds != 30 {
		t.Fatalf("unexpected default storage or queue options: %v", err)
	}
	cfg, err = loadText(t, dir, `data_dir: my data
log_to_file: false
log_retention_days: 1
persist_stats: false
max_queued_requests: 0
queue_timeout_seconds: 300`)
	if err != nil || cfg.DataDir != filepath.Join(dir, "my data") || cfg.LogToFile || cfg.PersistStats || cfg.LogRetentionDays != 1 || cfg.MaxQueuedRequests != 0 || cfg.QueueTimeoutSeconds != 300 {
		t.Fatalf("settings not applied: %v", err)
	}
}

func TestAudioPolicy(t *testing.T) {
	dir := t.TempDir()
	legacy, err := loadText(t, dir, "language: zh-CN\n")
	if err != nil || legacy.TempDir != "" || !legacy.CleanupStaleTemp || legacy.AudioTrackIndex != 0 || legacy.PassthroughOggOpus ||
		legacy.ChunkSeconds != 120 || legacy.SilenceSearchStartSeconds != 20 || legacy.SilenceSearchEndSeconds != 5 ||
		legacy.MaxUploadMB != 200 || legacy.MaxDurationSeconds != 3600 || legacy.UpstreamTimeoutSeconds != 120 ||
		legacy.PreprocessTimeout() != 3*time.Minute || legacy.ProcessingTimeout() != 20*time.Minute {
		t.Fatalf("legacy defaults changed: %v", err)
	}
	cfg, err := loadText(t, dir, `temp_dir: 缓存 files
cleanup_stale_temp: false
audio_track_index: 2
passthrough_ogg_opus: true
upstream_audio_format: ogg_opus
chunk_seconds: 37
silence_search_start_seconds: 7
silence_search_end_seconds: 3
preprocess_timeout_seconds: 86400
processing_timeout_seconds: 1`)
	output := cfg.AudioOutput()
	if err != nil || output.TempDir != filepath.Join(dir, "缓存 files") || cfg.CleanupStaleTemp || output.TrackIndex != 2 || !output.PassthroughOggOpus ||
		output.Opus == nil || output.Split.Seconds != 37 || output.Split.SearchStart != 7 || output.Split.SearchEnd != 3 ||
		cfg.PreprocessTimeout() != 24*time.Hour || cfg.ProcessingTimeout() != time.Second {
		t.Fatalf("incorrect pipeline settings: %+v (%v)", output, err)
	}
	cfg, err = loadText(t, dir, "chunk_seconds: 1\nsilence_search_start_seconds: 0\nsilence_search_end_seconds: 0\n")
	if err != nil || cfg.ChunkSeconds != 1 || cfg.SilenceSearchStartSeconds != 0 || cfg.SilenceSearchEndSeconds != 0 {
		t.Fatalf("exact cuts not accepted: %v", err)
	}
}

func TestDisplayLanguage(t *testing.T) {
	dir := t.TempDir()
	for _, want := range []i18n.Language{"en-US", "zh-CN", "ja-JP", "ko-KR", "ru-RU"} {
		text := "language: " + string(want) + "\n"
		cfg, err := loadText(t, dir, text)
		if err != nil || cfg.Language != want {
			t.Errorf("language %q: got %q, %v", want, cfg.Language, err)
		}
		bad, err := loadText(t, dir, text+"max_upload_mb: 0\n")
		if err == nil || bad != (Config{Language: want}) || err.Error() != want.Format(i18n.ConfigMinimum, "max_upload_mb", 1) {
			t.Errorf("expected localized config validation for %q, got %v", want, err)
		}
	}
	for _, input := range []string{"en", "zh", "ja", "ko", "ru", "zh-cn", "JA_jp", "zh-Hans", "en-GB", "", "secret"} {
		_, err := loadText(t, dir, "language: '"+input+"'")
		if err == nil || strings.Contains(err.Error(), "secret") || !strings.Contains(err.Error(), "en-US, zh-CN, ja-JP, ko-KR, ru-RU") {
			t.Errorf("expected unsupported language error for %q, got %v", input, err)
		}
	}
}

func TestFixedConfig(t *testing.T) {
	dir := t.TempDir()
	cfg, err := loadText(t, dir, `auth:
  mode: fixed
  adapter_key: local
  deepseek_api_key: upstream
ffmpeg_path: ./tools/ffmpeg
log_requests: false
price_cny_per_hour: 0.78
max_retries: 0`)
	if err != nil || cfg.Auth.AdapterKey != "local" || cfg.Auth.DeepSeekAPIKey != "upstream" ||
		!cfg.Auth.CheckOnStart || cfg.LogRequests || cfg.PriceCNYPerHour != 0.78 ||
		cfg.MaxRetries != 0 || cfg.FFmpegPath != filepath.Join(dir, "tools", "ffmpeg") {
		t.Fatalf("fixed config not loaded correctly: %v", err)
	}
}

func TestFFmpegSettings(t *testing.T) {
	dir := t.TempDir()
	tools := filepath.Join(dir, "tools with spaces")
	file := filepath.Join(tools, "ffmpeg.exe")
	for _, tc := range []struct{ input, want string }{
		{`ffmpeg_path: ""`, ""},
		{`ffmpeg_path: '  '`, ""},
		{`ffmpeg_path: './tools with spaces/ffmpeg.exe'`, file},
		{`ffmpeg_path: 'tools with spaces'`, tools},
		{`ffmpeg_path: ffmpeg`, filepath.Join(dir, "ffmpeg")},
		{"ffmpeg_path: '" + strings.ReplaceAll(file, "'", "''") + "'", file},
	} {
		cfg, err := loadText(t, dir, tc.input+"\nupstream_audio_format: ogg_opus\n")
		encoder := cfg.AudioOutput().Opus
		if err != nil || cfg.FFmpegPath != tc.want || encoder == nil || encoder.FFmpeg != tc.want {
			t.Errorf("%q: got %q, %v; want %q", tc.input, cfg.FFmpegPath, err, tc.want)
		}
	}
}

func TestLocalLimitsIndependentOfASR(t *testing.T) {
	cfg, err := loadText(t, t.TempDir(), `
max_upload_mb: 2048
max_duration_seconds: 7200
max_concurrent_requests: 60
max_queued_requests: 1001
queue_timeout_seconds: 1200
max_parallel_chunks: 50
upstream_timeout_seconds: 1200
max_retries: 6
`)
	if err != nil || cfg.MaxUploadMB != 2048 || cfg.MaxDurationSeconds != 7200 || cfg.MaxParallelChunks != 50 || cfg.MaxConcurrentRequests != 60 {
		t.Fatalf("unexpected local limit: %+v, %v", cfg, err)
	}
}

func TestInvalidConfig(t *testing.T) {
	for _, text := range []string{
		"", "bad_field: true", "listen: localhost", "listen: localhost:65536", "{}\n---\n{}",
		`ffmpeg: ""`, "ffmpeg: auto", "ffmpeg: ./tools/ffmpeg",
		"ffmpeg: secret\nffmpeg_path: tools", "ffmpeg_path: tools\nffmpeg: secret",
		"ffmpeg_paths: secret", "ffmpeg_path: [secret]", "ffmpeg_path: a\nffmpeg_path: b", "auth: {ffmpeg: secret}",
		"auth: {mode: invalid}", "auth: {mode: fixed, adapter_key: secret}",
		"auth: {mode: fixed, adapter_key: secret, deepseek_api_key: secret}",
		"auth: {mode: fixed, adapter_key: 'a b', deepseek_api_key: secret}",
		"auth: {deepseek_api_key: secret}", "auth: secret", "max_parallel_chunks: 51", "max_retries: -1",
		"upstream_audio_format: mp3", "upstream_audio_format: secret", "upstream_audio_format: ''",
		"wav_sample_rate_hz: 0", "wav_sample_rate_hz: 12000", "wav_sample_rate_hz: 16000.5", "wav_sample_rate_hz: 96000", "wav_sample_rate_hz: secret",
		"opus_bitrate_kbps: 0", "opus_bitrate_kbps: 257", "opus_bitrate_kbps: -1", "opus_bitrate_kbps: 24.5", "opus_vbr: secret",
		"max_duration_seconds: 0", "max_concurrent_requests: 0", "max_upload_mb: 0",
		"temp_dir: '  '", `temp_dir: "secret\npath"`, "cleanup_stale_temp: secret", "passthrough_ogg_opus: secret",
		"audio_track_index: -1", "audio_track_index: 1.5", "audio_track_index: 2147483648",
		"chunk_seconds: 0", "chunk_seconds: 121", "chunk_seconds: 0.5", "silence_search_start_seconds: 121",
		"silence_search_start_seconds: 5", "silence_search_end_seconds: 21", "silence_search_end_seconds: -1",
		"preprocess_timeout_seconds: 0", "preprocess_timeout_seconds: 86401", "processing_timeout_seconds: 0", "processing_timeout_seconds: 86401",
		"max_upload_mb: 8796093022207", "max_duration_seconds: 9223372037", "max_parallel_chunks: 0",
		"max_upload_mb: 1.5", "max_duration_seconds: 2.7", "max_concurrent_requests: 1.5",
		"max_queued_requests: -0.5", "queue_timeout_seconds: 1200.1", "log_retention_days: 7.5",
		"max_parallel_chunks: 50.9", "upstream_timeout_seconds: 1.5", "max_retries: -0.5",
		"data_dir: '  '", "log_retention_days: 0", "log_retention_days: 3651", "log_to_file: secret",
		"show_transcription: secret", "log_transcription: secret",
		"max_queued_requests: -1", "queue_timeout_seconds: 0", "queue_timeout_seconds: 1201", "upstream_timeout_seconds: 1201",
		"price_cny_per_hour: -1", "price_cny_per_hour: .nan", "price_cny_per_hour: .inf",
	} {
		_, err := loadText(t, t.TempDir(), text)
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("expected a safe error for %q, got %v", text, err)
		}
	}
}
