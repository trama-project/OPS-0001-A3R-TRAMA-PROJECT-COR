package mcp

import (
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strings"
	"unicode"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
)

// Import warning codes.
const (
	ImportWarnDefault = "W_IMPORT_MCP_DEFAULT"
	ImportWarnField   = "W_IMPORT_MCP_FIELD"
	ImportWarnSkipped = "W_IMPORT_MCP_SKIPPED"
)

// ImportWarning is one non-fatal notice from converting a server.
type ImportWarning struct {
	Code   string
	Params map[string]string
}

// Imported is one server converted from an agent configuration. Vars lists the
// references the conversion created, never their values.
type Imported struct {
	Name     string
	Def      Definition
	Vars     []string
	Warnings []ImportWarning
}

type importSkip struct {
	warnings []ImportWarning
}

func (e *importSkip) Error() string { return "server skipped" }

// FromClaude converts the mcpServers of a .mcp.json document.
func FromClaude(data []byte) ([]Imported, []Invalid, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, nil, errors.New("invalid .mcp.json")
	}
	raw, ok := root["mcpServers"]
	if !ok {
		return nil, nil, nil
	}
	var servers map[string]json.RawMessage
	if err := json.Unmarshal(raw, &servers); err != nil {
		return nil, nil, errors.New("invalid .mcp.json")
	}
	return convertServers(servers, func(name string, raw json.RawMessage) (Imported, error) {
		return parseServer(name, raw, "claude")
	})
}

// FromOpenCode converts the mcp section of an opencode.json document, both V1
// (mcp.<name>) and V2 (mcp.servers.<name>).
func FromOpenCode(data []byte) ([]Imported, []Invalid, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, nil, errors.New("invalid opencode.json")
	}
	raw, ok := root["mcp"]
	if !ok {
		return nil, nil, nil
	}
	var section map[string]json.RawMessage
	if err := json.Unmarshal(raw, &section); err != nil {
		return nil, nil, errors.New("invalid mcp section")
	}
	servers := section
	if nested, ok := section["servers"]; ok {
		var v2 map[string]json.RawMessage
		if err := json.Unmarshal(nested, &v2); err == nil {
			servers = v2
		}
	}
	return convertServers(servers, func(name string, raw json.RawMessage) (Imported, error) {
		return parseServer(name, raw, "opencode")
	})
}

type serverParser func(string, json.RawMessage) (Imported, error)

func convertServers(servers map[string]json.RawMessage, parse serverParser) ([]Imported, []Invalid, error) {
	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}
	sort.Strings(names)

	var imported []Imported
	var invalid []Invalid
	for _, name := range names {
		if !format.SafeName(name) {
			invalid = append(invalid, Invalid{Name: name, Reason: "invalid server name"})
			continue
		}
		item, err := parse(name, servers[name])
		if err != nil {
			var skip *importSkip
			if errors.As(err, &skip) {
				for _, warning := range skip.warnings {
					invalid = append(invalid, Invalid{Name: name, Code: warning.Code, Params: warning.Params})
				}
				continue
			}
			invalid = append(invalid, Invalid{Name: name, Reason: err.Error()})
			continue
		}
		imported = append(imported, item)
	}
	return imported, invalid, nil
}

