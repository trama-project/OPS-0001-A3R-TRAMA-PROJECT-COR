package mcp

import "strings"

// isSensitiveFlagName applies the sensitive-name rule to a flag name (without
// leading dashes). A flag whose first word is "no" and has more words
// (--no-auth, --no-password, --no_token, --noAuth) is not sensitive.
func isSensitiveFlagName(name string) bool {
	words := splitNameWords(name)
	if len(words) > 1 && words[0] == "no" {
		return false
	}
	return isSensitiveName(name)
}

func isShortSingleOption(value string) bool {
	if len(value) != 2 || value[0] != '-' || value[1] == '-' {
		return false
	}
	c := value[1]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// isFlagValueCandidate reports whether the token after a sensitive flag is a
// value. A long flag (--x) stays a flag and a one-letter short option (-v) is
// not a value; a single-dash token such as -abc123 is a value.
func isFlagValueCandidate(value string) bool {
	if strings.HasPrefix(value, "--") {
		return false
	}
	if isShortSingleOption(value) {
		return false
	}
	return true
}
