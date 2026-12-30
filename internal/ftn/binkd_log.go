package ftn

import (
	"os"
	"path/filepath"
	"strings"
)

// BinkdLogPath returns the file binkd.conf's log line names, or "" when there
// is none to read. A relative path is taken from bbsRoot, where binkd runs.
func BinkdLogPath(confPath, bbsRoot string) string {
	content, err := os.ReadFile(confPath)
	if err != nil {
		return ""
	}
	for _, line := range confLines(string(content)) {
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.EqualFold(fields[0], "log") {
			continue
		}
		path := strings.Trim(fields[1], `"`)
		if path != "" && !filepath.IsAbs(path) {
			path = filepath.Join(bbsRoot, path)
		}
		return path
	}
	return ""
}
