package eventlog

import (
	"fmt"
	"io"
	"strings"
)

// Summary is written only to the original terminal, never to a log fan-out.
// Apply styles after escaping fields and measuring their visible widths.
func Summary(console io.Writer, name, version, platform, serving string, rows ...Line) {
	_, color := console.(colorWriter)
	style := func(code, text string) string {
		if !color {
			return text
		}
		return "\x1b[" + code + "m" + text + "\x1b[0m"
	}
	var out strings.Builder
	panel := summaryWidth(console)
	rule := style("90", strings.Repeat("=", panel)) + "\n"
	out.WriteString(rule)
	writeLogos(&out, panel, style)
	name = singleLine(name)
	build := singleLine(version + "  ·  " + platform)
	sep := "  "
	if cells(name)+2+cells(build) > panel {
		sep = "\n"
	}
	fmt.Fprintf(&out, "%s%s%s\n\n", style("1", name), sep, style("90", build))
	width := len("[READY]")
	for _, row := range rows {
		width = max(width, cells(singleLine(row.Label)))
	}
	url, hint, hasHint := strings.Cut(singleLine(serving), "  ·  ")
	fmt.Fprintf(&out, "  %s%s", style("1;32", column("[READY]", width)), style("1;36", url))
	indent := strings.Repeat(" ", width+4)
	available := panel - len(indent)
	if hasHint {
		sep := "  ·  "
		if cells(url+sep+hint) > available {
			sep = "\n" + indent
		}
		out.WriteString(style("90", sep+hint))
	}
	out.WriteByte('\n')
	for i, row := range rows {
		if i > 0 && row.Scope != rows[i-1].Scope {
			out.WriteByte('\n')
		}
		fmt.Fprintf(&out, "  %s", style("90", column(singleLine(row.Label), width)))
		// Break between fields, not between an amount and its currency.
		text := singleLine(row.Text)
		for cells(text) > available {
			left, rest, ok := strings.Cut(text, "  ·  ")
			if !ok {
				break
			}
			out.WriteString(left + "\n" + indent)
			text = rest
		}
		out.WriteString(text + "\n")
	}
	out.WriteString(rule)
	io.WriteString(console, out.String())
}
