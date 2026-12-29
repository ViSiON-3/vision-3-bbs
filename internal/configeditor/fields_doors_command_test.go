package configeditor

import (
	"path/filepath"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

func TestMenuCommandDoorEditorRoundTripAndFields(t *testing.T) {
	m := newDoorModel(map[string]config.DoorConfig{})
	m.insertRecord()
	m.recordEditIdx = 0
	for _, f := range m.fieldsDoor() {
		if f.Label == "Type" {
			for _, item := range f.LookupItems() {
				if item.Value == "menu_command" {
					if err := f.Set(item.Value); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	want := map[string]bool{"Code": true, "Name": true, "Type": true, "Command": true, "Min Access Level": true, "ACS": true, "Category": true, "Description": true, "Hidden": true, "Sort Order": true}
	for _, f := range m.fieldsDoor() {
		if !want[f.Label] {
			t.Errorf("irrelevant field %s", f.Label)
		}
		delete(want, f.Label)
		if f.Label == "Command" {
			if err := f.Set("RUN:TOPTEN posts"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(want) > 0 {
		t.Fatalf("missing fields %v", want)
	}
	dir := t.TempDir()
	if err := saveDoors(dir, m.configs.Doors); err != nil {
		t.Fatal(err)
	}
	doors, err := config.LoadDoors(filepath.Join(dir, "doors.json"))
	if err != nil {
		t.Fatal(err)
	}
	d := doors["NEWDOOR1"]
	if !d.IsMenuCommand() || d.Command != "RUN:TOPTEN posts" || doorTypeLabel(&d) != "Menu" {
		t.Fatalf("saved door %+v", d)
	}
}
