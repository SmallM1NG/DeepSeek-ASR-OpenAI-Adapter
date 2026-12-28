package usage

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"deepseek-asr-openai-adapter/internal/eventlog"
	"deepseek-asr-openai-adapter/internal/i18n"
	"deepseek-asr-openai-adapter/internal/identity"
)

func persistentSession(t *testing.T, path string, rate float64, lang i18n.Language) (*Session, *bytes.Buffer) {
	t.Helper()
	var output bytes.Buffer
	s := New(log.New(&output, "", 0), rate, lang)
	if err := s.EnablePersistence(path); err != nil {
		t.Fatal(err)
	}
	eventlog.Print(s.log, eventlog.Stats, s.StartupLines(false)...)
	return s, &output
}

func TestPersistenceRestartsAndRateChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "stats.json")
	first, _ := persistentSession(t, path, 0.39, i18n.Chinese)
	if initial, err := readSnapshot(path); err != nil || initial != (snapshot{Version: identity.Version}) {
		t.Fatalf("initial stats: %+v, %v", initial, err)
	}
	_, req := first.Begin(context.Background())
	req.started = time.Now().Add(-2 * time.Second)
	req.Uploaded(1234, "WAV")
	req.Prepared(5*time.Second, 3, time.Millisecond)
	req.Confirm(1, 1300*time.Millisecond, time.Second)
	req.Confirm(2, 100*time.Millisecond, time.Second)
	req.Finish(502, "upstream_error")

	second, output := persistentSession(t, path, 0.78, i18n.Chinese)
	if rows := second.StartupLines(true); len(rows) != 1 || !strings.Contains(rows[0].Text, "失败 1") || !strings.Contains(rows[0].Text, "¥0.000325") {
		t.Fatalf("unexpected compact history: %v", rows)
	}
	if second.total != (totals{}) || second.previous.Elapsed != first.total.elapsed || first.total.elapsed < 2*time.Second {
		t.Fatalf("incorrect session or restored elapsed time: %+v, %+v", second.total, second.previous)
	}
	for _, want := range []string{"[STATS]  历史累计    成功 0 / 失败 1", "音频 1.4 秒", "[STATS]  历史明细    总耗时", "计费 3 秒", "预估 ¥0.000325"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("missing %q at startup: %s", want, output)
		}
	}
	_, req = second.Begin(context.Background())
	req.Confirm(1, time.Second, time.Millisecond)
	req.Finish(200, "")
	for _, want := range []string{"[STATS]  会话累计    成功 1  ·  平均", "[STATS]  历史累计    成功 1 / 失败 1", "音频 2.4 秒", "预估 ¥0.000542"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("missing %q after Finish: %s", want, output)
		}
	}
	third, _ := persistentSession(t, path, 0, i18n.English)
	h := third.previous
	if h.Success != 1 || h.Failed != 1 || h.Elapsed != first.total.elapsed+second.total.elapsed ||
		h.Audio != 2400*time.Millisecond || h.Seconds != 4 || math.Abs(h.Cost-(3*0.39+0.78)/3600) > 1e-15 {
		t.Fatalf("bad totals or historical cost repriced: %+v", h)
	}

	// Only the adapter version and numeric aggregates may be retained.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["version"] != identity.Version {
		t.Fatalf("unexpected adapter version: %v", fields["version"])
	}
	delete(fields, "version")
	for _, key := range []string{"success", "failed", "elapsed_ns", "audio_ns", "billable_seconds", "estimated_cost_cny"} {
		if _, ok := fields[key].(float64); !ok {
			t.Errorf("missing numeric aggregate: %s", key)
		}
		delete(fields, key)
	}
	if len(fields) != 0 {
		t.Fatal("unexpected fields persisted")
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("unsafe stats permissions: %v, %v", info, err)
		}
	}
}

const versionField = `"version":"` + identity.Version + `"`
const validStats = `{` + versionField + `,"success":1,"failed":0,"elapsed_ns":1,"audio_ns":1,"billable_seconds":1,"estimated_cost_cny":0.1}`