func parseServer(name string, raw json.RawMessage, source string) (Imported, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return Imported{}, errors.New("invalid server object")
	}

	var unsupported []string
	for _, field := range []string{"cwd", "envFile", "inputs", "headersHelper"} {
		if _, ok := fields[field]; ok {
			unsupported = append(unsupported, field)
		}
	}
	if len(unsupported) > 0 {
		return Imported{}, &importSkip{warnings: []ImportWarning{{
			Code:   ImportWarnSkipped,
			Params: map[string]string{"field": strings.Join(unsupported, ", ")},
		}}}
	}

	for _, raw := range fields {
		if strings.Contains(string(raw), "${input:") {
			return Imported{}, &importSkip{warnings: []ImportWarning{{
				Code:   ImportWarnSkipped,
				Params: map[string]string{"field": "input"},
			}}}
		}
	}

	serverType, _, err := optionalString(fields, "type")
	if err != nil {
		return Imported{}, err
	}
	lowerType := strings.ToLower(serverType)
	if lowerType == "sse" || lowerType == "ws" {
		return Imported{}, &importSkip{warnings: []ImportWarning{{
			Code:   ImportWarnSkipped,
			Params: map[string]string{"field": lowerType},
		}}}
	}

	command, err := decodeImportCommand(source, fields["command"])
	if err != nil {
		return Imported{}, err
	}
	args, err := optionalStringSlice(fields, "args")
	if err != nil {
		return Imported{}, err
	}
	if len(args) == 0 {
		if command.restArgs != nil {
			args = command.restArgs
		}
	}
	var localEnv map[string]string
	if source == "opencode" {
		localEnv, _, err = optionalStringMap(fields, "environment")
		if err != nil {
			return Imported{}, err
		}
		if len(localEnv) == 0 {
			localEnv, _, err = optionalStringMap(fields, "env")
			if err != nil {
				return Imported{}, err
			}
		}
	} else {
		localEnv, _, err = optionalStringMap(fields, "env")
		if err != nil {
			return Imported{}, err
		}
	}
	rawURL, _, err := optionalString(fields, "url")
	if err != nil {
		return Imported{}, err
	}
	headers, _, err := optionalStringMap(fields, "headers")
	if err != nil {
		return Imported{}, err
	}

	if scheme := urlScheme(rawURL); scheme == "ws" || scheme == "wss" {
		return Imported{}, &importSkip{warnings: []ImportWarning{{
			Code:   ImportWarnSkipped,
			Params: map[string]string{"field": "ws"},
		}}}
	}

	allStrings := []string{command.command, rawURL}
	allStrings = append(allStrings, args...)
	for _, value := range localEnv {
		allStrings = append(allStrings, value)
	}
	for _, value := range headers {
		allStrings = append(allStrings, value)
	}
	for _, value := range allStrings {
		if containsInputPlaceholder(value) {
			return Imported{}, &importSkip{warnings: []ImportWarning{{
				Code:   ImportWarnSkipped,
				Params: map[string]string{"field": "input"},
			}}}
		}
	}

	ctx := &importCtx{
		server:      name,
		used:        map[string]bool{},
		defaultSeen: map[string]bool{},
	}
	var extraFields []string
	known := map[string]bool{
		"type": true, "command": true, "args": true, "env": true, "url": true,
		"headers": true, "timeout": true, "enabled": true, "disabled": true, "oauth": true,
	}
	if source == "opencode" {
		known["environment"] = true
	}
	var unknown []string
	for key := range fields {
		if !known[key] {
			unknown = append(unknown, key)
		}
	}
	sort.Strings(unknown)
	extraFields = append(extraFields, unknown...)

	isLocal := command.command != "" || serverType == "stdio" || serverType == TypeLocal
	isRemote := rawURL != "" || serverType == "http" || serverType == "streamable-http" || serverType == TypeRemote
	if !isLocal && !isRemote {
		return Imported{}, errors.New("server has neither command nor url")
	}

	def := Definition{Name: name, Format: SupportedFormat}
	var oauthRaw json.RawMessage
	if raw, ok := fields["oauth"]; ok {
		oauthRaw = raw
	}

	if isLocal && (!isRemote || command.command != "") {
		def.Type = TypeLocal
		def.Command = command.command
		def.Args = ctx.convertArgs(args)
		convertedEnv := make(map[string]string, len(localEnv))
		for _, key := range sortedKeys(localEnv) {
			convertedEnv[key] = ctx.convertValue(key, localEnv[key], false)
		}
		if len(convertedEnv) > 0 {
			def.Env = convertedEnv
		}
	} else if isRemote {
		def.Type = TypeRemote
		convertedURL, err := ctx.convertURL(rawURL)
		if err != nil {
			return Imported{}, err
		}
		def.URL = convertedURL
		if len(headers) > 0 {
			converted := make(map[string]string, len(headers))
			for _, key := range sortedKeys(headers) {
				converted[key] = ctx.convertValue(key, headers[key], true)
			}
			def.Headers = converted
		}
	} else {
		return Imported{}, errors.New("server has neither command nor url")
	}

	// Overrides.
	if raw, ok := fields["timeout"]; ok {
		if source == "opencode" {
			if def.OpenCode == nil {
				def.OpenCode = map[string]json.RawMessage{}
			}
			def.OpenCode["timeout"] = append(json.RawMessage(nil), raw...)
		} else {
			if def.Claude == nil {
				def.Claude = map[string]json.RawMessage{}
			}
			def.Claude["timeout"] = append(json.RawMessage(nil), raw...)
		}
	}
	for _, key := range []string{"enabled", "disabled"} {
		if raw, ok := fields[key]; ok {
			var value bool
			if err := json.Unmarshal(raw, &value); err != nil {
				return Imported{}, errors.New("invalid boolean override")
			}
			if def.OpenCode == nil {
				def.OpenCode = map[string]json.RawMessage{}
			}
			data, _ := json.Marshal(value)
			def.OpenCode[key] = data
		}
	}

	if len(oauthRaw) > 0 {
		common, override, fieldsWarn, err := ctx.convertOAuth(source, def.Type, oauthRaw)
		if err != nil {
			return Imported{}, err
		}
		extraFields = append(extraFields, fieldsWarn...)
		if len(common) > 0 {
			def.OAuth = common
		}
		if len(override) > 0 {
			if def.OpenCode == nil {
				def.OpenCode = map[string]json.RawMessage{}
			}
			def.OpenCode["oauth"] = override
		}
	}

	if err := def.Validate(); err != nil {
		return Imported{}, err
	}

	var warnings []ImportWarning
	if len(extraFields) > 0 {
		sort.Strings(extraFields)
		warnings = append(warnings, ImportWarning{
			Code:   ImportWarnField,
			Params: map[string]string{"fields": strings.Join(uniqueStrings(extraFields), ", ")},
		})
	}
	if len(ctx.defaultSeen) > 0 {
		var names []string
		for name := range ctx.defaultSeen {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			warnings = append(warnings, ImportWarning{
				Code:   ImportWarnDefault,
				Params: map[string]string{"var": name},
			})
		}
	}
	return Imported{Name: name, Def: def, Vars: uniqueSorted(ctx.vars), Warnings: warnings}, nil
}

