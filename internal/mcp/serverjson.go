package mcp

import (
	"bytes"
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
)

var serverJSONSchemaVersions = []string{
	"2025-09-16",
	"2025-09-29",
	"2025-10-11",
	"2025-10-17",
	"2025-12-11",
}

var serverJSONSchemaPattern = regexp.MustCompile(`^https://static\.modelcontextprotocol\.io/schemas/([^/]+)/server\.schema\.json$`)

var serverJSONOldSnakeKeys = map[string]bool{
	"registry_type":            true,
	"registry_base_url":        true,
	"environment_variables":    true,
	"runtime_arguments":        true,
	"package_arguments":        true,
	"is_required":              true,
	"is_secret":                true,
	"is_repeated":              true,
	"value_hint":               true,
	"file_sha256":              true,
	"runtime_hint":             true,
	"website_url":              true,
	"auth_server_metadata_url": true,
}

func acceptedServerJSONVersions() string {
	return strings.Join(serverJSONSchemaVersions, ", ")
}

func isAcceptedServerJSONVersion(version string) bool {
	for _, item := range serverJSONSchemaVersions {
		if item == version {
			return true
		}
	}
	return false
}

func looksLikeServerJSONObject(root map[string]json.RawMessage) bool {
	if _, ok := root["packages"]; ok {
		return true
	}
	if _, ok := root["remotes"]; ok {
		return true
	}
	if raw, ok := root["$schema"]; ok {
		var value string
		if json.Unmarshal(raw, &value) == nil && strings.HasSuffix(value, "/server.schema.json") {
			return true
		}
	}
	return false
}

func peekServerJSONSchemaVersion(root map[string]json.RawMessage) string {
	raw, ok := root["$schema"]
	if !ok {
		return "2025-12-11"
	}
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return "?"
	}
	if match := serverJSONSchemaPattern.FindStringSubmatch(value); match != nil {
		return match[1]
	}
	return "?"
}

func peekServerJSONName(root map[string]json.RawMessage) string {
	raw, ok := root["name"]
	if !ok {
		return ""
	}
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	derived, ok := deriveServerJSONName(value)
	if !ok {
		return ""
	}
	return derived
}

func deriveServerJSONName(value string) (string, bool) {
	idx := strings.LastIndex(value, "/")
	if idx < 0 || idx+1 >= len(value) {
		return "", false
	}
	part := value[idx+1:]
	if strings.Contains(part, "/") || !format.SafeName(part) {
		return "", false
	}
	return part, true
}

func safeSchemaValue(value string) string {
	if len([]rune(value)) > 80 {
		value = string([]rune(value)[:80])
	}
	return safeAddParam(value)
}

var serverJSONStructuralFields = map[string]bool{
	"packages":             true,
	"remotes":              true,
	"variables":            true,
	"runtimeArguments":     true,
	"packageArguments":     true,
	"environmentVariables": true,
	"headers":              true,
	"transport":            true,
}

func hasServerJSONOldSnakeKeys(root map[string]json.RawMessage) bool {
	strct := map[string]json.RawMessage{}
	for key, value := range root {
		if serverJSONOldSnakeKeys[key] {
			return true
		}
		if serverJSONStructuralFields[key] {
			strct[key] = value
		}
	}
	var walkRaw func(json.RawMessage) bool
	var walkAny func(any) bool
	walkAny = func(item any) bool {
		switch typed := item.(type) {
		case map[string]any:
			for key, child := range typed {
				if serverJSONOldSnakeKeys[key] {
					return true
				}
				if serverJSONStructuralFields[key] && walkAny(child) {
					return true
				}
			}
		case []any:
			for _, child := range typed {
				if walkAny(child) {
					return true
				}
			}
		}
		return false
	}
	walkRaw = func(raw json.RawMessage) bool {
		var value any
		if json.Unmarshal(raw, &value) != nil {
			return false
		}
		return walkAny(value)
	}
	for _, raw := range strct {
		if walkRaw(raw) {
			return true
		}
	}
	return false
}

func validateServerJSONSchema(root map[string]json.RawMessage) (string, bool, error) {
	accepted := acceptedServerJSONVersions()
	if raw, ok := root["$schema"]; ok {
		value, err := sjStringField(raw, "?", "$schema")
		if err != nil {
			return "", false, err
		}
		match := serverJSONSchemaPattern.FindStringSubmatch(value)
		if match == nil {
			return "", false, addError(failure.CodeMCPSchema, "error.mcp.serverjson.schema_format",
				map[string]string{"version": safeSchemaValue(value), "accepted": accepted})
		}
		version := match[1]
		if version == "2025-07-09" {
			return "", false, addError(failure.CodeMCPSchema, "error.mcp.serverjson.schema_old",
				map[string]string{"version": version, "accepted": accepted})
		}
		if !isAcceptedServerJSONVersion(version) {
			key := "error.mcp.serverjson.schema_version"
			if looksLikeDate(version) && version > "2025-12-11" {
				key = "error.mcp.serverjson.schema_newer"
			}
			return "", false, addError(failure.CodeMCPSchema, key,
				map[string]string{"version": safeSchemaValue(version), "accepted": accepted})
		}
		return version, false, nil
	}
	if hasServerJSONOldSnakeKeys(root) {
		return "", false, addError(failure.CodeMCPSchema, "error.mcp.serverjson.schema_snake",
			map[string]string{"version": "2025-07-09", "accepted": accepted})
	}
	return "2025-12-11", true, nil
}

func looksLikeDate(value string) bool {
	if len(value) != 10 || value[4] != '-' || value[7] != '-' {
		return false
	}
	for i, r := range value {
		if i == 4 || i == 7 {
			continue
		}
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func sjStringField(raw json.RawMessage, server, field string) (string, error) {
	if isJSONNull(raw) {
		return "", addError(failure.CodeMCPField, "error.mcp.field.null",
			map[string]string{"server": safeAddParam(server), "field": safeAddParam(field)})
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", addError(failure.CodeMCPField, "error.mcp.field.invalid",
			map[string]string{"server": safeAddParam(server), "field": safeAddParam(field)})
	}
	return value, nil
}

func sjBoolField(raw json.RawMessage, server, field string) (bool, error) {
	if isJSONNull(raw) {
		return false, addError(failure.CodeMCPField, "error.mcp.field.null",
			map[string]string{"server": safeAddParam(server), "field": safeAddParam(field)})
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return false, addError(failure.CodeMCPField, "error.mcp.field.invalid",
			map[string]string{"server": safeAddParam(server), "field": safeAddParam(field)})
	}
	return value, nil
}

func sjObjectField(raw json.RawMessage, server, field string) (map[string]json.RawMessage, error) {
	if isJSONNull(raw) {
		return nil, addError(failure.CodeMCPField, "error.mcp.field.null",
			map[string]string{"server": safeAddParam(server), "field": safeAddParam(field)})
	}
	var value map[string]json.RawMessage
	if err := json.Unmarshal(raw, &value); err != nil || value == nil {
		return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
			map[string]string{"server": safeAddParam(server), "field": safeAddParam(field)})
	}
	return value, nil
}

func sjArrayField(raw json.RawMessage, server, field string) ([]json.RawMessage, error) {
	if isJSONNull(raw) {
		return nil, addError(failure.CodeMCPField, "error.mcp.field.null",
			map[string]string{"server": safeAddParam(server), "field": safeAddParam(field)})
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
			map[string]string{"server": safeAddParam(server), "field": safeAddParam(field)})
	}
	var value []json.RawMessage
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
			map[string]string{"server": safeAddParam(server), "field": safeAddParam(field)})
	}
	return value, nil
}

