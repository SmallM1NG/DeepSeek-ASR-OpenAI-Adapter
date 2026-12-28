package eventlog

import (
	"bytes"
	"io"
	"os"
	"regexp"
	"strings"

	"golang.org/x/term"
)

// Interactive is independent of color support: NO_COLOR still gets the summary.
func Interactive(w io.Writer) bool {
	switch dst := w.(type) {
	case colorWriter:
		return true
	case *os.File:
		return dst != nil && term.IsTerminal(int(dst.Fd()))
	}
	return false
}

// Terminal decorates just the interactive branch of a log writer. Call restore
// after the final write, even if the stream was returned unchanged.
func Terminal(w io.Writer) (output io.Writer, restore func()) {
	_, noColor := os.LookupEnv("NO_COLOR")
	file, ok := w.(*os.File)
	if ok && file != nil && !noColor && !strings.EqualFold(os.Getenv("TERM"), "dumb") {
		if restore := enableANSI(file); restore != nil {
			return colorWriter{w}, restore
		}
	}
	return w, func() {}
}

type colorWriter struct{ dst io.Writer }

func summaryWidth(w io.Writer) int {
	if color, ok := w.(colorWriter); ok {
		w = color.dst
	}
	if file, ok := w.(*os.File); ok && file != nil {
		if cols, _, err := term.GetSize(int(file.Fd())); err == nil && cols > 1 {
			return min(80, cols-1) // Leave the last column free to avoid a soft wrap.
		}
	}
	return 80
}

// Recognize only Print's time, padded level, bracketed scope and optional
// label. Leave banners and unrelated writes alone; never modify the caller's
// slice, which io.MultiWriter also passes to the plain log file.
var rowPrefix = regexp.MustCompile(
	`(?m)^((?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d)  ` +
		`(INFO |OK   |WARN |ERROR)  ` +
		`(\[[^\]\r\n]*\])` +
		// A blank label leaves at least 14 spaces between scope and text.
		`(?: {14,}| {2,7}([^ \r\n][^\r\n]*?)(?:  |$)|$)`)

var levelColor = map[Level]string{
	Info: "\x1b[90m", OK: "\x1b[32m", Warn: "\x1b[33m", Error: "\x1b[1;31m",
}

func (w colorWriter) Write(p []byte) (int, error) {
	var out bytes.Buffer
	last := 0
	paint := func(start, end int, color string) {
		out.Write(p[last:start])
		out.WriteString(color)
		out.Write(p[start:end])
		out.WriteString("\x1b[0m")
		last = end
	}
	for _, m := range rowPrefix.FindAllSubmatchIndex(p, -1) {
		paint(m[2], m[3], "\x1b[90m")
		level := Level(bytes.TrimSpace(p[m[4]:m[5]]))
		paint(m[4], m[4]+len(level), levelColor[level])
		scopeColor := "\x1b[36m"
		if string(p[m[6]:m[7]]) == "["+Stats+"]" {
			scopeColor = "\x1b[35m"
		}
		paint(m[6], m[7], scopeColor)
		if m[8] >= 0 {
			paint(m[8], m[9], "\x1b[1m")
		}
	}
	if last == 0 {
		return w.dst.Write(p)
	}
	out.Write(p[last:])
	n, err := w.dst.Write(out.Bytes())
	if n != out.Len() {
		if err == nil {
			err = io.ErrShortWrite
		}
		return 0, err
	}
	return len(p), err
}