type decodedCommand struct {
	command  string
	restArgs []string
}

func decodeImportCommand(source string, raw json.RawMessage) (decodedCommand, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return decodedCommand{}, nil
	}
	if source == "claude" {
		var command string
		if err := json.Unmarshal(raw, &command); err != nil {
			return decodedCommand{}, errors.New("invalid command")
		}
		return decodedCommand{command: command}, nil
	}
	var command string
	if err := json.Unmarshal(raw, &command); err == nil {
		return decodedCommand{command: command}, nil
	}
	var parts []string
	if err := json.Unmarshal(raw, &parts); err != nil {
		return decodedCommand{}, errors.New("invalid command")
	}
	if len(parts) == 0 {
		return decodedCommand{}, nil
	}
	return decodedCommand{command: parts[0], restArgs: parts[1:]}, nil
}

func optionalString(fields map[string]json.RawMessage, key string) (string, bool, error) {
	raw, ok := fields[key]
	if !ok {
		return "", false, nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", false, errors.New("invalid " + key)
	}
	return value, true, nil
}

func optionalStringSlice(fields map[string]json.RawMessage, key string) ([]string, error) {
	raw, ok := fields[key]
	if !ok {
		return nil, nil
	}
	var values []string
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, errors.New("invalid " + key)
	}
	return values, nil
}

func optionalStringMap(fields map[string]json.RawMessage, key string) (map[string]string, bool, error) {
	raw, ok := fields[key]
	if !ok {
		return nil, false, nil
	}
	var values map[string]string
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, false, errors.New("invalid " + key)
	}
	return values, true, nil
}

