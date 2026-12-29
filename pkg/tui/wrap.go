package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	xansi "github.com/charmbracelet/x/ansi"
)

// WordWrap wraps text to fit within the given visual width. ANSI escape
// sequences are preserved and not counted toward width.
func WordWrap(text string, width int) string {
	if width <= 0 || text == "" {
		return text
	}

	return xansi.Hardwrap(text, width, false)
}

// WrapInput wraps a long input line at the terminal width, accounting for
// the prompt prefix ("┃ " = 2 chars).
func WrapInput(input string, prefixLen, width int) []string {
	maxWidth := width - prefixLen
	if maxWidth <= 0 {
		maxWidth = 1
	}
	wrapped := WordWrap(input, maxWidth)
	return strings.Split(wrapped, "\n")
}

// WrapIndented wraps each line to width while keeping the original leading
// indent on continuation lines. Display width is used so CJK and other wide
// runes count as two columns. ANSI sequences are preserved and ignored for
// width. A non-positive width leaves text unchanged.
func WrapIndented(text string, width int) string {
	if width <= 0 || text == "" {
		return text
	}
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, wrapIndentedLine(line, width)...)
	}
	return strings.Join(out, "\n")
}

func wrapIndentedLine(line string, width int) []string {
	if width <= 0 || line == "" || xansi.StringWidth(line) <= width {
		return []string{line}
	}

	indent := visibleLeadingIndent(line)
	indentWidth := xansi.StringWidth(indent)
	if indentWidth >= width {
		indent = ""
		indentWidth = 0
	}

	var (
		out     []string
		cur     strings.Builder
		col     int
		wrapped bool
	)
	flush := func(nextWidth int) {
		out = append(out, cur.String())
		cur.Reset()
		col = 0
		wrapped = true
		// Keep continuation indent only when the next rune still fits.
		if indent != "" && indentWidth+nextWidth <= width {
			cur.WriteString(indent)
			col = indentWidth
		}
	}

	for i := 0; i < len(line); {
		if line[i] == 0x1b {
			seq, n := consumeANSI(line[i:])
			cur.WriteString(seq)
			i += n
			continue
		}
		r, size := utf8.DecodeRuneInString(line[i:])
		if r == utf8.RuneError && size == 1 {
			r = rune(line[i])
		}
		rw := xansi.StringWidth(string(r))
		if rw < 0 {
			rw = 0
		}
		if col+rw > width && col > 0 {
			flush(rw)
			// Drop a single wrap-point space so continuation indent stays aligned.
			if r == ' ' {
				i += size
				continue
			}
		}
		cur.WriteRune(r)
		col += rw
		i += size
	}
	if cur.Len() > 0 || !wrapped {
		out = append(out, cur.String())
	}
	if len(out) == 0 {
		return []string{line}
	}
	return out
}

func visibleLeadingIndent(line string) string {
	plain := xansi.Strip(line)
	var b strings.Builder
	for _, r := range plain {
		if r == ' ' || r == '\t' {
			b.WriteRune(r)
			continue
		}
		if unicode.IsSpace(r) {
			b.WriteRune(r)
			continue
		}
		break
	}
	return b.String()
}

func consumeANSI(s string) (string, int) {
	if s == "" || s[0] != 0x1b {
		if s == "" {
			return "", 0
		}
		return s[:1], 1
	}
	if len(s) == 1 {
		return s, 1
	}
	switch s[1] {
	case '[': // CSI
		i := 2
		for i < len(s) {
			c := s[i]
			i++
			if c >= 0x40 && c <= 0x7e {
				break
			}
		}
		return s[:i], i
	case ']': // OSC, terminated by BEL or ST
		i := 2
		for i < len(s) {
			if s[i] == 0x07 {
				i++
				break
			}
			if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
				i += 2
				break
			}
			i++
		}
		return s[:i], i
	default:
		return s[:2], 2
	}
}
