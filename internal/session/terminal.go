package session

import "strconv"

// TerminalKeys lists the optional DOORDROP.INI fields supplied by login
// detection, in display order. Screen geometry and encoding are managed
// separately because they can change after login.
func TerminalKeys() []string {
	return []string{
		"TERM_NAME", "TERM_CTERM", "TERM_RIP", "TERM_BACKSPACE", "TERM_STATUS_CONTROL",
		"TERM_PIXEL_COLS", "TERM_PIXEL_ROWS", "TERM_CELL_WIDTH", "TERM_CELL_HEIGHT",
		"TERM_SIXEL", "TERM_PPM", "TERM_JXL", "TERM_SNDFILE", "TERM_MOUSE",
		"TERM_KEYS_EVDEV", "TERM_KEYS_KITTY", "TERM_DOORWAY", "TERM_FONTS_LOADABLE",
		"TERM_BRIGHT_BG", "TERM_PALETTE", "TERM_FONT_SELECT", "TERM_PALETTE_EXT",
	}
}

// Fields returns a fresh copy for each consumer. An absent key means no
// valid reply; an explicit negative reply is the string "0".
func (c TerminalCapabilities) Fields() map[string]string {
	m := map[string]string{}
	for k, v := range map[string]string{"TERM_NAME": c.Name, "TERM_CTERM": c.CTerm, "TERM_RIP": c.RIP, "TERM_JXL": string(c.JXL), "TERM_SNDFILE": string(c.Sound)} {
		if v != "" {
			m[k] = v
		}
	}
	for k, v := range map[string]bool{
		"TERM_DOORWAY": c.CTerm != "", "TERM_FONTS_LOADABLE": c.Fonts, "TERM_BRIGHT_BG": c.BrightBG,
		"TERM_PALETTE": c.Palette, "TERM_FONT_SELECT": c.FontSelect, "TERM_PALETTE_EXT": c.PaletteExt,
		"TERM_KEYS_EVDEV": c.Evdev, "TERM_KEYS_KITTY": c.Kitty, "TERM_STATUS_CONTROL": c.StatusControl,
		"TERM_SIXEL": c.Sixel, "TERM_PPM": c.PPM,
	} {
		if v {
			m[k] = "1"
		}
	}
	if c.Mouse > 0 {
		m["TERM_MOUSE"] = strconv.Itoa(c.Mouse)
	}
	if c.Backspace > 0 {
		m["TERM_BACKSPACE"] = strconv.Itoa(c.Backspace)
	}
	if c.CellWidth > 0 && c.CellHeight > 0 {
		m["TERM_CELL_WIDTH"] = strconv.Itoa(c.CellWidth)
		m["TERM_CELL_HEIGHT"] = strconv.Itoa(c.CellHeight)
	}
	if c.PixelCols > 0 && c.PixelRows > 0 {
		m["TERM_PIXEL_COLS"] = strconv.Itoa(c.PixelCols)
		m["TERM_PIXEL_ROWS"] = strconv.Itoa(c.PixelRows)
	}
	return m
}
