// Package ui contains the lazygit-inspired visual language.
package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var (
	Accent  = lipgloss.AdaptiveColor{Light: "#1f6feb", Dark: "#7aa2f7"}
	Green   = lipgloss.AdaptiveColor{Light: "#1a7f37", Dark: "#9ece6a"}
	Yellow  = lipgloss.AdaptiveColor{Light: "#9a6700", Dark: "#e0af68"}
	Red     = lipgloss.AdaptiveColor{Light: "#cf222e", Dark: "#f7768e"}
	Magenta = lipgloss.AdaptiveColor{Light: "#8250df", Dark: "#bb9af7"}
	Cyan    = lipgloss.AdaptiveColor{Light: "#0a7ea4", Dark: "#7dcfff"}
	Dim     = lipgloss.AdaptiveColor{Light: "#6e7781", Dark: "#565f89"}
	Ink     = lipgloss.AdaptiveColor{Light: "#24292f", Dark: "#c0caf5"}
	SelBg   = lipgloss.AdaptiveColor{Light: "#dbeafe", Dark: "#283457"}
)

var (
	AppTitle = lipgloss.NewStyle().Bold(true).Foreground(Accent)
	DimStyle = lipgloss.NewStyle().Foreground(Dim)
	Text     = lipgloss.NewStyle().Foreground(Ink)
	Error    = lipgloss.NewStyle().Foreground(Red)
	Success  = lipgloss.NewStyle().Foreground(Green)
	Warn     = lipgloss.NewStyle().Foreground(Yellow)
	AccentTx = lipgloss.NewStyle().Foreground(Accent)
	Override = lipgloss.NewStyle().Foreground(Magenta)
	CyanTx   = lipgloss.NewStyle().Foreground(Cyan)

	Selected = lipgloss.NewStyle().Foreground(Accent).Bold(true)
	Normal   = lipgloss.NewStyle().Foreground(Ink)
	Faint    = lipgloss.NewStyle().Foreground(Dim)

	PaneTitle = lipgloss.NewStyle().Bold(true).Foreground(Accent)
	Section   = lipgloss.NewStyle().Bold(true).Foreground(Cyan)
	KeyStyle  = lipgloss.NewStyle().Foreground(Accent).Bold(true)
	HelpTitle = lipgloss.NewStyle().Bold(true).Foreground(Ink)

	OverlayBorder = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(Accent).
			Padding(1, 2)
)

// Chip renders a small inline badge.
func Chip(text string, bg, fg lipgloss.TerminalColor) string {
	return lipgloss.NewStyle().
		Background(bg).
		Foreground(fg).
		Padding(0, 1).
		Render(text)
}

// ChipGreen, ChipYellow, ChipMagenta and ChipDim are common badges.
func ChipAccent(text string) string  { return Chip(text, Accent, lipgloss.Color("#ffffff")) }
func ChipGreen(text string) string   { return Chip(text, Green, lipgloss.Color("#ffffff")) }
func ChipRed(text string) string     { return Chip(text, Red, lipgloss.Color("#ffffff")) }
func ChipYellow(text string) string  { return Chip(text, Yellow, lipgloss.Color("#1f2328")) }
func ChipMagenta(text string) string { return Chip(text, Magenta, lipgloss.Color("#ffffff")) }
func ChipDim(text string) string     { return Chip(text, Dim, lipgloss.Color("#ffffff")) }

// Truncate shortens plain text to width terminal cells.
func Truncate(value string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= width {
		return value
	}
	if width == 1 {
		return "…"
	}
	return string(runes[:width-1]) + "…"
}

// PadRight pads plain text with spaces to width.
func PadRight(value string, width int) string {
	visible := lipgloss.Width(value)
	if visible >= width {
		return Truncate(value, width)
	}
	return value + strings.Repeat(" ", width-visible)
}

// Spread returns left and right aligned on one line of exactly width cells.
func Spread(left, right string, width int) string {
	leftWidth := lipgloss.Width(left)
	rightWidth := lipgloss.Width(right)
	if leftWidth+rightWidth+1 > width {
		return Truncate(left+" "+right, width)
	}
	return left + strings.Repeat(" ", width-leftWidth-rightWidth) + right
}