func sjStringArrayField(raw json.RawMessage, server, field string) ([]string, error) {
	elements, err := sjArrayField(raw, server, field)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(elements))
	for _, element := range elements {
		value, err := sjStringField(element, server, field)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, nil
}

type sjVarMeta struct {
	isRequired   bool
	isSecret     bool
	hasValue     bool
	value        string
	hasDefault   bool
	defaultValue string
	choices      []string
}

func parseSJVarMeta(obj map[string]json.RawMessage, server string, includeValue bool) (sjVarMeta, error) {
	var meta sjVarMeta
	var err error
	if raw, ok := obj["isRequired"]; ok {
		meta.isRequired, err = sjBoolField(raw, server, "isRequired")
		if err != nil {
			return meta, err
		}
	}
	if raw, ok := obj["isSecret"]; ok {
		meta.isSecret, err = sjBoolField(raw, server, "isSecret")
		if err != nil {
			return meta, err
		}
	}
	if includeValue {
		if raw, ok := obj["value"]; ok {
			meta.value, err = sjStringField(raw, server, "value")
			if err != nil {
				return meta, err
			}
			meta.hasValue = true
		}
	}
	if raw, ok := obj["default"]; ok {
		meta.defaultValue, err = sjStringField(raw, server, "default")
		if err != nil {
			return meta, err
		}
		meta.hasDefault = true
	}
	if raw, ok := obj["choices"]; ok {
		meta.choices, err = sjStringArrayField(raw, server, "choices")
		if err != nil {
			return meta, err
		}
	}
	return meta, nil
}

func cleanSJChoices(values []string, secret bool) []string {
	if secret || len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if hasControl(value) || len([]rune(value)) > 200 || valueHasLiteralSecret(value) {
			continue
		}
		out = append(out, value)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sjSuggestion(name string, meta sjVarMeta, secretCtx bool) string {
	if meta.isSecret || secretCtx {
		return ""
	}
	value := ""
	ok := false
	if meta.hasValue {
		value, ok = meta.value, true
	} else if meta.hasDefault {
		value, ok = meta.defaultValue, true
	}
	if !ok || value == "" {
		return ""
	}
	if defaultValueSecret(name, defaultValue{value: value, secretCtx: secretCtx}) {
		return ""
	}
	return value
}

type sjVarAgg struct {
	used       map[string]bool
	suggested  string
	fullHeader bool
	secret     bool
	choices    []string
}

type sjBuilder struct {
	server       string
	otherUses    map[string]bool
	used         map[string]bool
	origins      map[string]string
	vars         map[string]*sjVarAgg
	omitted      []OptionalUse
	repeated     []string
	placeholders *placeholderCtx
}

func newSJBuilder(server string, existing []string) *sjBuilder {
	other := map[string]bool{}
	for _, name := range existing {
		other[name] = true
	}
	used := map[string]bool{}
	ph := newPlaceholderCtx(server, other)
	ph.used = used
	return &sjBuilder{
		server:       server,
		otherUses:    other,
		used:         used,
		origins:      map[string]string{},
		vars:         map[string]*sjVarAgg{},
		placeholders: ph,
	}
}

func (b *sjBuilder) envVarName(key string) string {
	candidate := sanitizeVarKey(key)
	if reservedEnvKey(candidate) || b.otherUses[candidate] || b.used[candidate] {
		return uniqueVar(VarName(b.server, key), b.used)
	}
	b.used[candidate] = true
	return candidate
}

func (b *sjBuilder) explicitName(origin, base string) string {
	if name, ok := b.origins[origin]; ok {
		return name
	}
	name := base
	if b.used[name] {
		name = uniqueVar(base, b.used)
	} else {
		b.used[name] = true
	}
	b.origins[origin] = name
	return name
}

func (b *sjBuilder) addVar(name, where string, secret bool, suggested string, choices []string, fullHeader bool) {
	agg := b.vars[name]
	if agg == nil {
		agg = &sjVarAgg{used: map[string]bool{}}
		b.vars[name] = agg
	}
	agg.used[where] = true
	agg.secret = agg.secret || secret
	if fullHeader {
		agg.fullHeader = true
	}
	if suggested != "" && agg.suggested == "" && !agg.secret {
		agg.suggested = suggested
	}
	if len(choices) > 0 && len(agg.choices) == 0 && !agg.secret {
		agg.choices = append([]string(nil), choices...)
	}
}

func (b *sjBuilder) omit(name, where string, secret bool, choices []string) {
	item := OptionalUse{Name: name, Used: []string{where}, Secret: secret}
	if !secret {
		item.Choices = append([]string(nil), choices...)
	}
	b.omitted = append(b.omitted, item)
}

func (b *sjBuilder) addRepeated(label string) {
	label = sjSafeDisplay(label)
	if label == "" {
		return
	}
	b.repeated = append(b.repeated, label)
}

func (b *sjBuilder) askOptional(opts AddParseOptions, q OptionalQuestion) (bool, error) {
	if !opts.Interactive || opts.AskOptional == nil {
		return false, nil
	}
	yes, err := opts.AskOptional(q)
	if err != nil {
		return false, err
	}
	return yes, nil
}

func (b *sjBuilder) varUses() []VarUse {
	names := make([]string, 0, len(b.vars))
	for name := range b.vars {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]VarUse, 0, len(names))
	for _, name := range names {
		agg := b.vars[name]
		used := make([]string, 0, len(agg.used))
		for where := range agg.used {
			used = append(used, where)
		}
		sort.Strings(used)
		item := VarUse{
			Name:       name,
			Used:       used,
			FullHeader: agg.fullHeader,
			Secret:     agg.secret,
		}
		if !agg.secret {
			item.Suggested = agg.suggested
			item.Choices = append([]string(nil), agg.choices...)
		}
		if item.Suggested != "" && defaultValueSecret(name, defaultValue{value: item.Suggested}) {
			item.Suggested = ""
		}
		out = append(out, item)
	}
	return out
}

func sjSafeDisplay(value string) string {
	if value == "" || hasControl(value) || len([]rune(value)) > 200 || valueHasLiteralSecret(value) {
		return "?"
	}
	return strings.NewReplacer("{", "(", "}", ")").Replace(value)
}

func sjOptionalUses(items []OptionalUse) []OptionalUse {
	if items == nil {
		return nil
	}
	out := make([]OptionalUse, 0, len(items))
	for _, item := range items {
		used := append([]string(nil), item.Used...)
		sort.Strings(used)
		item.Used = used
		if item.Secret {
			item.Choices = nil
		}
		out = append(out, item)
	}
	return out
}

type sjVarTable struct {
	server string
	raw    map[string]json.RawMessage
	cache  map[string]sjVarMeta
}

func newSJVarTable(raw json.RawMessage, server, field string) (*sjVarTable, error) {
	obj, err := sjObjectField(raw, server, field)
	if err != nil {
		return nil, err
	}
	return &sjVarTable{server: server, raw: obj, cache: map[string]sjVarMeta{}}, nil
}

func (t *sjVarTable) meta(key string) (sjVarMeta, bool, error) {
	if t == nil || t.raw == nil {
		return sjVarMeta{}, false, nil
	}
	raw, ok := t.raw[key]
	if !ok {
		return sjVarMeta{}, false, nil
	}
	if cached, ok := t.cache[key]; ok {
		return cached, true, nil
	}
	obj, err := sjObjectField(raw, t.server, "variables")
	if err != nil {
		return sjVarMeta{}, false, err
	}
	meta, err := parseSJVarMeta(obj, t.server, true)
	if err != nil {
		return sjVarMeta{}, false, err
	}
	t.cache[key] = meta
	return meta, true, nil
}

