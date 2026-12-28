package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"deepseek-asr-openai-adapter/internal/config"
	"deepseek-asr-openai-adapter/internal/dailylog"
	"deepseek-asr-openai-adapter/internal/eventlog"
	"deepseek-asr-openai-adapter/internal/ffmpeg"
	"deepseek-asr-openai-adapter/internal/i18n"
	"deepseek-asr-openai-adapter/internal/identity"
	"deepseek-asr-openai-adapter/internal/usage"
)

// Only startup diagnostics bypass the interactive terminal. Request progress
// uses the main logger; transcript text has its own opt-in destinations.
type startupReport struct {
	details     *log.Logger
	transcripts []*log.Logger
	fields      []eventlog.Line
}

func (r *startupReport) field(label, text string) {
	r.fields = append(r.fields, eventlog.Row(eventlog.Info, label, text))
}

// A setting has the same text in the terminal summary and the detailed log.
func (r *startupReport) setting(scope, label, text string) {
	row := eventlog.Row(eventlog.Info, label, text)
	r.fields = append(r.fields, row.In(scope))
	eventlog.Print(r.details, scope, row)
}

func logFailure(logger *log.Logger, err error) {
	eventlog.Print(logger, "EXIT", eventlog.Row(eventlog.Error, "Adapter", err.Error()))
}

// Hold the checked socket until Serve takes ownership; probing and rebinding
// would leave a window in which another process could claim the port.
func checkListener(ctx context.Context, cfg config.Config) (net.Listener, error) {
	lang := cfg.Language
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.Listen)
	if err != nil {
		// Windows reports Winsock WSAEADDRINUSE rather than EADDRINUSE.
		if errors.Is(err, syscall.EADDRINUSE) || (runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(10048))) {
			return nil, fmt.Errorf(lang.Text(i18n.PortBusy), cfg.Listen)
		}
		return nil, fmt.Errorf(lang.Text(i18n.ListenFailed), cfg.Listen, err)
	}
	return ln, nil
}

func (r *startupReport) logAccess(cfg config.Config, addr net.Addr, checkOnly bool) {
	lang := cfg.Language
	eventlog.Print(r.details, "CHECK", eventlog.Row(eventlog.OK, lang.Text(i18n.LogListen), addr.String()))
	if tcp, ok := addr.(*net.TCPAddr); ok && !tcp.IP.IsLoopback() {
		eventlog.Log(eventlog.Warn, "CHECK", lang.Text(i18n.LogNetwork), lang.Text(i18n.NetworkWarning))
	}
	mode := i18n.Passthrough
	if cfg.Auth.Mode == "fixed" {
		mode = i18n.FixedAuth
	}
	r.setting("AUTH", lang.Text(i18n.LogAuth), lang.Text(mode))
	if cfg.Auth.Mode != "fixed" {
		return
	}
	keyCheck := i18n.CheckingKey
	if checkOnly {
		keyCheck = i18n.KeySkipped
	} else if !cfg.Auth.CheckOnStart {
		r.setting("AUTH", lang.Text(i18n.LogKey), lang.Text(i18n.CheckOff))
		return
	}
	eventlog.Print(r.details, "AUTH", eventlog.Row(eventlog.Info, lang.Text(i18n.LogKey), lang.Text(keyCheck)))
}

func (r *startupReport) logFFmpeg(info ffmpeg.Info, lang i18n.Language) {
	// Hide distributor suffixes only on the panel; keep the build ID in diagnostics.
	short := info.Version
	if base, _, ok := strings.Cut(short, "-"); ok && strings.Contains(base, ".") {
		short = base
	}
	suffix := "  ·  " + lang.Text(info.Build) + "  ·  " + lang.Text(info.Source)
	r.field("FFmpeg", short+suffix)
	eventlog.Print(r.details, "CHECK",
		eventlog.Row(eventlog.OK, "FFmpeg", info.Version+suffix),
		eventlog.Row(eventlog.Info, lang.Text(i18n.LogDecoderPath), info.Path))
}