// Wrap breaks plain text into lines at most width cells wide.
func Wrap(value string, width int) []string {
	if width <= 2 {
		return []string{Truncate(value, width)}
	}

	var out []string
	for _, paragraph := range strings.Split(value, "\n") {
		paragraph = strings.TrimRight(paragraph, " \t\r")
		if paragraph == "" {
			out = append(out, "")
			continue
		}

		line := ""
		for _, word := range strings.Fields(paragraph) {
			if line == "" {
				if lipgloss.Width(word) <= width {
					line = word
				} else {
					out = append(out, Truncate(word, width))
				}
				continue
			}
			if lipgloss.Width(line)+1+lipgloss.Width(word) <= width {
				line += " " + word
			} else {
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		out = append(out, "")
	}
	return out
}

// Pane renders a bordered pane with a title line inside.
//
// width and height are the total outer dimensions. The border (2) and the
// horizontal padding (2) are subtracted from the content area manually, so the
// border never spills into the neighbouring pane.
func Pane(title string, body []string, width, height int, focused bool) string {
	if width < 6 || height < 4 {
		return ""
	}

	borderColor := Dim
	if focused {
		borderColor = Accent
	}

	innerWidth := width - 4   // border 2 + padding 2
	innerHeight := height - 3 // border 2 + title line

	fit := func(value string) string {
		line := lipgloss.NewStyle().MaxWidth(innerWidth).Render(value)
		visible := lipgloss.Width(line)
		if visible < innerWidth {
			line += strings.Repeat(" ", innerWidth-visible)
		}
		return line
	}

	content := make([]string, 0, innerHeight+1)
	content = append(content, fit(PaneTitle.Render(Truncate(title, innerWidth))))

	bodyLines := body
	if len(bodyLines) > innerHeight {
		bodyLines = bodyLines[:innerHeight]
	}
	for _, line := range bodyLines {
		content = append(content, fit(line))
	}
	for len(content) < innerHeight+1 {
		content = append(content, strings.Repeat(" ", innerWidth))
	}

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderColor).
		Padding(0, 1).
		Render(strings.Join(content, "\n"))
}

// WrapWords wraps plain text on word boundaries, breaking words that do not
// fit into width-sized chunks instead of truncating them with an ellipsis.
func WrapWords(value string, width int) []string {
	if width < 1 {
		width = 1
	}
	var out []string
	for _, paragraph := range strings.Split(value, "\n") {
		paragraph = strings.TrimRight(paragraph, " \t\r")
		if paragraph == "" {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range strings.Fields(paragraph) {
			for lipgloss.Width(word) > width {
				if line != "" {
					out = append(out, line)
					line = ""
				}
				var chunk string
				chunk, word = cutWidth(word, width)
				out = append(out, chunk)
			}
			if word == "" {
				continue
			}
			if line == "" {
				line = word
				continue
			}
			if lipgloss.Width(line)+1+lipgloss.Width(word) <= width {
				line += " " + word
			} else {
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		out = append(out, "")
	}
	return out
}

// WrapRunes hard-wraps text into lines of at most width display cells,
// preserving every rune exactly: no word logic, no whitespace collapsing.
// Used where the text must be shown verbatim, such as edit boxes.
func WrapRunes(value string, width int) []string {
	if width < 1 {
		width = 1
	}
	var out []string
	for _, paragraph := range strings.Split(value, "\n") {
		var line []rune
		used := 0
		for _, value := range paragraph {
			cell := lipgloss.Width(string(value))
			if used+cell > width && len(line) > 0 {
				out = append(out, string(line))
				line = line[:0]
				used = 0
			}
			line = append(line, value)
			used += cell
		}
		out = append(out, string(line))
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}

// cutWidth splits value at the given display width.
func cutWidth(value string, width int) (string, string) {
	runes := []rune(value)
	used := 0
	for index, value := range runes {
		cell := lipgloss.Width(string(value))
		if used+cell > width {
			return string(runes[:index]), string(runes[index:])
		}
		used += cell
	}
	return value, ""
}

// OverlayBottomRight lays block over the bottom-right corner of base with a
// consistent one-cell margin from the base's inner right edge and one-line
// margin above its inner bottom edge. Every covered line keeps the width of
// the base, so the layout below is unaffected. ANSI escapes of the base (its
// right border in particular) are preserved.
func OverlayBottomRight(base, block string) string {
	baseLines := strings.Split(base, "\n")
	blockLines := strings.Split(block, "\n")
	if len(blockLines) == 0 || len(blockLines)+3 > len(baseLines) {
		return base
	}

	blockWidth := 0
	for _, line := range blockLines {
		if width := lipgloss.Width(line); width > blockWidth {
			blockWidth = width
		}
	}
	baseWidth := lipgloss.Width(baseLines[0])
	for _, line := range baseLines[1:] {
		if width := lipgloss.Width(line); width < baseWidth {
			baseWidth = width
		}
	}
	if baseWidth < blockWidth+4 {
		return base
	}
	keep := baseWidth - blockWidth - 2

	start := len(baseLines) - 2 - len(blockLines)
	if start < 1 {
		return base
	}
	for index, blockLine := range blockLines {
		target := start + index
		padded := blockLine + strings.Repeat(" ", blockWidth-lipgloss.Width(blockLine))
		line := baseLines[target]
		baseLines[target] = ansi.Cut(line, 0, keep) + padded + ansi.Cut(line, keep+blockWidth, baseWidth)
	}
	return strings.Join(baseLines, "\n")
}