func convertSJTemplate(value string, lookup func(key string) (string, bool, error)) (string, error) {
	var b strings.Builder
	for i := 0; i < len(value); {
		open := strings.IndexByte(value[i:], '{')
		if open < 0 {
			b.WriteString(value[i:])
			break
		}
		open += i
		closeIdx := strings.IndexByte(value[open+1:], '}')
		if closeIdx < 0 {
			b.WriteString(value[open:])
			break
		}
		closeIdx += open + 1
		key := value[open+1 : closeIdx]
		if key == "" {
			b.WriteString(value[open : closeIdx+1])
			i = closeIdx + 1
			continue
		}
		replacement, ok, err := lookup(key)
		if err != nil {
			return "", err
		}
		if ok {
			if open > i && value[open-1] == '$' && strings.HasPrefix(replacement, "${") {
				b.WriteString(value[i : open-1])
			} else {
				b.WriteString(value[i:open])
			}
			b.WriteString(replacement)
		} else {
			b.WriteString(value[i : closeIdx+1])
		}
		i = closeIdx + 1
	}
	return b.String(), nil
}

func singleSJPlaceholder(value string) (string, bool) {
	if len(value) < 3 || !strings.HasPrefix(value, "{") || !strings.HasSuffix(value, "}") {
		return "", false
	}
	inner := value[1 : len(value)-1]
	if inner == "" || strings.ContainsAny(inner, "{}") {
		return "", false
	}
	return inner, true
}

func hasSJPlaceholder(value string) bool {
	for i := 0; i < len(value); {
		open := strings.IndexByte(value[i:], '{')
		if open < 0 {
			return false
		}
		open += i
		closeIdx := strings.IndexByte(value[open+1:], '}')
		if closeIdx < 0 {
			return false
		}
		if closeIdx > 0 {
			return true
		}
		i = open + 1
	}
	return false
}

func urlPlaceholderSecretContext(rawURL, key string) bool {
	token := "{" + key + "}"
	idx := strings.Index(rawURL, "://")
	if idx < 0 {
		return false
	}
	rest := rawURL[idx+3:]
	end := strings.IndexAny(rest, "/?#")
	authority := rest
	suffix := ""
	if end >= 0 {
		authority = rest[:end]
		suffix = rest[end:]
	}
	if at := strings.LastIndex(authority, "@"); at >= 0 {
		userinfo := authority[:at]
		if strings.Contains(userinfo, token) {
			return true
		}
	}
	if suffix == "" {
		return false
	}
	base := suffix
	if hash := strings.Index(base, "#"); hash >= 0 {
		fragment := base[hash+1:]
		if q := strings.Index(fragment, "?"); q >= 0 {
			params := fragment[q+1:]
			if paramsHavePlaceholder(params, key, token) {
				return true
			}
		}
		if paramsHavePlaceholder(fragment, key, token) {
			return true
		}
		base = base[:hash]
	}
	if q := strings.Index(base, "?"); q >= 0 {
		if paramsHavePlaceholder(base[q+1:], key, token) {
			return true
		}
	}
	return false
}

func paramsHavePlaceholder(params, key, token string) bool {
	for _, pair := range strings.Split(params, "&") {
		paramKey, value, has := strings.Cut(pair, "=")
		if !has || !strings.Contains(value, token) {
			continue
		}
		if isSensitiveName(paramKey) || paramKey == key {
			return true
		}
	}
	return false
}

func sjURLHost(rawURL string) string {
	value := rawURL
	if idx := strings.Index(value, "://"); idx >= 0 {
		value = value[idx+3:]
	}
	if end := strings.IndexAny(value, "/?#"); end >= 0 {
		value = value[:end]
	}
	if at := strings.LastIndex(value, "@"); at >= 0 {
		value = value[at+1:]
	}
	if value == "" || hasControl(value) || len([]rune(value)) > 200 || valueHasLiteralSecret(value) {
		return "?"
	}
	return strings.NewReplacer("{", "(", "}", ")").Replace(value)
}

type sjOption struct {
	kind         string
	label        string
	usable       bool
	pkg          map[string]json.RawMessage
	remote       map[string]json.RawMessage
	registryType string
	transport    string
	identifier   string
	version      string
	host         string
}

func (o sjOption) choice() ServerJSONChoice {
	if o.kind == "package" {
		return ServerJSONChoice{Kind: "package", Type: o.registryType, Package: o.identifier, Version: o.version}
	}
	return ServerJSONChoice{Kind: "remote", Type: o.registryType, Host: o.host}
}

func (o sjOption) describe() string {
	if o.kind == "package" {
		return o.registryType + " " + o.identifier + "@" + o.version
	}
	return o.registryType + " " + o.host
}

func validateNPMPackageIdentifier(identifier string) bool {
	if identifier == "" || len(identifier) > 214 || strings.HasPrefix(identifier, "-") || strings.Contains(identifier, "://") {
		return false
	}
	if strings.ContainsAny(identifier, "\\:?%# \t\r\n") {
		return false
	}
	parts := []string{identifier}
	if strings.HasPrefix(identifier, "@") {
		body := identifier[1:]
		if strings.Count(body, "/") != 1 {
			return false
		}
		parts = strings.SplitN(body, "/", 2)
	} else if strings.Contains(identifier, "/") {
		return false
	}
	for _, part := range parts {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasPrefix(part, "-") || strings.HasPrefix(part, "_") {
			return false
		}
		for _, r := range part {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' || r == '~' {
				continue
			}
			return false
		}
	}
	return true
}

func validNPMVersion(version string) bool {
	if version == "" || strings.EqualFold(version, "latest") {
		return false
	}
	for _, r := range version {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '.' || r == '+' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func classifySJOptions(packageObjs, remoteObjs []map[string]json.RawMessage, server string) ([]sjOption, error) {
	var options []sjOption
	for _, pkg := range packageObjs {
		rawType, ok := pkg["registryType"]
		if !ok {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "registryType"})
		}
		registryType, err := sjStringField(rawType, server, "registryType")
		if err != nil {
			return nil, err
		}
		if registryType == "" {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "registryType"})
		}
		option := sjOption{kind: "package", registryType: registryType, pkg: pkg, label: sjSafeDisplay(registryType)}
		if registryType != "npm" {
			option.usable = false
			options = append(options, option)
			continue
		}
		option.label = "npm"
		transportRaw, hasTransport := pkg["transport"]
		if !hasTransport {
			option.label = "npm (no transport)"
			option.usable = false
			options = append(options, option)
			continue
		}
		transport, err := sjObjectField(transportRaw, server, "transport")
		if err != nil {
			return nil, err
		}
		typeRaw, hasType := transport["type"]
		if !hasType {
			option.label = "npm (no transport)"
			option.usable = false
			options = append(options, option)
			continue
		}
		transportType, err := sjStringField(typeRaw, server, "transport")
		if err != nil {
			return nil, err
		}
		option.transport = transportType
		if transportType != "stdio" {
			option.label = "npm (" + sjSafeDisplay(transportType) + ")"
			option.usable = false
			options = append(options, option)
			continue
		}
		idRaw, ok := pkg["identifier"]
		if !ok {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "identifier"})
		}
		identifier, err := sjStringField(idRaw, server, "identifier")
		if err != nil {
			return nil, err
		}
		if !validateNPMPackageIdentifier(identifier) {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "identifier"})
		}
		verRaw, ok := pkg["version"]
		if !ok {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "version"})
		}
		version, err := sjStringField(verRaw, server, "version")
		if err != nil {
			return nil, err
		}
		if !validNPMVersion(version) {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "version"})
		}
		option.identifier = identifier
		option.version = version
		option.usable = true
		options = append(options, option)
	}
	for _, remote := range remoteObjs {
		rawType, ok := remote["type"]
		if !ok {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "type"})
		}
		remoteType, err := sjStringField(rawType, server, "type")
		if err != nil {
			return nil, err
		}
		if remoteType == "" {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "type"})
		}
		option := sjOption{kind: "remote", registryType: remoteType, remote: remote, label: sjSafeDisplay(remoteType)}
		if remoteType != "streamable-http" {
			option.usable = false
			options = append(options, option)
			continue
		}
		rawURL, ok := remote["url"]
		if !ok {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "url"})
		}
		urlValue, err := sjStringField(rawURL, server, "url")
		if err != nil {
			return nil, err
		}
		if urlValue == "" {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "url"})
		}
		option.host = sjURLHost(urlValue)
		option.usable = true
		options = append(options, option)
	}
	return options, nil
}

