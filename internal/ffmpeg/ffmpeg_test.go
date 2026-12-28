package ffmpeg

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"deepseek-asr-openai-adapter/internal/i18n"
)

// Use this test executable to exercise the real -version subprocess without
// requiring FFmpeg on the developer's PATH.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "-version" {
		if os.Getenv("TEST_FFMPEG_BANNER") == "slow" {
			time.Sleep(10 * time.Second)
		}
		fmt.Println(os.Getenv("TEST_FFMPEG_BANNER"))
		return
	}
	os.Exit(m.Run())
}

func TestProbe(t *testing.T) {
	// The child is a copy of this test binary. Don't count the race
	// detector's artificial exit delay against the FFmpeg probe timeout.
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_FFMPEG_BANNER", "ffmpeg version 9.1-full_build-www.gyan.dev Copyright (c) ...")
	info, err := Resolve(context.Background(), exe, i18n.English)
	want := Info{Path: exe, Version: "9.1-full_build-www.gyan.dev", Build: i18n.FFmpegFull, Source: i18n.FFmpegConfigured}
	if err != nil || info != want {
		t.Fatalf("probe: %+v, %v", info, err)
	}
	// The original Lite artifact has no build suffix and its audio options occur
	// well beyond the version line. Detect it even under a different filename.
	t.Setenv("TEST_FFMPEG_BANNER", "ffmpeg version 9.1 Copyright (c) ...\r\nbuilt with gcc\r\nconfiguration: "+
		strings.Repeat("--flag ", 50)+"--disable-everything --disable-network --enable-encoder='pcm_s16le,libopus' --enable-muxer='pcm_s16le,ogg'")
	info, err = Resolve(context.Background(), exe, i18n.English)
	if err != nil || info.Version != "9.1" || info.Build != i18n.FFmpegLite {
		t.Fatalf("Lite probe: %+v, %v", info, err)
	}
	t.Setenv("TEST_FFMPEG_BANNER", "ffmpeg version secret\x1b[31m")
	invalid := Info{Path: exe}
	if err := invalid.probe(context.Background(), i18n.English); err == nil || strings.Contains(err.Error(), "secret") || invalid.Version != "" || invalid.Build != 0 {
		t.Fatalf("unexpected banner accepted or exposed: %+v, %v", invalid, err)
	}
	t.Setenv("TEST_FFMPEG_BANNER", "slow")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if info, err := Resolve(ctx, exe, i18n.English); err == nil || info.Path != "" || ctx.Err() == nil {
		t.Fatalf("probe did not honor deadline: %+v, %v", info, err)
	}
}

func TestBuildLabel(t *testing.T) {
	for _, tc := range []struct {
		path, version string
		want          i18n.Message
	}{
		{"FFmpeg-Lite.EXE", "9.1", i18n.FFmpegLite},
		{"ffmpeg-lite.exe", "9.1-full_build-www.gyan.dev", i18n.FFmpegFull},
		{"ffmpeg.exe", "8.0.1-full_build", i18n.FFmpegFull},
		{"ffmpeg.exe", "9.1-essentials_build-www.gyan.dev", i18n.FFmpegOther},
		{filepath.Join("ffmpeg-lite", "ffmpeg"), "9.1", i18n.FFmpegOther},
	} {
		out := banner("ffmpeg version " + tc.version + "\nconfiguration: --enable-small --disable-network")
		if got := out.build(tc.path, tc.version); got != tc.want {
			t.Errorf("%s %s: got %q, want %q", tc.path, tc.version, i18n.English.Text(got), i18n.English.Text(tc.want))
		}
	}
}

func TestWindowsLitePriority(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows package names")
	}
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	t.Setenv("TEST_FFMPEG_BANNER", "ffmpeg version 9.1")
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	full, lite := filepath.Join(dir, "ffmpeg.exe"), filepath.Join(dir, "ffmpeg-lite.exe")
	check := func(configured, adjacent, want string) {
		t.Helper()
		info, err := resolve(context.Background(), configured, adjacent, i18n.English)
		if err != nil || info.Path != want {
			t.Fatalf("got %q, %v; want %q", info.Path, err, want)
		}
		if want == lite && (info.Build != i18n.FFmpegLite || info.Version != "9.1") {
			t.Fatalf("missing Lite label or version: %+v", info)
		}
	}
	if err := os.WriteFile(lite, fixture, 0700); err != nil {
		t.Fatal(err)
	}
	check("", dir, lite)
	check(dir, "", lite)
	check("", "", lite)
	if err := os.WriteFile(full, fixture, 0700); err != nil {
		t.Fatal(err)
	}
	check("", dir, full)
	check(dir, "", full)
	check(lite, dir, lite)
	if err := os.WriteFile(full, []byte("broken"), 0700); err != nil {
		t.Fatal(err)
	}
	check("", dir, lite)
}

func TestSearchOrder(t *testing.T) {
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	install := func(data []byte) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), executableName())
		if err := os.WriteFile(path, data, 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	configured, local, system := install(fixture), install(fixture), install(fixture)
	broken := install([]byte("not an executable"))
	empty := t.TempDir()
	missing := filepath.Join(empty, executableName())
	var output bytes.Buffer
	flags := log.Flags()
	log.SetFlags(0)
	defer log.SetFlags(flags)
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	t.Setenv("TEST_FFMPEG_BANNER", "ffmpeg version 9.1")
	for _, tc := range []struct {
		name, configured, adjacent, path, want, source string
		warn                                           bool
	}{
		{"configured wins", configured, local, system, configured, "指定路径", false},
		{"configured directory", filepath.Dir(configured), local, system, configured, "指定路径", false},
		{"missing configured", missing, local, system, local, "主程序同目录", true},
		{"broken configured", broken, local, system, local, "主程序同目录", true},
		{"adjacent wins", "", local, system, local, "主程序同目录", false},
		{"system fallback", "", missing, system, system, "系统 PATH", false},
		{"broken adjacent", "", broken, system, system, "系统 PATH", true},
		{"all missing", missing, missing, missing, "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output.Reset()
			t.Setenv("PATH", filepath.Dir(tc.path))
			got, err := resolve(context.Background(), tc.configured, filepath.Dir(tc.adjacent), i18n.Chinese)
			if (err != nil) != (tc.want == "") || got.Path != tc.want || i18n.Chinese.Text(got.Source) != tc.source {
				t.Fatalf("got %+v, %v; want %s (%s); diagnostics: %s", got, err, tc.want, tc.source, output.String())
			}
			if strings.Contains(output.String(), "WARN   [CHECK]  FFmpeg") != tc.warn {
				t.Fatalf("unexpected diagnostics: %q", output.String())
			}
		})
	}
}
