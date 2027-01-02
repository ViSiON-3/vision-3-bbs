package menu

import (
	"bytes"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/mattn/go-runewidth"
	"golang.org/x/term"
)

// colorCodeToAnsi converts a DOS-style color code (0-255) to ANSI escape sequence.
// Assumes Color = Background*16 + Foreground. A bright foreground is bold plus
// the normal colour, which every terminal knows; the aixterm codes (90-97) are
// unknown to DOS-era ones. terminalio.CompatWriter adds those for the modern
// terminals that need them.
func colorCodeToAnsi(code int) string {
	fgCode := code % 16
	bgCode := code / 16

	fg := fmt.Sprint(ansiFg[fgCode%8])
	if fgCode > 7 {
		fg = "1;" + fg
	}

	// Use standard background colors (40-47). Bright backgrounds (100-107) have less support.
	bgAnsi, okBg := ansiBg[bgCode%8]
	if !okBg {
		bgAnsi = 40 // Default to black background if invalid bg code
	}

	// Reset first, then apply colors (ensures clean state)
	return fmt.Sprintf("\x1b[0m\x1b[%s;%dm", fg, bgAnsi)
}

// wrapAnsiString wraps a string containing ANSI codes to a given width.
// NOTE: This is a simplified version and does NOT perfectly handle ANSI state across wrapped lines.
// It primarily prevents lines from exceeding the terminal width visually.
// containsAnsiArt detects if text contains ANSI art by checking for cursor positioning
// or other non-color ANSI escape sequences. ANSI art should not be word-wrapped.
func containsAnsiArt(text string) bool {
	// Check for cursor positioning commands: ESC[<row>;<col>H or ESC[<row>;<col>f
	// Also check for save/restore cursor, cursor up/down/forward/back
	// These indicate the text is using absolute positioning (ANSI art)
	ansiArtPatterns := []string{
		"\x1b[", // Start of ANSI sequence
	}

	hasAnsiSequence := false
	for _, pattern := range ansiArtPatterns {
		if strings.Contains(text, pattern) {
			hasAnsiSequence = true
			break
		}
	}

	if !hasAnsiSequence {
		return false
	}

	// Look for specific ANSI art indicators:
	// - Cursor positioning: ESC[n;mH or ESC[n;mf
	// - Cursor movement: ESC[nA, ESC[nB, ESC[nC, ESC[nD
	// - Save/restore cursor: ESC[s, ESC[u
	// - Column, row, next and previous line: ESC[nG, ESC[nd, ESC[nE, ESC[nF,
	//   the count optional as for the moves above
	ansiArtIndicators := regexp.MustCompile(`\x1b\[(\d+;\d+[HhFf]|\d*[ABCDsu]|\d*[GdEF])`)
	return ansiArtIndicators.MatchString(text)
}

// escapeLen returns the byte length of the escape sequence at s[i], or 0 if
// one does not start there. It is the single recognizer for the whole wrapping
// path: measuring, segmenting and hard-breaking all consult it, so none of
// them can disagree about where an escape ends.
//
// CSI is parsed to the ECMA-48 grammar rather than "digits and semicolons then
// a letter". That earlier shape missed the private forms (ESC[?25l), the
// colon-separated parameters of ITU-T T.416 (ESC[38:5:12m) and any sequence
// with an intermediate byte, so their bytes were counted as visible columns
// and a hard break could cut one in half.
func escapeLen(s string, i int) int {
	if i >= len(s) || s[i] != 0x1b {
		return 0
	}
	j := i + 1
	if j >= len(s) {
		return 1 // lone ESC at the end of the string
	}
	if s[j] != '[' {
		// Two-character escapes such as ESC(B, and anything else we do not
		// recognise, which is consumed a byte at a time.
		if s[j] == '(' || s[j] == ')' {
			if j+1 < len(s) {
				return j + 2 - i
			}
		}
		return 2
	}
	j++
	for j < len(s) && s[j] >= 0x30 && s[j] <= 0x3f { // parameter bytes 0-9 : ; < = > ?
		j++
	}
	for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f { // intermediate bytes
		j++
	}
	if j < len(s) && s[j] >= 0x40 && s[j] <= 0x7e { // final byte
		return j + 1 - i
	}
	return j - i // unterminated; consume what we saw
}

