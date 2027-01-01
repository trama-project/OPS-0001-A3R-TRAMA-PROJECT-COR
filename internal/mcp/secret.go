package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
	"unicode"
)

// Review checks that a changed canonical MCP file can be inspected for
// secrets: valid JSON object, known top-level fields, right types, allowed
// override keys and a well-formed oauth object. It does not require the full
// canonical validation (legacy files with repos are still accepted).
func Review(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("MCP definition must be a JSON object")
	}
	if err := rejectDuplicateKeys(data); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var root map[string]json.RawMessage
	if err := dec.Decode(&root); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("trailing data")
	}
	if root == nil {
		return errors.New("MCP definition must be a JSON object")
	}
	for key, raw := range root {
		switch key {
		case "format":
			if !isJSONNumber(raw) && !isJSONString(raw) {
				return errors.New("invalid format type")
			}
		case "type", "command", "url":
			if !isJSONString(raw) {
				return errors.New("invalid " + key + " type")
			}
		case "args", "os", "repos":
			if err := checkStringArray(raw); err != nil {
				return err
			}
		case "env", "headers":
			if err := checkStringMap(raw); err != nil {
				return err
			}
		case "oauth":
			if err := checkCommonOAuthShape(raw); err != nil {
				return err
			}
		case "claude":
			if err := checkOverridesShape("claude", raw); err != nil {
				return err
			}
		case "opencode":
			if err := checkOverridesShape("opencode", raw); err != nil {
				return err
			}
		default:
			return errors.New("unknown field " + key)
		}
	}
	return nil
}

// rejectDuplicateKeys walks every JSON value and rejects an object that
// repeats a key, even at a nested level.
func rejectDuplicateKeys(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := scanJSONValue(dec); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("trailing data")
	}
	return nil
}

func scanJSONValue(dec *json.Decoder) error {
	token, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			keyToken, err := dec.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return errors.New("invalid object key")
			}
			if seen[key] {
				return errors.New("duplicate key")
			}
			seen[key] = true
			if err := scanJSONValue(dec); err != nil {
				return err
			}
		}
		end, err := dec.Token()
		if err != nil {
			return err
		}
		if end != json.Delim('}') {
			return errors.New("invalid object")
		}
	case '[':
		for dec.More() {
			if err := scanJSONValue(dec); err != nil {
				return err
			}
		}
		end, err := dec.Token()
		if err != nil {
			return err
		}
		if end != json.Delim(']') {
			return errors.New("invalid array")
		}
	}
	return nil
}

func isJSONString(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) > 0 && t[0] == '"'
}

func isJSONNumber(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 {
		return false
	}
	return t[0] == '-' || (t[0] >= '0' && t[0] <= '9')
}

func checkStringArray(raw json.RawMessage) error {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || t[0] != '[' {
		return errors.New("array type expected")
	}
	var values []json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return err
	}
	for _, value := range values {
		if !isJSONString(value) {
			return errors.New("array element must be a string")
		}
	}
	return nil
}

func checkStringMap(raw json.RawMessage) error {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || t[0] != '{' {
		return errors.New("object type expected")
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return err
	}
	for _, value := range values {
		if !isJSONString(value) {
			return errors.New("object value must be a string")
		}
	}
	return nil
}

func checkCommonOAuthShape(raw json.RawMessage) error {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || t[0] != '{' {
		return errors.New("oauth must be an object")
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return err
	}
	for key, value := range object {
		switch key {
		case "clientId", "scope":
			if !isJSONString(value) {
				return errors.New("invalid oauth type")
			}
		case "callbackPort":
			var port int
			if err := json.Unmarshal(value, &port); err != nil {
				return errors.New("invalid oauth type")
			}
		case "authServerMetadataUrl":
			if !isJSONString(value) {
				return errors.New("invalid oauth type")
			}
		default:
			return errors.New("unknown oauth field")
		}
	}
	return nil
}

