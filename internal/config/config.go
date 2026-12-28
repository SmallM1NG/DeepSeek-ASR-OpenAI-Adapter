package config

import (
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"deepseek-asr-openai-adapter/internal/audio"
	"deepseek-asr-openai-adapter/internal/deepseek"
	"deepseek-asr-openai-adapter/internal/i18n"
	"go.yaml.in/yaml/v3"
)

const (
	defaultProcessingSeconds = 1200
	defaultPreprocessSeconds = 180
	maxProcessingSeconds     = 24 * 60 * 60
)

// yaml.v3 normally truncates fractional numbers when decoding into an int.
type Integer int

func (k *Integer) UnmarshalYAML(node *yaml.Node) error {
	if node.ShortTag() != "!!int" {
		return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: expected an integer", node.Line)}}
	}
	return node.Decode((*int)(k))
}

type Config struct {
	Language                  i18n.Language `yaml:"language"`
	DataDir                   string        `yaml:"data_dir"`
	TempDir                   string        `yaml:"temp_dir"`
	CleanupStaleTemp          bool          `yaml:"cleanup_stale_temp"`
	LogToFile                 bool          `yaml:"log_to_file"`
	LogRetentionDays          Integer       `yaml:"log_retention_days"`
	Listen                    string        `yaml:"listen"`
	Auth                      Auth          `yaml:"auth"`
	FFmpegPath                string        `yaml:"ffmpeg_path"`
	AudioTrackIndex           Integer       `yaml:"audio_track_index"`
	PassthroughOggOpus        bool          `yaml:"passthrough_ogg_opus"`
	UpstreamAudioFormat       audio.Format  `yaml:"upstream_audio_format"`
	WAVSampleRateHz           Integer       `yaml:"wav_sample_rate_hz"`
	OpusBitrateKbps           Integer       `yaml:"opus_bitrate_kbps"`
	OpusVBR                   bool          `yaml:"opus_vbr"`
	MaxUploadMB               Integer       `yaml:"max_upload_mb"`
	MaxDurationSeconds        Integer       `yaml:"max_duration_seconds"`
	ChunkSeconds              Integer       `yaml:"chunk_seconds"`
	SilenceSearchStartSeconds Integer       `yaml:"silence_search_start_seconds"`
	SilenceSearchEndSeconds   Integer       `yaml:"silence_search_end_seconds"`
	PreprocessTimeoutSeconds  Integer       `yaml:"preprocess_timeout_seconds"`
	ProcessingTimeoutSeconds  Integer       `yaml:"processing_timeout_seconds"`
	MaxConcurrentRequests     Integer       `yaml:"max_concurrent_requests"`
	MaxQueuedRequests         Integer       `yaml:"max_queued_requests"`
	QueueTimeoutSeconds       Integer       `yaml:"queue_timeout_seconds"`
	MaxParallelChunks         Integer       `yaml:"max_parallel_chunks"`
	UpstreamTimeoutSeconds    Integer       `yaml:"upstream_timeout_seconds"`
	MaxRetries                Integer       `yaml:"max_retries"`
	LogRequests               bool          `yaml:"log_requests"`
	ShowTranscription         bool          `yaml:"show_transcription"`
	LogTranscription          bool          `yaml:"log_transcription"`
	PersistStats              bool          `yaml:"persist_stats"`
	PriceCNYPerHour           float64       `yaml:"price_cny_per_hour"`
}

type Auth struct {
	Mode           string `yaml:"mode"`
	AdapterKey     string `yaml:"adapter_key"`
	DeepSeekAPIKey string `yaml:"deepseek_api_key"`
	CheckOnStart   bool   `yaml:"check_on_start"`
}

func (c Config) AudioOutput() audio.Output {
	out := audio.Output{
		TempDir: c.TempDir, TrackIndex: int(c.AudioTrackIndex), PassthroughOggOpus: c.PassthroughOggOpus,
		Split: audio.SplitOptions{Seconds: int(c.ChunkSeconds), SearchStart: int(c.SilenceSearchStartSeconds), SearchEnd: int(c.SilenceSearchEndSeconds)},
	}
	if c.UpstreamAudioFormat == audio.OggOpus {
		out.Opus = &audio.OpusEncoder{
			FFmpeg: c.FFmpegPath, BitrateKbps: int(c.OpusBitrateKbps), VBR: c.OpusVBR,
		}
	} else {
		out.WAVSampleRateHz = int(c.WAVSampleRateHz)
	}
	return out
}