// stripEscapes removes every escape sequence from s, leaving what occupies
// columns on screen.
func stripEscapes(s string) string {
	if !strings.Contains(s, "\x1b") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if n := escapeLen(s, i); n > 0 {
			i += n
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// visibleColumns is the on-screen width of s for mode, escapes excluded. It is
// the measure wrapping uses, so anything that re-checks a wrapped line against
// the same budget must use it too or the two will disagree about the same
// line.
func visibleColumns(s string, mode ansi.OutputMode) int {
	// Encoding is judged on s itself, escapes and all: see columnWidth.
	return columnWidth(stripEscapes(s), utf8.ValidString(s), mode)
}

// wrapAnsiString word wraps a message body to width, leaving ANSI art, lines
// that already fit, and quote, tear and origin lines as they are. The reader
// reflows quote lines itself before this runs.
func wrapAnsiString(text string, width int, mode ansi.OutputMode) []string {
	return wrapAnsiLines(text, width, mode, isMessageTrailerOrQuote)
}

// wrapNewsString is wrapAnsiString for text that is not a message, such as a
// news item: every line word wraps, including one that only looks like a
// quote ("C:\> dir") or a tearline.
func wrapNewsString(text string, width int, mode ansi.OutputMode) []string {
	return wrapAnsiLines(text, width, mode, nil)
}

// isMessageTrailerOrQuote reports whether a message body line is a quote,
// tearline or origin line, which wrapAnsiString leaves as they are.
func isMessageTrailerOrQuote(plain string) bool {
	return isQuoteLine(plain) || isTearLine(plain) || isOriginLine(plain)
}

// wrapAnsiLines does the wrapping for wrapAnsiString and wrapNewsString. A
// line keep reports true for, given without escapes, is left as it is; keep
// may be nil.
func wrapAnsiLines(text string, width int, mode ansi.OutputMode, keep func(plain string) bool) []string {
	if width <= 0 {
		return strings.Split(text, "\n") // No wrapping if width is invalid
	}

	// Check if this is ANSI art (contains cursor positioning or movement commands)
	// ANSI art should NOT be word-wrapped as it uses absolute positioning
	if containsAnsiArt(text) {
		// Just split by newlines, don't word-wrap
		return strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	}

	var wrappedLines []string
	// Split input into lines first based on existing newlines
	inputLines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")

	for _, line := range inputLines {
		plainLine := stripEscapes(line)
		// Blank means ASCII whitespace, as the word splitter below counts it.
		// strings.TrimSpace also trims NBSP, the UTF-8 form of a CP437 0xFF
		// cell, and would drop a row of them along with its colour.
		if strings.Trim(plainLine, " \t\r\n\v\f") == "" {
			wrappedLines = append(wrappedLines, "")
			continue
		}
		if keep != nil && keep(plainLine) {
			wrappedLines = append(wrappedLines, line)
			continue
		}

		// Message bodies arrive as raw bytes that may be CP437 or UTF-8, so a
		// column is not always a byte. asUTF8 settles it once for the whole
		// line, the same way terminalio decides a span's encoding.
		asUTF8 := utf8.ValidString(line)

		// A line that already fits is left exactly as the author typed it.
		// Re-flowing it would collapse the runs of spaces that column-aligned
		// signatures, tables and ASCII boxes are built out of.
		if columnWidth(plainLine, asUTF8, mode) <= width {
			wrappedLines = append(wrappedLines, line)
			continue
		}

		wrappedLines = append(wrappedLines, wrapVisualLine(line, width, asUTF8, mode)...)
	}

	return wrappedLines
}

// clipColumns cuts s to at most width on-screen columns for mode, keeping
// every escape sequence (so colours still apply and reset) and dropping only
// visible text. Columns are measured as columnWidth measures them, with the
// encoding judged once on the whole of s.
func clipColumns(s string, width int, mode ansi.OutputMode) string {
	asUTF8 := utf8.ValidString(s)
	var b strings.Builder
	b.Grow(len(s))
	used := 0
	for i := 0; i < len(s); {
		if n := escapeLen(s, i); n > 0 {
			b.WriteString(s[i : i+n])
			i += n
			continue
		}
		size := 1
		if asUTF8 {
			_, size = utf8.DecodeRuneInString(s[i:])
		}
		w := columnWidth(s[i:i+size], asUTF8, mode)
		if used+w <= width {
			b.WriteString(s[i : i+size])
			used += w
		}
		i += size
	}
	return b.String()
}

// columnWidth is the on-screen width of escape-free text. Measure it the way
// the writer will actually render it, or wrapping decides against a width the
// terminal never sees.
//
// Message bodies are raw bytes that may be CP437 or UTF-8, and the two cannot
// be told apart byte by byte - plenty of adjacent CP437 pairs form a valid
// UTF-8 sequence - so asUTF8 is decided once per line, exactly as terminalio
// resolves the same ambiguity per span. Callers decide it on the line with its
// escapes still in: stripped, two CP437 bytes a colour change sat between can
// join into one valid rune and measure a column short, while the writer, which
// never sees them joined, sends both.
//
// A span that is not valid UTF-8 is CP437 and reaches the terminal untouched:
// one column per byte in either mode. A valid UTF-8 span depends on where it
// is going. UTF-8 mode passes it through, so display width applies and a CJK
// rune is two columns while a combining mark is none. CP437 mode folds each
// rune to a single CP437 byte, or to '?' where it does not map, so every rune
// is exactly one column whatever its display width.
func columnWidth(plain string, asUTF8 bool, mode ansi.OutputMode) int {
	if !asUTF8 {
		return len(plain)
	}
	if mode == ansi.OutputModeCP437 {
		return utf8.RuneCountInString(plain)
	}
	return runewidth.StringWidth(plain)
}

// wrapSeg is one run of a line: either whitespace or non-whitespace, never a
// mix. text is the run as it appeared, escapes included; codes is just those
// escapes, so a whitespace run that a line break swallows can still hand its
// colour on to the next line.
type wrapSeg struct {
	text  string
	codes string
	width int
	space bool
}

// splitWrapSegments breaks a line into alternating whitespace and word runs.
// Escape sequences carry no width, so they ride along with the run they sit in
// (or with the run that follows, when they open the line).
func splitWrapSegments(line string, asUTF8 bool, mode ansi.OutputMode) []wrapSeg {
	var segs []wrapSeg
	var text, codes, pending strings.Builder
	width := 0
	space := false
	open := false

	closeSeg := func() {
		if !open {
			return
		}
		segs = append(segs, wrapSeg{text: text.String(), codes: codes.String(), width: width, space: space})
		text.Reset()
		codes.Reset()
		width = 0
		open = false
	}

	for i := 0; i < len(line); {
		if line[i] == 0x1b {
			end := i + escapeLen(line, i)
			if open {
				text.WriteString(line[i:end])
				codes.WriteString(line[i:end])
			} else {
				pending.WriteString(line[i:end])
			}
			i = end
			continue
		}
		isSpace := line[i] == ' ' || line[i] == '\t'
		if !open || isSpace != space {
			closeSeg()
			space = isSpace
			open = true
			text.WriteString(pending.String())
			codes.WriteString(pending.String())
			pending.Reset()
		}
		n, w := 1, 1
		if asUTF8 {
			r, size := utf8.DecodeRuneInString(line[i:])
			n = size
			// One CP437 byte per rune on the way out, so one column; only a
			// UTF-8 terminal sees the rune's real display width.
			if mode != ansi.OutputModeCP437 {
				w = runewidth.RuneWidth(r)
			}
		}
		text.WriteString(line[i : i+n])
		width += w
		i += n
	}
	closeSeg()

	if pending.Len() > 0 {
		// A trailing reset, normally. Keep it on the tail of the line.
		if n := len(segs); n > 0 {
			segs[n-1].text += pending.String()
			segs[n-1].codes += pending.String()
		} else {
			segs = append(segs, wrapSeg{text: pending.String(), codes: pending.String()})
		}
	}
	return segs
}

// wrapVisualLine greedily wraps one over-long line at whitespace. Leading
// indent and interior spacing are kept; only the whitespace a break lands on
// is consumed, the way a terminal would. A word wider than the whole line is
// emitted oversized rather than cut mid-word.
func wrapVisualLine(line string, width int, asUTF8 bool, mode ansi.OutputMode) []string {
	var (
		out      []string
		cur      strings.Builder
		curWidth int
		broken   bool
	)

	flush := func() {
		out = append(out, cur.String())
		cur.Reset()
		curWidth = 0
		broken = true
	}

	for _, seg := range splitWrapSegments(line, asUTF8, mode) {
		if seg.space {
			switch {
			case curWidth == 0 && broken:
				// This run is the break itself; keep only its colour.
				cur.WriteString(seg.codes)
			case curWidth+seg.width <= width:
				cur.WriteString(seg.text)
				curWidth += seg.width
			default:
				flush()
				cur.WriteString(seg.codes)
			}
			continue
		}
		if curWidth > 0 && curWidth+seg.width > width {
			flush()
		}
		cur.WriteString(seg.text)
		curWidth += seg.width
	}

	switch {
	case curWidth > 0:
		out = append(out, cur.String())
	case cur.Len() > 0 && len(out) > 0:
		// Nothing visible left, only escapes - a trailing reset, typically.
		// Keep them on the last line rather than spending a row on them, so
		// the colour they close cannot bleed into the rest of the body.
		out[len(out)-1] += cur.String()
	case cur.Len() > 0:
		out = append(out, cur.String())
	}
	return out
}

// writeProcessedStringWithManualEncoding takes bytes that have already had pipe codes
// replaced with standard ANSI escapes and writes them to the terminal, handling
// character encoding manually based on the desired outputMode.
// It now correctly handles UTF-8 input strings containing ANSI codes.
func writeProcessedStringWithManualEncoding(terminal *term.Terminal, processedBytes []byte, outputMode ansi.OutputMode) error {
	var finalBuf bytes.Buffer
	i := 0
	processedString := string(processedBytes) // Work with the UTF-8 string

	for i < len(processedString) {
		// Check for ANSI escape sequence start
		if processedString[i] == '\x1b' { // <-- Corrected: Use character literal
			start := i
			// Find the end of the ANSI sequence (basic CSI parsing)
			if i+1 < len(processedString) && processedString[i+1] == '[' {
				i += 2 // Skip ESC [
				for i < len(processedString) {
					c := processedString[i]
					if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') { // Found terminator
						i++
						break
					}
					i++
					// Basic protection
					if i-start > 30 {
						slog.Warn("potential runaway ANSI sequence encountered")
						break
					}
				}
			} else {
				// Handle other potential escape sequences if necessary (e.g., ESC ( B )
				// For now, assume simple non-CSI escapes are short or handle known ones
				// Example: ESC ( B (designate US-ASCII) is 3 bytes
				if i+2 < len(processedString) && processedString[i+1] == '(' && processedString[i+2] == 'B' {
					i += 3
				} else {
					i++ // Just skip the ESC if unknown sequence
				}
			}
			// Write the entire ANSI sequence as is
			finalBuf.WriteString(processedString[start:i])
			continue // Continue outer loop
		}

		// Decode the next rune from the UTF-8 string
		r, size := utf8.DecodeRuneInString(processedString[i:])
		if r == utf8.RuneError && size <= 1 {
			// Invalid UTF-8 sequence, write a placeholder or skip
			finalBuf.WriteByte('?')
			i++ // Move past the invalid byte
			continue
		}

		// Now handle the valid rune 'r' based on outputMode
		if outputMode == ansi.OutputModeCP437 {
			if r < 128 {
				// ASCII character, write directly
				finalBuf.WriteByte(byte(r))
			} else if cp437Byte, ok := ansi.UnicodeToCP437[r]; ok {
				// Found a corresponding CP437 byte
				finalBuf.WriteByte(cp437Byte)
			} else {
				// Unicode character doesn't exist in CP437, write fallback
				finalBuf.WriteByte('?')
			}
		} else { // OutputModeUTF8 or OutputModeAuto (assuming UTF-8 if not CP437)
			// Write the original rune (which is already UTF-8)
			finalBuf.WriteRune(r)
		}

		i += size // Move past the processed rune
	}

	// Write the fully processed buffer to the terminal
	err := terminalio.WriteProcessedBytes(terminal, finalBuf.Bytes(), outputMode)
	return err
}

// ANSI foreground color codes of the eight normal colours
var ansiFg = map[int]int{
	0: 30, 1: 34, 2: 32, 3: 36, 4: 31, 5: 35, 6: 33, 7: 37,
}

// ANSI background color codes (standard, non-bright)
var ansiBg = map[int]int{
	0: 40, 1: 44, 2: 42, 3: 46, 4: 41, 5: 45, 6: 43, 7: 47,
	// Note: 40-47 are standard (darker) backgrounds
	// 100-107 would be bright backgrounds (less terminal support)
}