func (r *startupReport) checkAudio(ctx context.Context, cfg *config.Config) error {
	lang := cfg.Language
	if err := checkTempDir(cfg.TempDir); err != nil {
		return fmt.Errorf(lang.Text(i18n.TempFailed), err)
	}
	temp := lang.Text(i18n.TempReady)
	if cfg.TempDir != "" {
		temp += "  ·  " + filepath.Dir(cfg.TempDir)
	}
	temp += fmt.Sprintf("  ·  cleanup_stale_temp: %t", cfg.CleanupStaleTemp)
	eventlog.Print(r.details, "CHECK", eventlog.Row(eventlog.OK, lang.Text(i18n.LogTemp), temp))
	info, err := ffmpeg.Resolve(ctx, cfg.FFmpegPath, lang)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	cfg.FFmpegPath = info.Path
	output := cfg.AudioOutput()
	if err != nil {
		if output.TrackIndex != 0 {
			return errors.New(lang.Text(i18n.TrackNeedsFFmpeg))
		}
		if output.Opus != nil {
			return errors.New(lang.Text(i18n.OpusUnavailable))
		}
		warning := i18n.FFmpegWAVOnly
		if output.PassthroughOggOpus {
			warning = i18n.FFmpegDirectOnly
		}
		eventlog.Log(eventlog.Warn, "CHECK", "FFmpeg", lang.Format(warning, err, output.SampleRate()))
	} else {
		r.logFFmpeg(info, lang)
	}
	encoding := fmt.Sprintf("WAV  ·  PCM16 / %d Hz / 1 ch  ·  %g kbps", output.SampleRate(), float64(output.SampleRate()*16)/1000)
	if opus := output.Opus; opus != nil {
		if err := opus.Check(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errors.New(lang.Text(i18n.OpusUnavailable))
		}
		mode := "CBR"
		if opus.VBR {
			mode = "VBR"
		}
		encoding = fmt.Sprintf("Ogg Opus  ·  %d kbps %s / 1 ch", opus.BitrateKbps, mode)
	}
	if output.Opus == nil {
		r.field(lang.Text(i18n.LogEncoding), fmt.Sprintf("WAV  ·  PCM16  ·  %g kHz  ·  %g kbps", float64(output.SampleRate())/1000, float64(output.SampleRate()*16)/1000))
	} else {
		r.field(lang.Text(i18n.LogEncoding), encoding)
	}
	eventlog.Print(r.details, "CHECK", eventlog.Row(eventlog.Info, lang.Text(i18n.LogEncoding), encoding))
	track := fmt.Sprintf("audio_track_index: %d", output.TrackIndex)
	if output.TrackIndex != 0 {
		r.field(lang.Text(i18n.LogTrack), track)
	} else if output.PassthroughOggOpus {
		r.field(lang.Text(i18n.LogTrack), lang.Text(i18n.OpusDirectEnabled))
	}
	eventlog.Print(r.details, "CHECK", eventlog.Row(eventlog.Info, lang.Text(i18n.LogTrack), track+fmt.Sprintf("  ·  passthrough_ogg_opus: %t", output.PassthroughOggOpus)))
	search := lang.Text(i18n.SearchDisabled)
	if cfg.SilenceSearchStartSeconds != 0 {
		search = lang.Format(i18n.SearchRange, cfg.SilenceSearchStartSeconds, cfg.SilenceSearchEndSeconds)
	}
	eventlog.Print(r.details, "LIMIT",
		eventlog.Row(eventlog.Info, lang.Text(i18n.LogUpload), fmt.Sprintf("%d MiB", cfg.MaxUploadMB)),
		eventlog.Row(eventlog.Info, lang.Text(i18n.LogDuration), lang.Format(i18n.Seconds, cfg.MaxDurationSeconds)),
		eventlog.Row(eventlog.Info, lang.Text(i18n.LogSplit), lang.Format(i18n.Seconds, cfg.ChunkSeconds)),
		eventlog.Row(eventlog.Info, lang.Text(i18n.LogSilence), search),
		eventlog.Row(eventlog.Info, lang.Text(i18n.LogPreprocess), lang.Format(i18n.Seconds, cfg.PreprocessTimeoutSeconds)),
		eventlog.Row(eventlog.Info, lang.Text(i18n.LogProcessing), lang.Format(i18n.Seconds, cfg.ProcessingTimeoutSeconds)))
	return nil
}

func checkTempDir(dir string) error {
	f, err := os.CreateTemp(dir, "upload-*")
	if err != nil {
		return err
	}
	_, writeErr := f.Write([]byte{0})
	return errors.Join(writeErr, f.Close(), os.Remove(f.Name()))
}

type logOutputs struct{ terminal, file io.Writer }

// Unlike io.MultiWriter, always attempt both destinations once per batch.
func (w logOutputs) Write(p []byte) (int, error) {
	terminalN, terminalErr := w.terminal.Write(p)
	fileN, fileErr := w.file.Write(p)
	n, err := min(terminalN, fileN), errors.Join(terminalErr, fileErr)
	if n < len(p) && err == nil {
		err = io.ErrShortWrite
	}
	return n, err
}

