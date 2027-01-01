package mcp

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// placeholderTokenPrefixes are the recognizable token prefixes whose marker
// forms are placeholders and never literal secrets.
var placeholderTokenPrefixes = []string{
	"sk-", "ghp_", "gho_", "ghu_", "ghs_", "github_pat_", "glpat-",
	"xoxa-", "xoxb-", "xoxp-", "xoxr-", "xoxs-", "akia",
}

var placeholderMarkerWords = map[string]bool{
	"your": true, "my": true, "api": true, "key": true, "apikey": true,
	"token": true, "secret": true, "password": true, "access": true,
	"client": true, "auth": true, "here": true, "goes": true,
	"insert": true, "replace": true, "replaceme": true, "change": true,
	"changeme": true, "me": true, "example": true, "placeholder": true,
}

var (
	placeholderTokenScan = regexp.MustCompile(`(?i)\b(?:sk-|ghp_|gho_|ghu_|ghs_|github_pat_|glpat-|xox[abprs]-|akia)[A-Za-z0-9_-]*`)
)

// isPlaceholder reports whether the complete value is a placeholder marker,
// strictly and without length or entropy heuristics.
func isPlaceholder(value string) bool {
	if value == "" || len([]rune(value)) > 60 {
		return false
	}
	if strings.HasPrefix(value, "<") && strings.HasSuffix(value, ">") && len(value) >= 2 {
		inner := value[1 : len(value)-1]
		if inner == "" {
			return false
		}
		for _, r := range inner {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '-' || r == '_' || r == '.' {
				continue
			}
			return false
		}
		return true
	}
	lower := strings.ToLower(value)
	for _, prefix := range placeholderTokenPrefixes {
		if !strings.HasPrefix(lower, prefix) {
			continue
		}
		rest := value[len(prefix):]
		if prefix == "akia" && (strings.HasPrefix(rest, "-") || strings.HasPrefix(rest, "_")) {
			rest = rest[1:]
		}
		return markerWords(rest)
	}
	return markerWords(value)
}

func markerWords(value string) bool {
	if value == "" {
		return false
	}
	segments := splitMarkerSegments(value)
	if len(segments) == 0 {
		return false
	}
	for _, segment := range segments {
		if segment == "" {
			return false
		}
		if !isMarkerWord(segment) {
			return false
		}
	}
	return hasMarker(segments)
}

func splitMarkerSegments(value string) []string {
	var out []string
	var current []rune
	for _, r := range value {
		if r == '-' || r == '_' {
			out = append(out, strings.ToLower(string(current)))
			current = current[:0]
			continue
		}
		current = append(current, r)
	}
	out = append(out, strings.ToLower(string(current)))
	return out
}

func isMarkerWord(word string) bool {
	if placeholderMarkerWords[word] {
		return true
	}
	return len(word) >= 3 && strings.Trim(word, "x") == ""
}

func hasMarker(words []string) bool {
	for i, word := range words {
		switch word {
		case "your", "replace", "replaceme", "changeme", "insert", "example", "placeholder", "here":
			return true
		case "change":
			if i+1 < len(words) && words[i+1] == "me" {
				return true
			}
		}
		if len(word) >= 3 && strings.Trim(word, "x") == "" {
			return true
		}
	}
	return false
}