func urlScheme(raw string) string {
	idx := strings.Index(raw, "://")
	if idx <= 0 {
		return ""
	}
	return strings.ToLower(raw[:idx])
}

type importCtx struct {
	server      string
	used        map[string]bool
	vars        []string
	defaultSeen map[string]bool
}

func (c *importCtx) newVar(key string) string {
	name := uniqueVar(VarName(c.server, key), c.used)
	c.vars = append(c.vars, name)
	return name
}

func (c *importCtx) prepare(value string) string {
	value = replaceDefaults(value, c.defaultSeen, nil)
	return replaceEnvRefs(value)
}

func (c *importCtx) convertValue(key, value string, header bool) string {
	value = c.prepare(value)
	if isRef(value) {
		return value
	}
	if header {
		if prefix, rest, ok := splitBearerPrefix(value); ok {
			if isRef(rest) {
				return prefix + rest
			}
			return prefix + "${" + c.newVar(key) + "}"
		}
	}
	return "${" + c.newVar(key) + "}"
}

func splitBearerPrefix(value string) (prefix, rest string, ok bool) {
	if len(value) < 7 || !strings.EqualFold(value[:7], "bearer ") {
		return "", "", false
	}
	return "Bearer ", value[7:], true
}

func (c *importCtx) convertURL(raw string) (string, error) {
	raw = c.prepare(raw)
	if idx := strings.Index(raw, "://"); idx > 0 {
		rest := raw[idx+3:]
		end := strings.IndexAny(rest, "/?#")
		authority := rest
		suffix := ""
		if end >= 0 {
			authority = rest[:end]
			suffix = rest[end:]
		}
		at := strings.LastIndex(authority, "@")
		if at >= 0 {
			userinfo := authority[:at]
			host := authority[at+1:]
			parts := strings.SplitN(userinfo, ":", 2)
			newParts := make([]string, 0, len(parts))
			keys := []string{"USER", "PASSWORD"}
			for i, part := range parts {
				if isRef(part) {
					newParts = append(newParts, part)
					continue
				}
				newParts = append(newParts, "${"+c.newVar(keys[i])+"}")
			}
			raw = raw[:idx+3] + strings.Join(newParts, ":") + "@" + host + suffix
		}
	}
	raw = c.sanitizeURLSecrets(raw)
	if err := validateURL(raw); err != nil {
		return "", err
	}
	return raw, nil
}

