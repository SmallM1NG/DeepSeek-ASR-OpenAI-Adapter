package eventlog

import "strings"

// Each pair is one terminal row. Braille cells give us a 2×4 dot grid without
// requiring an image protocol or a special icon font. See THIRD-PARTY-LICENSES.txt for credits.
var logos = [][2]string{
	{"    ⢀⣀⣀⣤⣤⣀⣠⣤⣶⡶⠂   ⣾⣆      ⢀", "     ⣠⣶⠿⠟⠻⠷⣦⣄⣤⣤⣀⡀"},
	{"  ⣠⣾⣿⣿⣿⣿⣿⣿⣿⣿⣿⣧⣀   ⣿⣿⣿⣦⣠⣤⣤⣶⣿", "    ⣼⠏  ⣀⣤⡶⠟⠋⠉⠉⠉⠻⣷⣄"},
	{"⢀⣾⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣷⣄ ⠘⢿⣿⣿⣿⣿⣿⡿⠃", " ⣠⣶⢿⣿  ⣿⠛⠁⢀⣠⣴⡾⣶⣄⡀⠈⣿⡄"},
	{"⣼⣿⠟⠛⠿⠿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣷⣄⣀⣿⣿⡟⠋⠉", "⣼⡟⠁⢸⣿  ⣿⣤⡶⠿⢿⣥⣀ ⠉⠻⢷⣿⡇"},
	{"⣿⣿     ⠈⠛⢿⣿⣿⣿⣿⠦⡄⠙⣿⣿⣿⣿⣿⡇", "⣿⡇ ⢸⣿  ⣿⠉   ⠉⣿⠿⣦⣄ ⠈⢿⣆"},
	{"⢿⣿⡆       ⠙⢿⣿⣿⣿⣧⣀⣈⣿⣿⣿⡿", "⠹⣷⡀ ⠙⠻⢶⣿⣀   ⣀⣿  ⣿⡇ ⢸⣿"},
	{"⠸⣿⣿⣄       ⠈⠻⣿⣿⣿⣿⣿⣿⣿⡿⠃", " ⢸⣿⢷⣦⣀ ⠉⢛⣷⣶⠾⠛⣿  ⣿⡇⢀⣼⡟"},
	{" ⠙⣿⣿⣦⡀  ⠠⣶⣤⡀ ⠙⢿⣿⣿⣿⣿⠟⠁", " ⠘⣿⡀⠈⠙⠻⠾⠟⠋ ⢀⣤⣿  ⣿⣷⠿⠋"},
	{"  ⠈⠻⣿⣿⣷⣤⣤⣿⣿⣿⣶⣄⣈⣙⣿⣿⣿⣷⣦⡄", "  ⠙⢿⣦⣀⣀⣀⣠⣴⠾⠛⠉  ⣰⡟"},
	{"     ⠙⠛⠿⢿⣿⣿⣿⣿⠿⠟⠋⠁ ⠉⠉⠁", "    ⠈⠉⠛⠛⠙⠻⢶⣶⣴⣶⠿⠋"},
}

var smallLogos = [][2]string{
	{" ⢀⣠⣤⣶⣶⣴⣶⡟  ⢸⣦⡀⢀⣀⣠", "  ⢀⡴⠛⠛⣻⡶⠶⠦⣄⡀"},
	{"⢠⣿⣿⣿⣿⣿⣿⣿⣿⣷⣄⠘⢿⣿⣿⡿⠏", "⢀⡴⢾ ⣴⠋⣁⡤⠶⣤⣈⣷"},
	{"⣿⡉⠉⠉⠛⠿⣿⣿⣿⣛⢻⣷⣾⣿⠃", "⣿ ⣿ ⣿⠛⠉⠛⣶⣄⡉⠻⣄"},
	{"⢿⣧    ⠈⢻⣿⣿⣤⣿⣿⡟", "⠙⣦⣈⠙⠿⣤⣀⣤⣿ ⣿ ⣿"},
	{"⠈⢿⣷⣄ ⠰⣤⡀⠙⢿⣿⣿⠋", " ⢿⡉⠛⠶⠚⢉⣠⠟ ⡿⠞⠁"},
	{"  ⠙⠻⢿⣿⣿⣿⣷⠶⠛⠛⠛⠃", " ⠈⠙⠲⠶⠺⣯⣤⣤⠞⠁"},
}

