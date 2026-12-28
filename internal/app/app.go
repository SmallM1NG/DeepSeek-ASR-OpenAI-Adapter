// SPDX-License-Identifier: GPL-3.0-only

// Package app handles the adapter CLI and server lifecycle.
package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	"deepseek-asr-openai-adapter/internal/config"
	"deepseek-asr-openai-adapter/internal/deepseek"
	"deepseek-asr-openai-adapter/internal/eventlog"
	"deepseek-asr-openai-adapter/internal/i18n"
	"deepseek-asr-openai-adapter/internal/identity"
	"deepseek-asr-openai-adapter/internal/openai"
	"deepseek-asr-openai-adapter/internal/scratch"
	"deepseek-asr-openai-adapter/internal/transcription"
	"deepseek-asr-openai-adapter/internal/usage"
)

// Run executes the command and returns its process exit status.
func Run(args []string) int {
	// Each event supplies its own timestamp, including every line of a batch.
	log.SetFlags(0)
	terminal, restore := eventlog.Terminal(os.Stderr)
	defer restore()
	log.SetOutput(terminal)
	if err := command(args, os.Stdout); err != nil {
		logFailure(log.Default(), err)
		return 1
	}
	return 0
}

type options struct {
	path, listen    string
	check, checkKey bool
}

func command(args []string, out io.Writer) error {
	flags := flag.NewFlagSet(identity.Slug, flag.ContinueOnError)
	// Parse --config before rendering help, regardless of flag order. Don't
	// echo arbitrary command-line arguments (they may include credentials).
	flags.SetOutput(io.Discard)
	var opt options
	flags.StringVar(&opt.path, "config", defaultConfigPath(), "")
	flags.StringVar(&opt.listen, "listen", "", "")
	showVersion := flags.Bool("version", false, "")
	flags.BoolVar(&opt.check, "check", false, "")
	flags.BoolVar(&opt.checkKey, "check-key", false, "")
	var help bool
	flags.BoolVar(&help, "help", false, "")
	flags.BoolVar(&help, "h", false, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || (opt.check && opt.checkKey) {
		cfg, _ := config.Load(opt.path)
		return errors.New(cfg.Language.Text(i18n.HelpInvalid))
	}
	if help {
		cfg, _ := config.Load(opt.path) // Help is available even without a valid config.
		lang := cfg.Language
		fmt.Fprintln(out, lang.Format(i18n.HelpUsage, filepath.Base(os.Args[0])))
		fmt.Fprintln(out, "  --config <path>  "+lang.Text(i18n.HelpConfig))
		fmt.Fprintln(out, "  --listen <addr>  "+lang.Text(i18n.HelpListen))
		fmt.Fprintln(out, "  --check          "+lang.Text(i18n.HelpCheck))
		fmt.Fprintln(out, "  --check-key      "+lang.Text(i18n.HelpKey))
		fmt.Fprintln(out, "  --version        "+lang.Text(i18n.HelpVersion))
		fmt.Fprintln(out, "  -h, --help       "+lang.Text(i18n.HelpShow))
		return nil
	}
	if *showVersion {
		fmt.Fprintln(out, identity.Version)
		return nil
	}
	return run(opt)
}

func defaultConfigPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "config.yaml"
	}
	return configPathFor(exe)
}

func configPathFor(exe string) string {
	sibling := filepath.Join(filepath.Dir(exe), "config.yaml")
	if _, err := os.Lstat(sibling); errors.Is(err, os.ErrNotExist) {
		if _, err := os.Lstat("config.yaml"); !errors.Is(err, os.ErrNotExist) {
			return "config.yaml"
		}
	}
	return sibling
}

func (r *startupReport) newHandler(cfg config.Config, session *usage.Session) http.Handler {
	client := deepseek.New(time.Duration(cfg.UpstreamTimeoutSeconds) * time.Second)
	transcriber := transcription.New(cfg, client.Transcribe)
	return openai.NewWithSession(cfg, transcriber.Transcribe, deepseek.New(keyCheckTimeout).CheckKey, session, r.transcripts...)
}

