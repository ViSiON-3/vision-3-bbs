package ftn

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// BinkdLogPath returns the file binkd.conf's log line names, or "" when there
// is none to read. binkd takes the last of several. A relative path is taken
// from bbsRoot, where binkd runs.
func BinkdLogPath(confPath, bbsRoot string) string {
	content, err := os.ReadFile(confPath)
	if err != nil {
		return ""
	}
	path := ""
	for _, line := range confLines(string(content)) {
		words := binkdWords(line)
		if len(words) >= 2 && words[1] != "" && strings.EqualFold(words[0], "log") {
			path = words[1]
		}
	}
	if path != "" && !filepath.IsAbs(path) {
		path = filepath.Join(bbsRoot, path)
	}
	return path
}

// binkdWords splits a binkd.conf line as binkd does: at spaces outside double
// quotes, up to a word that starts with #. A backslash keeps the space, quote
// or backslash after it. binkd's other escapes and its %VAR% are left as they
// are; they have no use in a path.
func binkdWords(line string) []string {
	var words []string
	var word strings.Builder
	inWord, isQuoted := false, false
	runes := []rune(line)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch {
		case c == '"':
			inWord, isQuoted = true, !isQuoted
		case unicode.IsSpace(c) && !isQuoted:
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		case c == '#' && !inWord:
			return words
		default:
			if c == '\\' && i+1 < len(runes) && strings.ContainsRune(" \"\\", runes[i+1]) {
				i++
				c = runes[i]
			}
			inWord = true
			word.WriteRune(c)
		}
	}
	if inWord {
		words = append(words, word.String())
	}
	return words
}