func checkOverridesShape(agent string, raw json.RawMessage) error {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || t[0] != '{' {
		return errors.New("override must be an object")
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return err
	}
	for key, value := range object {
		if !allowedOverride(agent, key) {
			return errors.New("override key not allowed")
		}
		trimmed := bytes.TrimSpace(value)
		if len(trimmed) == 0 {
			return errors.New("empty override value")
		}
		switch key {
		case "timeout":
			if agent == "opencode" {
				if err := checkTimeoutType(value); err != nil {
					return err
				}
			} else if !isJSONNumber(value) {
				return errors.New("invalid timeout type")
			}
		case "enabled", "disabled":
			if string(trimmed) != "true" && string(trimmed) != "false" {
				return errors.New("invalid boolean type")
			}
		case "oauth":
			if err := checkOverrideOAuthShape(value); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkTimeoutType(raw json.RawMessage) error {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 {
		return errors.New("invalid timeout")
	}
	if t[0] == '{' {
		return checkTimeoutObjectShape(raw)
	}
	if !isJSONNumber(raw) {
		return errors.New("invalid timeout type")
	}
	return nil
}

func checkTimeoutObjectShape(raw json.RawMessage) error {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return err
	}
	if len(object) == 0 {
		return errors.New("empty timeout object")
	}
	for key, value := range object {
		if key != "startup" && key != "catalog" && key != "execution" {
			return errors.New("unknown timeout field")
		}
		if !isJSONNumber(value) {
			return errors.New("invalid timeout type")
		}
	}
	return nil
}

func checkOverrideOAuthShape(raw json.RawMessage) error {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 {
		return errors.New("invalid oauth")
	}
	if string(t) == "false" {
		return nil
	}
	if t[0] != '{' {
		return errors.New("oauth must be false or an object")
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return err
	}
	for key, value := range object {
		if key == "" || hasControl(key) {
			return errors.New("invalid oauth key")
		}
		if key == "callbackPort" && isJSONNumber(value) {
			continue
		}
		if !isJSONString(value) {
			return errors.New("invalid oauth type")
		}
	}
	return nil
}

// HasLiteralSecret reports whether data looks like it carries a literal secret:
// literal values or keys in env or headers, URL credentials or tokens,
// sensitive arguments or command text, sensitive query or fragment parameters,
// and literal oauth or override values or keys. It never prints a value.
func HasLiteralSecret(data []byte) bool {
	var loose struct {
		Command  string                     `json:"command"`
		Env      map[string]string          `json:"env"`
		Headers  map[string]string          `json:"headers"`
		URL      string                     `json:"url"`
		Args     []string                   `json:"args"`
		OAuth    json.RawMessage            `json:"oauth"`
		Claude   map[string]json.RawMessage `json:"claude"`
		OpenCode map[string]json.RawMessage `json:"opencode"`
	}
	if err := json.Unmarshal(data, &loose); err != nil {
		return false
	}
	for _, values := range []map[string]string{loose.Env, loose.Headers} {
		for key, value := range values {
			if valueHasLiteralSecret(key) || !isNonSecretValue(value) {
				return true
			}
		}
	}
	if urlHasLiteralSecret(loose.URL) {
		return true
	}
	if loose.Command != "" && textHasLiteralSecret(loose.Command) {
		return true
	}
	if argsHaveSecret(loose.Args) {
		return true
	}
	if oauthHasLiteralSecret(loose.OAuth) {
		return true
	}
	if overridesHaveLiteralSecret(loose.Claude) {
		return true
	}
	return overridesHaveLiteralSecret(loose.OpenCode)
}

func urlHasLiteralSecret(raw string) bool {
	if raw == "" {
		return false
	}
	return hasLiteralUserinfo(raw) || queryHasSecret(raw) || containsSecretPattern(raw)
}

// textHasLiteralSecret applies every text secret detector used for arguments
// and command strings: tokens, connection strings, JSON text, embedded flags
// or assignments, headers, Bearer tokens and URL credentials or parameters.
func textHasLiteralSecret(value string) bool {
	if value == "" {
		return false
	}
	if containsSecretPattern(value) {
		return true
	}
	clean := stripURLsInText(value)
	if containsConnectionPassword(clean) || containsSensitiveJSONLiteral(clean) {
		return true
	}
	if textHasLiteralSecretFlagOrAssignment(clean) {
		return true
	}
	if bearerLiteralInArg(clean) {
		return true
	}
	if argHasHeaderSecret(value) || restHasHeaderSecret(clean) {
		return true
	}
	if argURLHasSecret(value) || queryHasSecret(value) {
		return true
	}
	return false
}

func stripURLsInText(text string) string {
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
		pos = end
	}
	return b.String()
}

func oauthHasLiteralSecret(raw json.RawMessage) bool {
	if len(bytes.TrimSpace(raw)) == 0 {
		return false
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return false
	}
	for key, value := range object {
		if valueHasLiteralSecret(key) {
			return true
		}
		switch key {
		case "authServerMetadataUrl", "auth_server_metadata_url":
			var text string
			if err := json.Unmarshal(value, &text); err != nil {
				continue
			}
			if isRef(text) {
				continue
			}
			if metadataURLHasSecret(text) || containsSecretPattern(text) {
				return true
			}
		case "clientId", "scope":
			var text string
			if err := json.Unmarshal(value, &text); err != nil {
				continue
			}
			if !isRef(text) && textHasLiteralSecret(text) {
				return true
			}
		case "callbackPort":
			// Numeric port; not a secret.
		default:
			if rawValueHasLiteralSecret(value) {
				return true
			}
		}
	}
	return false
}

func rawValueHasLiteralSecret(raw json.RawMessage) bool {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return false
	}
	switch typed := value.(type) {
	case string:
		if isRef(typed) || isNonSecretValue(typed) {
			return false
		}
		return textHasLiteralSecret(typed)
	case []any:
		for _, item := range typed {
			if rawAnyHasLiteralSecret(item) {
				return true
			}
		}
	case map[string]any:
		for key, item := range typed {
			if valueHasLiteralSecret(key) || rawAnyHasLiteralSecret(item) {
				return true
			}
		}
	}
	return false
}