// Config literals in callers may omit budgets; YAML explicitly setting zero
// is still rejected. The preparation context inherits the whole request limit.
func (c Config) ProcessingTimeout() time.Duration {
	if c.ProcessingTimeoutSeconds == 0 {
		return defaultProcessingSeconds * time.Second
	}
	return time.Duration(c.ProcessingTimeoutSeconds) * time.Second
}

func (c Config) PreprocessTimeout() time.Duration {
	if c.PreprocessTimeoutSeconds == 0 {
		return defaultPreprocessSeconds * time.Second
	}
	return time.Duration(c.PreprocessTimeoutSeconds) * time.Second
}

const wavRates = "8000, 16000, 22050, 24000, 32000, 44100, 48000"

func defaults() Config {
	return Config{
		Language:                  i18n.English,
		DataDir:                   "data",
		CleanupStaleTemp:          true,
		LogToFile:                 true,
		LogRetentionDays:          7,
		Listen:                    "127.0.0.1:8000",
		Auth:                      Auth{Mode: "passthrough", CheckOnStart: true},
		UpstreamAudioFormat:       audio.WAV,
		WAVSampleRateHz:           audio.DefaultSampleRate,
		OpusBitrateKbps:           32,
		MaxUploadMB:               200,
		MaxDurationSeconds:        audio.DefaultMaxDurationSeconds,
		ChunkSeconds:              deepseek.ASRMaxSeconds,
		SilenceSearchStartSeconds: audio.DefaultSearchStart,
		SilenceSearchEndSeconds:   audio.DefaultSearchEnd,
		PreprocessTimeoutSeconds:  defaultPreprocessSeconds,
		ProcessingTimeoutSeconds:  defaultProcessingSeconds,
		MaxConcurrentRequests:     2,
		MaxQueuedRequests:         8,
		QueueTimeoutSeconds:       30,
		MaxParallelChunks:         5,
		UpstreamTimeoutSeconds:    120,
		MaxRetries:                2,
		LogRequests:               true,
		PersistStats:              true,
		PriceCNYPerHour:           0.39,
	}
}

// Ensure creates a missing file from code defaults, never from a local copy
// that could contain credentials. Existing files are opened only by Load.
func Ensure(path string) (bool, error) {
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	data, err := defaultYAML()
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return false, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return false, err
	}
	return true, nil
}

func Load(path string) (Config, error) {
	return LoadWithListen(path, "")
}

// LoadWithListen applies a nonempty --listen override before validation so
// containers and native installations can share the same read-only file.
// On a configuration error, retain only the display language, never credentials.
func LoadWithListen(path, listen string) (Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return Config{}, err
	}
	defer file.Close()
	cfg := defaults()
	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	err = decoder.Decode(&cfg)
	lang := cfg.Language
	if languageErr := lang.Validate(); languageErr != nil {
		return Config{Language: i18n.English}, languageErr
	}
	empty := Config{Language: lang}
	if err != nil {
		// YAML type errors can quote values, including misplaced credentials.
		var typeErr *yaml.TypeError
		var line int
		if errors.As(err, &typeErr) && len(typeErr.Errors) != 0 {
			_, _ = fmt.Sscanf(typeErr.Errors[0], "line %d:", &line)
		} else {
			_, _ = fmt.Sscanf(err.Error(), "yaml: line %d:", &line)
		}
		if line > 0 {
			return empty, fmt.Errorf(lang.Text(i18n.ConfigLine), line)
		}
		return empty, errors.New(lang.Text(i18n.ConfigYAML))
	}
	if decoder.Decode(new(any)) != io.EOF {
		return empty, errors.New(lang.Text(i18n.ConfigDocuments))
	}
	if listen != "" {
		cfg.Listen = listen
	}
	if err := cfg.validate(); err != nil {
		return empty, err
	}
	if !filepath.IsAbs(cfg.DataDir) {
		cfg.DataDir = filepath.Join(filepath.Dir(path), cfg.DataDir)
	}
	if cfg.TempDir != "" && !filepath.IsAbs(cfg.TempDir) {
		cfg.TempDir = filepath.Join(filepath.Dir(path), cfg.TempDir)
	}
	cfg.FFmpegPath = strings.TrimSpace(cfg.FFmpegPath)
	if cfg.FFmpegPath != "" && !filepath.IsAbs(cfg.FFmpegPath) {
		cfg.FFmpegPath, err = filepath.Abs(filepath.Join(filepath.Dir(path), cfg.FFmpegPath))
		if err != nil {
			return empty, err
		}
	}
	return cfg, nil
}

