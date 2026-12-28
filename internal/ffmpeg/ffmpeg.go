// Package ffmpeg selects and verifies the decoder once at startup.
package ffmpeg

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"deepseek-asr-openai-adapter/internal/eventlog"
	"deepseek-asr-openai-adapter/internal/i18n"
)

const liteName = "ffmpeg-lite.exe"

type Info struct {
	Path    string
	Version string
	Build   i18n.Message
	Source  i18n.Message
}

// Resolve uses the running program's directory, not the working directory or
// the directory of a config selected with -config.
func Resolve(ctx context.Context, configured string, lang i18n.Language) (Info, error) {
	var dir string
	if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	return resolve(ctx, configured, dir, lang)
}

func executableName() string {
	if runtime.GOOS == "windows" {
		return "ffmpeg.exe"
	}
	return "ffmpeg"
}

func resolve(ctx context.Context, configured, dir string, lang i18n.Language) (Info, error) {
	name := executableName()
	var candidates []Info
	addDir := func(path string, source i18n.Message) {
		candidates = append(candidates, Info{Source: source, Path: filepath.Join(path, name)})
		if runtime.GOOS == "windows" {
			candidates = append(candidates, Info{Source: source, Path: filepath.Join(path, liteName)})
		}
	}
	if configured != "" {
		if stat, err := os.Stat(configured); err == nil && stat.IsDir() {
			addDir(configured, i18n.FFmpegConfigured)
		} else {
			candidates = append(candidates, Info{Source: i18n.FFmpegConfigured, Path: configured})
		}
	}
	configuredCount := len(candidates)
	if dir != "" {
		addDir(dir, i18n.FFmpegAdjacent)
	}
	// Avoid Windows' implicit current-directory lookup. A broken executable
	// in an earlier PATH directory should not hide a working one later on.
	for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(entry) {
			addDir(entry, i18n.FFmpegSystem)
		}
	}
	seen := make(map[string]bool)
	for i, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return Info{}, err
		}
		key := filepath.Clean(candidate.Path)
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		stat, err := os.Stat(candidate.Path)
		if err != nil || !stat.Mode().IsRegular() {
			if i+1 == configuredCount {
				eventlog.Log(eventlog.Warn, "CHECK", "FFmpeg", lang.Format(i18n.FFmpegBadPath, configured))
			}
			continue
		}
		configuredCount = 0 // A failed probe already reports the configured file.
		err = candidate.probe(ctx, lang)
		if err == nil {
			return candidate, nil
		}
		if ctx.Err() != nil {
			return Info{}, ctx.Err()
		}
		eventlog.Log(eventlog.Warn, "CHECK", "FFmpeg", lang.Format(i18n.FFmpegProbeFailed, lang.Text(candidate.Source), candidate.Path, err))
	}
	return Info{}, errors.New(lang.Text(i18n.FFmpegNotFound))
}

// Keep enough of -version for the configuration line, but never log raw output.
type banner []byte

func (b *banner) Write(p []byte) (int, error) {
	*b = append(*b, p[:min(len(p), 4096-len(*b))]...)
	return len(p), nil
}

func (b banner) build(path, version string) i18n.Message {
	if strings.Contains(strings.ToLower(version), "-full_build") {
		return i18n.FFmpegFull
	}
	// The Lite artifact is named ffmpeg.exe before packaging. Its version has
	// no suffix, so also recognize the audio-only profile from ci/ffmpeg/build.sh.
	_, config, _ := strings.Cut(string(b), "\nconfiguration:")
	line, _, _ := strings.Cut(config, "\n")
	flags := strings.Fields(strings.ReplaceAll(line, "'", ""))
	if slices.Contains(flags, "--disable-everything") && slices.Contains(flags, "--disable-network") &&
		slices.Contains(flags, "--enable-encoder=pcm_s16le,libopus") && slices.Contains(flags, "--enable-muxer=pcm_s16le,ogg") {
		return i18n.FFmpegLite
	}
	if strings.EqualFold(filepath.Base(path), liteName) {
		return i18n.FFmpegLite
	}
	// Other distributors can also use the plain ffmpeg name for reduced builds.
	return i18n.FFmpegOther
}

var versionPattern = regexp.MustCompile(`^ffmpeg version ([A-Za-z0-9._+~-]{1,128})(?:\s|$)`)

func (info *Info) probe(ctx context.Context, lang i18n.Language) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, info.Path, "-version")
	cmd.WaitDelay = time.Second
	var out banner
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return errors.New(lang.Text(i18n.FFmpegTimeout))
		}
		return errors.New(lang.Text(i18n.FFmpegCannotRun))
	}
	match := versionPattern.FindSubmatch(out)
	if match == nil {
		return errors.New(lang.Text(i18n.FFmpegUnknownVersion))
	}
	info.Version = string(match[1])
	info.Build = out.build(info.Path, info.Version)
	return nil
}