// Route file errors directly to the original terminal writer, never back into
// the failing writer. A read-only install can still run without disk logging.
func startLogging(cfg config.Config, path string, created, compact bool) (*startupReport, func(error)) {
	lang := cfg.Language
	terminal := log.Writer()
	console := log.New(terminal, "", 0)
	warn := func(err error) {
		eventlog.Print(console, "LOG", eventlog.Row(eventlog.Warn, lang.Text(i18n.LogFiles), lang.Format(i18n.LogProblem, err)))
	}
	dir := filepath.Join(cfg.DataDir, "logs")
	var file *dailylog.Writer
	if cfg.LogToFile {
		var err error
		file, err = dailylog.Open(dir, int(cfg.LogRetentionDays), warn)
		if err != nil {
			warn(err)
		} else {
			log.SetOutput(logOutputs{terminal, file})
		}
	}
	r := &startupReport{details: log.Default()}
	// Neither the shared logger nor the diagnostics logger isolates private text.
	if cfg.ShowTranscription {
		r.transcripts = append(r.transcripts, console)
	}
	if cfg.LogTranscription && file != nil {
		r.transcripts = append(r.transcripts, log.New(file, "", 0))
	}
	if compact {
		var dst io.Writer = io.Discard
		if file != nil {
			dst = file
		}
		r.details = log.New(dst, "", 0)
	}
	configRow := eventlog.Row(eventlog.Info, lang.Text(i18n.LogConfig), path)
	if created {
		configRow.Level = eventlog.OK
		configRow.Text = lang.Format(i18n.CreatedConfig, path)
		if compact {
			eventlog.Print(console, "START", configRow)
		}
	}
	destination := lang.Text(i18n.LogConsoleOnly)
	if file != nil {
		destination = lang.Format(i18n.LogFolder, cfg.LogRetentionDays, dir)
	}
	eventlog.Print(r.details, "START",
		eventlog.Row(eventlog.Info, "Adapter", identity.Name+" "+identity.Version),
		eventlog.Row(eventlog.Info, lang.Text(i18n.LogEnvironment), fmt.Sprintf("%s/%s  ·  %s", runtime.GOOS, runtime.GOARCH, lang)),
		configRow,
		eventlog.Row(eventlog.Info, lang.Text(i18n.LogFiles), destination))
	if file == nil {
		return r, func(error) {}
	}
	return r, func(runErr error) {
		log.SetOutput(terminal)
		if runErr != nil {
			// main prints the fatal error on the console after this file closes.
			logFailure(log.New(file, "", 0), runErr)
		}
		if err := file.Close(); err != nil {
			warn(err)
		}
	}
}

func (r *startupReport) logRequestLimits(cfg config.Config) {
	lang := cfg.Language
	r.field(lang.Text(i18n.LogCapacity), lang.Format(i18n.Capacity, cfg.MaxConcurrentRequests, cfg.MaxQueuedRequests, cfg.MaxParallelChunks))
	queue := lang.Text(i18n.QueueOff)
	if cfg.MaxQueuedRequests > 0 {
		queue = lang.Format(i18n.QueueLimits, cfg.MaxQueuedRequests, cfg.QueueTimeoutSeconds)
	}
	eventlog.Print(r.details, "LIMIT",
		eventlog.Row(eventlog.Info, lang.Text(i18n.LogRequests), lang.Format(i18n.ParallelLimit, cfg.MaxConcurrentRequests)),
		eventlog.Row(eventlog.Info, lang.Text(i18n.LogQueue), queue),
		eventlog.Row(eventlog.Info, lang.Text(i18n.LogChunks), lang.Format(i18n.ParallelLimit, cfg.MaxParallelChunks)),
		eventlog.Row(eventlog.Info, lang.Text(i18n.LogTimeout), lang.Format(i18n.Seconds, cfg.UpstreamTimeoutSeconds)),
		eventlog.Row(eventlog.Info, lang.Text(i18n.LogRetries), lang.Format(i18n.RetryLimit, cfg.MaxRetries)))
}

func (r *startupReport) startUsage(cfg config.Config) *usage.Session {
	lang := cfg.Language
	if !cfg.LogRequests {
		r.setting(eventlog.Stats, lang.Text(i18n.LogStats), lang.Text(i18n.StatsOff))
		return nil
	}
	r.setting(eventlog.Stats, lang.Text(i18n.LogRate), lang.Format(i18n.Rate, cfg.PriceCNYPerHour))
	s := usage.New(log.Default(), cfg.PriceCNYPerHour, lang)
	if cfg.PersistStats {
		path := filepath.Join(cfg.DataDir, "stats.json")
		if err := s.EnablePersistence(path); err != nil {
			eventlog.Log(eventlog.Warn, eventlog.Stats, lang.Text(i18n.LogStats), lang.Format(i18n.StatsProblem, path))
		} else {
			eventlog.Print(r.details, eventlog.Stats, s.StartupLines(false)...)
			r.fields = append(r.fields, s.StartupLines(true)...)
		}
	} else {
		r.setting(eventlog.Stats, lang.Text(i18n.LogStats), lang.Text(i18n.StatsMemory))
	}
	return s
}
