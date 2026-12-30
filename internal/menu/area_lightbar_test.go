package menu

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/editor"
)

// newTestPicker builds a picker over n string items with a simple item-line
// builder that records invocations, using a bytes.Buffer as the terminal.
func newTestPicker(n, visibleRows int) (*areaLightbarPicker[string], *bytes.Buffer, *[]string) {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf("item-%d", i)
	}
	var out bytes.Buffer
	calls := &[]string{}
	p := &areaLightbarPicker[string]{
		terminal:   &out,
		outputMode: ansi.OutputModeCP437,
		items:      items,
		buildItemLine: func(item string, displayIdx int) string {
			*calls = append(*calls, fmt.Sprintf("%s:%d", item, displayIdx))
			return item
		},
		termWidth:        80,
		termHeight:       24,
		itemAreaStartRow: 5,
		visibleRows:      visibleRows,
	}
	return p, &out, calls
}

func TestClampSelectionBounds(t *testing.T) {
	p, _, _ := newTestPicker(10, 5)

	p.selectedIndex = -3
	p.clampSelection()
	if p.selectedIndex != 0 {
		t.Errorf("negative selection: got %d, want 0", p.selectedIndex)
	}

	p.selectedIndex = 42
	p.clampSelection()
	if p.selectedIndex != 9 {
		t.Errorf("overshoot selection: got %d, want 9", p.selectedIndex)
	}
	// Selection past the window must scroll topIndex down.
	if p.topIndex != 5 {
		t.Errorf("topIndex after scroll down: got %d, want 5", p.topIndex)
	}

	// Selection above the window must scroll topIndex up.
	p.selectedIndex = 3
	p.clampSelection()
	if p.topIndex != 1 {
		t.Errorf("topIndex after scroll up: got %d, want 1", p.topIndex)
	}
}

// The highlight stays clear of the first and last rows while there are more
// items past them, so the caller sees what comes next.
func TestScrollKeepsItemsInView(t *testing.T) {
	const visible, total = 18, 60
	for name, tc := range map[string]struct{ from, to, step int }{
		"down": {0, total - 1, 1}, "up": {total - 1, 0, -1},
	} {
		top := scrollTop(0, tc.from, visible, total)
		for sel := tc.from; sel != tc.to+tc.step; sel += tc.step {
			next := scrollTop(top, sel, visible, total)
			if d := next - top; d < -1 || d > 1 {
				t.Errorf("%s to %d: the list jumped %d rows", name, sel, d)
			}
			top = next
			above, below := sel-top, top+visible-1-sel
			if above < min(scrollMargin, sel) || below < min(scrollMargin, total-1-sel) {
				t.Errorf("%s to %d: %d rows above and %d below", name, sel, above, below)
			}
		}
	}
	if got := scrollTop(4, 2, visible, 5); got != 0 {
		t.Errorf("a list that fits is scrolled to %d", got)
	}
	for sel := range 10 { // two rows leave no room for a margin
		if top := scrollTop(0, sel, 2, 10); sel < top || sel > top+1 {
			t.Errorf("item %d is off a 2-row window at %d", sel, top)
		}
	}
}

func TestClampSelectionEmptyList(t *testing.T) {
	p, _, _ := newTestPicker(0, 5)
	p.selectedIndex, p.topIndex = 7, 3
	p.clampSelection()
	if p.selectedIndex != 0 || p.topIndex != 0 {
		t.Errorf("empty list: got (%d,%d), want (0,0)", p.selectedIndex, p.topIndex)
	}
}

func TestMoveSelection(t *testing.T) {
	p, _, _ := newTestPicker(20, 5)

	p.moveSelection(editor.KeyArrowDown)
	if p.selectedIndex != 1 {
		t.Errorf("arrow down: got %d, want 1", p.selectedIndex)
	}
	p.moveSelection(editor.KeyArrowUp)
	if p.selectedIndex != 0 {
		t.Errorf("arrow up: got %d, want 0", p.selectedIndex)
	}

	p.moveSelection(editor.KeyPageDown)
	if p.selectedIndex != 5 || p.topIndex != 5 {
		t.Errorf("page down: got (%d,%d), want (5,5)", p.selectedIndex, p.topIndex)
	}
	p.moveSelection(editor.KeyPageUp)
	if p.selectedIndex != 0 || p.topIndex != 0 {
		t.Errorf("page up: got (%d,%d), want (0,0)", p.selectedIndex, p.topIndex)
	}
	// Page up at the top must not push topIndex negative.
	p.moveSelection(editor.KeyPageUp)
	if p.topIndex != 0 {
		t.Errorf("page up at top: topIndex got %d, want 0", p.topIndex)
	}

	p.moveSelection(editor.KeyEnd)
	if p.selectedIndex != 19 {
		t.Errorf("end: got %d, want 19", p.selectedIndex)
	}
	p.moveSelection(editor.KeyHome)
	if p.selectedIndex != 0 {
		t.Errorf("home: got %d, want 0", p.selectedIndex)
	}

	// Digit shortcuts: '3' selects index 2, '0' selects index 9.
	p.moveSelection('3')
	if p.selectedIndex != 2 {
		t.Errorf("digit 3: got %d, want 2", p.selectedIndex)
	}
	p.moveSelection('0')
	if p.selectedIndex != 9 {
		t.Errorf("digit 0: got %d, want 9", p.selectedIndex)
	}

	// Digit beyond list length is ignored.
	short, _, _ := newTestPicker(2, 5)
	short.moveSelection('9')
	if short.selectedIndex != 0 {
		t.Errorf("digit beyond list: got %d, want 0", short.selectedIndex)
	}
}

