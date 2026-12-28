package eventlog

import (
	"bytes"
	"log"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSummary(t *testing.T) {
	var plain, tty bytes.Buffer
	rows := []Line{Row(Info, "鉴权方式", "fixed"), Row(Info, "FFmpeg", "v1\n\x1b[2J"), Row(Info, "同時リクエスト", "2")}
	const serving = "http://127.0.0.1:8000/v1  ·  Ctrl+C 停止"
	Summary(&plain, "Adapter", "v1", "windows/amd64", serving, rows...)
	Summary(colorWriter{&tty}, "Adapter", "v1", "windows/amd64", serving, rows...)
	if strings.Contains(plain.String(), "\x1b") || !strings.Contains(plain.String(), `v1\n\x1b[2J`) || !strings.Contains(tty.String(), "\x1b[1;36mhttp://") {
		t.Fatalf("unexpected styles or unsafe values: %q / %q", plain.String(), tty.String())
	}
	if stripped := regexp.MustCompile(`\x1b\[[0-9;]+m`).ReplaceAllString(tty.String(), ""); stripped != plain.String() {
		t.Fatalf("styles changed the panel layout: %q", stripped)
	}
	for _, row := range codecLink {
		if !strings.Contains(tty.String(), "\x1b[38;2;255;255;255m"+row+"\x1b[0m") {
			t.Errorf("expected a white speech API icon row: %q", row)
		}
	}
	if !strings.Contains(tty.String(), "\x1b[38;2;91;148;255m"+logos[0][0]) || !strings.Contains(tty.String(), "\x1b[38;2;48;200;158m"+logos[0][1]) {
		t.Error("the two logos must retain their original colors")
	}
	rule := strings.Repeat("=", 80) + "\n"
	if !strings.HasPrefix(plain.String(), rule) || !strings.HasSuffix(plain.String(), rule) || strings.Count(plain.String(), rule) != 2 {
		t.Fatalf("missing or misplaced dividers: %s", plain.String())
	}
	if !strings.Contains(plain.String(), "\nAdapter  v1  ·  windows/amd64\n\n  [READY]") {
		t.Fatalf("expected a flush-left title and build information: %s", plain.String())
	}
	for _, text := range []string{"http://", "fixed", `v1\n`, "2\n"} {
		prefix, _, found := strings.Cut(plain.String(), text)
		if !found || cells(prefix[strings.LastIndexByte(prefix, '\n')+1:]) != 18 {
			t.Fatalf("misaligned %q: %s", text, plain.String())
		}
	}
}

func TestSummaryGroupsAndWrapsFields(t *testing.T) {
	var out bytes.Buffer
	Summary(&out, "Adapter", "v1", "windows/amd64", "http://localhost/v1  ·  Ctrl+C: stop",
		Row(Info, "Auth", "local").In("AUTH"),
		Row(Info, "Audio", "WAV"),
		Row(Info, "Rate", "CNY 0.39 per hour").In(Stats),
		Row(Info, "All time", "1234 OK / 42 failed  ·  avg 381 ms  ·  audio 01:02:03  ·  est. CNY 0.4682").In(Stats))
	got := out.String()
	if !strings.Contains(got, "local\n\n  Audio") || !strings.Contains(got, "WAV\n\n  Rate") ||
		!strings.Contains(got, "hour\n  All time") || !strings.Contains(got, "\n            avg 381 ms") {
		t.Fatalf("unexpected grouping or continuation: %s", got)
	}
	for _, line := range strings.Split(got, "\n") {
		if cells(line) > 80 {
			t.Errorf("line exceeds panel width: %q", line)
		}
	}
}

func TestCodecLinkRowWidths(t *testing.T) {
	for width, link := range map[int][]string{18: codecLink, 13: mediumCodecLink, 9: smallCodecLink, 7: narrowCodecLink, 3: tinyCodecLink} {
		for i, row := range link {
			if got := cells(row); got != width {
				t.Errorf("speech API icon row %d: got %d cells, want %d: %q", i, got, width, row)
			}
		}
	}
}

func TestSideBySideLogos(t *testing.T) {
	for width := 1; width <= 80; width++ {
		var out strings.Builder
		writeLogos(&out, width, func(_, s string) string { return s })
		if width < 34 {
			if out.Len() != 0 {
				t.Fatalf("width %d: art would wrap", width)
			}
			continue
		}
		art, leftWidth, rightWidth := logos, 27, 21
		if width < 64 {
			art, leftWidth, rightWidth = smallLogos, 17, 13
		}
		link := codecLink
		switch {
		case width < 38:
			link = tinyCodecLink
		case width < 42:
			link = narrowCodecLink
		case width < 46:
			link = smallCodecLink
		case width < 71:
			link = mediumCodecLink
		}
		lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
		if len(lines) != len(art) {
			t.Fatalf("width %d: got %d rows", width, len(lines))
		}
		for i, line := range lines {
			indent, rest, leftOK := strings.Cut(line, art[i][0])
			middle, rightOK := strings.CutSuffix(rest, art[i][1])
			if cells(line) > width || !leftOK || !rightOK || strings.TrimSpace(indent) != "" {
				t.Fatalf("width %d: broken logo row %q", width, line)
			}
			want := ""
			if j := i - (len(art)-len(link))/2; j >= 0 && j < len(link) {
				want = strings.TrimSpace(link[j])
				before, _, found := strings.Cut(middle, link[j])
				if !found {
					t.Fatalf("width %d: incomplete speech API icon row %q", width, line)
				}
				// Double the measured centers so half-cell offsets stay exact.
				left := 2*cells(indent) + leftWidth
				center := 2*cells(indent+art[i][0]+before) + cells(link[j])
				right := 2*(cells(line)-cells(art[i][1])) + rightWidth
				if center < width-1 || center > width+1 || center-left != right-center {
					t.Errorf("width %d: uneven centers (half-cells): %d, %d, %d", width, left, center, right)
				}
			}
			if strings.TrimSpace(middle) != want || !strings.HasPrefix(middle, " ") || !strings.HasSuffix(middle, " ") {
				t.Errorf("width %d: missing or crowded speech API icon in %q", width, line)
			}
		}
	}
}

func TestRequest(t *testing.T) {
	for id, want := range map[uint64]string{
		0: "#0000", 1: "#0001", 9999: "#9999", 10000: "#10000", ^uint64(0): "#18446744073709551615",
	} {
		if got := Request(id); got != want {
			t.Errorf("Request(%d) = %q, want %q", id, got, want)
		}
	}
}

type writes []string

func (w *writes) Write(p []byte) (int, error) {
	*w = append(*w, string(p))
	return len(p), nil
}

func TestPrintBatch(t *testing.T) {
	var out writes
	logger := log.New(&out, "", 0)
	Print(logger, "EMPTY")
	Print(logger, Request(1),
		Row(Info, "收到请求", "POST /v1/audio/transcriptions"),
		Row(OK, "服务地址", "http://127.0.0.1:8000/v1  "),
		Row(Warn, "重试", ""),
		Row(Error, "", ""),
	)
	if len(out) != 1 || len(out[0]) < 8 {
		t.Fatalf("expected one batch, got %q", out)
	}
	stamp := out[0][:8]
	if _, err := time.Parse(time.TimeOnly, stamp); err != nil {
		t.Fatal(err)
	}
	want := stamp + "  INFO   [#0001]  收到请求    POST /v1/audio/transcriptions\n" +
		stamp + "  OK     [#0001]  服务地址    http://127.0.0.1:8000/v1\n" +
		stamp + "  WARN   [#0001]  重试\n" +
		stamp + "  ERROR  [#0001]\n"
	if out[0] != want {
		t.Errorf("got %q, want %q", out[0], want)
	}
}

func TestMixedScopeBatch(t *testing.T) {
	var out writes
	Print(log.New(&out, "", 0), Request(10000),
		Row(OK, "転写完了", "one"), Row(Info, "This run", "two").In(Stats),
		Row(Info, "All time", "three").In(Stats), Row(Warn, "Warning", "four"))
	if len(out) != 1 {
		t.Fatalf("expected one atomic batch, got %d", len(out))
	}
	stamp := out[0][:8]
	want := stamp + "  OK     [#10000]  転写完了    one\n" +
		stamp + "  INFO   [STATS]   This run    two\n" +
		stamp + "  INFO   [STATS]   All time    three\n" +
		stamp + "  WARN   [#10000]  Warning     four\n"
	if out[0] != want {
		t.Errorf("mixed scopes not aligned:\n%s\nwant:\n%s", out[0], want)
	}
}

func TestLocalizedColumns(t *testing.T) {
	for _, tc := range []struct{ scope, label, want string }{
		{"READY", "服务地址", "[READY]  服务地址    host"},
		{"S", "音声", "[S]      音声        host"},
		{"配置", "서버 주소", "[配置]   서버 주소   host"},
		{"READY", "Режим", "[READY]  Режим       host"},
		{"READY", "ＣＰＵ", "[READY]  ＣＰＵ      host"},
		{"READY", "e\u0301", "[READY]  e\u0301           host"},
		{"#12345", "起動ステータス", "[#12345]  起動ステータス  host"},
	} {
		var out bytes.Buffer
		Print(log.New(&out, "", 0), tc.scope, Row(OK, tc.label, "host"))
		if !strings.HasSuffix(out.String(), "  OK     "+tc.want+"\n") {
			t.Errorf("got %q, want suffix %q", out.String(), tc.want)
		}
	}
}

func TestEscapeAllFields(t *testing.T) {
	var out bytes.Buffer
	logger := log.New(&out, "", log.LUTC)
	Print(logger, "S\r", Line{Level: "IN\nFO", Label: "L\x1b[2J", Text: "C:\\a \"b\"\n\r\t\x00\x1b[31m\u009b\u2028\u2029\u202e\xff"})
	want := `  IN\nFO  [S\r]    L\x1b[2J    C:\a "b"\n\r\t\x00\x1b[31m\u009b\u2028\u2029\u202e�` + "\n"
	if !strings.HasSuffix(out.String(), want) || strings.Count(out.String(), "\n") != 1 {
		t.Errorf("unsafe or garbled output: %q, want suffix %q", out.String(), want)
	}
	if logger.Flags() != log.LUTC {
		t.Error("Print changed logger flags")
	}
}

func TestConcurrentBatches(t *testing.T) {
	var out writes
	logger := log.New(&out, "", 0)
	var wg sync.WaitGroup
	const count = 32
	for i := range count {
		wg.Add(1)
		go func() {
			defer wg.Done()
			Print(logger, Request(uint64(i)), Row(Info, "Start", "one"), Row(OK, "End", "two"))
		}()
	}
	wg.Wait()
	if len(out) != count {
		t.Fatalf("got %d writes for %d batches", len(out), count)
	}
	for _, batch := range out {
		first, second, ok := strings.Cut(batch, "\n")
		if !ok || len(first) < 24 || len(second) < 24 || first[17:24] != second[17:24] {
			t.Fatalf("interleaved batch: %q", batch)
		}
	}
}
