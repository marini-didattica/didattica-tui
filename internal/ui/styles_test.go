package ui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestAdaptiveColorFollowsBackground(t *testing.T) {
	previous := DarkBackground()
	defer SetDarkBackground(previous)

	SetDarkBackground(true)
	r, g, b, _ := Accent.RGBA()
	dr, dg, db, _ := Accent.Dark.RGBA()
	if r != dr || g != dg || b != db {
		t.Fatal("the dark palette should use the Dark color")
	}

	SetDarkBackground(false)
	r, g, b, _ = Accent.RGBA()
	lr, lg, lb, _ := Accent.Light.RGBA()
	if r != lr || g != lg || b != lb {
		t.Fatal("the light palette should use the Light color")
	}
}

func TestAdaptiveStylesRenderBothPalettes(t *testing.T) {
	previous := DarkBackground()
	defer SetDarkBackground(previous)

	SetDarkBackground(true)
	dark := AppTitle.Render("x")
	SetDarkBackground(false)
	light := AppTitle.Render("x")
	if dark == light {
		t.Fatal("styles must be resolved with the current palette at render time")
	}
}

func TestInitialDarkBackground(t *testing.T) {
	t.Setenv("COLORFGBG", "15;0")
	if !initialDarkBackground() {
		t.Fatal("COLORFGBG background 0 should be dark")
	}
	t.Setenv("COLORFGBG", "0;15")
	if initialDarkBackground() {
		t.Fatal("COLORFGBG background 15 should be light")
	}
	t.Setenv("COLORFGBG", "")
	if !initialDarkBackground() {
		t.Fatal("without COLORFGBG, default to the dark palette")
	}
}

func TestTruncateIsANSIAware(t *testing.T) {
	styled := "\x1b[31mabcdef\x1b[0m"
	got := Truncate(styled, 4)
	if plain := ansi.Strip(got); plain != "abc…" {
		t.Fatalf("truncated text = %q, want %q", plain, "abc…")
	}
	if width := lipgloss.Width(got); width != 4 {
		t.Fatalf("truncated width = %d, want 4", width)
	}
	if !strings.Contains(got, "\x1b[31m") {
		t.Fatalf("truncated text lost its styling: %q", got)
	}
	if got := Truncate(styled, 1); ansi.Strip(got) != "…" {
		t.Fatalf("width 1 truncation = %q, want the ellipsis", ansi.Strip(got))
	}
}

func TestWrapWordsNeverTruncates(t *testing.T) {
	long := strings.Repeat("parola ", 40) // ~280 cells
	lines := WrapWords(long, 40)
	if len(lines) < 6 {
		t.Fatalf("wrapped into %d lines, want at least 6", len(lines))
	}
	joined := strings.Join(lines, " ")
	if !strings.HasPrefix(joined, "parola") {
		t.Fatalf("wrapped text lost its beginning: %q", joined)
	}
	if strings.Contains(joined, "…") {
		t.Fatalf("wrapped text contains an ellipsis: %q", joined)
	}
	count := strings.Count(joined, "parola")
	if count != 40 {
		t.Fatalf("word count = %d, want 40", count)
	}
}

func TestWrapWordsBreaksUnbreakableWords(t *testing.T) {
	long := strings.Repeat("x", 90)
	lines := WrapWords(long, 40)
	if len(lines) != 3 {
		t.Fatalf("unbreakable word wrapped into %d lines, want 3: %q", len(lines), lines)
	}
	total := 0
	for _, line := range lines {
		if got := len([]rune(line)); got > 40 {
			t.Fatalf("chunk length = %d, want at most 40", got)
		}
		total += len([]rune(line))
		if strings.Contains(line, "…") {
			t.Fatalf("chunk contains an ellipsis: %q", line)
		}
	}
	if total != 90 {
		t.Fatalf("chunk total = %d, want 90", total)
	}
}

func TestWrapRunesIsVerbatim(t *testing.T) {
	text := "a      b\n" + strings.Repeat("y", 25)
	lines := WrapRunes(text, 10)
	if len(lines) != 4 {
		t.Fatalf("wrapped into %d lines, want 4: %q", len(lines), lines)
	}
	if lines[0] != "a      b" {
		t.Fatalf("first line = %q, want the spaces preserved", lines[0])
	}
	want := strings.ReplaceAll(text, "\n", "")
	if strings.Join(lines, "") != want {
		t.Fatalf("wrapped text is not verbatim: %q", strings.Join(lines, ""))
	}
}

func TestPaneIsBorderlessAndKeepsSize(t *testing.T) {
	pane := Pane("title", []string{"body"}, 24, 7, true)
	plain := ansi.Strip(pane)
	lines := strings.Split(plain, "\n")
	if len(lines) != 7 {
		t.Fatalf("pane height = %d, want 7\n%s", len(lines), plain)
	}
	for index, line := range lines {
		if width := lipgloss.Width(line); width != 24 {
			t.Fatalf("pane line %d width = %d, want 24: %q", index, width, line)
		}
	}
	for _, border := range []string{"╭", "╮", "╰", "╯"} {
		if strings.Contains(plain, border) {
			t.Fatalf("pane still contains rounded border %q\n%s", border, plain)
		}
	}
	if strings.Contains(pane, "\x1b[48") {
		t.Fatalf("pane should not paint a background:\n%q", pane)
	}
	if !strings.Contains(plain, "title") || !strings.Contains(plain, "body") {
		t.Fatalf("pane lost its content:\n%s", plain)
	}
}