func (c *importCtx) sanitizeURLSecrets(raw string) string {
	hash := strings.Index(raw, "#")
	base := raw
	fragment := ""
	hasFragment := false
	if hash >= 0 {
		base = raw[:hash]
		fragment = raw[hash+1:]
		hasFragment = true
	}
	query := ""
	hasQuery := false
	if q := strings.Index(base, "?"); q >= 0 {
		query = base[q+1:]
		base = base[:q]
		hasQuery = true
	}
	if hasQuery {
		query = c.sanitizeParams(query)
	}
	if hasFragment {
		if q := strings.Index(fragment, "?"); q >= 0 && !strings.Contains(fragment[:q], "=") {
			fragment = fragment[:q+1] + c.sanitizeParams(fragment[q+1:])
		} else {
			fragment = c.sanitizeParams(fragment)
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

func (c *importCtx) sanitizeParams(params string) string {
	parts := strings.Split(params, "&")
	for i, pair := range parts {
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
		if isNonSecretValue(decodedValue) {
			continue
		}
		name := c.newVar(decodedKey)
		parts[i] = key + "=${" + name + "}"
	}
	return strings.Join(parts, "&")
}

func (c *importCtx) convertArgs(args []string) []string {
	return c.convertArgsPreserving(args, nil)
}

func (c *importCtx) convertArgsPreserving(args []string, preserved map[int]bool) []string {
	if len(args) == 0 {
		return nil
	}
	out := make([]string, len(args))
	for i, arg := range args {
		if preserved[i] {
			out[i] = arg
			continue
		}
		out[i] = c.prepare(arg)
	}
	for i := 0; i < len(out); i++ {
		if preserved[i] {
			continue
		}
		arg := out[i]
		if arg == "--header" || arg == "-H" {
			if i+1 < len(out) {
				out[i+1] = c.sanitizeHeaderLine(out[i+1])
			}
			continue
		}
		if rest, ok := strings.CutPrefix(arg, "--header="); ok {
			out[i] = "--header=" + c.sanitizeHeaderLine(rest)
			arg = out[i]
		} else if rest, ok := strings.CutPrefix(arg, "-H="); ok {
			out[i] = "-H=" + c.sanitizeHeaderLine(rest)
			arg = out[i]
		}
		if strings.HasPrefix(arg, "--") {
			body := arg[2:]
			if name, value, hasEq := strings.Cut(body, "="); hasEq {
				if isSensitiveFlagName(name) && !isNonSecretValue(value) {
					out[i] = "--" + name + "=" + c.sanitizeSensitiveValue(name, value)
					arg = out[i]
				}
			} else if isSensitiveFlagName(body) && i+1 < len(out) && !strings.HasPrefix(out[i+1], "-") && !isNonSecretValue(out[i+1]) {
				out[i+1] = c.sanitizeSensitiveValue(body, out[i+1])
			}
		} else if name, value, hasEq := strings.Cut(arg, "="); hasEq {
			if isEnvLikeName(name) && isSensitiveName(name) && !isNonSecretValue(value) {
				out[i] = name + "=" + c.sanitizeSensitiveValue(name, value)
				arg = out[i]
			}
		}
		if colon := strings.Index(arg, ":"); colon > 0 && !strings.Contains(arg, "://") {
			name := strings.TrimSpace(arg[:colon])
			if validHeaderName(name) {
				out[i] = c.sanitizeHeaderLine(arg)
				arg = out[i]
			}
		}
		if !strings.HasPrefix(arg, "--header") && !strings.HasPrefix(arg, "-H") {
			out[i] = c.sanitizeBearerInArg(arg)
			arg = out[i]
		}
		out[i] = c.sanitizeURLsInArg(arg)
		arg = out[i]
		out[i] = c.sanitizeURLSecrets(arg)
	}
	return out
}

func (c *importCtx) sanitizeSensitiveValue(key, value string) string {
	if isNonSecretValue(value) {
		return value
	}
	if prefix, rest, ok := splitBearerPrefix(value); ok {
		if rest == "" || isNonSecretValue(rest) {
			return prefix + rest
		}
		return prefix + "${" + c.newVar(key) + "}"
	}
	return "${" + c.newVar(key) + "}"
}

func (c *importCtx) sanitizeHeaderLine(line string) string {
	colon := strings.Index(line, ":")
	if colon <= 0 {
		return line
	}
	name := strings.TrimSpace(line[:colon])
	if !validHeaderName(name) || !isSensitiveName(name) {
		return line
	}
	valueStart := colon + 1
	for valueStart < len(line) && line[valueStart] == ' ' {
		valueStart++
	}
	value := line[valueStart:]
	if isNonSecretValue(value) {
		return line
	}
	return line[:valueStart] + c.sanitizeSensitiveValue(name, value)
}

func (c *importCtx) sanitizeBearerInArg(arg string) string {
	lower := strings.ToLower(arg)
	var b strings.Builder
	last := 0
	search := 0
	for {
		idx := strings.Index(lower[search:], "bearer ")
		if idx < 0 {
			break
		}
		start := search + idx
		after := start + 7
		end := after
		for end < len(arg) && !unicode.IsSpace(rune(arg[end])) {
			end++
		}
		token := arg[after:end]
		if token == "" || isNonSecretValue(token) {
			search = after
			continue
		}
		b.WriteString(arg[last:after])
		b.WriteString("${" + c.newVar("BEARER") + "}")
		last = end
		search = end
	}
	if last == 0 {
		return arg
	}
	b.WriteString(arg[last:])
	return b.String()
}

func (c *importCtx) sanitizeURLsInArg(arg string) string {
	var b strings.Builder
	pos := 0
	for pos < len(arg) {
		idx := strings.Index(arg[pos:], "://")
		if idx < 0 {
			b.WriteString(arg[pos:])
			break
		}
		sep := pos + idx
		start := sep
		for start > 0 {
			ch := arg[start-1]
			if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '+' || ch == '-' || ch == '.' {
				if start == pos && pos > 0 {
					break
				}
				start--
				continue
			}
			break
		}
		if start == sep {
			b.WriteString(arg[pos : sep+3])
			pos = sep + 3
			continue
		}
		end := sep + 3
		for end < len(arg) && !unicode.IsSpace(rune(arg[end])) && arg[end] != '"' && arg[end] != '\'' {
			end++
		}
		b.WriteString(arg[pos:start])
		sub := arg[start:end]
		sub = c.sanitizeURLPasswordInArg(sub)
		sub = c.sanitizeURLSecrets(sub)
		b.WriteString(sub)
		pos = end
	}
	return b.String()
}

func (c *importCtx) sanitizeURLPasswordInArg(raw string) string {
	idx := strings.Index(raw, "://")
	if idx <= 0 {
		return raw
	}
	rest := raw[idx+3:]
	end := strings.IndexAny(rest, "/?#")
	authority := rest
	suffix := ""
	if end >= 0 {
		authority = rest[:end]
		suffix = rest[end:]
	}
	at := strings.LastIndex(authority, "@")
	if at < 0 {
		return raw
	}
	userinfo := authority[:at]
	host := authority[at+1:]
	colon := strings.Index(userinfo, ":")
	if colon < 0 {
		return raw
	}
	user := userinfo[:colon]
	password := userinfo[colon+1:]
	if password == "" || isNonSecretValue(password) {
		return raw
	}
	return raw[:idx+3] + user + ":" + "${" + c.newVar("PASSWORD") + "}" + "@" + host + suffix
}

var oauthCommonKeys = map[string]bool{
	"clientId": true, "scope": true, "callbackPort": true, "authServerMetadataUrl": true,
}

func normalizeOAuthKey(key string) string {
	switch key {
	case "client_id":
		return "clientId"
	case "client_secret":
		return "clientSecret"
	case "scopes":
		return "scope"
	case "callback_port":
		return "callbackPort"
	case "redirect_uri":
		return "redirectUri"
	case "auth_server_metadata_url":
		return "authServerMetadataUrl"
	default:
		return key
	}
}

func oauthVarKey(key string) string {
	switch key {
	case "clientId":
		return "client_id"
	case "clientSecret":
		return "client_secret"
	case "callbackPort":
		return "callback_port"
	case "redirectUri":
		return "redirect_uri"
	case "authServerMetadataUrl":
		return "auth_server_metadata_url"
	case "scope":
		return "scope"
	default:
		return key
	}
}

func (c *importCtx) convertOAuth(source, serverType string, raw json.RawMessage) (common json.RawMessage, override json.RawMessage, omittedFields []string, err error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "false" {
		if source == "claude" {
			return nil, nil, []string{"oauth"}, nil
		}
		return nil, json.RawMessage("false"), nil, nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, nil, nil, errors.New("invalid oauth")
	}
	if len(object) == 0 {
		if source == "claude" {
			return nil, nil, nil, nil
		}
		return nil, json.RawMessage("{}"), nil, nil
	}

	normalized := map[string]json.RawMessage{}
	for key, value := range object {
		mapped := normalizeOAuthKey(key)
		if source == "claude" && !oauthCommonKeys[mapped] {
			omittedFields = append(omittedFields, key)
			continue
		}
		normalized[mapped] = value
	}

	// Prepare string values (defaults and {env:} references) before
	// classifying them.
	for key, value := range normalized {
		var text string
		if err := json.Unmarshal(value, &text); err == nil {
			normalized[key] = json.RawMessage(mustMarshal(c.prepare(text)))
		}
	}

	commonEligible := serverType == TypeRemote && len(normalized) > 0
	var commonObj map[string]any
	if commonEligible {
		commonObj = map[string]any{}
		for key, value := range normalized {
			if !oauthCommonKeys[key] {
				commonEligible = false
				break
			}
			switch key {
			case "clientId", "scope", "authServerMetadataUrl":
				var text string
				if err := json.Unmarshal(value, &text); err != nil {
					commonEligible = false
					break
				}
				if key == "authServerMetadataUrl" && strings.Contains(text, "${") {
					commonEligible = false
					break
				}
				commonObj[key] = text
			case "callbackPort":
				var port int
				if err := json.Unmarshal(value, &port); err != nil {
					commonEligible = false
					break
				}
				commonObj[key] = port
			}
			if !commonEligible {
				break
			}
		}
	}
	if commonEligible {
		data, err := json.Marshal(commonObj)
		if err != nil {
			return nil, nil, nil, err
		}
		if _, err := parseCommonOAuth(data); err != nil {
			commonEligible = false
		} else {
			return data, nil, omittedFields, nil
		}
	}

	if source == "claude" {
		// Claude Code reads the common oauth block, so never write an
		// OpenCode override from a .mcp.json source.
		omittedFields = append(omittedFields, "oauth")
		return nil, nil, omittedFields, nil
	}

	// Fallback for OpenCode: an override with literal values converted into
	// references (scope stays literal; callbackPort may stay an integer; a
	// clean literal authServerMetadataUrl stays literal).
	overrideObj := map[string]any{}
	for key, value := range normalized {
		switch key {
		case "scope":
			var text string
			if err := json.Unmarshal(value, &text); err != nil || hasControl(text) {
				return nil, nil, nil, errors.New("invalid oauth scope")
			}
			overrideObj[key] = text
		case "callbackPort":
			var port int
			if err := json.Unmarshal(value, &port); err == nil {
				overrideObj[key] = port
				continue
			}
			var text string
			if err := json.Unmarshal(value, &text); err != nil {
				return nil, nil, nil, errors.New("invalid oauth callbackPort")
			}
			if isRef(text) {
				overrideObj[key] = text
			} else {
				overrideObj[key] = "${" + c.newVar(oauthVarKey(key)) + "}"
			}
		case "authServerMetadataUrl":
			var text string
			if err := json.Unmarshal(value, &text); err != nil {
				return nil, nil, nil, errors.New("invalid oauth value")
			}
			if isRef(text) || validateMetadataURL(text, true) == nil {
				overrideObj[key] = text
			} else {
				overrideObj[key] = "${" + c.newVar(oauthVarKey(key)) + "}"
			}
		default:
			var text string
			if err := json.Unmarshal(value, &text); err != nil {
				return nil, nil, nil, errors.New("invalid oauth value")
			}
			if isRef(text) {
				overrideObj[key] = text
			} else {
				overrideObj[key] = "${" + c.newVar(oauthVarKey(key)) + "}"
			}
		}
	}
	data, err := json.Marshal(overrideObj)
	if err != nil {
		return nil, nil, nil, err
	}
	return nil, data, omittedFields, nil
}

func mustMarshal(value string) []byte {
	data, _ := json.Marshal(value)
	return data
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func decodeCommand(raw json.RawMessage) (string, []string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil, nil
	}
	var command string
	if err := json.Unmarshal(raw, &command); err == nil {
		return command, nil, nil
	}
	var parts []string
	if err := json.Unmarshal(raw, &parts); err != nil {
		return "", nil, errors.New("invalid command")
	}
	if len(parts) == 0 {
		return "", nil, nil
	}
	return parts[0], parts[1:], nil
}

func uniqueSorted(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

// FormatVars joins variable names for messages; it never shows a value.
func FormatVars(vars []string) string {
	return strings.Join(vars, ", ")
}
