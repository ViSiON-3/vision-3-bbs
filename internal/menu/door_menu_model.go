package menu

import (
	"sort"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"golang.org/x/text/cases"
)

type doorMenuEntry struct {
	code, name, description string
	category                bool
	door                    config.DoorConfig
}

// doorMenuGroups returns the doors the caller may see, by category. Unknown category names
// join Other; known but inaccessible categories never leak through Other.
// allows evaluates an ACS string for the caller. A door is listed when it is
// not hidden and passes doorRulesPass, the rule the DOOR handler applies at
// launch (doorAllowed); a category's own rules only decide whether the
// category, and so its doors, appear in this menu.
func doorMenuGroups(doors map[string]config.DoorConfig, cfg config.ServerConfig, level int, allows func(string) bool) map[string][]doorMenuEntry {
	cats := map[string]config.DoorCategory{}
	for _, cat := range cfg.DoorCategories {
		cats[cat.Code] = cat
	}
	groups := map[string][]doorMenuEntry{}
	for code, d := range doors {
		if d.Hidden || !doorRulesPass(d, level, allows) {
			continue
		}
		group := d.Category
		if cat, ok := cats[group]; ok {
			if cat.MinAccessLevel > level || !allows(cat.ACS) {
				continue
			}
		} else {
			group = "OTHER"
		}
		groups[group] = append(groups[group], doorMenuEntry{code: code, name: d.Name, description: d.Description, door: d})
	}
	return groups
}

// buildDoorMenuEntries is shared by both input modes: the categories, or the
// doors of one category or of a board without any.
func buildDoorMenuEntries(doors map[string]config.DoorConfig, cfg config.ServerConfig, category string, level int, allows func(string) bool, otherName string) []doorMenuEntry {
	cats := map[string]config.DoorCategory{}
	for _, cat := range cfg.DoorCategories {
		cats[cat.Code] = cat
	}
	groups := doorMenuGroups(doors, cfg, level, allows)
	var entries []doorMenuEntry
	if len(cats) > 0 && category == "" {
		for code, cat := range cats {
			if len(groups[code]) > 0 {
				entries = append(entries, doorMenuEntry{code: code, name: cat.Name, description: cat.Description, category: true})
			}
		}
		sort.Slice(entries, func(i, j int) bool {
			a, b := cats[entries[i].code], cats[entries[j].code]
			if a.SortOrder != b.SortOrder {
				return a.SortOrder < b.SortOrder
			}
			if !strings.EqualFold(a.Name, b.Name) {
				return strings.ToUpper(a.Name) < strings.ToUpper(b.Name)
			}
			return a.Code < b.Code
		})
		if len(groups["OTHER"]) > 0 {
			entries = append(entries, doorMenuEntry{code: "OTHER", name: otherName, category: true})
		}
		return entries
	}
	if category != "" {
		entries = groups[category]
	} else {
		for _, group := range groups {
			entries = append(entries, group...)
		}
	}
	order := cfg.DoorMenuSort
	if cat, ok := cats[category]; ok && cat.Sort != "" {
		order = cat.Sort
	}
	sortDoorEntries(entries, order)
	return entries
}

// searchDoorEntries flattens only the groups visible to this caller.
func searchDoorEntries(doors map[string]config.DoorConfig, cfg config.ServerConfig, query string, level int, allows func(string) bool, otherName string) []doorMenuEntry {
	names := map[string]string{"OTHER": otherName}
	for _, cat := range cfg.DoorCategories {
		names[cat.Code] = cat.Name
	}
	fold := cases.Fold()
	query = fold.String(query)
	matches := func(s string) bool { return strings.Contains(fold.String(s), query) }
	var entries []doorMenuEntry
	for code, group := range doorMenuGroups(doors, cfg, level, allows) {
		categoryMatch := matches(names[code])
		for _, entry := range group {
			if categoryMatch || matches(entry.name) || matches(entry.code) || matches(entry.description) {
				entries = append(entries, entry)
			}
		}
	}
	sortDoorEntries(entries, cfg.DoorMenuSort)
	return entries
}

func sortDoorEntries(entries []doorMenuEntry, order string) {
	sort.Slice(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		switch order {
		case "manual":
			if a.door.SortOrder != b.door.SortOrder {
				return a.door.SortOrder < b.door.SortOrder
			}
		case "config":
			if a.door.ConfigOrder != b.door.ConfigOrder {
				return a.door.ConfigOrder < b.door.ConfigOrder
			}
		case "code":
			return a.code < b.code
		default:
			if !strings.EqualFold(a.name, b.name) {
				return strings.ToUpper(a.name) < strings.ToUpper(b.name)
			}
		}
		return a.code < b.code
	})
}

func doorMenuPageSize(height, top, bottom, prompt, rowHeight int) int {
	if rowHeight < 1 {
		rowHeight = 1
	}
	// One spare line keeps the last prompt off the scrolling bottom row.
	return max(1, (height-top-bottom-prompt-1)/rowHeight)
}

// doorMenuMinCellWidth is the narrowest column worth drawing, separator
// included. It is 19 so the maximum of four columns fits in 80 columns with
// the last one left free. A terminal too narrow for the configured columns
// gets as many as fit, and at least one.
const doorMenuMinCellWidth = 19

// doorMenuFitColumns returns how many of cols columns fit in width, leaving
// the last column free as the rest of the layout does.
func doorMenuFitColumns(cols, width int) int {
	return max(1, min(cols, (width-1)/doorMenuMinCellWidth))
}
