package menu

import "regexp"

var areaLightbarAnsiRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripAreaAnsi(s string) string {
	return areaLightbarAnsiRe.ReplaceAllString(s, "")
}

// scrollMargin is how many items stay in view past the highlight while there
// are more to scroll to.
const scrollMargin = 3

// scrollTop returns the first item to show so that selected is in view in a
// list of total items, visible at a time, that now starts at top.
func scrollTop(top, selected, visible, total int) int {
	margin := max(0, min(scrollMargin, (visible-1)/2))
	top = min(top, selected-margin)
	top = max(top, selected+margin-visible+1)
	return max(0, min(top, total-visible))
}

// accessibleConf is a minimal conference descriptor for lightbar navigation.
type accessibleConf struct {
	id   int
	name string
}

// nextConf returns the ID of the conference after confID in the list, wrapping around.
func nextConf(confs []accessibleConf, confID int) int {
	if len(confs) == 0 {
		return confID
	}
	for i, c := range confs {
		if c.id == confID {
			return confs[(i+1)%len(confs)].id
		}
	}
	return confs[0].id
}

// prevConf returns the ID of the conference before confID in the list, wrapping around.
func prevConf(confs []accessibleConf, confID int) int {
	if len(confs) == 0 {
		return confID
	}
	for i, c := range confs {
		if c.id == confID {
			return confs[(i-1+len(confs))%len(confs)].id
		}
	}
	return confs[len(confs)-1].id
}
