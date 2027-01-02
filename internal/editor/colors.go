package editor

import "fmt"

// ANSI foreground color codes of the eight normal colours
var ansiFg = map[int]int{
	0: 30, 1: 34, 2: 32, 3: 36, 4: 31, 5: 35, 6: 33, 7: 37,
}

// ANSI background color codes (standard)
var ansiBg = map[int]int{
	0: 40, 1: 44, 2: 42, 3: 46, 4: 41, 5: 45, 6: 43, 7: 47,
}

// colorCodeToAnsi converts a DOS-style color code (0-255) to ANSI escape sequence.
// Assumes Color = Background*16 + Foreground. With blackBg false a black
// background is left out, so the terminal's own background stays behind the
// text. It resets first: a bright foreground is bold plus the normal colour
// (DOS-era terminals don't know the aixterm codes, 90-97), and bold would carry
// into the next colour.
func colorCodeToAnsi(code int, blackBg bool) string {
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

	if bgAnsi == 40 && !blackBg {
		return fmt.Sprintf("\x1b[0;%sm", fg)
	}
	return fmt.Sprintf("\x1b[0;%s;%dm", fg, bgAnsi)
}
