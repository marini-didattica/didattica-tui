package app

import (
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
)

type bigGlyph [3]string

var bigGlyphs = map[rune]bigGlyph{
	'A':  {"▄▀▄", "█▀█", "▀ ▀"},
	'B':  {"█▀▄", "█▀▄", "▀▀ "},
	'C':  {"▄▀▀", "█  ", "▀▀ "},
	'D':  {"█▀▄", "█ █", "▀▀ "},
	'E':  {"█▀▀", "█▀ ", "▀▀ "},
	'F':  {"█▀▀", "█▀ ", "▀  "},
	'G':  {"▄▀▀", "█ █", "▀▀ "},
	'H':  {"█ █", "█▀█", "▀ ▀"},
	'I':  {"▀█▀", " █ ", "▀█▀"},
	'J':  {"  █", "  █", "▀▀ "},
	'K':  {"█ █", "█▀▄", "▀ ▀"},
	'L':  {"█  ", "█  ", "▀▀ "},
	'M':  {"█▄█", "█ █", "▀ ▀"},
	'N':  {"█▄ ", "█ █", "▀ ▀"},
	'O':  {"▄▀▄", "█ █", "▀▀ "},
	'P':  {"█▀▄", "█▀ ", "▀  "},
	'Q':  {"▄▀▄", "█ █", "▀▀▄"},
	'R':  {"█▀▄", "█▀▄", "▀ ▀"},
	'S':  {"▄▀▀", "▀▀▄", "▀▀ "},
	'T':  {"▀█▀", " █ ", " ▀ "},
	'U':  {"█ █", "█ █", "▀▀ "},
	'V':  {"█ █", "█ █", " ▀ "},
	'W':  {"█ █", "█▄█", "▀ ▀"},
	'X':  {"█ █", " ▀ ", "▀ ▀"},
	'Y':  {"█ █", " ▀ ", " ▀ "},
	'Z':  {"▀▀█", " ▀ ", "█▀▀"},
	' ':  {"   ", "   ", "   "},
	'-':  {"   ", "▀▀▀", "   "},
	'\'': {" ▀ ", "   ", "   "},
	'.':  {"   ", "   ", " ▀ "},
	'?':  {"▄▀▄", " ▀ ", " ▀ "},
}

func normalizeBigText(value string) string {
	var out []rune
	for _, r := range strings.ToUpper(value) {
		switch r {
		case 'À', 'Á', 'Â', 'Ä':
			r = 'A'
		case 'È', 'É', 'Ê', 'Ë':
			r = 'E'
		case 'Ì', 'Í', 'Î', 'Ï':
			r = 'I'
		case 'Ò', 'Ó', 'Ô', 'Ö':
			r = 'O'
		case 'Ù', 'Ú', 'Û', 'Ü':
			r = 'U'
		case 'Ç':
			r = 'C'
		case 'Ñ':
			r = 'N'
		}
		if r == ' ' || r == '-' || r == '\'' || r == '.' {
			out = append(out, r)
			continue
		}
		if unicode.IsLetter(r) {
			out = append(out, r)
		}
	}
	return strings.TrimSpace(string(out))
}

// bigTextLines renders a short name as three blocky rows. It returns false if
// the text would overflow the available width, so callers can fall back to the
// normal single-line name.
func bigTextLines(value string, width int) ([]string, bool) {
	text := normalizeBigText(value)
	if text == "" {
		return nil, false
	}
	rows := [3]string{}
	for index, r := range text {
		glyph, ok := bigGlyphs[r]
		if !ok {
			glyph = bigGlyphs['?']
		}
		if index > 0 {
			for row := range rows {
				rows[row] += " "
			}
		}
		for row := range rows {
			rows[row] += glyph[row]
		}
	}
	if lipgloss.Width(rows[0]) > width {
		return nil, false
	}
	lines := make([]string, 3)
	for index, row := range rows {
		lines[index] = centerText(row, width)
	}
	return lines, true
}