func parseServerJSON(raw json.RawMessage, opts AddParseOptions) (AddResult, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil || root == nil {
		return AddResult{}, addError(failure.CodeMCPForm, "error.mcp.form.unsupported", nil)
	}
	version, assumed, err := validateServerJSONSchema(root)
	if err != nil {
		return AddResult{}, err
	}
	var rootName string
	hasRootName := false
	if rawName, ok := root["name"]; ok {
		value, err := sjStringField(rawName, "?", "name")
		if err != nil {
			return AddResult{}, err
		}
		rootName = value
		hasRootName = true
	}

	server := ""
	nameDerived := false
	if opts.Name != "" {
		if err := validateServerName(opts.Name); err != nil {
			return AddResult{}, err
		}
		server = opts.Name
	} else {
		if !hasRootName {
			return AddResult{}, addError(failure.CodeMCPName, "error.mcp.serverjson.name_required", nil)
		}
		derived, ok := deriveServerJSONName(rootName)
		if !ok {
			return AddResult{}, addError(failure.CodeMCPName, "error.mcp.serverjson.name_required", nil)
		}
		if containsSecretPattern(derived) || containsSensitiveJSONLiteral(derived) || containsConnectionPassword(derived) {
			return AddResult{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
				map[string]string{"server": "?", "field": "name"})
		}
		server = derived
		nameDerived = true
	}

	var packageObjs []map[string]json.RawMessage
	if rawPackages, ok := root["packages"]; ok {
		elements, err := sjArrayField(rawPackages, server, "packages")
		if err != nil {
			return AddResult{}, err
		}
		for _, element := range elements {
			obj, err := sjObjectField(element, server, "packages")
			if err != nil {
				return AddResult{}, err
			}
			packageObjs = append(packageObjs, obj)
		}
	}
	var remoteObjs []map[string]json.RawMessage
	if rawRemotes, ok := root["remotes"]; ok {
		elements, err := sjArrayField(rawRemotes, server, "remotes")
		if err != nil {
			return AddResult{}, err
		}
		for _, element := range elements {
			obj, err := sjObjectField(element, server, "remotes")
			if err != nil {
				return AddResult{}, err
			}
			remoteObjs = append(remoteObjs, obj)
		}
	}
	if len(packageObjs) == 0 && len(remoteObjs) == 0 {
		return AddResult{}, addError(failure.CodeMCPOption, "error.mcp.serverjson.no_options",
			map[string]string{"server": safeAddParam(server)})
	}

	options, err := classifySJOptions(packageObjs, remoteObjs, server)
	if err != nil {
		return AddResult{}, err
	}
	var usableIndexes []int
	var usableChoices []ServerJSONChoice
	var foundLabels []string
	for i, option := range options {
		if option.usable {
			usableIndexes = append(usableIndexes, i)
			usableChoices = append(usableChoices, option.choice())
		}
		if !containsStringValue(foundLabels, option.label) {
			foundLabels = append(foundLabels, option.label)
		}
	}
	if len(usableIndexes) == 0 {
		return AddResult{}, addError(failure.CodeMCPOption, "error.mcp.serverjson.no_usable",
			map[string]string{"server": safeAddParam(server), "types": strings.Join(foundLabels, ", ")})
	}
	chosenIndex := usableIndexes[0]
	if len(usableIndexes) > 1 {
		descriptions := make([]string, 0, len(usableIndexes))
		for _, index := range usableIndexes {
			descriptions = append(descriptions, options[index].describe())
		}
		if !opts.Interactive || opts.ChooseServerOption == nil {
			return AddResult{}, addError(failure.CodeMCPOption, "error.mcp.serverjson.multiple",
				map[string]string{"server": safeAddParam(server), "options": strings.Join(descriptions, "; ")})
		}
		choice, err := opts.ChooseServerOption(usableChoices)
		if err != nil {
			if ferr, ok := err.(*failure.Error); ok {
				return AddResult{}, ferr
			}
			return AddResult{}, addError(failure.CodeMCPOption, "error.mcp.serverjson.choice", nil)
		}
		if choice < 0 || choice >= len(usableIndexes) {
			return AddResult{}, addError(failure.CodeMCPOption, "error.mcp.serverjson.choice", nil)
		}
		chosenIndex = usableIndexes[choice]
	}

	omittedLabels := []string{}
	for i, option := range options {
		if i == chosenIndex {
			continue
		}
		if !containsStringValue(omittedLabels, option.label) {
			omittedLabels = append(omittedLabels, option.label)
		}
	}

	builder := newSJBuilder(server, opts.ExistingVars)
	chosen := options[chosenIndex]
	var def Definition
	if chosen.kind == "package" {
		def, err = convertSJPackage(server, chosen, opts, builder)
	} else {
		def, err = convertSJRemote(server, chosen, opts, builder)
	}
	if err != nil {
		return AddResult{}, err
	}
	parsed, err := finishSJServer(server, def, builder)
	if err != nil {
		return AddResult{}, err
	}
	parsed.NameDerived = nameDerived
	parsed.ChosenOption = chosen.describe()
	parsed.OmittedOptions = omittedLabels
	parsed.OmittedOptionals = sjOptionalUses(builder.omitted)
	parsed.RepeatedArgs = builder.repeated
	return AddResult{
		Form:          "server.json (" + version + ")",
		Servers:       []ParsedServer{parsed},
		SchemaVersion: version,
		SchemaAssumed: assumed,
	}, nil
}