func TestExistingStatsStartupChecks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "stats.json")
	if err := os.WriteFile(path, []byte(validStats), 0o600); err != nil {
		t.Fatal(err)
	}
	persistentSession(t, path, 0.39, i18n.English)
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatalf("probe file not removed: %v, %v", files, err)
	}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		if err := New(log.Default(), 0, i18n.English).EnablePersistence(path); err == nil {
			t.Error("accepted unwritable stats directory")
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(path, 0o600)
	if err := New(log.Default(), 0, i18n.English).EnablePersistence(path); err == nil {
		t.Error("accepted read-only stats file")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != validStats {
		t.Fatalf("startup rewrote existing stats: %v", err)
	}
}

func TestDataDirLinkRejected(t *testing.T) {
	target := t.TempDir()
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.Symlink(target, dir); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := New(log.Default(), 0, i18n.English).EnablePersistence(filepath.Join(dir, "stats.json")); err == nil {
		t.Fatal("accepted linked data directory")
	}
	if files, err := os.ReadDir(target); err != nil || len(files) != 0 {
		t.Fatalf("link target changed: %v, %v", files, err)
	}
}

func TestInvalidStatsPreserved(t *testing.T) {
	const good = validStats
	for name, data := range map[string]string{
		"empty":           "",
		"truncated":       `{` + versionField + `,`,
		"incomplete":      `{` + versionField + `}`,
		"trailing":        good + "{}",
		"unknown":         strings.Replace(good, "{", `{"private-marker":"secret",`, 1),
		"numeric version": strings.Replace(good, versionField, `"version":1`, 1),
		"quoted number":   strings.Replace(good, versionField, `"version":"1"`, 1),
		"missing version": strings.Replace(good, versionField+`,`, "", 1),
		"null version":    strings.Replace(good, versionField, `"version":null`, 1),
		"bad version":     strings.Replace(good, versionField, `"version":"v0.invalid"`, 1),
		"null":            strings.Replace(good, `"failed":0`, `"failed":null`, 1),
		"negative":        strings.Replace(good, `"failed":0`, `"failed":-1`, 1),
		"overflow":        strings.Replace(good, `"failed":0`, `"failed":9223372036854775807`, 1),
		"cost":            strings.Replace(good, `"estimated_cost_cny":0.1`, `"estimated_cost_cny":1e999`, 1),
		"audio":           strings.Replace(good, `"audio_ns":1`, `"audio_ns":2000000000`, 1),
		"large":           good + strings.Repeat(" ", 4096),
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "private-marker.json")
			if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			s := New(log.New(&output, "", 0), 0.39, i18n.English)
			if err := s.EnablePersistence(path); err == nil || strings.Contains(err.Error(), "private-marker") {
				t.Errorf("expected safe startup error, got %v", err)
			}
			_, req := s.Begin(context.Background())
			req.Finish(200, "")
			if s.total.success != 1 || s.statsPath != "" || strings.Contains(output.String(), "private-marker") {
				t.Fatal("did not safely fall back to memory")
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != data {
				t.Fatalf("invalid file not preserved: %v", err)
			}
		})
	}
}

func TestSaveFailureAndRecovery(t *testing.T) {
	for _, tc := range []struct {
		lang           i18n.Language
		title, warning string
	}{
		{i18n.English, "All time", "Save failed"},
		{i18n.Chinese, "历史累计", "保存失败"},
		{i18n.Japanese, "通算", "保存に失敗"},
		{i18n.Korean, "전체 누적", "저장 실패"},
		{i18n.Russian, "Всего", "Сбой записи"},
	} {
		t.Run(string(tc.lang), func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "private-marker.json")
			s, output := persistentSession(t, path, 0.39, tc.lang)
			// A directory in the way forces the final rename to fail on both
			// Windows and Linux, even when the tests run as root.
			if err := os.Rename(path, path+".bak"); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
			_, req := s.Begin(context.Background())
			req.Confirm(1, time.Second, time.Millisecond)
			req.Finish(502, "upstream_error")
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
				t.Fatalf("unexpected files after failed rename: %v, %v", entries, err)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(path+".bak", path); err != nil {
				t.Fatal(err)
			}
			_, req = s.Begin(context.Background())
			req.Finish(200, "")
			h, err := readSnapshot(path)
			if err != nil || h.Success != 1 || h.Failed != 1 || h.Seconds != 1 || h.Audio != time.Second || h.Cost != s.cost(1) {
				t.Fatalf("missing totals after recovery: %+v, %v", h, err)
			}
			got := output.String()
			if strings.Count(got, tc.title) != 3 || strings.Count(got, tc.warning) != 1 || strings.Contains(got, "%!") || strings.Contains(got, "private-marker") {
				t.Errorf("unexpected history report: %s", got)
			}
			for _, line := range strings.Split(got, "\n") {
				if strings.Contains(line, tc.warning) && !strings.Contains(line, "WARN   [STATS]") {
					t.Errorf("missing scope on save warning: %s", line)
				}
			}
		})
	}
}

func TestConcurrentPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stats.json")
	s, _ := persistentSession(t, path, 0.39, i18n.English)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, req := s.Begin(context.Background())
			req.Confirm(1, 1200*time.Millisecond, time.Millisecond)
			if i%2 == 0 {
				req.Finish(200, "")
			} else {
				req.Finish(502, "upstream_error")
			}
		}()
	}
	wg.Wait()
	h, err := readSnapshot(path)
	if err != nil || h.Success != 10 || h.Failed != 10 || h.Seconds != 40 || h.Audio != 24*time.Second || h.Elapsed != s.total.elapsed || h.Cost != s.cost(40) {
		t.Fatalf("concurrent update lost: %+v, %v", h, err)
	}
}
