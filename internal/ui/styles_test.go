package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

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
