package mcp

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

// MaskDefinition returns a copy of d safe to show: values that mcp :add would
// convert or reject are replaced by *** so no secret reaches the output.
func MaskDefinition(d Definition) Definition {
	out := d
	out.Command = maskTextSafe(d.Command)
	out.Args = maskArgs(d.Args)
	for i := range out.Args {
		if out.Args[i] != "***" && argsHaveSecret([]string{out.Args[i]}) {
			out.Args[i] = "***"
		}
	}
	out.URL = maskURLSafe(d.URL)
	if len(d.Env) > 0 {
		out.Env = map[string]string{}
		for key, value := range d.Env {
			maskedKey := maskMapKey(key)
			if isRef(value) {
				out.Env[maskedKey] = value
			} else {
				out.Env[maskedKey] = "***"
			}
		}
	}
	if len(d.Headers) > 0 {
		out.Headers = map[string]string{}
		for key, value := range d.Headers {
			out.Headers[maskMapKey(key)] = maskHeaderValue(value)
		}
	}
	if len(strings.TrimSpace(string(d.OAuth))) > 0 {
		out.OAuth = maskRawObject(d.OAuth, false)
	}
	if len(d.Claude) > 0 {
		out.Claude = map[string]json.RawMessage{}
		for key, raw := range d.Claude {
			out.Claude[key] = maskRawObject(raw, false)
		}
	}
	if len(d.OpenCode) > 0 {
		out.OpenCode = map[string]json.RawMessage{}
		for key, raw := range d.OpenCode {
			out.OpenCode[key] = maskRawObject(raw, key == "oauth")
		}
	}
	return out
}

func maskTextSafe(value string) string {
	result := maskText(value)
	if textHasLiteralSecret(result) {
		return "***"
	}
	return result
}

func maskURLSafe(value string) string {
	result := maskText(value)
	if urlHasLiteralSecret(result) {
		return "***"
	}
	return result
}

func maskMapKey(key string) string {
	if valueHasLiteralSecret(key) {
		return "***"
	}
	return key
}

func maskHeaderValue(value string) string {
	if isRef(value) {
		return value
	}
	if prefix, rest, ok := splitBearerPrefix(value); ok {
		if isRef(rest) {
			return prefix + rest
		}
		return prefix + "***"
	}
	return "***"
}

func maskArgs(args []string) []string {
	out := make([]string, len(args))
	skip := false
	for i, arg := range args {
		if skip {
			out[i] = "***"
			skip = false
			continue
		}
		if arg == "--header" || arg == "-H" {
			out[i] = arg
			if i+1 < len(args) {
				if strings.HasPrefix(args[i+1], "-") {
					out[i+1] = "***"
				} else {
					out[i+1] = maskHeaderLine(args[i+1])
				}
				skip = true
			}
			continue
		}
		if strings.HasPrefix(arg, "--header=") {
			out[i] = "--header=" + maskHeaderLine(strings.TrimPrefix(arg, "--header="))
			continue
		}
		if strings.HasPrefix(arg, "-H=") {
			out[i] = "-H=" + maskHeaderLine(strings.TrimPrefix(arg, "-H="))
			continue
		}
		if isSensitiveFlag(arg) {
			out[i] = arg
			if i+1 < len(args) {
				out[i+1] = "***"
				skip = true
			}
			continue
		}
		out[i] = maskArgValue(arg)
	}
	return out
}

func maskArgValue(arg string) string {
	if strings.HasPrefix(arg, "--") {
		if name, value, hasEq := strings.Cut(arg[2:], "="); hasEq && isSensitiveFlagName(name) {
			return "--" + name + "=" + maskSensitiveAssignment(value)
		}
	}
	if name, value, hasEq := strings.Cut(arg, "="); hasEq && isEnvLikeName(name) && isSensitiveName(name) {
		return name + "=" + maskSensitiveAssignment(value)
	}
	if colon := strings.Index(arg, ":"); colon > 0 && !strings.Contains(arg, "://") {
		name := strings.TrimSpace(arg[:colon])
		if validHeaderName(name) && isSensitiveName(name) {
			return maskHeaderLine(arg)
		}
	}
	return maskText(arg)
}

func maskHeaderLine(line string) string {
	colon := strings.Index(line, ":")
	if colon <= 0 {
		return maskText(line)
	}
	name := strings.TrimSpace(line[:colon])
	if !validHeaderName(name) || !isSensitiveName(name) {
		return maskText(line)
	}
	valueStart := colon + 1
	for valueStart < len(line) && line[valueStart] == ' ' {
		valueStart++
	}
	value := line[valueStart:]
	if isNonSecretValue(value) {
		return line
	}
	return line[:valueStart] + maskSensitiveAssignment(value)
}

func maskSensitiveAssignment(value string) string {
	if isNonSecretValue(value) {
		return value
	}
	if prefix, rest, ok := splitBearerPrefix(value); ok {
		if isRef(rest) || isNonSecretValue(rest) {
			return prefix + rest
		}
		return prefix + "***"
	}
	return "***"
}

// MaskReason masks any secret-like text in a reason string shown to the user.
func MaskReason(value string) string { return maskText(value) }