func isTokenShapedPlaceholder(value string) bool {
	if !isPlaceholder(value) {
		return false
	}
	lower := strings.ToLower(value)
	for _, prefix := range placeholderTokenPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

type placeholderCtx struct {
	server      string
	other       map[string]bool
	used        map[string]bool
	warned      map[string]bool
	placeholder []string
	generated   map[string]int
}

func newPlaceholderCtx(server string, other map[string]bool) *placeholderCtx {
	otherCopy := map[string]bool{}
	for name := range other {
		otherCopy[name] = true
	}
	return &placeholderCtx{
		server:    server,
		other:     otherCopy,
		used:      map[string]bool{},
		warned:    map[string]bool{},
		generated: map[string]int{},
	}
}

func (p *placeholderCtx) unique(base string) string {
	name := base
	for i := 2; p.used[name] || p.other[name]; i++ {
		name = fmt.Sprintf("%s_%d", base, i)
	}
	p.used[name] = true
	return name
}

func (p *placeholderCtx) name(kind, key string) string {
	var name string
	switch kind {
	case "variable":
		candidate := sanitizeVarKey(key)
		if !reservedEnvKey(candidate) && !p.other[candidate] && !p.used[candidate] {
			p.used[candidate] = true
			return candidate
		}
		name = p.unique(VarName(p.server, key))
	case "flag", "parameter", "assignment", "header":
		if kind == "parameter" {
			decoded, err := url.QueryUnescape(key)
			if err == nil {
				key = decoded
			}
		}
		name = p.unique(VarName(p.server, key))
	default: // no context
		name = p.unique(VarName(p.server, "API_KEY"))
	}
	return name
}

func (p *placeholderCtx) ref(kind, key string) string {
	name := p.name(kind, key)
	p.generated[name]++
	if !p.warned[name] {
		p.warned[name] = true
		p.placeholder = append(p.placeholder, name)
	}
	return "${" + name + "}"
}

func (p *placeholderCtx) warnings() []string {
	out := append([]string(nil), p.placeholder...)
	sort.Strings(out)
	return out
}

func (p *placeholderCtx) generatedSnapshot() map[string]int {
	out := make(map[string]int, len(p.generated))
	for name, count := range p.generated {
		out[name] = count
	}
	return out
}

func (p *placeholderCtx) generatedSince(before map[string]int) map[string]bool {
	out := map[string]bool{}
	for name, count := range p.generated {
		if count > before[name] {
			out[name] = true
		}
	}
	return out
}

func (p *placeholderCtx) record(name string) {
	if name == "" || p.warned[name] {
		return
	}
	p.warned[name] = true
	p.placeholder = append(p.placeholder, name)
}

func containsTokenPlaceholder(text string) bool {
	for _, loc := range placeholderTokenScan.FindAllStringIndex(text, -1) {
		if isPlaceholder(text[loc[0]:loc[1]]) {
			return true
		}
	}
	return false
}

func placeholderNeedsReplacement(value string, sensitive bool) bool {
	if value == "" {
		return false
	}
	if sensitive && isPlaceholder(value) {
		return true
	}
	if isTokenShapedPlaceholder(value) || containsTokenPlaceholder(value) {
		return true
	}
	if sensitive {
		if _, rest, ok := splitBearerPrefix(value); ok && isPlaceholder(rest) {
			return true
		}
	}
	return false
}

// replaceWholePlaceholder replaces value when the whole value is a placeholder
// in a sensitive position or has token shape. It reports whether it changed.
func (p *placeholderCtx) replaceWholePlaceholder(value, kind, key string, sensitive bool) (string, bool) {
	if value == "" || !isPlaceholder(value) {
		return value, false
	}
	if !sensitive && !isTokenShapedPlaceholder(value) {
		return value, false
	}
	return p.ref(kind, key), true
}

// replaceTokenPlaceholders replaces every token-shaped placeholder span of
// value with a reference named with the given context.
func (p *placeholderCtx) replaceTokenPlaceholders(value, kind, key string) string {
	matches := placeholderTokenScan.FindAllStringIndex(value, -1)
	if len(matches) == 0 {
		return value
	}
	var b strings.Builder
	last := 0
	changed := false
	for _, loc := range matches {
		match := value[loc[0]:loc[1]]
		if !isPlaceholder(match) {
			continue
		}
		b.WriteString(value[last:loc[0]])
		b.WriteString(p.ref(kind, key))
		last = loc[1]
		changed = true
	}
	if !changed {
		return value
	}
	b.WriteString(value[last:])
	return b.String()
}

func (p *placeholderCtx) replaceValue(value, kind, key string, sensitive bool) (string, bool) {
	if value == "" {
		return value, false
	}
	if replaced, ok := p.replaceWholePlaceholder(value, kind, key, sensitive); ok {
		return replaced, true
	}
	replaced := p.replaceTokenPlaceholders(value, kind, key)
	return replaced, replaced != value
}

// substituteText replaces placeholders embedded in a larger text: connection
// strings, JSON text, flags/assignments, URLs and token-shaped markers.
func (p *placeholderCtx) substituteText(text string) string {
	if text == "" {
		return text
	}
	out := text
	out = p.replaceConnectionPlaceholders(out)
	out = p.replaceJSONPlaceholders(out)
	out = p.replaceEmbeddedFlagPlaceholders(out)
	out = p.replaceEmbeddedAssignmentPlaceholders(out)
	out = p.replaceURLsInText(out)
	out = p.replaceTokenPlaceholders(out, "default", "")
	return out
}

func (p *placeholderCtx) replaceConnectionPlaceholders(text string) string {
	matches := connectionPasswordPattern.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	for _, loc := range matches {
		candidate := text[loc[6]:loc[7]]
		if !isPlaceholder(candidate) {
			continue
		}
		b.WriteString(text[last:loc[6]])
		b.WriteString(p.ref("variable", "PASSWORD"))
		last = loc[7]
	}
	if b.Len() == 0 {
		return text
	}
	b.WriteString(text[last:])
	return b.String()
}

func (p *placeholderCtx) replaceJSONPlaceholders(text string) string {
	matches := jsonKeyValuePattern.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	changed := false
	for _, loc := range matches {
		rawKey := text[loc[2]:loc[3]]
		rawItem := text[loc[4]:loc[5]]
		var key, item string
		if err := jsonUnescape(rawKey, &key); err != nil {
			key = rawKey
		}
		if err := jsonUnescape(rawItem, &item); err != nil {
			item = rawItem
		}
		if !isSensitiveName(key) || !isPlaceholder(item) {
			continue
		}
		b.WriteString(text[last:loc[4]])
		b.WriteString(p.ref("variable", key))
		last = loc[5]
		changed = true
	}
	if !changed {
		return text
	}
	b.WriteString(text[last:])
	return b.String()
}

func jsonUnescape(raw string, target *string) error {
	return json.Unmarshal([]byte(`"`+raw+`"`), target)
}

func (p *placeholderCtx) replaceEmbeddedFlagPlaceholders(text string) string {
	matches := embeddedFlagPattern.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	changed := false
	for _, loc := range matches {
		flag := text[loc[2]:loc[3]]
		groupStart, groupEnd := 0, 0
		for _, idx := range [][2]int{{loc[4], loc[5]}, {loc[6], loc[7]}, {loc[8], loc[9]}} {
			if idx[0] >= 0 {
				groupStart, groupEnd = idx[0], idx[1]
				break
			}
		}
		if groupStart == 0 || groupEnd <= groupStart {
			continue
		}
		val := text[groupStart:groupEnd]
		name := strings.TrimPrefix(flag, "--")
		if !isSensitiveFlagName(name) || !isFlagValueCandidate(val) {
			continue
		}
		replaced, ok := p.replaceValue(val, "flag", name, true)
		if !ok {
			continue
		}
		b.WriteString(text[last:groupStart])
		b.WriteString(replaced)
		last = groupEnd
		changed = true
	}
	if !changed {
		return text
	}
	b.WriteString(text[last:])
	return b.String()
}

func (p *placeholderCtx) replaceEmbeddedAssignmentPlaceholders(text string) string {
	matches := embeddedEnvPattern.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	changed := false
	for _, loc := range matches {
		name := text[loc[2]:loc[3]]
		if !isEnvLikeName(name) {
			continue
		}
		groupStart, groupEnd := 0, 0
		for _, idx := range [][2]int{{loc[4], loc[5]}, {loc[6], loc[7]}, {loc[8], loc[9]}} {
			if idx[0] >= 0 {
				groupStart, groupEnd = idx[0], idx[1]
				break
			}
		}
		if groupStart == 0 || groupEnd <= groupStart {
			continue
		}
		val := text[groupStart:groupEnd]
		if !isSensitiveName(name) {
			if !isPlaceholder(val) && !placeholderTokenScan.MatchString(val) {
				continue
			}
		}
		sensitive := isSensitiveName(name)
		replaced, ok := p.replaceValue(val, "assignment", name, sensitive)
		if !ok {
			continue
		}
		b.WriteString(text[last:groupStart])
		b.WriteString(replaced)
		last = groupEnd
		changed = true
	}
	if !changed {
		return text
	}
	b.WriteString(text[last:])
	return b.String()
}

func (p *placeholderCtx) substituteArgs(args []string) []string {
	out := append([]string(nil), args...)
	for i := 0; i < len(out); i++ {
		arg := out[i]
		if arg == "--header" || arg == "-H" {
			if i+1 < len(out) {
				out[i+1] = p.substituteHeaderLine(out[i+1])
			}
			continue
		}
		if rest, ok := strings.CutPrefix(arg, "--header="); ok {
			out[i] = "--header=" + p.substituteHeaderLine(rest)
			continue
		}
		if rest, ok := strings.CutPrefix(arg, "-H="); ok {
			out[i] = "-H=" + p.substituteHeaderLine(rest)
			continue
		}
		if isSensitiveFlag(arg) && i+1 < len(out) && isFlagValueCandidate(out[i+1]) {
			name := strings.TrimPrefix(arg, "--")
			if replaced, ok := p.replaceValue(out[i+1], "flag", name, true); ok {
				out[i+1] = replaced
				i++
				continue
			}
		}
		if strings.HasPrefix(arg, "--") {
			body := arg[2:]
			if name, value, hasEq := strings.Cut(body, "="); hasEq && isSensitiveFlagName(name) {
				if replaced, ok := p.replaceValue(value, "flag", name, true); ok {
					out[i] = "--" + name + "=" + replaced
					continue
				}
			}
		} else if name, value, hasEq := strings.Cut(arg, "="); hasEq && isEnvLikeName(name) && isSensitiveName(name) {
			if replaced, ok := p.replaceValue(value, "assignment", name, true); ok {
				out[i] = name + "=" + replaced
				continue
			}
		}
		if colon := strings.Index(arg, ":"); colon > 0 && !strings.Contains(arg, "://") {
			name := strings.TrimSpace(arg[:colon])
			if validHeaderName(name) {
				out[i] = p.substituteHeaderLine(arg)
				continue
			}
		}
		out[i] = p.substituteText(arg)
	}
	return out
}

func (p *placeholderCtx) substituteHeaderLine(line string) string {
	colon := strings.Index(line, ":")
	if colon <= 0 {
		return p.substituteText(line)
	}
	name := strings.TrimSpace(line[:colon])
	if !validHeaderName(name) {
		return p.substituteText(line)
	}
	valueStart := colon + 1
	for valueStart < len(line) && line[valueStart] == ' ' {
		valueStart++
	}
	value := line[valueStart:]
	sensitive := strings.EqualFold(name, "Authorization") || isSensitiveName(name)
	if prefix, rest, ok := splitBearerPrefix(value); ok {
		if replaced, changed := p.replaceValue(rest, "header", name, sensitive || isTokenShapedPlaceholder(rest) || isPlaceholder(rest) && sensitive); changed {
			return line[:valueStart] + prefix + replaced
		}
		return p.substituteText(line)
	}
	if replaced, ok := p.replaceValue(value, "header", name, sensitive); ok {
		return line[:valueStart] + replaced
	}
	return p.substituteText(line)
}

func (p *placeholderCtx) substituteEnvValue(key, value string) string {
	sensitive := isSensitiveName(key)
	if replaced, ok := p.replaceWholePlaceholder(value, "variable", key, sensitive); ok {
		return replaced
	}
	if placeholderTokenScan.MatchString(value) {
		return p.replaceTokenPlaceholders(value, "variable", key)
	}
	return value
}

func (p *placeholderCtx) substituteHeaderValue(key, value string) string {
	sensitive := strings.EqualFold(key, "Authorization") || isSensitiveName(key)
	if prefix, rest, ok := splitBearerPrefix(value); ok {
		if replaced, changed := p.replaceValue(rest, "header", key, sensitive); changed {
			return prefix + replaced
		}
		return value
	}
	if replaced, ok := p.replaceValue(value, "header", key, sensitive); ok {
		return replaced
	}
	return value
}

func (p *placeholderCtx) substituteURL(raw string) string {
	if raw == "" {
		return raw
	}
	base := raw
	fragment := ""
	hasFragment := false
	if hash := strings.Index(base, "#"); hash >= 0 {
		fragment = base[hash+1:]
		base = base[:hash]
		hasFragment = true
	}
	query := ""
	hasQuery := false
	if q := strings.Index(base, "?"); q >= 0 {
		query = base[q+1:]
		base = base[:q]
		hasQuery = true
	}
	base = p.substituteURLBase(base)
	if hasQuery {
		query = p.substituteURLParams(query)
	}
	if hasFragment {
		if q := strings.Index(fragment, "?"); q >= 0 && !strings.Contains(fragment[:q], "=") {
			fragment = fragment[:q+1] + p.substituteURLParams(fragment[q+1:])
		} else {
			fragment = p.substituteURLParams(fragment)
		}
	}
	out := base
	if hasQuery {
		out += "?" + query
	}
	if hasFragment {
		out += "#" + fragment
	}
	return out
}

func (p *placeholderCtx) substituteURLBase(base string) string {
	idx := strings.Index(base, "://")
	if idx < 0 {
		return p.substituteURLPath(base)
	}
	rest := base[idx+3:]
	end := strings.IndexAny(rest, "/?#")
	authority := rest
	suffix := ""
	if end >= 0 {
		authority = rest[:end]
		suffix = rest[end:]
	}
	if at := strings.LastIndex(authority, "@"); at >= 0 {
		userinfo := authority[:at]
		host := authority[at+1:]
		parts := strings.SplitN(userinfo, ":", 2)
		keys := []string{"USER", "PASSWORD"}
		for i, part := range parts {
			if replaced, ok := p.replaceValue(part, "flag", keys[i], true); ok {
				parts[i] = replaced
			}
		}
		userinfo = strings.Join(parts, ":")
		authority = userinfo + "@" + host
	}
	return base[:idx+3] + authority + p.substituteURLPath(suffix)
}

func (p *placeholderCtx) substituteURLPath(path string) string {
	if path == "" {
		return path
	}
	if replaced, ok := p.replaceWholePlaceholder(path, "default", "", true); ok {
		return replaced
	}
	return p.replaceTokenPlaceholders(path, "default", "")
}

func (p *placeholderCtx) substituteURLParams(params string) string {
	parts := strings.Split(params, "&")
	for i, pair := range parts {
		key, value, has := strings.Cut(pair, "=")
		if !has {
			parts[i] = p.replaceTokenPlaceholders(pair, "default", "")
			continue
		}
		decodedKey, err := url.QueryUnescape(key)
		if err != nil {
			decodedKey = key
		}
		if isSensitiveName(decodedKey) {
			if replaced, ok := p.replaceValue(value, "parameter", decodedKey, true); ok {
				parts[i] = key + "=" + replaced
				continue
			}
		}
		parts[i] = key + "=" + p.replaceTokenPlaceholders(value, "default", "")
	}
	return strings.Join(parts, "&")
}

func (p *placeholderCtx) replaceURLsInText(text string) string {
	var b strings.Builder
	pos := 0
	for pos < len(text) {
		idx := strings.Index(text[pos:], "://")
		if idx < 0 {
			b.WriteString(text[pos:])
			break
		}
		sep := pos + idx
		start := sep
		for start > 0 {
			c := text[start-1]
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.' {
				start--
				continue
			}
			break
		}
		if start == sep {
			b.WriteString(text[pos : sep+3])
			pos = sep + 3
			continue
		}
		end := sep + 3
		for end < len(text) && text[end] != ' ' && text[end] != '\t' && text[end] != '"' && text[end] != '\'' && text[end] != '\n' && text[end] != '\r' {
			end++
		}
		b.WriteString(text[pos:start])
		b.WriteString(p.substituteURL(text[start:end]))
		pos = end
	}
	return b.String()
}

func (p *placeholderCtx) substituteCommand(command string) string {
	if replaced, ok := p.replaceWholePlaceholder(command, "default", "", true); ok {
		return replaced
	}
	return p.substituteText(command)
}

// filterPlaceholderWarnings keeps only variables that the final definition
// actually references, so a placeholder warning never names a stale variable.
func filterPlaceholderWarnings(def Definition, warnings []string) []string {
	refs := map[string]bool{}
	for _, name := range def.References() {
		refs[name] = true
	}
	if names, err := scanRefNames(def.Command, true); err == nil {
		for _, name := range names {
			refs[name] = true
		}
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(warnings))
	for _, name := range warnings {
		if refs[name] && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}