func convertSJPackage(server string, option sjOption, opts AddParseOptions, b *sjBuilder) (Definition, error) {
	pkg := option.pkg
	if raw, ok := pkg["registryBaseUrl"]; ok {
		baseURL, err := sjStringField(raw, server, "registryBaseUrl")
		if err != nil {
			return Definition{}, err
		}
		if baseURL != "https://registry.npmjs.org" && baseURL != "https://registry.npmjs.org/" {
			return Definition{}, addError(failure.CodeMCPField, "error.mcp.serverjson.registry_base_url",
				map[string]string{"server": safeAddParam(server)})
		}
	}
	if raw, ok := pkg["runtimeHint"]; ok {
		hint, err := sjStringField(raw, server, "runtimeHint")
		if err != nil {
			return Definition{}, err
		}
		if hint != "npx" {
			return Definition{}, addError(failure.CodeMCPField, "error.mcp.serverjson.runtime_hint",
				map[string]string{"server": safeAddParam(server), "hint": sjSafeDisplay(hint)})
		}
	}
	identifier := option.identifier
	version := option.version
	packageSpec := identifier + "@" + version

	var runtimeOut []string
	packageForm := false
	if raw, ok := pkg["runtimeArguments"]; ok {
		elements, err := sjArrayField(raw, server, "runtimeArguments")
		if err != nil {
			return Definition{}, err
		}
		for i := 0; i < len(elements); {
			obj, err := sjObjectField(elements[i], server, "runtimeArguments")
			if err != nil {
				return Definition{}, err
			}
			rawType, ok := obj["type"]
			if !ok {
				return Definition{}, addError(failure.CodeMCPField, "error.mcp.serverjson.runtime_arg",
					map[string]string{"server": safeAddParam(server)})
			}
			argType, err := sjStringField(rawType, server, "runtimeArguments")
			if err != nil {
				return Definition{}, err
			}
			switch argType {
			case "positional":
				rawValue, ok := obj["value"]
				if !ok {
					return Definition{}, addError(failure.CodeMCPField, "error.mcp.serverjson.runtime_arg",
						map[string]string{"server": safeAddParam(server)})
				}
				value, err := sjStringField(rawValue, server, "runtimeArguments")
				if err != nil {
					return Definition{}, err
				}
				if value == "-y" || value == "--yes" || value == identifier || value == packageSpec {
					i++
					continue
				}
				return Definition{}, addError(failure.CodeMCPField, "error.mcp.serverjson.runtime_arg",
					map[string]string{"server": safeAddParam(server)})
			case "named":
				rawName, ok := obj["name"]
				if !ok {
					return Definition{}, addError(failure.CodeMCPField, "error.mcp.serverjson.runtime_arg",
						map[string]string{"server": safeAddParam(server)})
				}
				name, err := sjStringField(rawName, server, "runtimeArguments")
				if err != nil {
					return Definition{}, err
				}
				var value string
				hasValue := false
				if rawValue, ok := obj["value"]; ok {
					value, err = sjStringField(rawValue, server, "runtimeArguments")
					if err != nil {
						return Definition{}, err
					}
					hasValue = true
				}
				switch name {
				case "-y", "--yes":
					if hasValue && value != "" {
						return Definition{}, addError(failure.CodeMCPField, "error.mcp.serverjson.runtime_arg",
							map[string]string{"server": safeAddParam(server)})
					}
					i++
				case "-p", "--package":
					if packageForm || !hasValue || (value != identifier && value != packageSpec) {
						return Definition{}, addError(failure.CodeMCPField, "error.mcp.serverjson.runtime_arg",
							map[string]string{"server": safeAddParam(server)})
					}
					if i+1 >= len(elements) {
						return Definition{}, addError(failure.CodeMCPField, "error.mcp.serverjson.runtime_arg",
							map[string]string{"server": safeAddParam(server)})
					}
					nextObj, err := sjObjectField(elements[i+1], server, "runtimeArguments")
					if err != nil {
						return Definition{}, err
					}
					nextTypeRaw, ok := nextObj["type"]
					if !ok {
						return Definition{}, addError(failure.CodeMCPField, "error.mcp.serverjson.runtime_arg",
							map[string]string{"server": safeAddParam(server)})
					}
					nextType, err := sjStringField(nextTypeRaw, server, "runtimeArguments")
					if err != nil {
						return Definition{}, err
					}
					nextValueRaw, hasNextValue := nextObj["value"]
					if nextType != "positional" || !hasNextValue {
						return Definition{}, addError(failure.CodeMCPField, "error.mcp.serverjson.runtime_arg",
							map[string]string{"server": safeAddParam(server)})
					}
					bin, err := sjStringField(nextValueRaw, server, "runtimeArguments")
					if err != nil {
						return Definition{}, err
					}
					if bin == "" || strings.HasPrefix(bin, "-") || strings.ContainsAny(bin, " \t\r\n") || hasControl(bin) {
						return Definition{}, addError(failure.CodeMCPField, "error.mcp.serverjson.runtime_arg",
							map[string]string{"server": safeAddParam(server)})
					}
					packageForm = true
					runtimeOut = append(runtimeOut, "--package", packageSpec, bin)
					i += 2
				default:
					return Definition{}, addError(failure.CodeMCPField, "error.mcp.serverjson.runtime_arg",
						map[string]string{"server": safeAddParam(server)})
				}
			default:
				return Definition{}, addError(failure.CodeMCPField, "error.mcp.serverjson.runtime_arg",
					map[string]string{"server": safeAddParam(server)})
			}
		}
	}

	args := []string{"-y"}
	args = append(args, runtimeOut...)
	if !packageForm {
		args = append(args, packageSpec)
	}
	var env map[string]string
	if raw, ok := pkg["environmentVariables"]; ok {
		converted, err := convertSJEnvironmentVariables(server, raw, opts, b)
		if err != nil {
			return Definition{}, err
		}
		env = converted
	}
	if raw, ok := pkg["packageArguments"]; ok {
		convertedArgs, err := convertSJPackageArguments(server, raw, opts, b)
		if err != nil {
			return Definition{}, err
		}
		args = append(args, convertedArgs...)
	}
	def := Definition{
		Name:    server,
		Format:  SupportedFormat,
		Type:    TypeLocal,
		Command: "npx",
		Args:    args,
		Env:     env,
	}
	return def, nil
}

func convertSJEnvironmentVariables(server string, raw json.RawMessage, opts AddParseOptions, b *sjBuilder) (map[string]string, error) {
	elements, err := sjArrayField(raw, server, "environmentVariables")
	if err != nil {
		return nil, err
	}
	env := map[string]string{}
	seen := map[string]bool{}
	for _, element := range elements {
		obj, err := sjObjectField(element, server, "environmentVariables")
		if err != nil {
			return nil, err
		}
		rawName, ok := obj["name"]
		if !ok {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "environmentVariables"})
		}
		key, err := sjStringField(rawName, server, "environmentVariables")
		if err != nil {
			return nil, err
		}
		if key == "" || hasControl(key) || seen[key] {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "environmentVariables"})
		}
		seen[key] = true
		if valueHasLiteralSecret(key) {
			return nil, addError(failure.CodeMCPSecret, "error.mcp.secret",
				map[string]string{"server": safeAddParam(server), "field": "environmentVariables"})
		}
		meta, err := parseSJVarMeta(obj, server, true)
		if err != nil {
			return nil, err
		}
		varName := b.envVarName(key)
		secret := meta.isSecret || isSensitiveName(varName) || isSensitiveName(key)
		if (meta.hasValue && placeholderNeedsReplacement(meta.value, secret)) ||
			(meta.hasDefault && placeholderNeedsReplacement(meta.defaultValue, secret)) {
			b.placeholders.record(varName)
		}
		suggested := sjSuggestion(varName, meta, secret)
		choices := cleanSJChoices(meta.choices, secret)
		required := meta.isRequired || meta.hasValue
		if !required {
			yes, err := b.askOptional(opts, OptionalQuestion{
				Name: varName, Used: []string{"env." + key}, Secret: secret, Choices: choices,
			})
			if err != nil {
				return nil, err
			}
			if !yes {
				b.omit(varName, "env."+key, secret, choices)
				continue
			}
		}
		env[key] = "${" + varName + "}"
		b.addVar(varName, "env."+key, secret, suggested, choices, false)
	}
	if len(env) == 0 {
		return nil, nil
	}
	return env, nil
}

func listSJPlaceholders(value string) []string {
	var keys []string
	for i := 0; i < len(value); {
		open := strings.IndexByte(value[i:], '{')
		if open < 0 {
			break
		}
		open += i
		closeIdx := strings.IndexByte(value[open+1:], '}')
		if closeIdx < 0 {
			break
		}
		closeIdx += open + 1
		key := value[open+1 : closeIdx]
		if key != "" && !strings.ContainsAny(key, "{}") {
			keys = append(keys, key)
		}
		i = closeIdx + 1
	}
	return keys
}