func rawAnyHasLiteralSecret(value any) bool {
	data, err := json.Marshal(value)
	if err != nil {
		return false
	}
	return rawValueHasLiteralSecret(data)
}

func oauthHasMetadataSecret(raw json.RawMessage) bool {
	if len(bytes.TrimSpace(raw)) == 0 {
		return false
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return false
	}
	for _, key := range []string{"authServerMetadataUrl", "auth_server_metadata_url"} {
		value, ok := object[key]
		if !ok {
			continue
		}
		var text string
		if err := json.Unmarshal(value, &text); err == nil && metadataURLHasSecret(text) {
			return true
		}
	}
	return false
}

func metadataURLHasSecret(raw string) bool {
	if raw == "" {
		return false
	}
	_, _, _, hasUser := splitURL(raw)
	if hasUser {
		return true
	}
	return queryHasSecret(raw)
}

// validateMetadataURL checks the oauth authServerMetadataUrl rule: a literal
// https URL without userinfo and without a sensitive query or fragment
// parameter with a literal value. allowRefs still requires the authority to be
// literal and accepts valid ${NAME} references in the path, query or fragment.
func validateMetadataURL(raw string, allowRefs bool) error {
	if hasControl(raw) || strings.Contains(raw, LoomToken) {
		return errors.New("invalid metadata url")
	}
	if !allowRefs && strings.Contains(raw, "${") {
		return errors.New("invalid metadata url")
	}
	if _, err := scanRefNames(raw, false); err != nil {
		return errors.New("invalid metadata url")
	}
	scheme, host, _, hasUser := splitURL(raw)
	if scheme != "https" || host == "" || hasUser || strings.ContainsAny(host, " \t") || strings.Contains(host, "${") {
		return errors.New("invalid metadata url")
	}
	if queryHasSecret(raw) {
		return errors.New("metadata url carries a literal secret")
	}
	return nil
}

func overridesHaveLiteralSecret(overrides map[string]json.RawMessage) bool {
	if len(overrides) == 0 {
		return false
	}
	for key, raw := range overrides {
		if valueHasLiteralSecret(key) {
			return true
		}
		if key == "oauth" {
			if hasLiteralOverrideSecret(overrides) {
				return true
			}
			continue
		}
		if rawValueHasLiteralSecret(raw) {
			return true
		}
	}
	return false
}

func hasLiteralOverrideSecret(overrides map[string]json.RawMessage) bool {
	raw, ok := overrides["oauth"]
	if !ok {
		return false
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return false
	}
	switch typed := value.(type) {
	case string:
		return !isRef(typed) && typed != "***"
	case map[string]any:
		for key, item := range typed {
			if valueHasLiteralSecret(key) {
				return true
			}
			if key == "scope" {
				if text, ok := item.(string); ok && !isRef(text) && textHasLiteralSecret(text) {
					return true
				}
				continue
			}
			if key == "authServerMetadataUrl" || key == "auth_server_metadata_url" {
				if text, ok := item.(string); ok {
					if isRef(text) {
						continue
					}
					if metadataURLHasSecret(text) || containsSecretPattern(text) {
						return true
					}
					continue
				}
			}
			if text, ok := item.(string); ok && !isRef(text) && text != "***" {
				return true
			}
			if _, ok := item.(float64); ok && key == "callbackPort" {
				continue
			}
			if key == "callbackPort" || key == "callback_port" {
				continue
			}
			if rawAnyHasLiteralSecret(item) {
				return true
			}
		}
	}
	return false
}

func hasLiteralUserinfo(raw string) bool {
	_, _, userinfo, has := splitURL(raw)
	if !has {
		return false
	}
	isSafePart := func(value string) bool { return isRef(value) || value == "***" }
	parts := strings.SplitN(userinfo, ":", 2)
	if len(parts) == 1 {
		return !isSafePart(parts[0])
	}
	return !isSafePart(parts[0]) || !isSafePart(parts[1])
}