func TestBackgroundLinesFillWidthAndSurviveResets(t *testing.T) {
	lines := BackgroundLines([]string{Success.Render("body")}, 12, PanelBg)
	if len(lines) != 1 {
		t.Fatalf("lines = %d, want 1", len(lines))
	}
	if got := lipgloss.Width(lines[0]); got != 12 {
		t.Fatalf("line width = %d, want 12", got)
	}
	end := strings.Index(lines[0], "m")
	if end < 0 {
		t.Fatalf("line has no ANSI sequence: %q", lines[0])
	}
	background := lines[0][:end+1]
	if count := strings.Count(lines[0], background); count < 2 {
		t.Fatalf("background was cleared by inner styling: %q", lines[0])
	}
}

func TestOverlayBottomRightFlush(t *testing.T) {
	base := strings.Join([]string{
		"aaaaaaaaaa",
		"bbbbbbbbbb",
		"cccccccccc",
		"dddddddddd",
		"eeeeeeeeee",
		"ffffffffff",
	}, "\n")
	out := OverlayBottomRightFlush(base, "xx\nyy")
	lines := strings.Split(out, "\n")
	if len(lines) != 6 {
		t.Fatalf("flush overlay changed the line count: %q", lines)
	}
	if lines[4] != "eeeeeeeexx" || lines[5] != "ffffffffyy" {
		t.Fatalf("flush overlay is not in the corner: %q", lines[4:])
	}
	for index, line := range lines {
		if got := lipgloss.Width(line); got != 10 {
			t.Fatalf("line %d is %d cells wide, want 10: %q", index, got, line)
		}
	}
}

func TestOverlayBottomRight(t *testing.T) {
	base := strings.Join([]string{
		"aaaaaaaaaa",
		"bbbbbbbbbb",
		"cccccccccc",
		"dddddddddd",
		"eeeeeeeeee",
		"ffffffffff",
	}, "\n")
	block := strings.Join([]string{
		"xx",
		"yy",
	}, "\n")

	out := OverlayBottomRight(base, block)
	lines := strings.Split(out, "\n")
	if len(lines) != 6 {
		t.Fatalf("overlay changed the line count: %q", lines)
	}
	if lines[0] != "aaaaaaaaaa" || lines[1] != "bbbbbbbbbb" {
		t.Fatalf("the lines above the block must be untouched: %q", lines[:2])
	}
	if lines[2] != "cccccc"+"xx"+"cc" {
		t.Fatalf("unexpected overlay line: %q", lines[2])
	}
	if lines[3] != "dddddd"+"yy"+"dd" {
		t.Fatalf("unexpected overlay line: %q", lines[3])
	}
	// One empty line of margin above the bottom border, and two cells of
	// margin (padding + border) on the right.
	if lines[4] != "eeeeeeeeee" || lines[5] != "ffffffffff" {
		t.Fatalf("the bottom margin must stay empty: %q", lines[4:])
	}
	for index, line := range lines {
		if got := len([]rune(line)); got != 10 {
			t.Fatalf("line %d is %d cells wide, want 10: %q", index, got, line)
		}
	}
}

func TestOverlayBottomRightKeepsANSI(t *testing.T) {
	escape := "\x1b[31m"
	reset := "\x1b[0m"
	base := strings.Join([]string{
		"aaaaaaaaaa",
		"bbbbbbbbbb",
		escape + "cccccccccc" + reset,
		"dddddddddd",
		"eeeeeeeeee",
		"ffffffffff",
	}, "\n")
	out := OverlayBottomRight(base, "xx\nyy")
	lines := strings.Split(out, "\n")
	if len(lines) != 6 {
		t.Fatalf("overlay changed the line count: %q", lines)
	}
	if got := ansi.Strip(lines[2]); got != "ccccccxxcc" {
		t.Fatalf("the covered line lost its styling: %q", got)
	}
	if !strings.Contains(lines[2], escape) {
		t.Fatalf("the base escape was dropped: %q", lines[2])
	}
	if got := lipgloss.Width(lines[2]); got != 10 {
		t.Fatalf("covered line is %d cells wide, want 10", got)
	}
}

func TestOverlayBottomRightSkipsTinyBase(t *testing.T) {
	base := "a\nb"
	if out := OverlayBottomRight(base, "xxxxx\nxxxxx"); out != base {
		t.Fatalf("overlay on a too small base must be a no-op: %q", out)
	}
	if out := OverlayBottomRight(base, "xx\nyy\nzz"); out != base {
		t.Fatalf("overlay taller than the base must be a no-op: %q", out)
	}
	narrow := strings.Join([]string{"aaaaa", "bbbbb", "ccccc", "ddddd", "eeeee"}, "\n")
	if out := OverlayBottomRight(narrow, "xxx\nyyy"); out != narrow {
		t.Fatalf("overlay wider than the base must be a no-op: %q", out)
	}
}

func TestWrapRunesKeepsTheCursorMarker(t *testing.T) {
	text := strings.Repeat("z", 15) + "▌" + strings.Repeat("z", 15)
	lines := WrapRunes(text, 10)
	found := false
	for _, line := range lines {
		if strings.Contains(line, "▌") {
			found = true
		}
	}
	if !found {
		t.Fatalf("cursor marker lost while wrapping: %q", lines)
	}
	if strings.Contains(strings.Join(lines, ""), "…") {
		t.Fatal("wrap introduced an ellipsis")
	}
}