func maskBasic(value string) string {
	// Defaults are always masked: mcp :add never shows or keeps them.
	result := defaultExtractPattern.ReplaceAllString(value, "${$1:-***}")
	for _, pattern := range tokenPatterns {
		result = pattern.ReplaceAllStringFunc(result, func(match string) string { return "***" })
	}
	result = maskConnectionPasswords(result)
	result = maskJSONSensitive(result)
	result = maskBearer(result)
	result = maskTextFlags(result)
	result = maskMalformedRefs(result)
	return result
}

var (
	textLongFlag  = regexp.MustCompile(`(--[A-Za-z][A-Za-z0-9-]*)(=|\s+)([^\s"']+)`)
	textEnvAssign = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)=([^\s"']+)`)
)

func maskTextFlags(value string) string {
	result := textLongFlag.ReplaceAllStringFunc(value, func(match string) string {
		parts := textLongFlag.FindStringSubmatch(match)
		if len(parts) < 4 {
			return match
		}
		name := strings.TrimPrefix(parts[1], "--")
		if !isSensitiveFlagName(name) {
			return match
		}
		if isNonSecretValue(parts[3]) {
			return match
		}
		return parts[1] + parts[2] + "***"
	})
	return textEnvAssign.ReplaceAllStringFunc(result, func(match string) string {
		parts := textEnvAssign.FindStringSubmatch(match)
		if len(parts) < 3 {
			return match
		}
		if !isSensitiveName(parts[1]) || isNonSecretValue(parts[2]) {
			return match
		}
		return parts[1] + "=***"
	})
}

func maskText(value string) string {
	result := maskBasic(value)
	result = maskURLsInText(result)
	result = maskBareURLParams(result)
	return result
}

var (
	connReplacePattern = regexp.MustCompile(`(?i)((?:^|[^A-Za-z0-9_])(?:password|pwd)\s*=\s*)([^;\s&,"']+)`)
	bearerReplace      = regexp.MustCompile(`(?i)\bbearer\s+([^\s"']+)`)
	validRefWithDef    = regexp.MustCompile(`^\$\{[A-Z_][A-Z0-9_]*(?::-[^}]*)?\}`)
)

func maskConnectionPasswords(value string) string {
	return connReplacePattern.ReplaceAllStringFunc(value, func(match string) string {
		parts := connReplacePattern.FindStringSubmatch(match)
		if len(parts) < 3 {
			return match
		}
		candidate := parts[2]
		if isNonSecretValue(candidate) {
			return match
		}
		return strings.TrimSuffix(match, candidate) + "***"
	})
}

func maskJSONSensitive(value string) string {
	return jsonKeyValuePattern.ReplaceAllStringFunc(value, func(match string) string {
		parts := jsonKeyValuePattern.FindStringSubmatch(match)
		if len(parts) < 3 {
			return match
		}
		var key, item string
		if err := json.Unmarshal([]byte(`"`+parts[1]+`"`), &key); err != nil {
			key = parts[1]
		}
		if err := json.Unmarshal([]byte(`"`+parts[2]+`"`), &item); err != nil {
			item = parts[2]
		}
		if !isSensitiveName(key) || isNonSecretValue(item) {
			return match
		}
		colon := strings.Index(match, ":")
		if colon < 0 {
			return match
		}
		return match[:colon+1] + ` "***"`
	})
}

func maskBearer(value string) string {
	return bearerReplace.ReplaceAllStringFunc(value, func(match string) string {
		parts := bearerReplace.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		token := parts[1]
		if isRef(token) || isNonSecretValue(token) {
			return match
		}
		idx := strings.Index(strings.ToLower(match), "bearer")
		return match[:idx] + "Bearer ***"
	})
}

func maskMalformedRefs(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); {
		idx := strings.Index(value[i:], "${")
		if idx < 0 {
			b.WriteString(value[i:])
			break
		}
		start := i + idx
		b.WriteString(value[i:start])
		if loc := validRefWithDef.FindStringIndex(value[start:]); loc != nil {
			b.WriteString(value[start : start+loc[1]])
			i = start + loc[1]
			continue
		}
		end := strings.IndexByte(value[start:], '}')
		if end < 0 {
			b.WriteString("***")
			break
		}
		b.WriteString("***")
		i = start + end + 1
	}
	return b.String()
}

func maskURLsInText(value string) string {
	var b strings.Builder
	pos := 0
	for pos < len(value) {
		idx := strings.Index(value[pos:], "://")
		if idx < 0 {
			b.WriteString(value[pos:])
			break
		}
		sep := pos + idx
		start := sep
		for start > 0 {
			c := value[start-1]
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.' {
				start--
				continue
			}
			break
		}
		if start == sep {
			b.WriteString(value[pos : sep+3])
			pos = sep + 3
			continue
		}
		end := sep + 3
		for end < len(value) && value[end] != ' ' && value[end] != '\t' && value[end] != '"' && value[end] != '\'' && value[end] != '\n' && value[end] != '\r' {
			end++
		}
		b.WriteString(value[pos:start])
		b.WriteString(maskURLSecrets(value[start:end]))
		pos = end
	}
	return b.String()
}