func convertSJPackageArguments(server string, raw json.RawMessage, opts AddParseOptions, b *sjBuilder) ([]string, error) {
	elements, err := sjArrayField(raw, server, "packageArguments")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, element := range elements {
		obj, err := sjObjectField(element, server, "packageArguments")
		if err != nil {
			return nil, err
		}
		rawType, ok := obj["type"]
		if !ok {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "packageArguments"})
		}
		argType, err := sjStringField(rawType, server, "packageArguments")
		if err != nil {
			return nil, err
		}
		meta, err := parseSJVarMeta(obj, server, true)
		if err != nil {
			return nil, err
		}
		isRepeated := false
		if rawRepeated, ok := obj["isRepeated"]; ok {
			isRepeated, err = sjBoolField(rawRepeated, server, "isRepeated")
			if err != nil {
				return nil, err
			}
		}
		var table *sjVarTable
		if rawVars, ok := obj["variables"]; ok {
			table, err = newSJVarTable(rawVars, server, "variables")
			if err != nil {
				return nil, err
			}
		}
		makeLookup := func(secretCtx bool) func(string) (string, bool, error) {
			return func(key string) (string, bool, error) {
				varMeta, declared, err := table.meta(key)
				if err != nil {
					return "", false, err
				}
				if !declared {
					return "", false, nil
				}
				name := b.explicitName("sym:"+key, VarName(server, key))
				secret := varMeta.isSecret || secretCtx || isSensitiveName(name)
				suggested := sjSuggestion(name, varMeta, secretCtx)
				choices := cleanSJChoices(varMeta.choices, secret)
				b.addVar(name, "args", secret, suggested, choices, false)
				return "${" + name + "}", true, nil
			}
		}
		switch argType {
		case "positional":
			var valueHint string
			if rawHint, ok := obj["valueHint"]; ok {
				valueHint, err = sjStringField(rawHint, server, "packageArguments")
				if err != nil {
					return nil, err
				}
			}
			label := valueHint
			if meta.hasValue {
				rawValue := b.placeholders.substituteText(meta.value)
				kind, _ := classifyRiskyAssignment(rawValue)
				if kind != riskyAssignmentReject && kind != riskyAssignmentRejectMixed {
					if valueHasLiteralSecret(rawValue) || bearerEmptyTokenWithRest(rawValue) {
						return nil, addError(failure.CodeMCPSecret, "error.mcp.secret",
							map[string]string{"server": safeAddParam(server), "field": "args"})
					}
				}
				if containsReferencesInput(rawValue) {
					return nil, addError(failure.CodeMCPField, "error.mcp.field.input",
						map[string]string{"server": safeAddParam(server), "field": "args"})
				}
				converted, err := convertSJTemplate(rawValue, makeLookup(false))
				if err != nil {
					return nil, err
				}
				out = append(out, converted)
				if isRepeated {
					if label == "" {
						label = rawValue
					}
					b.addRepeated(label)
				}
				continue
			}
			if valueHint == "" {
				return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
					map[string]string{"server": safeAddParam(server), "field": "packageArguments"})
			}
			if valueHasLiteralSecret(valueHint) {
				return nil, addError(failure.CodeMCPSecret, "error.mcp.secret",
					map[string]string{"server": safeAddParam(server), "field": "args"})
			}
			if containsReferencesInput(valueHint) {
				return nil, addError(failure.CodeMCPField, "error.mcp.field.input",
					map[string]string{"server": safeAddParam(server), "field": "args"})
			}
			varName := b.explicitName("sym:"+valueHint, VarName(server, valueHint))
			secret := meta.isSecret || isSensitiveName(varName)
			suggested := sjSuggestion(varName, meta, false)
			choices := cleanSJChoices(meta.choices, secret)
			required := meta.isRequired
			if !required {
				yes, err := b.askOptional(opts, OptionalQuestion{
					Name: varName, Used: []string{"args"}, Secret: secret, Choices: choices,
				})
				if err != nil {
					return nil, err
				}
				if !yes {
					b.omit(varName, "args", secret, choices)
					continue
				}
			}
			out = append(out, "${"+varName+"}")
			b.addVar(varName, "args", secret, suggested, choices, false)
			if isRepeated {
				b.addRepeated(valueHint)
			}
		case "named":
			rawName, ok := obj["name"]
			if !ok {
				return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
					map[string]string{"server": safeAddParam(server), "field": "packageArguments"})
			}
			name, err := sjStringField(rawName, server, "packageArguments")
			if err != nil {
				return nil, err
			}
			if name == "" || hasControl(name) || valueHasLiteralSecret(name) {
				if valueHasLiteralSecret(name) {
					return nil, addError(failure.CodeMCPSecret, "error.mcp.secret",
						map[string]string{"server": safeAddParam(server), "field": "args"})
				}
				return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
					map[string]string{"server": safeAddParam(server), "field": "packageArguments"})
			}
			if containsReferencesInput(name) {
				return nil, addError(failure.CodeMCPField, "error.mcp.field.input",
					map[string]string{"server": safeAddParam(server), "field": "args"})
			}
			secretCtx := false
			if strings.HasPrefix(name, "-") {
				secretCtx = isSensitiveFlagName(strings.TrimLeft(name, "-"))
			} else {
				secretCtx = isSensitiveName(name)
			}
			if meta.hasValue {
				if meta.value == "" {
					out = append(out, name)
					if isRepeated {
						b.addRepeated(name)
					}
					continue
				}
				rawValue := meta.value
				if replaced, ok := b.placeholders.replaceValue(rawValue, "flag", strings.TrimLeft(name, "-"), secretCtx); ok {
					rawValue = replaced
				}
				kind, _ := classifyRiskyAssignment(rawValue)
				if kind != riskyAssignmentReject && kind != riskyAssignmentRejectMixed {
					if valueHasLiteralSecret(rawValue) || bearerEmptyTokenWithRest(rawValue) {
						return nil, addError(failure.CodeMCPSecret, "error.mcp.secret",
							map[string]string{"server": safeAddParam(server), "field": "args"})
					}
				}
				if containsReferencesInput(rawValue) {
					return nil, addError(failure.CodeMCPField, "error.mcp.field.input",
						map[string]string{"server": safeAddParam(server), "field": "args"})
				}
				converted, err := convertSJTemplate(rawValue, makeLookup(secretCtx))
				if err != nil {
					return nil, err
				}
				out = append(out, name, converted)
				if isRepeated {
					b.addRepeated(name)
				}
				continue
			}
			varName := b.explicitName("flag:"+name, VarName(server, name))
			secret := meta.isSecret || secretCtx || isSensitiveName(varName)
			suggested := sjSuggestion(varName, meta, secretCtx)
			choices := cleanSJChoices(meta.choices, secret)
			required := meta.isRequired
			if !required {
				yes, err := b.askOptional(opts, OptionalQuestion{
					Name: varName, Used: []string{"args"}, Secret: secret, Choices: choices,
				})
				if err != nil {
					return nil, err
				}
				if !yes {
					b.omit(varName, "args", secret, choices)
					continue
				}
			}
			out = append(out, name, "${"+varName+"}")
			b.addVar(varName, "args", secret, suggested, choices, false)
			if isRepeated {
				b.addRepeated(name)
			}
		default:
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "packageArguments"})
		}
	}
	return out, nil
}

