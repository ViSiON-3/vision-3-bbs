package configeditor

import (
	"strings"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
)

// fieldType defines the edit behavior for a field.
type fieldType int

const (
	ftString    fieldType = iota // Free-text string input
	ftInteger                    // Integer with min/max validation
	ftYesNo                      // Y/N boolean toggle
	ftDisplay                    // Read-only display
	ftLookup                     // Lookup picker (select from list)
	ftColorRamp                  // Colour ramp, edited in the ramp editor (color_ramp.go)
	ftColorAttr                  // DOS colour attribute 0-255, picked in color_attr.go
)

// LookupItem represents a selectable item in a lookup picker.
type LookupItem struct {
	Value   string // stored value (e.g. "1")
	Display string // shown in picker list (e.g. "Local Conferences (LOCAL)")
}

// fieldDef defines a single editable field on a config screen.
type fieldDef struct {
	Label       string    // Display label
	Help        string    // 1-line help text shown when field is active
	Type        fieldType // Edit type
	Col         int       // Column position (x) inside box
	Row         int       // Row position (y) inside box
	Width       int       // Input field width
	MaxLen      int       // Max input length; 0 = Width. Longer values scroll while editing
	Min         int       // Minimum value (for ftInteger)
	Max         int       // Maximum value (for ftInteger)
	Masked      bool      // Show '*' characters when not actively editing
	Get         func() string
	Set         func(val string) error
	AfterSet    func(m *Model, val string) // called after Set succeeds, on the current model
	LookupItems func() []LookupItem        // provider for ftLookup
	// Source, on a colour field, names where the value shown comes from
	// ("theme", "board override", ...); it is drawn after the swatch.
	Source func() string
	// Inherit, on a field whose value can be an override, removes the
	// override so the inherited value shows again ("Use theme default",
	// the D key). It reports whether there was one to remove.
	Inherit func() bool
	// Strip puts Y/N fields with the same Row side by side after this
	// label, each under its StripName; Left and Right move between them.
	Strip, StripName string
}

// acsMaxLen is how long an ACS field accepts, whatever its width on screen:
// enough for a compound expression with readable names, roles and
// permissions, such as (LEVEL>=20&FLAG:M)|SYSOP. Longer values scroll while
// editing.
const acsMaxLen = 255

// charLimit returns the textinput character limit for f.
func (f fieldDef) charLimit() int {
	if f.MaxLen > 0 {
		return f.MaxLen
	}
	return f.Width
}

// maskValue replaces each rune in s with '*'.
func maskValue(s string) string {
	if s == "" {
		return s
	}
	return strings.Repeat("*", utf8.RuneCountInString(s))
}

// padRight pads a string to width with spaces, truncating if longer.
func padRight(s string, width int) string {
	return ansi.PadRight(ansi.TruncateRunes(s, width, ""), width)
}

// padLeft pads a string on the left to width.
func padLeft(s string, width int) string {
	return ansi.PadLeft(ansi.TruncateRunes(s, width, ""), width)
}

// centerText centers a string within a given width using visual (rune) width.
func centerText(s string, width int) string {
	// Truncate before centring so the box holds its shape: an over-long title
	// is cut to the column budget rather than pushing the border out. Matches
	// menueditor and usereditor. Editable values are not affected — the
	// textinput fields scroll horizontally while editing.
	return ansi.Center(ansi.TruncateRunes(s, width, ""), width)
}
