package netrc

import (
	"fmt"
	"strings"
	"unicode"
)

// SetMachine returns netrc content where the entry for machine has the given login and password. It
// replaces the first existing entry for machine, or adds one before any default entry, because some
// clients stop reading at the default entry. Other entries, comments, and macros are preserved.
func SetMachine(content, machine, login, password string) (updated string, err error) {
	for _, value := range []string{machine, login, password} {
		if value == "" || strings.ContainsFunc(value, unicode.IsSpace) {
			return "", fmt.Errorf("netrc values must be non-empty and must not contain whitespace: %q", value)
		}
	}
	entry := fmt.Sprintf("machine %s\n  login %s\n  password %s", machine, login, password)

	tokens := tokenize(content)
	entryStart, entryEnd, defaultStart := -1, -1, -1
	for i := 0; i < len(tokens); i++ {
		switch tokens[i].value {
		case "default":
			if entryStart >= 0 && entryEnd < 0 {
				entryEnd = tokens[i-1].end
			}
			if defaultStart < 0 {
				defaultStart = tokens[i].start
			}
		case "machine", "macdef":
			if entryStart >= 0 && entryEnd < 0 {
				entryEnd = tokens[i-1].end
			}
			if tokens[i].value == "machine" && entryStart < 0 && i+1 < len(tokens) && tokens[i+1].value == machine {
				entryStart = tokens[i].start
			}
			i++
		case "login", "password", "account":
			i++
		}
	}
	if entryStart >= 0 && entryEnd < 0 {
		entryEnd = tokens[len(tokens)-1].end
	}

	if entryStart >= 0 {
		return content[:entryStart] + entry + content[entryEnd:], nil
	}
	if defaultStart >= 0 {
		return content[:defaultStart] + entry + "\n" + content[defaultStart:], nil
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content + entry + "\n", nil
}

type token struct {
	value      string
	start, end int
}

// tokenize splits netrc content into whitespace-separated tokens. It skips comments, which run from a
// token that starts with # to the end of the line, and macro bodies, which run from the line after
// "macdef name" to the next blank line.
func tokenize(content string) (tokens []token) {
	i := 0
	for i < len(content) {
		if unicode.IsSpace(rune(content[i])) {
			i++
			continue
		}
		start := i
		for i < len(content) && !unicode.IsSpace(rune(content[i])) {
			i++
		}
		if content[start] == '#' {
			i = findIndexFrom(content, "\n", i, len(content))
			continue
		}
		tokens = append(tokens, token{value: content[start:i], start: start, end: i})

		if len(tokens) >= 2 && tokens[len(tokens)-2].value == "macdef" {
			i = findIndexFrom(content, "\n\n", i, len(content))
		}
	}
	return tokens
}

// findIndexFrom returns the index of substr in s at or after from, or notFound if s does not contain it.
func findIndexFrom(s, substr string, from, notFound int) int {
	index := strings.Index(s[from:], substr)
	if index < 0 {
		return notFound
	}
	return from + index
}