func convertSJRemote(server string, option sjOption, opts AddParseOptions, b *sjBuilder) (Definition, error) {
	remote := option.remote
	rawURL, ok := remote["url"]
	if !ok {
		return Definition{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
			map[string]string{"server": safeAddParam(server), "field": "url"})
	}
	urlTemplate, err := sjStringField(rawURL, server, "url")
	if err != nil {
		return Definition{}, err
	}
	generatedBefore := b.placeholders.generatedSnapshot()
	urlTemplate = b.placeholders.substituteURL(urlTemplate)
	generated := b.placeholders.generatedSince(generatedBefore)
	if valueHasLiteralSecret(urlTemplate) {
		return Definition{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
			map[string]string{"server": safeAddParam(server), "field": "url"})
	}
	if containsReferencesInput(urlTemplate) {
		return Definition{}, addError(failure.CodeMCPField, "error.mcp.field.input",
			map[string]string{"server": safeAddParam(server), "field": "url"})
	}
	var table *sjVarTable
	if rawVars, ok := remote["variables"]; ok {
		table, err = newSJVarTable(rawVars, server, "variables")
		if err != nil {
			return Definition{}, err
		}
	}
	convertedURL, err := convertSJTemplate(urlTemplate, func(key string) (string, bool, error) {
		varMeta, declared, err := table.meta(key)
		if err != nil {
			return "", false, err
		}
		if !declared {
			if generated[key] {
				return "${" + key + "}", true, nil
			}
			return "", false, addError(failure.CodeMCPField, "error.mcp.serverjson.url_variable",
				map[string]string{"server": safeAddParam(server), "field": "url", "variable": sjSafeDisplay(key)})
		}
		name := b.explicitName("sym:"+key, VarName(server, key))
		secretCtx := urlPlaceholderSecretContext(urlTemplate, key)
		secret := varMeta.isSecret || secretCtx || isSensitiveName(name)
		if varMeta.hasValue {
			val := varMeta.value
			if placeholderNeedsReplacement(val, secret || secretCtx) {
				b.placeholders.record(name)
			}
			if !secret && !hasControl(val) && !valueHasLiteralSecret(val) &&
				!defaultValueSecret(name, defaultValue{value: val, secretCtx: secretCtx}) {
				return val, true, nil
			}
		}
		suggested := sjSuggestion(name, varMeta, secretCtx)
		choices := cleanSJChoices(varMeta.choices, secret)
		b.addVar(name, "url", secret, suggested, choices, false)
		return "${" + name + "}", true, nil
	})
	if err != nil {
		return Definition{}, err
	}
	if containsReferencesInput(convertedURL) {
		return Definition{}, addError(failure.CodeMCPField, "error.mcp.field.input",
			map[string]string{"server": safeAddParam(server), "field": "url"})
	}
	if valueHasLiteralSecret(convertedURL) {
		return Definition{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
			map[string]string{"server": safeAddParam(server), "field": "url"})
	}
	if err := validateURL(convertedURL); err != nil {
		key := "error.mcp.field.invalid"
		if HasMalformedRef(convertedURL) {
			key = "error.mcp.field.reference"
		}
		return Definition{}, addError(failure.CodeMCPField, key,
			map[string]string{"server": safeAddParam(server), "field": "url"})
	}
	var headers map[string]string
	if rawHeaders, ok := remote["headers"]; ok {
		headers, err = convertSJHeaders(server, rawHeaders, opts, b)
		if err != nil {
			return Definition{}, err
		}
	}
	def := Definition{
		Name:    server,
		Format:  SupportedFormat,
		Type:    TypeRemote,
		URL:     convertedURL,
		Headers: headers,
	}
	return def, nil
}

func convertSJHeaders(server string, raw json.RawMessage, opts AddParseOptions, b *sjBuilder) (map[string]string, error) {
	elements, err := sjArrayField(raw, server, "headers")
	if err != nil {
		return nil, err
	}
	headers := map[string]string{}
	seen := map[string]bool{}
	for _, element := range elements {
		obj, err := sjObjectField(element, server, "headers")
		if err != nil {
			return nil, err
		}
		rawName, ok := obj["name"]
		if !ok {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "headers"})
		}
		headerName, err := sjStringField(rawName, server, "headers")
		if err != nil {
			return nil, err
		}
		if !validHeaderName(headerName) || hasControl(headerName) {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "headers"})
		}
		if valueHasLiteralSecret(headerName) {
			return nil, addError(failure.CodeMCPSecret, "error.mcp.secret",
				map[string]string{"server": safeAddParam(server), "field": "headers"})
		}
		lower := strings.ToLower(headerName)
		if seen[lower] {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": "headers"})
		}
		seen[lower] = true
		headerMeta, err := parseSJVarMeta(obj, server, false)
		if err != nil {
			return nil, err
		}
		var headerValue string
		hasValue := false
		if rawValue, ok := obj["value"]; ok {
			headerValue, err = sjStringField(rawValue, server, "headers")
			if err != nil {
				return nil, err
			}
			hasValue = true
		}
		var table *sjVarTable
		if rawVars, ok := obj["variables"]; ok {
			table, err = newSJVarTable(rawVars, server, "variables")
			if err != nil {
				return nil, err
			}
		}
		headerSecretCtx := strings.EqualFold(headerName, "Authorization") || isSensitiveName(headerName)
		if hasValue {
			if p, rest, ok := splitBearerPrefix(headerValue); ok {
				if key, ok := singleSJPlaceholder(rest); ok {
					varMeta, declared, err := table.meta(key)
					if err != nil {
						return nil, err
					}
					if declared {
						name := b.explicitName("sym:"+key, VarName(server, key))
						secret := varMeta.isSecret || headerMeta.isSecret || headerSecretCtx || isSensitiveName(name)
						choices := cleanSJChoices(varMeta.choices, secret)
						suggested := sjSuggestion(name, varMeta, headerSecretCtx || headerMeta.isSecret)
						required := headerMeta.isRequired || varMeta.isRequired || varMeta.hasValue
						if !required {
							yes, err := b.askOptional(opts, OptionalQuestion{
								Name: name, Used: []string{"headers." + headerName}, Secret: secret, Choices: choices,
							})
							if err != nil {
								return nil, err
							}
							if !yes {
								b.omit(name, "headers."+headerName, secret, choices)
								continue
							}
						}
						headers[headerName] = p + "${" + name + "}"
						b.addVar(name, "headers."+headerName, secret, suggested, choices, false)
						continue
					}
				}
			}
			if key, ok := singleSJPlaceholder(headerValue); ok {
				varMeta, declared, err := table.meta(key)
				if err != nil {
					return nil, err
				}
				if declared {
					name := b.explicitName("sym:"+key, VarName(server, key))
					secret := varMeta.isSecret || headerMeta.isSecret || headerSecretCtx || isSensitiveName(name)
					choices := cleanSJChoices(varMeta.choices, secret)
					suggested := sjSuggestion(name, varMeta, headerSecretCtx || headerMeta.isSecret)
					required := headerMeta.isRequired || varMeta.isRequired || varMeta.hasValue
					if !required {
						yes, err := b.askOptional(opts, OptionalQuestion{
							Name: name, Used: []string{"headers." + headerName}, Secret: secret, Choices: choices,
						})
						if err != nil {
							return nil, err
						}
						if !yes {
							b.omit(name, "headers."+headerName, secret, choices)
							continue
						}
					}
					headers[headerName] = "${" + name + "}"
					b.addVar(name, "headers."+headerName, secret, suggested, choices, false)
					continue
				}
			}
		}
		wholeName := b.explicitName("header:"+headerName, VarName(server, headerName))
		if hasValue && placeholderNeedsReplacement(headerValue, headerSecretCtx) {
			b.placeholders.record(wholeName)
		}
		if !hasValue && headerMeta.hasDefault && placeholderNeedsReplacement(headerMeta.defaultValue, headerSecretCtx) {
			b.placeholders.record(wholeName)
		}
		anyVarSecret := false
		templateRequired := false
		if hasValue && hasSJPlaceholder(headerValue) {
			for _, key := range listSJPlaceholders(headerValue) {
				varMeta, declared, err := table.meta(key)
				if err != nil {
					return nil, err
				}
				if declared {
					if varMeta.isRequired || varMeta.hasValue {
						templateRequired = true
					}
					if varMeta.isSecret {
						anyVarSecret = true
					}
				}
			}
		}
		secretCtx := headerSecretCtx || headerMeta.isSecret || anyVarSecret
		required := headerMeta.isRequired
		if hasValue {
			if hasSJPlaceholder(headerValue) {
				required = headerMeta.isRequired || templateRequired
			} else {
				required = true
			}
		}
		valueForSecret := ""
		hasValueForSecret := false
		if hasValue {
			valueForSecret, hasValueForSecret = headerValue, true
		} else if headerMeta.hasDefault {
			valueForSecret, hasValueForSecret = headerMeta.defaultValue, true
		}
		valueSecret := false
		if hasValueForSecret && defaultValueSecret(wholeName, defaultValue{value: valueForSecret, secretCtx: secretCtx}) {
			valueSecret = true
		}
		secret := secretCtx || isSensitiveName(wholeName) || valueSecret
		choices := cleanSJChoices(headerMeta.choices, secret)
		suggested := ""
		if !secret {
			if hasValue {
				suggested = headerValue
			} else if headerMeta.hasDefault {
				suggested = headerMeta.defaultValue
			}
			if suggested != "" && defaultValueSecret(wholeName, defaultValue{value: suggested, secretCtx: secretCtx}) {
				suggested = ""
			}
		}
		if !required {
			yes, err := b.askOptional(opts, OptionalQuestion{
				Name: wholeName, Used: []string{"headers." + headerName}, Secret: secret, Choices: choices,
			})
			if err != nil {
				return nil, err
			}
			if !yes {
				b.omit(wholeName, "headers."+headerName, secret, choices)
				continue
			}
		}
		headers[headerName] = "${" + wholeName + "}"
		b.addVar(wholeName, "headers."+headerName, secret, suggested, choices, true)
	}
	if len(headers) == 0 {
		return nil, nil
	}
	return headers, nil
}