// Braces around an audio waveform represent the speech API. Keep each size's
// rows equally wide, including padding, so the braces stay aligned.
var codecLink = []string{
	" ⢀⣴⠶          ⠶⣦⡀ ",
	" ⢸⡇   ⢀⡀⢸⡇     ⢸⡇ ",
	"⣠⠞⠃ ⢠⡄⢸⡇⢸⡇⢸⡇⢠⡄ ⠘⠳⣄",
	"⠙⢦⡄ ⠘⠃⢸⡇⢸⡇⢸⡇⠘⠃ ⢠⡴⠋",
	" ⢸⡇   ⠈⠁⢸⡇     ⢸⡇ ",
	" ⠈⠻⠶          ⠶⠟⠁ ",
}

var mediumCodecLink = []string{
	" ⣾⠋   ⣀   ⠙⣷ ",
	"⣠⠟ ⣀⢰⡆⣿⢠⡄⣀ ⠻⣄",
	"⠙⣦ ⠉⠸⠇⣿⠘⠃⠉ ⣴⠋",
	" ⢿⣄   ⠉   ⣠⡿ ",
}

var smallCodecLink = []string{
	" ⣠⠄   ⠠⣄ ",
	"⣠⠇⡀⡆⣿⢰⢀⠸⣄",
	"⠙⡆⠁⠇⣿⠸⠈⢰⠋",
	" ⠙⠂   ⠐⠋ ",
}

var narrowCodecLink = []string{
	"⡰⠉⡀⣶⢀⠉⢆",
	"⠱⣀⠁⠿⠈⣀⠎",
}

// With only three cells to spare, keep the waveform alone.
var tinyCodecLink = []string{"⡀⣶⢀", "⠁⠿⠈"}

func writeLogos(out *strings.Builder, width int, style func(string, string) string) {
	if width < 34 {
		return // Keep the title rather than wrapping a drawing mid-row.
	}
	// Size the art for a centered link, allowing for the wider whale on the left.
	art, leftWidth, rightWidth := logos, 27, 21
	if width < 64 {
		art, leftWidth, rightWidth = smallLogos, 17, 13
	}
	link := mediumCodecLink
	switch {
	case width < 38:
		link = tinyCodecLink
	case width < 42:
		link = narrowCodecLink
	case width < 46:
		link = smallCodecLink
	case width >= 71:
		link = codecLink
	}

	// Center the waveform on the panel, giving the wider whale any spare cell.
	// Mirror the logo centers about the waveform, not their inner edges.
	top := (len(art) - len(link)) / 2
	linkWidth := cells(link[0])
	linkX := (width - linkWidth + 1) / 2
	leftX := max(0, (linkX-leftWidth)/2)
	rightX := 2*linkX + linkWidth - leftX - (leftWidth+rightWidth)/2
	indent := strings.Repeat(" ", leftX)
	for i, pair := range art {
		out.WriteString(indent)
		out.WriteString(style("38;2;91;148;255", pair[0]))
		x := leftX + cells(pair[0])
		if i >= top && i < top+len(link) {
			out.WriteString(strings.Repeat(" ", linkX-x))
			out.WriteString(style("38;2;255;255;255", link[i-top]))
			x = linkX + linkWidth
		}
		out.WriteString(strings.Repeat(" ", rightX-x))
		out.WriteString(style("38;2;48;200;158", pair[1]))
		out.WriteByte('\n')
	}
	out.WriteByte('\n')
}