func (c Config) validate() error {
	lang := c.Language
	_, port, err := net.SplitHostPort(c.Listen)
	n, portErr := strconv.Atoi(port)
	if err != nil || portErr != nil || n < 1 || n > 65535 {
		return errors.New(lang.Text(i18n.ConfigListen))
	}
	switch c.Auth.Mode {
	case "passthrough":
		if c.Auth.AdapterKey != "" || c.Auth.DeepSeekAPIKey != "" {
			return errors.New(lang.Text(i18n.ConfigPassthrough))
		}
	case "fixed":
		if !ValidKey(c.Auth.AdapterKey) || !ValidKey(c.Auth.DeepSeekAPIKey) || c.Auth.AdapterKey == c.Auth.DeepSeekAPIKey {
			return errors.New(lang.Text(i18n.ConfigFixed))
		}
	default:
		return errors.New(lang.Text(i18n.ConfigMode))
	}
	if c.UpstreamAudioFormat != audio.WAV && c.UpstreamAudioFormat != audio.OggOpus {
		return errors.New(lang.Text(i18n.ConfigAudioFormat))
	}
	if !audio.ValidWAVRate(int(c.WAVSampleRateHz)) {
		return fmt.Errorf(lang.Text(i18n.ConfigWAVRate), wavRates)
	}
	if math.IsNaN(c.PriceCNYPerHour) || math.IsInf(c.PriceCNYPerHour, 0) || c.PriceCNYPerHour < 0 {
		return errors.New(lang.Text(i18n.ConfigPrice))
	}
	if strings.TrimSpace(c.DataDir) == "" || strings.ContainsAny(c.DataDir, "\x00\r\n") {
		return errors.New(lang.Text(i18n.ConfigDataDir))
	}
	if c.TempDir != "" && (strings.TrimSpace(c.TempDir) == "" || strings.ContainsAny(c.TempDir, "\x00\r\n")) {
		return errors.New(lang.Text(i18n.ConfigTempDir))
	}
	// Leave room for multipart fields; decoded durations must fit time.Duration.
	const maxMiB = min(math.MaxInt, (math.MaxInt64>>20)-1)
	const maxSeconds = min(math.MaxInt, math.MaxInt64/1_000_000_000)
	for _, limit := range []struct {
		name            string
		value, min, max Integer
	}{
		{"audio_track_index", c.AudioTrackIndex, 0, math.MaxInt32},
		{"opus_bitrate_kbps", c.OpusBitrateKbps, audio.MinOpusKbps, audio.MaxOpusKbps},
		{"max_upload_mb", c.MaxUploadMB, 1, maxMiB},
		{"max_duration_seconds", c.MaxDurationSeconds, 1, maxSeconds},
		{"chunk_seconds", c.ChunkSeconds, 1, deepseek.ASRMaxSeconds},
		{"silence_search_start_seconds", c.SilenceSearchStartSeconds, 0, deepseek.ASRMaxSeconds},
		{"silence_search_end_seconds", c.SilenceSearchEndSeconds, 0, deepseek.ASRMaxSeconds},
		{"preprocess_timeout_seconds", c.PreprocessTimeoutSeconds, 1, maxProcessingSeconds},
		{"processing_timeout_seconds", c.ProcessingTimeoutSeconds, 1, maxProcessingSeconds},
		{"max_concurrent_requests", c.MaxConcurrentRequests, 1, math.MaxInt},
		{"max_queued_requests", c.MaxQueuedRequests, 0, math.MaxInt},
		{"queue_timeout_seconds", c.QueueTimeoutSeconds, 1, 1200},
		{"log_retention_days", c.LogRetentionDays, 1, 3650},
		{"max_parallel_chunks", c.MaxParallelChunks, 1, deepseek.ASRMaxConcurrent},
		{"upstream_timeout_seconds", c.UpstreamTimeoutSeconds, 1, 1200},
		{"max_retries", c.MaxRetries, 0, math.MaxInt},
	} {
		if limit.value < limit.min {
			return fmt.Errorf(lang.Text(i18n.ConfigMinimum), limit.name, limit.min)
		}
		if limit.value > limit.max {
			return fmt.Errorf(lang.Text(i18n.ConfigRange), limit.name, limit.min, limit.max)
		}
	}
	if c.SilenceSearchEndSeconds != 0 && c.SilenceSearchStartSeconds <= c.SilenceSearchEndSeconds {
		return errors.New(lang.Text(i18n.ConfigSilenceRange))
	}
	return nil
}

func ValidKey(s string) bool {
	if len(s) == 0 || len(s) > 4096 {
		return false
	}
	for _, r := range s {
		if r < '!' || r > '~' {
			return false
		}
	}
	return true
}