func run(opt options) (runErr error) {
	var created bool
	if !opt.checkKey {
		var err error
		created, err = config.Ensure(opt.path)
		if err != nil {
			return fmt.Errorf(i18n.English.Text(i18n.ConfigProblem), opt.path, err)
		}
	}
	cfg, err := config.LoadWithListen(opt.path, opt.listen)
	lang := cfg.Language
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf(lang.Text(i18n.ConfigMissing), opt.path)
		}
		return fmt.Errorf(lang.Text(i18n.ConfigProblem), opt.path, err)
	}
	if opt.checkKey {
		key := cfg.Auth.DeepSeekAPIKey
		if cfg.Auth.Mode == "passthrough" {
			key, err = readKey(lang)
			if err != nil {
				return err
			}
		}
		return verifyKey(context.Background(), key, lang)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	console := log.Writer()
	compact := !opt.check && eventlog.Interactive(console)
	report, finishLog := startLogging(cfg, opt.path, created, compact)
	defer func() { finishLog(runErr) }()

	ln, err := checkListener(ctx, cfg)
	if err != nil {
		return err
	}
	defer ln.Close()
	report.logAccess(cfg, ln.Addr(), opt.check)
	// Hold the instance lock across all uploads, decoder calls and spool reads.
	workspace, err := scratch.Open(cfg.TempDir, cfg.CleanupStaleTemp)
	if err != nil {
		return fmt.Errorf(lang.Text(i18n.TempFailed), err)
	}
	defer func() {
		if workspace.Close() != nil {
			eventlog.Log(eventlog.Warn, "STOP", lang.Text(i18n.LogTemp), lang.Text(i18n.TempCloseFailed))
		}
	}()
	cfg.TempDir = workspace.Dir
	if workspace.Cleaned > 0 {
		eventlog.Log(eventlog.OK, "CHECK", lang.Text(i18n.LogTemp), lang.Format(i18n.TempCleaned, workspace.Cleaned))
	}
	if workspace.Skipped > 0 {
		eventlog.Log(eventlog.Warn, "CHECK", lang.Text(i18n.LogTemp), lang.Format(i18n.TempSkipped, workspace.Skipped))
	}
	if err := report.checkAudio(ctx, &cfg); err != nil {
		return err
	}
	report.logRequestLimits(cfg)
	session := report.startUsage(cfg)

	if opt.check {
		eventlog.Log(eventlog.OK, "CHECK", lang.Text(i18n.LogChecks), lang.Text(i18n.CheckReady))
		return nil
	}
	serving := lang.Format(i18n.Serving, ln.Addr())
	eventlog.Print(report.details, "READY", eventlog.Row(eventlog.OK, lang.Text(i18n.LogServer), serving))
	if compact {
		eventlog.Summary(console, identity.Name, identity.Version, runtime.GOOS+"/"+runtime.GOARCH, serving, report.fields...)
	}
	return serve(ctx, cfg, ln, report.newHandler(cfg, session))
}

func serve(ctx context.Context, cfg config.Config, ln net.Listener, handler http.Handler) error {
	return serveWithGrace(ctx, cfg, ln, handler, 10*time.Second)
}

func serveWithGrace(ctx context.Context, cfg config.Config, ln net.Listener, handler http.Handler, gracePeriod time.Duration) error {
	lang := cfg.Language
	// net/http starts the body read deadline before the handler enters the queue.
	var wait time.Duration
	if cfg.MaxQueuedRequests > 0 {
		wait = time.Duration(cfg.QueueTimeoutSeconds) * time.Second
	}
	// A stop signal starts graceful drain, not request cancellation.
	requests, cancelRequests := context.WithCancel(context.Background())
	var connections sync.WaitGroup
	srv := &http.Server{
		BaseContext: func(net.Listener) context.Context { return requests },
		ConnState: func(_ net.Conn, state http.ConnState) {
			switch state {
			case http.StateNew:
				connections.Add(1)
			case http.StateClosed, http.StateHijacked:
				connections.Done()
			}
		},
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5*time.Minute + wait,
		IdleTimeout:       time.Minute,
		// net/http starts this deadline before queueing and reading the body.
		WriteTimeout:   cfg.ProcessingTimeout() + 10*time.Minute + wait,
		MaxHeaderBytes: 64 << 10,
	}
	if cfg.Auth.Mode == "fixed" && cfg.Auth.CheckOnStart {
		go func() {
			if err := verifyKey(ctx, cfg.Auth.DeepSeekAPIKey, lang); err != nil && ctx.Err() == nil {
				eventlog.Log(eventlog.Warn, "AUTH", lang.Text(i18n.LogKey), lang.Format(i18n.StartupWarning, err))
			}
		}()
	}
	stopped := make(chan error, 1)
	go func() { stopped <- srv.Serve(ln) }()
	var err error
	select {
	case err = <-stopped:
		_ = srv.Close()
	case <-ctx.Done():
		eventlog.Log(eventlog.Info, "STOP", lang.Text(i18n.LogServer), lang.Text(i18n.Stopping))
		grace, cancel := context.WithTimeout(context.Background(), gracePeriod)
		if srv.Shutdown(grace) != nil {
			err = srv.Close()
		}
		cancel()
		<-stopped
	}
	// Close alone may not cancel requests with unread bodies. Serve has
	// stopped adding connections (StateNew), so we can now wait for handler
	// cleanup before releasing the workspace lease.
	cancelRequests()
	connections.Wait()
	return err
}
