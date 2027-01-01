package mcp

import (
	"errors"
	"regexp"
	"strings"
)

var envRefExact = regexp.MustCompile(`^(?:\$\{env:([A-Za-z_][A-Za-z0-9_]*)\}|\{env:([A-Za-z_][A-Za-z0-9_]*)\})$`)
var envRefAnywhere = regexp.MustCompile(`(?:\$\{env:([A-Za-z_][A-Za-z0-9_]*)\}|\{env:([A-Za-z_][A-Za-z0-9_]*)\})`)
var defaultRefPattern = regexp.MustCompile(`\$\{([A-Z_][A-Z0-9_]*):-[^}]*\}`)

var errMalformedRef = errors.New("malformed variable reference")

// scanRefNames lists every ${NAME} occurrence of s and rejects any `${` that
// does not open a complete reference. A reserved TRAMA_LOOM reference is
// rejected unless allowLoom is true.
func scanRefNames(s string, allowLoom bool) ([]string, error) {
	var names []string
	for i := 0; i < len(s); {
		idx := strings.Index(s[i:], "${")
		if idx < 0 {
			break
		}
		start := i + idx
		j := start + 2
		if j >= len(s) || !isRefStart(s[j]) {
			return nil, errMalformedRef
		}
		k := j + 1
		for k < len(s) && isRefChar(s[k]) {
			k++
		}
		if k >= len(s) || s[k] != '}' {
			return nil, errMalformedRef
		}
		name := s[j:k]
		if name == LoomRef && !allowLoom {
			return nil, errMalformedRef
		}
		names = append(names, name)
		i = k + 1
	}
	return names, nil
}

func isRefStart(r byte) bool {
	return r == '_' || (r >= 'A' && r <= 'Z')
}

func isRefChar(r byte) bool {
	return isRefStart(r) || (r >= '0' && r <= '9')
}

// HasMalformedRef reports whether s contains a `${` that does not open a valid
// ${NAME} reference. TRAMA_LOOM is a valid reference for this check.
func HasMalformedRef(s string) bool {
	_, err := scanRefNames(s, true)
	return err != nil
}

// replaceRefsOpenCode translates every ${NAME} reference of s to {env:NAME},
// leaving TRAMA_LOOM untouched because it is resolved before translation.
func replaceRefsOpenCode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		idx := strings.Index(s[i:], "${")
		if idx < 0 {
			b.WriteString(s[i:])
			break
		}
		start := i + idx
		names, err := scanRefNames(s[start:], true)
		if err != nil || len(names) == 0 {
			b.WriteString(s[i:])
			break
		}
		// Find the end of the first reference to replace it in place.
		j := start + 2
		for j < len(s) && isRefChar(s[j]) {
			j++
		}
		if j >= len(s) || s[j] != '}' {
			b.WriteString(s[i:])
			break
		}
		name := s[start+2 : j]
		b.WriteString(s[i:start])
		if name == LoomRef {
			b.WriteString(s[start : j+1])
		} else {
			b.WriteString("{env:" + name + "}")
		}
		i = j + 1
	}
	return b.String()
}

func envRefExactName(value string) (string, bool) {
	match := envRefExact.FindStringSubmatch(value)
	if match == nil {
		return "", false
	}
	if match[1] != "" {
		return match[1], true
	}
	return match[2], true
}

func replaceEnvRefs(value string) string {
	return envRefAnywhere.ReplaceAllStringFunc(value, func(match string) string {
		parts := envRefAnywhere.FindStringSubmatch(match)
		if parts[1] != "" {
			return "${" + parts[1] + "}"
		}
		return "${" + parts[2] + "}"
	})
}

// replaceDefaults turns ${NAME:-default} into ${NAME}, adding each variable once
// to seen. The default is discarded and never returned.
func replaceDefaults(value string, seen map[string]bool, vars *[]string) string {
	return defaultRefPattern.ReplaceAllStringFunc(value, func(match string) string {
		parts := defaultRefPattern.FindStringSubmatch(match)
		name := parts[1]
		if seen != nil && !seen[name] {
			seen[name] = true
			if vars != nil {
				*vars = append(*vars, name)
			}
		}
		return "${" + name + "}"
	})
}

func containsInputPlaceholder(value string) bool {
	return strings.Contains(value, "${input:")
}