func TestRenderItemAreaInvokesBuilder(t *testing.T) {
	p, out, calls := newTestPicker(3, 5)
	p.topIndex, p.selectedIndex = 0, 1
	p.hiColorSeq = "\x1b[44m"

	if err := p.renderItemArea(); err != nil {
		t.Fatalf("renderItemArea: %v", err)
	}

	// Builder is called once per visible item with 1-based display index.
	want := []string{"item-0:1", "item-1:2", "item-2:3"}
	if len(*calls) != len(want) {
		t.Fatalf("builder calls: got %v, want %v", *calls, want)
	}
	for i, w := range want {
		if (*calls)[i] != w {
			t.Errorf("call %d: got %q, want %q", i, (*calls)[i], w)
		}
	}

	// The selected row is rendered with the highlight sequence and reset.
	rendered := out.String()
	if !strings.Contains(rendered, "\x1b[44m"+padRight("item-1", 80)+"\x1b[0m") {
		t.Errorf("selected row not highlighted; output: %q", rendered)
	}
	if !strings.Contains(rendered, "item-0") || !strings.Contains(rendered, "item-2") {
		t.Errorf("unselected rows missing; output: %q", rendered)
	}
}

// renderItemArea clamps the highlighted row's stripped text to termWidth
// with len(stripped) and stripped[:p.termWidth] — both byte counts. The row
// text comes from area Tag/Name/Description, which can hold multi-byte
// characters, so a byte-based clamp can split it mid-rune.
func TestRenderItemAreaHighlightedRowClampsByRunes(t *testing.T) {
	// 20 CJK runes = 60 bytes, well past termWidth=10.
	longName := strings.Repeat("日", 20)
	p, out, _ := newTestPicker(1, 5)
	p.buildItemLine = func(item string, displayIdx int) string { return longName }
	p.termWidth = 10
	p.selectedIndex = 0
	p.hiColorSeq = "\x1b[44m"
	p.outputMode = ansi.OutputModeUTF8

	if err := p.renderItemArea(); err != nil {
		t.Fatalf("renderItemArea: %v", err)
	}

	// A rune-correct clamp keeps all 10 runes of the highlighted row (it is
	// clamped to termWidth runes, not bytes).
	if got, want := strings.Count(out.String(), "日"), 10; got != want {
		t.Errorf("highlighted row has %d intact '日' runes, want %d (output %q)", got, want, out.String())
	}
}

func TestComputeLayout(t *testing.T) {
	p, _, _ := newTestPicker(1, 0)
	p.termHeight = 24
	p.computeLayout(4)
	if p.itemAreaStartRow != 5 || p.separatorRow != 23 || p.hintRow != 24 || p.visibleRows != 18 {
		t.Errorf("layout 24-row: got start=%d sep=%d hint=%d vis=%d",
			p.itemAreaStartRow, p.separatorRow, p.hintRow, p.visibleRows)
	}

	// Tiny terminal: separator pushed below header, visibleRows floored at 3.
	p.termHeight = 5
	p.computeLayout(10)
	if p.separatorRow != 12 || p.visibleRows != 3 {
		t.Errorf("layout tiny: got sep=%d vis=%d, want sep=12 vis=3", p.separatorRow, p.visibleRows)
	}
}

func TestResolveTermDims(t *testing.T) {
	w, h := resolveTermDims(nil, 0, 0)
	if w != 80 || h != 24 {
		t.Errorf("defaults: got %dx%d, want 80x24", w, h)
	}
	w, h = resolveTermDims(nil, 132, 50)
	if w != 132 || h != 50 {
		t.Errorf("explicit: got %dx%d, want 132x50", w, h)
	}
}
