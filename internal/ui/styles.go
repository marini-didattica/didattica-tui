// Package ui contains the lazygit-inspired visual language.
package ui

import (
	"image/color"
	"os"
	"strconv"
	"strings"
	"sync/atomic"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// AdaptiveColor is a color that follows the terminal background. Lip Gloss v2
// removed AdaptiveColor and resolves styles at render time, which is exactly
// what this type needs: RGBA is consulted whenever a style is rendered.
type AdaptiveColor struct {
	Light color.Color
	Dark  color.Color
}

func (c AdaptiveColor) RGBA() (r, g, b, a uint32) {
	if darkBackground.Load() {
		return c.Dark.RGBA()
	}
	return c.Light.RGBA()
}

var darkBackground atomic.Bool

func init() {
	darkBackground.Store(initialDarkBackground())
}

func initialDarkBackground() bool {
	parts := strings.Split(os.Getenv("COLORFGBG"), ";")
	if len(parts) >= 2 {
		if index, err := strconv.Atoi(parts[len(parts)-1]); err == nil {
			return index < 7 || index == 8
		}
	}
	return true
}

// SetDarkBackground updates the palette used by the AdaptiveColor values.
// Bubble Tea's BackgroundColorMsg drives it asynchronously after startup.
func SetDarkBackground(dark bool) {
	darkBackground.Store(dark)
}

// DarkBackground reports the palette currently in use.
func DarkBackground() bool {
	return darkBackground.Load()
}

var (
	// AppBg matches the default OpenCode theme background.
	AppBg       = AdaptiveColor{Light: lipgloss.Color("#ffffff"), Dark: lipgloss.Color("#080808")}
	Accent      = AdaptiveColor{Light: lipgloss.Color("#1f6feb"), Dark: lipgloss.Color("#7aa2f7")}
	AccentHover = AdaptiveColor{Light: lipgloss.Color("#3b82f6"), Dark: lipgloss.Color("#a5c8ff")}
	InkHover    = AdaptiveColor{Light: lipgloss.Color("#57606a"), Dark: lipgloss.Color("#e6edff")}
	Green       = AdaptiveColor{Light: lipgloss.Color("#1a7f37"), Dark: lipgloss.Color("#9ece6a")}
	Yellow      = AdaptiveColor{Light: lipgloss.Color("#9a6700"), Dark: lipgloss.Color("#e0af68")}
	Red         = AdaptiveColor{Light: lipgloss.Color("#cf222e"), Dark: lipgloss.Color("#f7768e")}
	Magenta     = AdaptiveColor{Light: lipgloss.Color("#8250df"), Dark: lipgloss.Color("#bb9af7")}
	Cyan        = AdaptiveColor{Light: lipgloss.Color("#0a7ea4"), Dark: lipgloss.Color("#7dcfff")}
	Dim         = AdaptiveColor{Light: lipgloss.Color("#6e7781"), Dark: lipgloss.Color("#565f89")}
	Ink         = AdaptiveColor{Light: lipgloss.Color("#24292f"), Dark: lipgloss.Color("#c0caf5")}
	SelBg       = AdaptiveColor{Light: lipgloss.Color("#dbeafe"), Dark: lipgloss.Color("#283457")}
	HoverBg     = AdaptiveColor{Light: lipgloss.Color("#f6f8fb"), Dark: lipgloss.Color("#1e2228")}
	PanelBg     = AdaptiveColor{Light: lipgloss.Color("#f2f2f2"), Dark: lipgloss.Color("#141414")}

	// Tinted block backgrounds used by the seating-plan editor. The Hover
	// variants are one step lighter so the cell under the mouse stands out.
	GreenBg   = AdaptiveColor{Light: lipgloss.Color("#dafbe1"), Dark: lipgloss.Color("#1f3d2b")}
	DimBg     = AdaptiveColor{Light: lipgloss.Color("#eaeef2"), Dark: lipgloss.Color("#2a2e3a")}
	MagentaBg = AdaptiveColor{Light: lipgloss.Color("#f3e8ff"), Dark: lipgloss.Color("#382b4d")}
	YellowBg  = AdaptiveColor{Light: lipgloss.Color("#fff8c5"), Dark: lipgloss.Color("#3d3420")}
)

var (
	AppTitle = lipgloss.NewStyle().Bold(true).Foreground(Accent)
	DimStyle = lipgloss.NewStyle().Foreground(Dim)
	Text     = lipgloss.NewStyle().Foreground(Ink)
	// Cursor is an in-place block cursor: it inverts the cell under it instead
	// of inserting a character, so moving it never shifts the edited text.
	Cursor   = Text.Inherit(lipgloss.NewStyle().Reverse(true))
	Error    = lipgloss.NewStyle().Foreground(Red)
	Success  = lipgloss.NewStyle().Foreground(Green)
	Warn     = lipgloss.NewStyle().Foreground(Yellow)
	AccentTx = lipgloss.NewStyle().Foreground(Accent)
	Override = lipgloss.NewStyle().Foreground(Magenta)
	CyanTx   = lipgloss.NewStyle().Foreground(Cyan)

	Selected = lipgloss.NewStyle().Foreground(Accent).Bold(true)
	Normal   = lipgloss.NewStyle().Foreground(Ink)
	Faint    = lipgloss.NewStyle().Foreground(Dim)
	// HoverRow is the shared mouse-hover wash for clickable rows and cells.
	HoverRow = lipgloss.NewStyle().Background(HoverBg)

	PaneTitle      = lipgloss.NewStyle().Bold(true).Foreground(Accent)
	PaneTitleMuted = lipgloss.NewStyle().Bold(true).Foreground(Dim)
	Section        = lipgloss.NewStyle().Bold(true).Foreground(Cyan)
	KeyStyle       = lipgloss.NewStyle().Foreground(Accent).Bold(true)
	HelpTitle      = lipgloss.NewStyle().Bold(true).Foreground(Ink)
)

// Chip renders a small inline badge.
func Chip(text string, bg, fg color.Color) string {
	return lipgloss.NewStyle().
		Background(bg).
		Foreground(fg).
		Padding(0, 1).
		Render(text)
}

// ChipGreen, ChipYellow, ChipMagenta and ChipDim are common badges.
func ChipAccent(text string) string { return Chip(text, Accent, lipgloss.Color("#ffffff")) }
func ChipHover(text string) string {
	return Chip(text, HoverBg, Accent)
}
func ChipGreen(text string) string   { return Chip(text, Green, lipgloss.Color("#ffffff")) }
func ChipRed(text string) string     { return Chip(text, Red, lipgloss.Color("#ffffff")) }
func ChipYellow(text string) string  { return Chip(text, Yellow, lipgloss.Color("#1f2328")) }
func ChipMagenta(text string) string { return Chip(text, Magenta, lipgloss.Color("#ffffff")) }
func ChipDim(text string) string     { return Chip(text, Dim, lipgloss.Color("#ffffff")) }

// Truncate shortens text to width terminal cells. It is ANSI-aware, so styled
// strings keep their escape sequences and wide characters still fit.
func Truncate(value string, width int) string {
	if width <= 0 {
		return ""
	}
	return ansi.Truncate(value, width, "…")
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
// BackgroundLines paints full-width background bands behind already rendered
// lines. It is used selectively, not on whole panes.
func BackgroundLines(lines []string, width int, background color.Color) []string {
	out := make([]string, len(lines))
	for index, line := range lines {
		out[index] = paintBackground(PadRight(line, width), background)
	}
	return out
}

// paintBackground wraps a rendered line in a background colour and re-applies
// it after every inner ANSI reset, so styled text does not punch holes in the
// band.
func paintBackground(line string, background color.Color) string {
	sample := lipgloss.NewStyle().Background(background).Render("x")
	prefix, _, _ := strings.Cut(sample, "x")
	line = strings.ReplaceAll(line, "\x1b[0m", "\x1b[0m"+prefix)
	line = strings.ReplaceAll(line, "\x1b[m", "\x1b[m"+prefix)
	line = strings.ReplaceAll(line, "\x1b[49m", "\x1b[49m"+prefix)
	return prefix + line + "\x1b[0m"
}

func Pane(title string, body []string, width, height int, focused bool) string {
	if width < 6 || height < 4 {
		return ""
	}

	titleStyle := PaneTitleMuted
	if focused {
		titleStyle = PaneTitle
	}

	innerWidth := width - 4 // horizontal padding 2 + 2
	innerHeight := height - 3

	fit := func(value string) string {
		line := lipgloss.NewStyle().MaxWidth(innerWidth).Render(value)
		visible := lipgloss.Width(line)
		if visible < innerWidth {
			line += strings.Repeat(" ", innerWidth-visible)
		}
		return line
	}

	content := make([]string, 0, innerHeight+1)
	content = append(content, fit(titleStyle.Render(Truncate(title, innerWidth))))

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

	lines := make([]string, 0, height)
	lines = append(lines, strings.Repeat(" ", width))
	for _, line := range content {
		lines = append(lines, "  "+line+"  ")
	}
	lines = append(lines, strings.Repeat(" ", width))
	return strings.Join(lines, "\n")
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

// OverlayBottomRightFlush lays block over the bottom-right corner of base,
// flush with its right and bottom edges. Every covered line keeps the width of
// the base, so the layout below is unaffected.
func OverlayBottomRightFlush(base, block string) string {
	baseLines := strings.Split(base, "\n")
	blockLines := strings.Split(block, "\n")
	if len(blockLines) == 0 || len(blockLines) > len(baseLines) {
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
	if baseWidth < blockWidth {
		return base
	}
	keep := baseWidth - blockWidth
	start := len(baseLines) - len(blockLines)

	for index, blockLine := range blockLines {
		target := start + index
		padded := blockLine + strings.Repeat(" ", blockWidth-lipgloss.Width(blockLine))
		line := baseLines[target]
		baseLines[target] = ansi.Cut(line, 0, keep) + padded + ansi.Cut(line, keep+blockWidth, baseWidth)
	}
	return strings.Join(baseLines, "\n")
}

// OverlayBottomRight lays block over the bottom-right corner of base with a
// consistent one-cell margin from the base's inner right edge and one-line
// margin above its inner bottom edge. ANSI escapes of the base (its right
// border in particular) are preserved.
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