func finishSJServer(server string, def Definition, b *sjBuilder) (ParsedServer, error) {
	preserved := map[int]bool{}
	for _, arg := range def.Args {
		if containsReferencesInput(arg) {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.input",
				map[string]string{"server": safeAddParam(server), "field": "args"})
		}
	}
	for i, arg := range def.Args {
		kind, varName := classifyRiskyAssignment(arg)
		switch kind {
		case riskyAssignmentReject:
			return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret.assignment",
				map[string]string{"server": safeAddParam(server), "field": "args",
					"reference": "${" + safeAddParam(varName) + "}"})
		case riskyAssignmentRejectMixed:
			return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret.assignment_mixed",
				map[string]string{"server": safeAddParam(server), "field": "args"})
		case riskyAssignmentPreserve:
			preserved[i] = true
		}
	}
	for i, arg := range def.Args {
		if preserved[i] {
			continue
		}
		if valueHasLiteralSecret(arg) {
			return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
				map[string]string{"server": safeAddParam(server), "field": "args"})
		}
		if textHasLiteralSecretFlagOrAssignment(arg) {
			return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
				map[string]string{"server": safeAddParam(server), "field": "args"})
		}
		if i+1 < len(def.Args) && isSensitiveFlag(arg) && !sensitiveFlagValueAllowed(arg, def.Args[i+1]) {
			if !(preserved[i+1] && isSensitiveFlag(arg) && splitRiskyAssignmentValuePrefixSafe(def.Args[i+1])) {
				return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
					map[string]string{"server": safeAddParam(server), "field": "args"})
			}
		}
	}
	for key := range def.Env {
		if valueHasLiteralSecret(key) {
			return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
				map[string]string{"server": safeAddParam(server), "field": "environmentVariables"})
		}
	}
	for key := range def.Headers {
		if valueHasLiteralSecret(key) {
			return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
				map[string]string{"server": safeAddParam(server), "field": "headers"})
		}
	}
	if def.Type == TypeRemote {
		if containsReferencesInput(def.URL) {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.input",
				map[string]string{"server": safeAddParam(server), "field": "url"})
		}
		if valueHasLiteralSecret(def.URL) {
			return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
				map[string]string{"server": safeAddParam(server), "field": "url"})
		}
		if err := validateURL(def.URL); err != nil {
			key := "error.mcp.field.invalid"
			if HasMalformedRef(def.URL) {
				key = "error.mcp.field.reference"
			}
			return ParsedServer{}, addError(failure.CodeMCPField, key,
				map[string]string{"server": safeAddParam(server), "field": "url"})
		}
	}
	for _, arg := range def.Args {
		if containsReferencesInput(arg) {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.input",
				map[string]string{"server": safeAddParam(server), "field": "args"})
		}
		if HasMalformedRef(arg) {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.reference",
				map[string]string{"server": safeAddParam(server), "field": "args"})
		}
	}
	if err := def.Validate(); err != nil {
		return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
			map[string]string{"server": safeAddParam(server), "field": "definition"})
	}
	data, err := Marshal(def)
	if err != nil {
		return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
			map[string]string{"server": safeAddParam(server), "field": "definition"})
	}
	if HasLiteralSecret(data) {
		return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
			map[string]string{"server": safeAddParam(server), "field": "definition"})
	}
	return ParsedServer{Name: server, Def: def, Vars: b.finalVarUses(def),
		PlaceholderVars: filterPlaceholderWarnings(def, b.placeholders.warnings())}, nil
}

func (b *sjBuilder) finalVarUses(def Definition) []VarUse {
	base := map[string]VarUse{}
	usage := map[string]map[string]bool{}
	for _, item := range b.varUses() {
		base[item.Name] = item
		places := map[string]bool{}
		for _, where := range item.Used {
			places[where] = true
		}
		usage[item.Name] = places
	}
	add := func(name, where string) {
		if name == "" || name == LoomRef {
			return
		}
		if usage[name] == nil {
			usage[name] = map[string]bool{}
		}
		usage[name][where] = true
	}
	for _, key := range sortedKeys(def.Env) {
		names, _ := scanRefNames(def.Env[key], false)
		for _, name := range names {
			add(name, "env."+key)
		}
	}
	for _, key := range sortedKeys(def.Headers) {
		names, _ := scanRefNames(def.Headers[key], false)
		for _, name := range names {
			add(name, "headers."+key)
		}
	}
	for _, arg := range def.Args {
		names, _ := scanRefNames(arg, true)
		for _, name := range names {
			add(name, "args")
		}
	}
	urlNames, _ := scanRefNames(def.URL, false)
	for _, name := range urlNames {
		add(name, "url")
	}
	names := make([]string, 0, len(usage))
	for name := range usage {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]VarUse, 0, len(names))
	for _, name := range names {
		item, ok := base[name]
		if !ok {
			item = VarUse{Name: name}
		}
		places := make([]string, 0, len(usage[name]))
		for where := range usage[name] {
			places = append(places, where)
		}
		sort.Strings(places)
		item.Used = places
		out = append(out, item)
	}
	return out
}

func splitRiskyAssignmentValuePrefixSafe(value string) bool {
	prefix, _, risky := splitRiskyAssignmentValue(value)
	return risky && isNonSecretValue(prefix)
}