// isSensitiveName splits by signs and camelCase and reports whether any word is
// sensitive, unless the last word names a non-secret kind of thing.
func isSensitiveName(name string) bool {
	words := splitNameWords(name)
	if len(words) == 0 {
		return false
	}
	switch words[len(words)-1] {
	case "file", "path", "dir", "type", "mode", "method", "url", "name", "env", "var", "id":
		return false
	}
	for _, word := range words {
		switch word {
		case "token", "secret", "password", "passwd", "pwd", "key", "apikey", "auth", "authorization",
			"credential", "credentials", "signature", "sig", "pat":
			return true
		}
	}
	return false
}

func splitNameWords(name string) []string {
	runes := []rune(name)
	var words []string
	var current []rune
	flush := func() {
		if len(current) > 0 {
			words = append(words, strings.ToLower(string(current)))
			current = current[:0]
		}
	}
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		if unicode.IsUpper(r) && i > 0 && len(current) > 0 {
			prev := runes[i-1]
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				flush()
			}
		}
		current = append(current, r)
	}
	flush()
	return words
}

func isNonSecretValue(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return true
	}
	if trimmed == "***" {
		return true
	}
	switch strings.ToLower(trimmed) {
	case "true", "false", "none":
		return true
	}
	if isRef(trimmed) || onlyRefs(trimmed) {
		return true
	}
	if len(trimmed) >= 2 && (trimmed[0] == '"' || trimmed[0] == '\'') && trimmed[len(trimmed)-1] == trimmed[0] &&
		onlyRefs(trimmed[1:len(trimmed)-1]) {
		return true
	}
	if len(trimmed) >= 7 && strings.EqualFold(trimmed[:7], "bearer ") {
		rest := strings.TrimSpace(trimmed[7:])
		if rest == "" || isRef(rest) || onlyRefs(rest) {
			return true
		}
	}
	return false
}

func onlyRefs(value string) bool {
	if value == "" {
		return false
	}
	count := 0
	for i := 0; i < len(value); {
		if !strings.HasPrefix(value[i:], "${") {
			return false
		}
		j := i + 2
		if j >= len(value) || !isRefStart(value[j]) {
			return false
		}
		j++
		for j < len(value) && isRefChar(value[j]) {
			j++
		}
		if j >= len(value) || value[j] != '}' {
			return false
		}
		count++
		i = j + 1
	}
	return count > 0
}

func queryHasSecret(raw string) bool {
	if raw == "" {
		return false
	}
	query := ""
	rest := raw
	if idx := strings.Index(rest, "?"); idx >= 0 {
		query = rest[idx+1:]
		if hash := strings.Index(query, "#"); hash >= 0 {
			query = query[:hash]
		}
	}
	if query != "" && paramsHaveSecret(query) {
		return true
	}
	if idx := strings.Index(rest, "#"); idx >= 0 {
		fragment := rest[idx+1:]
		if q := strings.Index(fragment, "?"); q >= 0 {
			fragment = fragment[q+1:]
		}
		if paramsHaveSecret(fragment) {
			return true
		}
	}
	return false
}

func paramsHaveSecret(params string) bool {
	for _, pair := range strings.Split(params, "&") {
		if pair == "" {
			continue
		}
		key, value, has := strings.Cut(pair, "=")
		if !has {
			continue
		}
		decodedKey, err := url.QueryUnescape(key)
		if err != nil {
			decodedKey = key
		}
		if !isSensitiveName(decodedKey) {
			continue
		}
		decodedValue, err := url.QueryUnescape(value)
		if err != nil {
			decodedValue = value
		}
		if !isNonSecretValue(decodedValue) {
			return true
		}
	}
	return false
}

