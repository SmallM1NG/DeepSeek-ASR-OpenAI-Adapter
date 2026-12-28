package eventlog

import (
	"bytes"
	"io"
	"log"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestTerminalPlain(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
	check := func(w io.Writer) {
		t.Helper()
		output, restore := Terminal(w)
		if restore == nil {
			t.Fatal("missing restore function")
		}
		restore()
		if output != w {
			t.Errorf("unexpected color wrapper for %T", w)
		}
	}
	check(&bytes.Buffer{})
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	check(w)
	t.Setenv("TERM", "dumb")
	check(os.Stdout)
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "1")
	check(os.Stdout)
}

func TestTerminalBranchOnly(t *testing.T) {
	var tty, plain bytes.Buffer
	w := io.MultiWriter(colorWriter{&tty}, &plain)
	const banner = "  /\\  \n  adapter  \n08:41:05  other text\n"
	if _, err := io.WriteString(w, banner); err != nil {
		t.Fatal(err)
	}
	Print(log.New(w, "", 0), Request(10000),
		Row(Info, "收到请求", "POST /v1"),
		Row(OK, "Completed", "HTTP 200"), Row(OK, "This call", "2 s billable"),
		Row(Info, "This run", "1 OK").In(Stats), Row(Info, "All time", "3 OK").In(Stats),
		Row(Warn, "Retry", ""), Row(Error, "", ""), Row(Info, "", "plain text"))
	if !strings.HasPrefix(tty.String(), banner) || strings.Contains(plain.String(), "\x1b") {
		t.Fatalf("modified banner or plain file: %q, %q", tty.String(), plain.String())
	}
	if !strings.HasSuffix(tty.String(), "  plain text\n") {
		t.Errorf("styled text as a label: %q", tty.String())
	}
	sgr := regexp.MustCompile(`\x1b\[[0-9;]+m`)
	if got := sgr.ReplaceAllString(tty.String(), ""); got != plain.String() {
		t.Errorf("color changed content: %q vs %q", got, plain.String())
	}
	const result = "\x1b[32mOK\x1b[0m     \x1b[36m[#10000]\x1b[0m"
	const total = "\x1b[90mINFO\x1b[0m   \x1b[35m[STATS]\x1b[0m"
	if strings.Count(tty.String(), result) != 2 || strings.Count(tty.String(), total) != 2 {
		t.Errorf("expected two green request results and two gray totals with distinct scopes: %q", tty.String())
	}
	for _, field := range []string{plain.String()[len(banner) : len(banner)+8], "[#10000]", "收到请求", "This call"} {
		if !strings.Contains(tty.String(), field+"\x1b[0m") {
			t.Errorf("missing styling on %q: %q", field, tty.String())
		}
	}
	colors := map[string]bool{}
	for _, level := range []Level{Info, OK, Warn, Error} {
		re := regexp.MustCompile(`(\x1b\[[0-9;]+m)` + string(level) + `\x1b\[0m`)
		m := re.FindStringSubmatch(tty.String())
		if m == nil || colors[m[1]] {
			t.Fatalf("missing or repeated level color for %s: %q", level, tty.String())
		}
		colors[m[1]] = true
	}
}
