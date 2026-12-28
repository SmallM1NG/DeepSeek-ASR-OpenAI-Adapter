// Package eventlog renders localized events as plain, single-line log records.
package eventlog

import (
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const Stats = "STATS"

type Level string

const (
	Info  Level = "INFO"  // Settings, work in progress and aggregate totals.
	OK    Level = "OK"    // Successful checks, completed stages and request results.
	Warn  Level = "WARN"  // Retries, rejected or canceled requests and partial results.
	Error Level = "ERROR" // Server errors and fatal failures.
)

type Line struct {
	Level Level
	Scope string // Optional override for a row in a single, atomic batch.
	Label string
	Text  string
}

func Row(level Level, label, text string) Line {
	return Line{Level: level, Label: label, Text: text}
}

func (l Line) In(scope string) Line {
	l.Scope = scope
	return l
}

func Request(id uint64) string {
	return fmt.Sprintf("#%04d", id)
}

// Log writes a single application event to the configured console and daily log.
func Log(level Level, scope, label, text string) {
	Print(log.Default(), scope, Row(level, label, text))
}

// Print writes a whole batch with one timestamp and one logger call. The caller
// supplies a logger with no prefix or flags and a scope without brackets.
func Print(logger *log.Logger, scope string, lines ...Line) {
	if len(lines) == 0 {
		return
	}
	stamp := time.Now().Format(time.TimeOnly)
	// Keep the stats columns aligned even after request #9999.
	scope = singleLine(scope)
	groupWidth, labelWidth := max(7, cells(scope)+2), 10
	for _, line := range lines {
		groupWidth = max(groupWidth, cells(singleLine(line.Scope))+2)
		labelWidth = max(labelWidth, cells(singleLine(line.Label)))
	}
	var batch strings.Builder
	for i, line := range lines {
		if i > 0 {
			batch.WriteByte('\n')
		}
		group := scope
		if line.Scope != "" {
			group = singleLine(line.Scope)
		}
		level := column(singleLine(string(line.Level)), 5)
		label := column(singleLine(line.Label), labelWidth)
		row := stamp + "  " + level + column("["+group+"]", groupWidth) + label + singleLine(line.Text)
		batch.WriteString(strings.TrimRightFunc(row, unicode.IsSpace))
	}
	logger.Print(batch.String())
}

// Escape controls (including terminal escapes and Unicode line separators)
// without quoting ordinary punctuation, file paths or localized messages.
func singleLine(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	var b strings.Builder
	start := 0
	for i, r := range s {
		if unicode.IsPrint(r) || unicode.Is(unicode.Zs, r) {
			continue
		}
		b.WriteString(s[start:i])
		quoted := strconv.QuoteRune(r)
		b.WriteString(quoted[1 : len(quoted)-1])
		start = i + len(string(r))
	}
	if start == 0 {
		return s
	}
	b.WriteString(s[start:])
	return b.String()
}

func column(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-cells(s))+2)
}

// Columns are measured in terminal cells, not bytes or Go's rune count.
// The built-in locales use CJK wide forms, combining marks and narrow text.
func cells(s string) int {
	width := 0
	for _, r := range s {
		switch {
		case unicode.In(r, unicode.Mn, unicode.Me):
		case r >= 0x1100 && r <= 0x115f, r >= 0x2e80 && r <= 0xa4cf,
			r >= 0xac00 && r <= 0xd7a3, r >= 0xf900 && r <= 0xfaff,
			r >= 0xfe10 && r <= 0xfe19, r >= 0xfe30 && r <= 0xfe6f,
			r >= 0xff01 && r <= 0xff60, r >= 0xffe0 && r <= 0xffe6,
			r >= 0x20000 && r <= 0x3fffd:
			width += 2
		default:
			width++
		}
	}
	return width
}