func maskBareURLParams(value string) string {
	if !strings.ContainsAny(value, "?#") {
		return value
	}
	var b strings.Builder
	for i := 0; i < len(value); {
		start := i
		for i < len(value) && !isURLTextBoundary(value[i]) {
			i++
		}
		token := value[start:i]
		if strings.ContainsAny(token, "?#") {
			b.WriteString(maskURLSecrets(token))
		} else {
			b.WriteString(token)
		}
		if i < len(value) {
			b.WriteByte(value[i])
			i++
		}
	}
	return b.String()
}

func isURLTextBoundary(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', '"', '\'':
		return true
	}
	return false
}

func maskURLSecrets(raw string) string {
	b := strings.Builder{}
	head := raw
	fragment := ""
	hasFragment := false
	if hash := strings.Index(head, "#"); hash >= 0 {
		fragment = head[hash+1:]
		head = head[:hash]
		hasFragment = true
	}
	query := ""
	hasQuery := false
	if q := strings.Index(head, "?"); q >= 0 {
		query = head[q+1:]
		head = head[:q]
		hasQuery = true
	}
	// Authority userinfo and path.
	if idx := strings.Index(head, "://"); idx > 0 {
		rest := head[idx+3:]
		end := strings.IndexByte(rest, '/')
		authority := rest
		path := ""
		if end >= 0 {
			authority = rest[:end]
			path = rest[end:]
		}
		if at := strings.LastIndex(authority, "@"); at >= 0 {
			userinfo := authority[:at]
			host := authority[at+1:]
			parts := strings.SplitN(userinfo, ":", 2)
			masked := make([]string, len(parts))
			for i, part := range parts {
				if isRef(part) || part == "" {
					masked[i] = maskBasic(part)
				} else {
					masked[i] = "***"
				}
			}
			head = head[:idx+3] + strings.Join(masked, ":") + "@" + maskBasic(host) + maskBasic(path)
		} else {
			head = head[:idx+3] + maskBasic(rest)
		}
	} else {
		head = maskBasic(head)
	}
	b.WriteString(head)
	if hasQuery {
		b.WriteString("?" + maskParams(query))
	}
	if hasFragment {
		b.WriteString("#" + maskParams(fragment))
	}
	return b.String()
}

func maskParams(params string) string {
	parts := strings.Split(params, "&")
	for i, pair := range parts {
		key, value, has := strings.Cut(pair, "=")
		if !has {
			parts[i] = maskBasic(pair)
			continue
		}
		maskedKey := maskBasic(key)
		decodedKey, err := url.QueryUnescape(key)
		if err != nil {
			decodedKey = key
		}
		if isSensitiveName(decodedKey) && !isNonSecretValue(value) {
			parts[i] = maskedKey + "=***"
			continue
		}
		parts[i] = maskedKey + "=" + maskBasic(value)
	}
	return strings.Join(parts, "&")
}

// maskRawObject masks raw JSON values used in oauth and overrides.
func maskRawObject(raw json.RawMessage, oauthOverride bool) json.RawMessage {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return raw
	}
	masked := maskRawValue(value, false, oauthOverride)
	data, err := json.Marshal(masked)
	if err != nil {
		return raw
	}
	return data
}

func maskRawValue(value any, sensitiveKey bool, oauthOverride bool) any {
	switch typed := value.(type) {
	case string:
		if isRef(typed) {
			return typed
		}
		var masked string
		switch {
		case oauthOverride && !sensitiveKey:
			// scope stays literal in overrides; everything else literal is
			// what mcp :add would turn into a reference.
			if strings.Contains(typed, "://") {
				masked = maskText(typed)
			} else {
				return "***"
			}
		case sensitiveKey && !isNonSecretValue(typed):
			return "***"
		case typed == "true" || typed == "false" || typed == "none" || typed == "":
			return typed
		default:
			masked = maskText(typed)
		}
		if textHasLiteralSecret(masked) {
			return "***"
		}
		return masked
	case map[string]any:
		out := map[string]any{}
		for key, item := range typed {
			displayKey := maskMapKey(key)
			childSensitive := sensitiveKey || isSensitiveName(key)
			if key == "scope" && oauthOverride {
				if text, ok := item.(string); ok {
					out[displayKey] = maskBasic(text)
					continue
				}
			}
			if (key == "authServerMetadataUrl" || key == "auth_server_metadata_url") && oauthOverride {
				if text, ok := item.(string); ok {
					if isRef(text) {
						out[displayKey] = text
					} else {
						out[displayKey] = maskText(text)
					}
					continue
				}
			}
			if key == "callbackPort" || key == "callback_port" {
				out[displayKey] = item
				continue
			}
			if key == "enabled" || key == "disabled" {
				out[displayKey] = item
				continue
			}
			if key == "oauth" {
				out[displayKey] = maskRawValue(item, true, true)
				continue
			}
			out[displayKey] = maskRawValue(item, childSensitive, oauthOverride)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = maskRawValue(item, sensitiveKey, oauthOverride)
		}
		return out
	default:
		return value
	}
}