func argsHaveSecret(args []string) bool {
	for i, arg := range args {
		kind, _ := classifyRiskyAssignment(arg)
		if kind == riskyAssignmentPreserve {
			continue
		}
		if argHasHeaderSecret(arg) {
			return true
		}
		if bearerLiteralInArg(arg) {
			return true
		}
		if strings.HasPrefix(arg, "--header=") || strings.HasPrefix(arg, "-H=") {
			_, value, _ := strings.Cut(arg, "=")
			if headerLineHasSecret(value) {
				return true
			}
		} else if arg == "--header" || arg == "-H" {
			if i+1 < len(args) && headerLineHasSecret(args[i+1]) {
				return true
			}
		} else if body, cut := strings.CutPrefix(arg, "--"); cut {
			if name, value, hasEq := strings.Cut(body, "="); hasEq {
				if isSensitiveFlagName(name) && !assignmentValueIsNonSecret(value) {
					return true
				}
			} else if isSensitiveFlagName(name) {
				if i+1 < len(args) && isFlagValueCandidate(args[i+1]) && !assignmentValueIsNonSecret(args[i+1]) {
					return true
				}
			}
		} else if name, value, hasEq := strings.Cut(arg, "="); hasEq {
			if isEnvLikeName(name) && isSensitiveName(name) && !assignmentValueIsNonSecret(value) {
				return true
			}
		}
		if textHasLiteralSecret(arg) {
			return true
		}
		if argURLHasSecret(arg) {
			return true
		}
		if queryHasSecret(arg) {
			return true
		}
	}
	return false
}

func isEnvLikeName(name string) bool {
	if name == "" {
		return false
	}
	// Only accept a plain variable-style name before '='.
	for i, r := range name {
		if r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			continue
		}
		if i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return name[0] != '-'
}

func argHasHeaderSecret(arg string) bool {
	if strings.Contains(arg, ":") && !strings.Contains(arg, "://") {
		if headerLineHasSecret(arg) {
			return true
		}
	}
	return false
}

func validHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		letter := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
		if i == 0 {
			if !letter {
				return false
			}
			continue
		}
		if !letter && !(c >= '0' && c <= '9') && c != '-' {
			return false
		}
	}
	return true
}

func headerLineHasSecret(line string) bool {
	idx := strings.Index(line, ":")
	if idx <= 0 {
		return false
	}
	name := strings.TrimSpace(line[:idx])
	if !validHeaderName(name) {
		return false
	}
	value := strings.TrimSpace(line[idx+1:])
	if !isSensitiveName(name) {
		return false
	}
	return !isNonSecretValue(value)
}

func bearerLiteralInArg(arg string) bool {
	return bearerTokensInArg(arg, func(token, after string) bool {
		if token == "" {
			return after != ""
		}
		return !isNonSecretValue(token)
	})
}

// bearerEmptyTokenWithRest reports whether an argument carries a Bearer value
// whose token is empty once quotes and punctuation are trimmed while more text
// follows it. The mcp :add argument sanitizer cannot replace that whole value,
// so such arguments are rejected instead of leaving the trailing literal.
func bearerEmptyTokenWithRest(arg string) bool {
	return bearerTokensInArg(arg, func(token, after string) bool {
		return token == "" && after != ""
	})
}

func bearerTokensInArg(arg string, match func(token, after string) bool) bool {
	lower := strings.ToLower(arg)
	search := 0
	for {
		idx := strings.Index(lower[search:], "bearer ")
		if idx < 0 {
			return false
		}
		start := search + idx + len("bearer ")
		rest := strings.TrimSpace(arg[start:])
		if rest == "" {
			search = start
			continue
		}
		// The value ends at the next whitespace or quote, keeping references intact.
		raw := rest
		if fields := strings.Fields(rest); len(fields) > 0 {
			raw = fields[0]
		}
		after := strings.TrimSpace(rest[len(raw):])
		token := strings.Trim(raw, "\"'`")
		token = strings.TrimRight(token, ";,&|<>`")
		if match(token, after) {
			return true
		}
		search = start + 1
	}
}

func argURLHasSecret(arg string) bool {
	for pos := 0; pos < len(arg); {
		idx := strings.Index(arg[pos:], "://")
		if idx < 0 {
			return false
		}
		sep := pos + idx
		start := sep
		for start > 0 {
			c := arg[start-1]
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.' {
				start--
				continue
			}
			break
		}
		if start == sep {
			pos = sep + 3
			continue
		}
		sub := arg[start:]
		if urlPasswordLiteral(sub) || queryHasSecret(sub) || containsSecretPattern(sub) {
			return true
		}
		pos = sep + 3
	}
	return false
}

func urlPasswordLiteral(raw string) bool {
	idx := strings.Index(raw, "://")
	if idx <= 0 {
		return false
	}
	rest := raw[idx+3:]
	end := len(rest)
	for i, r := range rest {
		if r == '/' || r == '?' || r == '#' || r == '"' || r == '\'' || unicode.IsSpace(r) {
			end = i
			break
		}
	}
	authority := rest[:end]
	at := strings.LastIndex(authority, "@")
	if at < 0 {
		return false
	}
	userinfo := authority[:at]
	colon := strings.Index(userinfo, ":")
	if colon < 0 {
		return false
	}
	password := userinfo[colon+1:]
	return password != "" && !isNonSecretValue(password)
}
