package mcp

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
)

// MaxInputSize is the largest input accepted by mcp :add (1 MiB).
const MaxInputSize = 1 << 20

// BlockChoice is one fenced JSON block found in a Markdown input.
type BlockChoice struct {
	Line  int
	Names []string
}

// VarUse describes one variable needed by an added definition. It never holds
// a secret: Suggested is only set for a non-secret default.
type VarUse struct {
	Name       string
	Used       []string
	Suggested  string
	FullHeader bool
	Secret     bool
	Choices    []string
}

// OptionalUse describes an optional variable that was not included.
type OptionalUse struct {
	Name    string
	Used    []string
	Secret  bool
	Choices []string
}

// ParsedServer is one server produced by ParseAdd.
type ParsedServer struct {
	Name             string
	Def              Definition
	Vars             []VarUse
	CmdStripped      bool
	NameDerived      bool
	ChosenOption     string
	OmittedOptions   []string
	OmittedOptionals []OptionalUse
	RepeatedArgs     []string
	PlaceholderVars  []string
}

// AddResult is the result of parsing an mcp :add input.
type AddResult struct {
	Form          string
	Servers       []ParsedServer
	SchemaVersion string
	SchemaAssumed bool
}

// ServerJSONChoice describes one usable option of a registry server.json.
type ServerJSONChoice struct {
	Kind    string
	Type    string
	Package string
	Version string
	Host    string
}

// OptionalQuestion describes one optional variable of a server.json.
type OptionalQuestion struct {
	Name    string
	Used    []string
	Secret  bool
	Choices []string
}

// AddParseOptions are the inputs of ParseAdd.
type AddParseOptions struct {
	// Name overrides the only server name of the input (--name).
	Name string
	// ExistingVars are the variable names already used by other definitions
	// of the loom.
	ExistingVars []string
	// Interactive enables terminal questions for server.json.
	Interactive bool
	// ChooseServerOption asks which usable server.json option to use.
	ChooseServerOption func([]ServerJSONChoice) (int, error)
	// AskOptional asks whether to include one optional server.json variable.
	AskOptional func(OptionalQuestion) (bool, error)
}

func addError(code, key string, params map[string]string) *failure.Error {
	return failure.New(code, key, params)
}

// ValueHasLiteralSecret reports whether value contains a recognizable literal
// secret. It never prints the value.
func ValueHasLiteralSecret(value string) bool {
	return valueHasLiteralSecret(value)
}

func safeAddParam(value string) string {
	if strings.ContainsAny(value, "{\n\r") || valueHasLiteralSecret(value) {
		return "?"
	}
	return value
}

// NormalizeInput decodes an input as UTF-8 (with optional BOM) or UTF-16 with
// BOM, validates UTF-8 and turns CRLF and CR into LF.
func NormalizeInput(raw []byte) ([]byte, error) {
	if len(raw) > MaxInputSize {
		return nil, addError(failure.CodeMCPInput, "error.mcp.input.too_large",
			map[string]string{"max": "1048576"})
	}
	data := raw
	switch {
	case len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE:
		decoded, err := decodeUTF16(data[2:], false)
		if err != nil {
			return nil, err
		}
		data = decoded
	case len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF:
		decoded, err := decodeUTF16(data[2:], true)
		if err != nil {
			return nil, err
		}
		data = decoded
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		data = data[3:]
	}
	if !utf8.Valid(data) {
		return nil, addError(failure.CodeMCPInput, "error.mcp.input.encoding", nil)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return []byte(text), nil
}

func decodeUTF16(raw []byte, bigEndian bool) ([]byte, error) {
	if len(raw)%2 != 0 {
		return nil, addError(failure.CodeMCPInput, "error.mcp.input.encoding", nil)
	}
	units := make([]uint16, 0, len(raw)/2)
	for i := 0; i < len(raw); i += 2 {
		if bigEndian {
			units = append(units, uint16(raw[i])<<8|uint16(raw[i+1]))
		} else {
			units = append(units, uint16(raw[i+1])<<8|uint16(raw[i]))
		}
	}
	return []byte(string(utf16.Decode(units))), nil
}

// ReadAllInput reads all input when stdin is not a terminal, or uses the
// terminal paste heuristic when it is.
func ReadAllInput(r io.Reader, interactive bool) ([]byte, error) {
	if r == nil {
		return nil, addError(failure.CodeMCPInput, "error.mcp.input.read", nil)
	}
	if !interactive {
		data, err := io.ReadAll(io.LimitReader(r, MaxInputSize+1))
		if err != nil {
			return nil, addError(failure.CodeMCPInput, "error.mcp.input.read", nil)
		}
		if len(data) > MaxInputSize {
			return nil, addError(failure.CodeMCPInput, "error.mcp.input.too_large",
				map[string]string{"max": "1048576"})
		}
		return data, nil
	}
	return readTerminalInput(r)
}

// readLineOne reads one line without buffering ahead, so whatever follows a
// pasted block stays available to the terminal.
func readLineOne(r io.Reader) (string, error) {
	var b strings.Builder
	buf := make([]byte, 1)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if buf[0] == '\n' {
				return b.String(), nil
			}
			b.WriteByte(buf[0])
		}
		if err != nil {
			if err == io.EOF {
				if b.Len() == 0 {
					return "", io.EOF
				}
				return b.String(), nil
			}
			return "", err
		}
	}
}

func readTerminalInput(r io.Reader) ([]byte, error) {
	var lines []string
	var first string
	var firstTrimmed string
	for {
		line, err := readLineOne(r)
		if err != nil {
			if err == io.EOF {
				return []byte(strings.Join(lines, "\n")), nil
			}
			return nil, addError(failure.CodeMCPInput, "error.mcp.input.read", nil)
		}
		trimmed := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if trimmed == "" {
			continue
		}
		first = strings.TrimSuffix(line, "\r")
		firstTrimmed = trimmed
		break
	}

	if strings.HasPrefix(firstTrimmed, "```") {
		lines = append(lines, first)
		if strings.Count(firstTrimmed, "```") >= 2 {
			return []byte(strings.Join(lines, "\n")), nil
		}
		for {
			line, err := readLineOne(r)
			if err != nil {
				break
			}
			clean := strings.TrimSuffix(line, "\r")
			lines = append(lines, clean)
			if strings.HasPrefix(strings.TrimSpace(clean), "```") {
				break
			}
		}
		return []byte(strings.Join(lines, "\n")), nil
	}

	if strings.HasPrefix(firstTrimmed, "{") || strings.HasPrefix(firstTrimmed, "\"") {
		var state jsonScanState
		lines = append(lines, first)
		state.scanLine(first)
		if state.stopAfter(first) {
			return []byte(strings.Join(lines, "\n")), nil
		}
		for {
			line, err := readLineOne(r)
			if err != nil {
				break
			}
			clean := strings.TrimSuffix(line, "\r")
			if strings.TrimSpace(clean) == "" && state.braceSeen && state.depth <= 0 {
				break
			}
			lines = append(lines, clean)
			state.scanLine(clean)
			if state.stopAfter(clean) {
				break
			}
		}
		return []byte(strings.Join(lines, "\n")), nil
	}

	lines = append(lines, first)
	for {
		line, err := readLineOne(r)
		if err != nil {
			break
		}
		lines = append(lines, strings.TrimSuffix(line, "\r"))
	}
	return []byte(strings.Join(lines, "\n")), nil
}

type jsonScanState struct {
	depth           int
	inString        bool
	escaped         bool
	inBlock         bool
	inLineComment   bool
	braceSeen       bool
	lastSignificant byte
}

func (s *jsonScanState) scanLine(line string) {
	s.inLineComment = false
	s.lastSignificant = 0
	for i := 0; i < len(line); i++ {
		c := line[i]
		if s.inLineComment {
			continue
		}
		if s.inBlock {
			if c == '*' && i+1 < len(line) && line[i+1] == '/' {
				s.inBlock = false
				i++
			}
			continue
		}
		if s.inString {
			s.lastSignificant = c
			if s.escaped {
				s.escaped = false
				continue
			}
			switch c {
			case '\\':
				s.escaped = true
			case '"':
				s.inString = false
			}
			continue
		}
		switch {
		case c == '"':
			s.inString = true
			s.lastSignificant = c
		case c == '/' && i+1 < len(line) && line[i+1] == '/':
			s.inLineComment = true
			i++
		case c == '/' && i+1 < len(line) && line[i+1] == '*':
			s.inBlock = true
			i++
		case c == '{':
			s.depth++
			s.braceSeen = true
			s.lastSignificant = c
		case c == '}':
			s.depth--
			s.lastSignificant = c
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
		default:
			s.lastSignificant = c
		}
	}
}

func (s *jsonScanState) stopAfter(line string) bool {
	if !s.braceSeen || s.depth > 0 || s.inString || s.inBlock {
		return false
	}
	return s.lastSignificant != 0 && s.lastSignificant != ','
}

type fencedBlock struct {
	line    int
	content string
}

func extractFences(text string) []fencedBlock {
	lines := strings.Split(text, "\n")
	var blocks []fencedBlock
	open := false
	accepted := false
	start := 0
	var content []string
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") {
			if !open {
				open = true
				info := strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
				word := ""
				if fields := strings.Fields(info); len(fields) > 0 {
					word = strings.ToLower(fields[0])
				}
				accepted = word == "" || word == "json" || word == "jsonc"
				start = i + 1
				content = nil
			} else {
				if accepted {
					blocks = append(blocks, fencedBlock{line: start, content: strings.Join(content, "\n")})
				}
				open = false
				accepted = false
			}
			continue
		}
		if open && accepted {
			content = append(content, raw)
		}
	}
	return blocks
}

// PrepareInput normalizes the input, picks the JSON block from Markdown when
// needed and removes comments and trailing commas.
func PrepareInput(raw []byte, interactive bool, choose func([]BlockChoice) (int, error)) ([]byte, error) {
	data, err := NormalizeInput(raw)
	if err != nil {
		return nil, err
	}
	fences := extractFences(string(data))
	if len(fences) > 0 {
		type candidate struct {
			block   fencedBlock
			content []byte
			form    detectedInput
		}
		var candidates []candidate
		for _, block := range fences {
			cleaned, err := NormalizeJSONC([]byte(block.content))
			if err != nil || !validJSONOrFragment(cleaned) {
				continue
			}
			detected, err := classifyJSON(cleaned)
			if err != nil {
				continue
			}
			candidates = append(candidates, candidate{block: block, content: cleaned, form: detected})
		}
		switch len(candidates) {
		case 0:
			return nil, addError(failure.CodeMCPForm, "error.mcp.form.unsupported", nil)
		case 1:
			return candidates[0].content, nil
		default:
			if !interactive || choose == nil {
				return nil, addError(failure.CodeMCPInput, "error.mcp.input.multiple_blocks",
					map[string]string{"count": itoa(len(candidates))})
			}
			choices := make([]BlockChoice, 0, len(candidates))
			for _, item := range candidates {
				names := make([]string, 0, len(item.form.Servers))
				for _, server := range item.form.Servers {
					if server.Name != "" {
						names = append(names, server.Name)
					}
				}
				sort.Strings(names)
				choices = append(choices, BlockChoice{Line: item.block.line, Names: names})
			}
			index, err := choose(choices)
			if err != nil {
				if ferr, ok := err.(*failure.Error); ok {
					return nil, ferr
				}
				return nil, addError(failure.CodeMCPInput, "error.mcp.input.choice", nil)
			}
			if index < 0 || index >= len(candidates) {
				return nil, addError(failure.CodeMCPInput, "error.mcp.input.choice", nil)
			}
			return candidates[index].content, nil
		}
	}
	cleaned, err := NormalizeJSONC(data)
	if err != nil || !validJSONOrFragment(cleaned) {
		return nil, addError(failure.CodeMCPForm, "error.mcp.form.unsupported", nil)
	}
	return cleaned, nil
}

// validJSONOrFragment accepts a JSON document or a fragment that starts with
// a quoted key and is wrapped by the form detector.
func validJSONOrFragment(data []byte) bool {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '"' {
		return true
	}
	return json.Valid(data)
}

func itoa(value int) string {
	return jsonNumber(value)
}

func jsonNumber(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	if negative {
		digits = append([]byte{'-'}, digits...)
	}
	return string(digits)
}

type namedServer struct {
	Name string
	Raw  json.RawMessage
}

type detectedInput struct {
	Form           string
	Servers        []namedServer
	ContainerMCP   bool
	SourceClaude   bool
	sourceExplicit bool
	ServerJSON     bool
	Raw            json.RawMessage
	SchemaVersion  string
	SchemaAssumed  bool
}

func classifyJSON(data []byte) (detectedInput, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return detectedInput{}, addError(failure.CodeMCPForm, "error.mcp.form.unsupported", nil)
	}
	wrapped := trimmed[0] == '"'
	work := data
	if wrapped {
		work = append([]byte("{"), trimmed...)
		work = append(work, '}')
		normalized, err := NormalizeJSONC(work)
		if err != nil {
			return detectedInput{}, addError(failure.CodeMCPForm, "error.mcp.form.unsupported", nil)
		}
		work = normalized
	} else if trimmed[0] != '{' {
		return detectedInput{}, addError(failure.CodeMCPForm, "error.mcp.form.unsupported", nil)
	}
	if err := rejectDuplicateKeys(work); err != nil {
		if strings.Contains(err.Error(), "duplicate") {
			return detectedInput{}, addError(failure.CodeMCPForm, "error.mcp.form.duplicate_key", nil)
		}
		return detectedInput{}, addError(failure.CodeMCPForm, "error.mcp.form.unsupported", nil)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(work, &root); err != nil || root == nil {
		return detectedInput{}, addError(failure.CodeMCPForm, "error.mcp.form.unsupported", nil)
	}
	containerKeys := []string{"mcpServers", "servers", "mcp"}
	present := []string{}
	for _, key := range containerKeys {
		if _, ok := root[key]; ok {
			present = append(present, key)
		}
	}
	if len(present) > 0 {
		for key := range root {
			if key == "$schema" || containsStringValue(containerKeys, key) {
				continue
			}
			return detectedInput{}, addError(failure.CodeMCPForm, "error.mcp.form.unknown_key",
				map[string]string{"key": safeAddParam(key)})
		}
		if len(present) > 1 {
			return detectedInput{}, addError(failure.CodeMCPForm, "error.mcp.form.unsupported", nil)
		}
		container := present[0]
		if container == "mcpServers" {
			servers, err := decodeServerMap(root[container])
			if err != nil {
				return detectedInput{}, err
			}
			form := "mcpServers"
			if wrapped {
				form = "fragment"
			}
			return detectedInput{Form: form, Servers: servers, SourceClaude: true, sourceExplicit: true}, nil
		}
		if container == "servers" {
			servers, err := decodeServerMap(root[container])
			if err != nil {
				return detectedInput{}, err
			}
			form := "servers"
			if wrapped {
				form = "fragment"
			}
			return detectedInput{Form: form, Servers: servers}, nil
		}
		// mcp: V2 nests servers, V1 lists them directly.
		var section map[string]json.RawMessage
		if err := json.Unmarshal(root["mcp"], &section); err != nil || section == nil {
			return detectedInput{}, addError(failure.CodeMCPForm, "error.mcp.form.unsupported", nil)
		}
		form := "mcp"
		serversRaw := root["mcp"]
		if nested, ok := section["servers"]; ok && looksLikeNestedServers(nested) {
			servers, err := decodeServerMap(nested)
			if err != nil {
				return detectedInput{}, err
			}
			form = "mcp.servers"
			if wrapped {
				form = "fragment"
			}
			return detectedInput{Form: form, Servers: servers, ContainerMCP: true}, nil
		}
		servers, err := decodeServerMap(serversRaw)
		if err != nil {
			return detectedInput{}, err
		}
		if wrapped {
			form = "fragment"
		}
		return detectedInput{Form: form, Servers: servers, ContainerMCP: true}, nil
	}

	if serverRaw, ok := root["server"]; ok {
		var inner map[string]json.RawMessage
		if err := json.Unmarshal(serverRaw, &inner); err == nil && looksLikeServerJSONObject(inner) {
			return detectedInput{}, addError(failure.CodeMCPForm, "error.mcp.form.unsupported", nil)
		}
	}
	if looksLikeServerJSONObject(root) {
		version := peekServerJSONSchemaVersion(root)
		return detectedInput{
			Form:          "server.json",
			Servers:       []namedServer{{Name: peekServerJSONName(root), Raw: json.RawMessage(work)}},
			ServerJSON:    true,
			Raw:           json.RawMessage(work),
			SchemaVersion: version,
		}, nil
	}
	if _, ok := root["command"]; ok {
		return detectedInput{Form: "single", Servers: []namedServer{{Name: "", Raw: json.RawMessage(trimmed)}}}, nil
	}
	if _, ok := root["url"]; ok {
		return detectedInput{Form: "single", Servers: []namedServer{{Name: "", Raw: json.RawMessage(trimmed)}}}, nil
	}
	if len(root) > 0 && allObjectValues(root) {
		servers, err := decodeServerMap(work)
		if err != nil {
			return detectedInput{}, err
		}
		return detectedInput{Form: "fragment", Servers: servers}, nil
	}
	return detectedInput{}, addError(failure.CodeMCPForm, "error.mcp.form.unsupported", nil)
}

func containsStringValue(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func allObjectValues(root map[string]json.RawMessage) bool {
	for _, raw := range root {
		t := bytes.TrimSpace(raw)
		if len(t) == 0 || t[0] != '{' {
			return false
		}
	}
	return true
}

func looksLikeNestedServers(raw json.RawMessage) bool {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return false
	}
	for key := range object {
		if isServerDefinitionField(key) {
			return false
		}
	}
	return true
}

func isServerDefinitionField(key string) bool {
	switch key {
	case "type", "command", "args", "env", "environment", "url", "headers",
		"timeout", "enabled", "disabled", "oauth":
		return true
	}
	return false
}

func decodeServerMap(raw json.RawMessage) ([]namedServer, error) {
	var servers map[string]json.RawMessage
	if err := json.Unmarshal(raw, &servers); err != nil || servers == nil {
		return nil, addError(failure.CodeMCPForm, "error.mcp.form.unsupported", nil)
	}
	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]namedServer, 0, len(names))
	for _, name := range names {
		out = append(out, namedServer{Name: name, Raw: servers[name]})
	}
	return out, nil
}

// ParseAdd turns a prepared JSON document into canonical definitions and the
// information needed by the add output.
func ParseAdd(data []byte, opts AddParseOptions) (AddResult, error) {
	detected, err := classifyJSON(data)
	if err != nil {
		return AddResult{}, err
	}
	if detected.ServerJSON {
		return parseServerJSON(detected.Raw, opts)
	}
	servers := detected.Servers
	if opts.Name != "" {
		if len(servers) != 1 {
			return AddResult{}, addError(failure.CodeMCPName, "error.mcp.name.multiple", nil)
		}
		if err := validateServerName(opts.Name); err != nil {
			return AddResult{}, err
		}
	}
	if len(servers) == 1 && servers[0].Name == "" {
		if opts.Name == "" {
			return AddResult{}, addError(failure.CodeMCPName, "error.mcp.name.required", nil)
		}
		servers[0].Name = opts.Name
	} else if opts.Name != "" {
		servers[0].Name = opts.Name
	}
	if len(servers) == 0 {
		return AddResult{}, addError(failure.CodeMCPForm, "error.mcp.form.unsupported", nil)
	}
	for i := range servers {
		if err := validateServerName(servers[i].Name); err != nil {
			return AddResult{}, err
		}
	}

	blockUses := make([]map[string]bool, len(servers))
	for i, server := range servers {
		blockUses[i] = collectRawNames(server.Raw, server.Name)
	}
	existing := map[string]bool{}
	for _, name := range opts.ExistingVars {
		existing[name] = true
	}

	result := AddResult{Form: detected.Form}
	for i, server := range servers {
		otherUses := map[string]bool{}
		for name := range existing {
			otherUses[name] = true
		}
		for j := range servers {
			if j == i {
				continue
			}
			for name := range blockUses[j] {
				otherUses[name] = true
			}
		}
		parsed, err := parseAddServer(server.Name, server.Raw, detected, otherUses)
		if err != nil {
			return AddResult{}, err
		}
		result.Servers = append(result.Servers, parsed)
	}
	return result, nil
}

func validateServerName(name string) error {
	if name == "" {
		return addError(failure.CodeMCPName, "error.mcp.name.required", nil)
	}
	if containsSecretPattern(name) || containsSensitiveJSONLiteral(name) || containsConnectionPassword(name) {
		return addError(failure.CodeMCPSecret, "error.mcp.secret",
			map[string]string{"server": "?", "field": "name"})
	}
	if !format.SafeName(name) {
		return addError(failure.CodeMCPName, "error.mcp.name.invalid",
			map[string]string{"name": safeAddParam(name)})
	}
	return nil
}

var refNamePattern = regexp.MustCompile(`\$\{([A-Z_][A-Z0-9_]*)\}`)
var envRefNameRegexp = regexp.MustCompile(`(?:\$\{env:([A-Za-z_][A-Za-z0-9_]*)\}|\{env:([A-Za-z_][A-Za-z0-9_]*)\})`)

func collectRawNames(raw json.RawMessage, serverName string) map[string]bool {
	out := map[string]bool{}
	var walk func(any)
	walk = func(value any) {
		switch typed := value.(type) {
		case string:
			for _, match := range refNamePattern.FindAllStringSubmatch(typed, -1) {
				out[match[1]] = true
			}
			for _, match := range defaultExtractPattern.FindAllStringSubmatch(typed, -1) {
				out[match[1]] = true
			}
			for _, match := range envRefNameRegexp.FindAllStringSubmatch(typed, -1) {
				if match[1] != "" {
					out[match[1]] = true
				} else {
					out[match[2]] = true
				}
			}
		case []any:
			for _, item := range typed {
				walk(item)
			}
		case map[string]any:
			for key, item := range typed {
				if key == "env" || key == "environment" {
					if env, ok := item.(map[string]any); ok {
						for envKey := range env {
							out[sanitizeVarKey(envKey)] = true
						}
					}
				}
				if key == "headers" {
					if headers, ok := item.(map[string]any); ok {
						for headerKey := range headers {
							out[VarName(serverName, headerKey)] = true
						}
					}
				}
				walk(item)
			}
		}
	}
	var value any
	if json.Unmarshal(raw, &value) == nil {
		walk(value)
	}
	return out
}

var sanitizeKeyRegexp = regexp.MustCompile(`[^A-Za-z0-9_]+`)

func sanitizeVarKey(key string) string {
	upper := strings.ToUpper(key)
	upper = sanitizeKeyRegexp.ReplaceAllString(upper, "_")
	upper = strings.Trim(upper, "_")
	if upper == "" {
		upper = "VALUE"
	}
	if upper[0] >= '0' && upper[0] <= '9' {
		upper = "V_" + upper
	}
	return upper
}

func reservedEnvKey(name string) bool {
	switch name {
	case "PATH", "HOME", "USER", "USERPROFILE", "APPDATA", "TEMP", "TMP", "SHELL", "LANG":
		return true
	}
	return false
}

var (
	tokenPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\bsk-[A-Za-z0-9_-]{4,}`),
		regexp.MustCompile(`(?i)\b(?:ghp_|gho_|ghu_|ghs_|github_pat_|glpat-)[A-Za-z0-9_-]{4,}`),
		regexp.MustCompile(`(?i)\bxox[abprs]-[A-Za-z0-9-]{4,}`),
		regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
		regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\b`),
	}
	connectionPasswordPattern = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_])(password|pwd)\s*=\s*([^;\s&,"']+)`)
	jsonKeyValuePattern       = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"\s*:\s*"((?:[^"\\]|\\.)*)"`)
)

func containsSecretPattern(value string) bool {
	for _, pattern := range tokenPatterns {
		if pattern.MatchString(value) {
			return true
		}
	}
	return false
}

func containsConnectionPassword(value string) bool {
	matches := connectionPasswordPattern.FindAllStringSubmatch(value, -1)
	for _, match := range matches {
		candidate := match[3]
		if !isNonSecretValue(candidate) {
			return true
		}
	}
	return false
}

func containsSensitiveJSONLiteral(value string) bool {
	matches := jsonKeyValuePattern.FindAllStringSubmatch(value, -1)
	for _, match := range matches {
		var key, item string
		if err := json.Unmarshal([]byte(`"`+match[1]+`"`), &key); err != nil {
			key = match[1]
		}
		if err := json.Unmarshal([]byte(`"`+match[2]+`"`), &item); err != nil {
			item = match[2]
		}
		if isSensitiveName(key) && !isNonSecretValue(item) {
			return true
		}
	}
	return false
}

func valueHasLiteralSecret(value string) bool {
	return containsSecretPattern(value) || containsConnectionPassword(value) || containsSensitiveJSONLiteral(value)
}

var defaultExtractPattern = regexp.MustCompile(`\$\{([A-Z_][A-Z0-9_]*):-([^}]*)\}`)

type defaultValue struct {
	value     string
	secretCtx bool
}

type defaultCollector struct {
	values map[string]defaultValue
}

func newDefaultCollector() *defaultCollector {
	return &defaultCollector{values: map[string]defaultValue{}}
}

func (c *defaultCollector) record(name, value string, secretCtx bool) {
	if _, ok := c.values[name]; !ok {
		c.values[name] = defaultValue{value: value, secretCtx: secretCtx}
		return
	}
	if secretCtx {
		item := c.values[name]
		item.secretCtx = true
		c.values[name] = item
	}
}

func (c *defaultCollector) scan(server, field, value string, secretCtx bool) error {
	for _, match := range defaultExtractPattern.FindAllStringSubmatch(value, -1) {
		if strings.Contains(match[2], "${") {
			return addError(failure.CodeMCPField, "error.mcp.field.nested_default",
				map[string]string{"server": safeAddParam(server), "field": field})
		}
		c.record(match[1], match[2], secretCtx)
	}
	return nil
}

func defaultValueSecret(name string, item defaultValue) bool {
	if item.secretCtx || isSensitiveName(name) {
		return true
	}
	value := item.value
	if hasControl(value) || len([]rune(value)) > 200 {
		return true
	}
	if len(value) >= 7 && strings.EqualFold(value[:7], "bearer ") {
		return true
	}
	if valueHasLiteralSecret(value) {
		return true
	}
	if strings.Contains(value, "://") {
		_, _, userinfo, hasUser := splitURL(value)
		if hasUser && !isNonSecretValue(userinfo) {
			return true
		}
		if queryHasSecret(value) {
			return true
		}
	}
	return false
}

func defaultURLSecretContext(rawURL, varName string) bool {
	if idx := strings.Index(rawURL, "://"); idx >= 0 {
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
			if strings.Contains(userinfo, "${"+varName) {
				return true
			}
		}
		if suffix != "" {
			base := suffix
			if hash := strings.Index(base, "#"); hash >= 0 {
				fragment := base[hash+1:]
				if q := strings.Index(fragment, "?"); q >= 0 {
					fragment = fragment[q+1:]
				}
				if paramHasVar(fragment, varName) {
					return true
				}
				base = base[:hash]
			}
			if q := strings.Index(base, "?"); q >= 0 {
				if paramHasVar(base[q+1:], varName) {
					return true
				}
			}
		}
	}
	return false
}

func paramHasVar(params, varName string) bool {
	for _, pair := range strings.Split(params, "&") {
		key, value, has := strings.Cut(pair, "=")
		if !has || !strings.Contains(value, "${"+varName) {
			continue
		}
		if isSensitiveName(key) {
			return true
		}
	}
	return false
}

func argDefaultSecretContext(args []string, index int) bool {
	arg := args[index]
	if index > 0 && isSensitiveFlag(args[index-1]) {
		return true
	}
	if isSensitiveFlag(arg) {
		return true
	}
	if strings.HasPrefix(arg, "--") {
		name, _, _ := strings.Cut(arg[2:], "=")
		if isSensitiveFlagName(name) {
			return true
		}
	}
	if name, _, has := strings.Cut(arg, "="); has && isEnvLikeName(name) && isSensitiveName(name) {
		return true
	}
	if colon := strings.Index(arg, ":"); colon > 0 && !strings.Contains(arg, "://") {
		header := strings.TrimSpace(arg[:colon])
		if validHeaderName(header) && isSensitiveName(header) {
			return true
		}
	}
	if strings.Contains(strings.ToLower(arg), "bearer ") {
		return true
	}
	for _, match := range defaultExtractPattern.FindAllStringSubmatch(arg, -1) {
		if strings.Contains(arg, "://") && defaultURLSecretContext(arg, match[1]) {
			return true
		}
	}
	return false
}

func isSensitiveFlag(token string) bool {
	if token == "--header" || token == "-H" {
		return true
	}
	if !strings.HasPrefix(token, "--") {
		return false
	}
	name := strings.TrimPrefix(token, "--")
	if idx := strings.Index(name, "="); idx >= 0 {
		return false
	}
	return isSensitiveFlagName(name)
}

var (
	embeddedFlagPattern = regexp.MustCompile(`(--[A-Za-z][A-Za-z0-9-]*)(?:=|\s+)(?:"([^"]*)"|'([^']*)'|([^\s"']+))`)
	embeddedEnvPattern  = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)=(?:"([^"]*)"|'([^']*)'|([^\s"']+))`)
)

func argumentValueIsNonSecret(value string) bool {
	normalized := defaultExtractPattern.ReplaceAllString(value, "${$1}")
	normalized = replaceEnvRefs(normalized)
	return isNonSecretValue(normalized)
}

func sensitiveFlagValueAllowed(flag, value string) bool {
	if strings.HasPrefix(value, "--") || isShortSingleOption(value) {
		return true
	}
	if flag == "--header" || flag == "-H" {
		return !headerLineHasSecret(value)
	}
	return argumentValueIsNonSecret(value)
}

func regexpValue(match []string) string {
	if match[2] != "" {
		return match[2]
	}
	if match[3] != "" {
		return match[3]
	}
	return match[4]
}

type riskyAssignmentKind int

const (
	riskyAssignmentNone riskyAssignmentKind = iota
	riskyAssignmentPreserve
	riskyAssignmentReject
	riskyAssignmentRejectMixed
)

// splitRiskyAssignmentValue reports whether a sensitive value has shell
// separators and returns the part before the first one. A leading Bearer
// prefix is ignored for this check.
func splitRiskyAssignmentValue(value string) (string, string, bool) {
	v := value
	if len(v) >= 7 && strings.EqualFold(v[:7], "bearer ") {
		v = v[7:]
	}
	for i, r := range v {
		if unicode.IsSpace(r) || strings.ContainsRune(";&|<>`", r) {
			return v[:i], v[i:], true
		}
		if r == '$' && i+1 < len(v) && v[i+1] == '(' {
			return v[:i], v[i:], true
		}
	}
	return "", "", false
}

// classifyRiskyAssignment applies P26 to one mcp :add argument: NAME=value or
// --flag=value with a sensitive name and a value with shell separators is kept
// whole when the part before the first separator is not a secret, and rejected
// otherwise.
func classifyRiskyAssignment(arg string) (riskyAssignmentKind, string) {
	var name, value, varName string
	if strings.HasPrefix(arg, "--") {
		body := arg[2:]
		eq := strings.IndexByte(body, '=')
		if eq <= 0 {
			return riskyAssignmentNone, ""
		}
		name = body[:eq]
		value = body[eq+1:]
		if !isSensitiveFlagName(name) {
			return riskyAssignmentNone, ""
		}
		varName = sanitizeVarKey(name)
	} else {
		eq := strings.IndexByte(arg, '=')
		if eq <= 0 {
			return riskyAssignmentNone, ""
		}
		name = arg[:eq]
		value = arg[eq+1:]
		if !isEnvLikeName(name) || !isSensitiveName(name) {
			return riskyAssignmentNone, ""
		}
		varName = sanitizeVarKey(name)
	}
	prefix, rest, risky := splitRiskyAssignmentValue(value)
	if !risky {
		return riskyAssignmentNone, ""
	}
	if prefix == "" || !isNonSecretValue(prefix) {
		return riskyAssignmentReject, varName
	}
	if !riskyAssignmentRestSafe(rest) {
		return riskyAssignmentRejectMixed, varName
	}
	return riskyAssignmentPreserve, varName
}

// riskyAssignmentRestSafe reports whether the text after the first shell
// separator of a risky assignment carries no literal secret and no literal
// assignment value. Only references, true, false and none are acceptable after
// an '='.
func riskyAssignmentRestSafe(rest string) bool {
	if valueHasLiteralSecret(rest) {
		return false
	}
	if textHasLiteralSecretFlagOrAssignment(rest) {
		return false
	}
	if queryHasSecret(rest) || argURLHasSecret(rest) || restHasURLCredentials(rest) {
		return false
	}
	if bearerLiteralInArg(rest) {
		return false
	}
	if restHasHeaderSecret(rest) {
		return false
	}
	if restHasLiteralAssignment(rest) {
		return false
	}
	return true
}

func restHasURLCredentials(rest string) bool {
	for pos := 0; pos < len(rest); {
		idx := strings.Index(rest[pos:], "://")
		if idx < 0 {
			return false
		}
		sep := pos + idx
		start := sep
		for start > 0 {
			c := rest[start-1]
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
		if hasLiteralUserinfo(rest[start:]) {
			return true
		}
		pos = sep + 3
	}
	return false
}

func restHasHeaderSecret(rest string) bool {
	for i := 0; i < len(rest); i++ {
		if rest[i] != '-' {
			continue
		}
		j := i
		if strings.HasPrefix(rest[j:], "--header") {
			j += len("--header")
			if j < len(rest) && (isASCIILetterOrDigit(rest[j]) || rest[j] == '-') {
				continue
			}
		} else if strings.HasPrefix(rest[j:], "-H") {
			j += len("-H")
			if j < len(rest) && (isASCIILetterOrDigit(rest[j]) || rest[j] == '-') {
				continue
			}
		} else {
			continue
		}
		if j < len(rest) && rest[j] == '=' {
			j++
		} else if j < len(rest) && unicode.IsSpace(rune(rest[j])) {
			for j < len(rest) && unicode.IsSpace(rune(rest[j])) {
				j++
			}
		} else {
			continue
		}
		if j >= len(rest) {
			continue
		}
		var line string
		if rest[j] == '"' || rest[j] == '\'' {
			quote := rest[j]
			j++
			start := j
			for j < len(rest) && rest[j] != quote {
				j++
			}
			line = rest[start:j]
		} else {
			line = strings.TrimSpace(rest[j:])
		}
		if line != "" && headerLineHasSecret(line) {
			return true
		}
	}
	return false
}

func isASCIILetterOrDigit(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func restHasLiteralAssignment(rest string) bool {
	for i := 0; i < len(rest); i++ {
		if rest[i] != '=' {
			continue
		}
		j := i + 1
		var value string
		if j < len(rest) && (rest[j] == '"' || rest[j] == '\'') {
			quote := rest[j]
			j++
			start := j
			for j < len(rest) && rest[j] != quote {
				j++
			}
			value = rest[start:j]
		} else {
			start := j
			for j < len(rest) {
				c := rest[j]
				if unicode.IsSpace(rune(c)) || strings.ContainsRune(";&|<>`\"'", rune(c)) {
					break
				}
				j++
			}
			value = rest[start:j]
		}
		if value == "" || !isNonSecretValue(value) {
			return true
		}
		i = j
	}
	return false
}

// assignmentValueIsNonSecret is the HasLiteralSecret view of an assignment
// value: a non-secret prefix before a shell separator is not a literal secret
// only when the rest carries no literal secret or literal assignment value.
func assignmentValueIsNonSecret(value string) bool {
	if isNonSecretValue(value) {
		return true
	}
	prefix, rest, risky := splitRiskyAssignmentValue(value)
	if !risky {
		return false
	}
	if prefix == "" || !isNonSecretValue(prefix) {
		return false
	}
	return riskyAssignmentRestSafe(rest)
}

func textHasLiteralSecretFlagOrAssignment(value string) bool {
	for _, match := range embeddedFlagPattern.FindAllStringSubmatch(value, -1) {
		flag := match[1]
		name := strings.TrimPrefix(flag, "--")
		if flag != "--header" && !isSensitiveFlagName(name) {
			continue
		}
		val := regexpValue(match)
		if strings.HasPrefix(val, "--") || isShortSingleOption(val) {
			continue
		}
		if flag == "--header" {
			if headerLineHasSecret(val) {
				return true
			}
			continue
		}
		if !argumentValueIsNonSecret(val) {
			return true
		}
	}
	for _, match := range embeddedEnvPattern.FindAllStringSubmatch(value, -1) {
		name := match[1]
		if !isEnvLikeName(name) || !isSensitiveName(name) {
			continue
		}
		if !argumentValueIsNonSecret(regexpValue(match)) {
			return true
		}
	}
	return false
}

type addServerCtx struct {
	server       string
	source       string
	containerMCP bool
	fields       map[string]json.RawMessage
	defaults     *defaultCollector
	existing     map[string]bool
	rawArgs      []string
	rawURL       string
}

func parseAddServer(name string, raw json.RawMessage, detected detectedInput, otherUses map[string]bool) (ParsedServer, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
			map[string]string{"server": safeAddParam(name), "field": "definition"})
	}
	if err := rejectDuplicateKeys(raw); err != nil {
		return ParsedServer{}, addError(failure.CodeMCPForm, "error.mcp.form.duplicate_key", nil)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
			map[string]string{"server": safeAddParam(name), "field": "definition"})
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	ph := newPlaceholderCtx(name, otherUses)

	admitted := map[string]bool{
		"type": true, "command": true, "args": true, "env": true, "environment": true,
		"url": true, "headers": true, "timeout": true, "enabled": true,
		"disabled": true, "oauth": true,
	}
	for _, key := range keys {
		if valueHasLiteralSecret(key) {
			return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
				map[string]string{"server": safeAddParam(name), "field": "?"})
		}
	}
	for _, key := range keys {
		if key == "cwd" {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.cwd",
				map[string]string{"server": safeAddParam(name)})
		}
	}
	for _, key := range keys {
		if !admitted[key] {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.unsupported",
				map[string]string{"server": safeAddParam(name), "field": safeAddParam(key)})
		}
	}
	for _, key := range keys {
		if bytes.Contains(fields[key], []byte("${input:")) {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.input",
				map[string]string{"server": safeAddParam(name), "field": safeAddParam(key)})
		}
	}
	for _, key := range keys {
		if isJSONNull(fields[key]) {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.null",
				map[string]string{"server": safeAddParam(name), "field": safeAddParam(key)})
		}
	}

	shapeOpenCode := detected.ContainerMCP
	if _, ok := fields["environment"]; ok {
		shapeOpenCode = true
	}
	if cmdRaw, ok := fields["command"]; ok {
		if t := bytes.TrimSpace(cmdRaw); len(t) > 0 && t[0] == '[' {
			shapeOpenCode = true
		}
	}
	if typeRaw, ok := fields["type"]; ok {
		var typeValue string
		if err := json.Unmarshal(typeRaw, &typeValue); err == nil {
			lower := strings.ToLower(typeValue)
			if lower == "local" || lower == "remote" {
				shapeOpenCode = true
			}
		}
	}
	source := "claude"
	if shapeOpenCode {
		source = "opencode"
	}

	// Type validation.
	var serverType string
	if typeRaw, ok := fields["type"]; ok {
		if err := decodeStringInto(typeRaw, &serverType); err != nil {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.type",
				map[string]string{"server": safeAddParam(name), "field": "type"})
		}
		lower := strings.ToLower(serverType)
		switch lower {
		case "sse":
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.sse",
				map[string]string{"server": safeAddParam(name)})
		case "ws":
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.ws",
				map[string]string{"server": safeAddParam(name)})
		case "stdio", "local":
			serverType = TypeLocal
		case "http", "streamable-http", "remote":
			serverType = TypeRemote
		default:
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.type",
				map[string]string{"server": safeAddParam(name), "field": "type"})
		}
	}

	_, hasCommand := fields["command"]
	_, hasURL := fields["url"]
	if hasCommand && hasURL {
		return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.both",
			map[string]string{"server": safeAddParam(name)})
	}
	if !hasCommand && !hasURL {
		return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.none",
			map[string]string{"server": safeAddParam(name)})
	}
	if serverType == TypeLocal && !hasCommand {
		return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.type",
			map[string]string{"server": safeAddParam(name), "field": "type"})
	}
	if serverType == TypeRemote && !hasURL {
		return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.type",
			map[string]string{"server": safeAddParam(name), "field": "type"})
	}
	if serverType == "" {
		if hasCommand {
			serverType = TypeLocal
		} else {
			serverType = TypeRemote
		}
	}

	var command string
	var args []string
	var hasArgsField bool
	if hasCommand {
		cmdRaw := fields["command"]
		t := bytes.TrimSpace(cmdRaw)
		if len(t) > 0 && t[0] == '[' {
			var parts []json.RawMessage
			if err := json.Unmarshal(cmdRaw, &parts); err != nil || len(parts) == 0 {
				return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
					map[string]string{"server": safeAddParam(name), "field": "command"})
			}
			values := make([]string, len(parts))
			for i, part := range parts {
				if isJSONNull(part) {
					return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.null",
						map[string]string{"server": safeAddParam(name), "field": "command"})
				}
				if err := json.Unmarshal(part, &values[i]); err != nil {
					return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
						map[string]string{"server": safeAddParam(name), "field": "command"})
				}
			}
			if strings.TrimSpace(values[0]) == "" {
				return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
					map[string]string{"server": safeAddParam(name), "field": "command"})
			}
			if _, ok := fields["args"]; ok {
				return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.conflict",
					map[string]string{"server": safeAddParam(name), "fields": "command, args"})
			}
			command = values[0]
			args = append(args, values[1:]...)
		} else {
			if err := decodeStringInto(cmdRaw, &command); err != nil {
				return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
					map[string]string{"server": safeAddParam(name), "field": "command"})
			}
			if strings.TrimSpace(command) == "" {
				return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
					map[string]string{"server": safeAddParam(name), "field": "command"})
			}
		}
		command = ph.substituteCommand(command)
		if valueHasLiteralSecret(command) {
			return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
				map[string]string{"server": safeAddParam(name), "field": "command"})
		}
		if containsReferencesInput(command) {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.input",
				map[string]string{"server": safeAddParam(name), "field": "command"})
		}
	}
	if rawArgs, ok := fields["args"]; ok {
		hasArgsField = true
		var parts []json.RawMessage
		t := bytes.TrimSpace(rawArgs)
		if len(t) == 0 || t[0] != '[' {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(name), "field": "args"})
		}
		if err := json.Unmarshal(rawArgs, &parts); err != nil {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(name), "field": "args"})
		}
		values := make([]string, len(parts))
		for i, part := range parts {
			if isJSONNull(part) {
				return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.null",
					map[string]string{"server": safeAddParam(name), "field": "args"})
			}
			if err := json.Unmarshal(part, &values[i]); err != nil {
				return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
					map[string]string{"server": safeAddParam(name), "field": "args"})
			}
		}
		args = values
	}
	_ = hasArgsField
	args = ph.substituteArgs(args)
	for _, arg := range args {
		kind, _ := classifyRiskyAssignment(arg)
		if kind != riskyAssignmentReject && kind != riskyAssignmentRejectMixed {
			if valueHasLiteralSecret(arg) || bearerEmptyTokenWithRest(arg) {
				return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
					map[string]string{"server": safeAddParam(name), "field": "args"})
			}
		}
		if containsReferencesInput(arg) {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.input",
				map[string]string{"server": safeAddParam(name), "field": "args"})
		}
	}

	// cmd /c npx|pnpm|yarn is normalized because Trama already wraps on Windows.
	command, args, stripped := stripWindowsCommand(command, args)
	preservedArgs := map[int]bool{}
	for i, arg := range args {
		kind, varName := classifyRiskyAssignment(arg)
		switch kind {
		case riskyAssignmentReject:
			return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret.assignment",
				map[string]string{"server": safeAddParam(name), "field": "args",
					"reference": "${" + safeAddParam(varName) + "}"})
		case riskyAssignmentRejectMixed:
			return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret.assignment_mixed",
				map[string]string{"server": safeAddParam(name), "field": "args"})
		case riskyAssignmentPreserve:
			preservedArgs[i] = true
		}
	}

	var rawURL string
	if hasURL {
		if err := decodeStringInto(fields["url"], &rawURL); err != nil {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(name), "field": "url"})
		}
		rawURL = ph.substituteURL(rawURL)
		if valueHasLiteralSecret(rawURL) {
			return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
				map[string]string{"server": safeAddParam(name), "field": "url"})
		}
		if containsReferencesInput(rawURL) {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.input",
				map[string]string{"server": safeAddParam(name), "field": "url"})
		}
		if scheme := urlScheme(rawURL); scheme == "ws" || scheme == "wss" {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.ws",
				map[string]string{"server": safeAddParam(name)})
		}
	}

	_, hasEnv := fields["env"]
	_, hasEnvironment := fields["environment"]
	if hasEnv && hasEnvironment {
		return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.conflict",
			map[string]string{"server": safeAddParam(name), "fields": "env, environment"})
	}
	if serverType == TypeRemote {
		if hasEnv || hasEnvironment {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(name), "field": "env"})
		}
		if len(args) > 0 {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(name), "field": "args"})
		}
	}
	if serverType == TypeLocal {
		if _, hasHeaders := fields["headers"]; hasHeaders {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(name), "field": "headers"})
		}
	}
	var env map[string]string
	envRaw, envPresent := fields["env"]
	if !envPresent {
		envRaw, envPresent = fields["environment"]
	}
	if envPresent {
		values, err := decodeStringMapStrict(envRaw, name, "env")
		if err != nil {
			return ParsedServer{}, err
		}
		env = values
		for key := range env {
			if valueHasLiteralSecret(key) {
				return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
					map[string]string{"server": safeAddParam(name), "field": "env"})
			}
		}
		for key, value := range env {
			env[key] = ph.substituteEnvValue(key, value)
		}
	}

	var headers map[string]string
	if rawHeaders, ok := fields["headers"]; ok {
		values, err := decodeStringMapStrict(rawHeaders, name, "headers")
		if err != nil {
			return ParsedServer{}, err
		}
		headers = values
		for key := range headers {
			if valueHasLiteralSecret(key) {
				return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
					map[string]string{"server": safeAddParam(name), "field": "headers"})
			}
		}
		for key, value := range headers {
			headers[key] = ph.substituteHeaderValue(key, value)
		}
	}

	var enabledRaw, disabledRaw json.RawMessage
	if raw, ok := fields["enabled"]; ok {
		enabledRaw = raw
		if err := validateBool(raw); err != nil {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(name), "field": "enabled"})
		}
	}
	if raw, ok := fields["disabled"]; ok {
		disabledRaw = raw
		if err := validateBool(raw); err != nil {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(name), "field": "disabled"})
		}
	}
	if enabledRaw != nil && disabledRaw != nil {
		return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.conflict",
			map[string]string{"server": safeAddParam(name), "fields": "enabled, disabled"})
	}

	var timeoutRaw json.RawMessage
	if raw, ok := fields["timeout"]; ok {
		timeoutRaw = raw
		if source == "opencode" {
			if err := validateOpenCodeTimeout(raw); err != nil {
				return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
					map[string]string{"server": safeAddParam(name), "field": "timeout"})
			}
		} else {
			if err := validateTimeoutNumber(raw); err != nil {
				return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
					map[string]string{"server": safeAddParam(name), "field": "timeout"})
			}
		}
	}

	var oauthRaw json.RawMessage
	if raw, ok := fields["oauth"]; ok {
		oauthRaw = raw
		if err := checkAddOAuth(raw, name); err != nil {
			return ParsedServer{}, err
		}
	}

	defaults := newDefaultCollector()
	scanCtx := func(field, value string, secret bool) error {
		return defaults.scan(name, field, value, secret)
	}
	if hasCommand {
		if err := scanCtx("command", command, false); err != nil {
			return ParsedServer{}, err
		}
		if strings.Contains(command, "${") {
			preview := defaultExtractPattern.ReplaceAllString(command, "${$1}")
			if HasMalformedRef(preview) {
				return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.reference",
					map[string]string{"server": safeAddParam(name), "field": "command"})
			}
			command = preview
		}
	}
	for _, key := range sortedKeys(env) {
		if err := scanCtx("env", env[key], isSensitiveName(key)); err != nil {
			return ParsedServer{}, err
		}
		if containsMalformedAfterDefaults(env[key]) {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.reference",
				map[string]string{"server": safeAddParam(name), "field": "env"})
		}
	}
	for _, key := range sortedKeys(headers) {
		secret := strings.EqualFold(key, "Authorization") || isSensitiveName(key)
		if err := scanCtx("headers", headers[key], secret); err != nil {
			return ParsedServer{}, err
		}
		if containsMalformedAfterDefaults(headers[key]) {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.reference",
				map[string]string{"server": safeAddParam(name), "field": "headers"})
		}
	}
	for i, arg := range args {
		if err := scanCtx("args", arg, argDefaultSecretContext(args, i)); err != nil {
			return ParsedServer{}, err
		}
		if containsMalformedAfterDefaults(arg) {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.reference",
				map[string]string{"server": safeAddParam(name), "field": "args"})
		}
	}
	if rawURL != "" {
		if err := scanOAuthOrURLDefaults(defaults, name, "url", rawURL, func(varName string) bool {
			return defaultURLSecretContext(rawURL, varName)
		}); err != nil {
			return ParsedServer{}, err
		}
		if containsMalformedAfterDefaults(rawURL) {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.reference",
				map[string]string{"server": safeAddParam(name), "field": "url"})
		}
	}
	if len(oauthRaw) > 0 {
		if err := collectOAuthDefaults(defaults, name, oauthRaw); err != nil {
			return ParsedServer{}, err
		}
	}

	c := &importCtx{
		server:      name,
		used:        ph.used,
		defaultSeen: map[string]bool{},
	}
	def := Definition{Name: name, Format: SupportedFormat, Type: serverType}
	if hasCommand {
		def.Command = command
	}
	if len(args) > 0 {
		def.Args = c.convertArgsPreserving(args, preservedArgs)
	}
	if hasCommand && textHasLiteralSecret(def.Command) {
		return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
			map[string]string{"server": safeAddParam(name), "field": "command"})
	}
	for i, arg := range def.Args {
		if !preservedArgs[i] && textHasLiteralSecret(arg) {
			return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
				map[string]string{"server": safeAddParam(name), "field": "args"})
		}
		if i+1 < len(def.Args) && isSensitiveFlag(arg) && !sensitiveFlagValueAllowed(arg, def.Args[i+1]) {
			return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
				map[string]string{"server": safeAddParam(name), "field": "args"})
		}
	}
	if len(env) > 0 {
		converted := map[string]string{}
		for _, key := range sortedKeys(env) {
			prepared := c.prepare(env[key])
			if isRef(prepared) {
				converted[key] = prepared
				continue
			}
			candidate := sanitizeVarKey(key)
			if reservedEnvKey(candidate) || otherUses[candidate] || c.used[candidate] {
				candidate = uniqueVar(VarName(name, key), c.used)
			} else {
				c.used[candidate] = true
			}
			converted[key] = "${" + candidate + "}"
		}
		def.Env = converted
	}
	fullHeaderVars := map[string]bool{}
	if len(headers) > 0 {
		converted := map[string]string{}
		for _, key := range sortedKeys(headers) {
			prepared := c.prepare(headers[key])
			if isRef(prepared) {
				converted[key] = prepared
				continue
			}
			if prefix, rest, ok := splitBearerPrefix(prepared); ok {
				if isRef(rest) {
					converted[key] = prefix + rest
					continue
				}
				vname := uniqueVar(VarName(name, key), c.used)
				converted[key] = prefix + "${" + vname + "}"
				continue
			}
			vname := uniqueVar(VarName(name, key), c.used)
			converted[key] = "${" + vname + "}"
			fullHeaderVars[vname] = true
		}
		def.Headers = converted
	}
	if hasURL {
		convertedURL, err := c.convertURL(rawURL)
		if err != nil {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.reference",
				map[string]string{"server": safeAddParam(name), "field": "url"})
		}
		def.URL = convertedURL
	}

	if timeoutRaw != nil {
		if source == "opencode" {
			if def.OpenCode == nil {
				def.OpenCode = map[string]json.RawMessage{}
			}
			def.OpenCode["timeout"] = append(json.RawMessage(nil), timeoutRaw...)
		} else {
			if def.Claude == nil {
				def.Claude = map[string]json.RawMessage{}
			}
			def.Claude["timeout"] = append(json.RawMessage(nil), timeoutRaw...)
		}
	}
	if enabledRaw != nil {
		if def.OpenCode == nil {
			def.OpenCode = map[string]json.RawMessage{}
		}
		def.OpenCode["enabled"] = append(json.RawMessage(nil), enabledRaw...)
	}
	if disabledRaw != nil {
		if def.OpenCode == nil {
			def.OpenCode = map[string]json.RawMessage{}
		}
		def.OpenCode["disabled"] = append(json.RawMessage(nil), disabledRaw...)
	}
	if len(oauthRaw) > 0 {
		common, override, omitted, err := c.convertOAuth(source, def.Type, oauthRaw)
		if err != nil || len(omitted) > 0 {
			return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.oauth",
				map[string]string{"server": safeAddParam(name)})
		}
		if source == "claude" {
			trimmedOAuth := strings.TrimSpace(string(oauthRaw))
			if common == nil && override == nil && (trimmedOAuth == "false" || trimmedOAuth == "{}") {
				return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.oauth",
					map[string]string{"server": safeAddParam(name)})
			}
		}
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
		return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
			map[string]string{"server": safeAddParam(name), "field": "definition"})
	}
	data, err := Marshal(def)
	if err != nil {
		return ParsedServer{}, addError(failure.CodeMCPField, "error.mcp.field.invalid",
			map[string]string{"server": safeAddParam(name), "field": "definition"})
	}
	if HasLiteralSecret(data) {
		return ParsedServer{}, addError(failure.CodeMCPSecret, "error.mcp.secret",
			map[string]string{"server": safeAddParam(name), "field": "definition"})
	}

	vars := buildVarUses(def, defaults, fullHeaderVars)
	return ParsedServer{
		Name:            name,
		Def:             def,
		Vars:            vars,
		CmdStripped:     stripped,
		PlaceholderVars: filterPlaceholderWarnings(def, ph.warnings()),
	}, nil
}

func buildVarUses(def Definition, defaults *defaultCollector, fullHeaders map[string]bool) []VarUse {
	usage := map[string]map[string]bool{}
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
	for key, raw := range def.OpenCode {
		collectJSONRefs(raw, "opencode."+key, add)
	}
	refs := def.References()
	refSet := map[string]bool{}
	for _, name := range refs {
		refSet[name] = true
	}
	var varNames []string
	for name := range usage {
		varNames = append(varNames, name)
	}
	sort.Strings(varNames)
	out := make([]VarUse, 0, len(varNames))
	for _, name := range varNames {
		places := make([]string, 0, len(usage[name]))
		for place := range usage[name] {
			places = append(places, place)
		}
		sort.Strings(places)
		item := VarUse{Name: name, Used: places, FullHeader: fullHeaders[name]}
		if refSet[name] {
			if record, ok := defaults.values[name]; ok && !defaultValueSecret(name, record) {
				item.Suggested = record.value
			}
		}
		out = append(out, item)
	}
	return out
}

func collectJSONRefs(raw json.RawMessage, prefix string, add func(string, string)) {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return
	}
	var walk func(any, string)
	walk = func(item any, path string) {
		switch typed := item.(type) {
		case string:
			for _, match := range refNamePattern.FindAllStringSubmatch(typed, -1) {
				add(match[1], path)
			}
		case map[string]any:
			keys := make([]string, 0, len(typed))
			for key := range typed {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				walk(typed[key], path+"."+key)
			}
		case []any:
			for i, entry := range typed {
				walk(entry, path+"."+jsonNumber(i))
			}
		}
	}
	walk(value, prefix)
}

func decodeStringInto(raw json.RawMessage, target *string) error {
	return json.Unmarshal(raw, target)
}

func decodeStringMapStrict(raw json.RawMessage, server, field string) (map[string]string, error) {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || t[0] != '{' {
		return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
			map[string]string{"server": safeAddParam(server), "field": field})
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
			map[string]string{"server": safeAddParam(server), "field": field})
	}
	out := make(map[string]string, len(object))
	for key, value := range object {
		if isJSONNull(value) {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.null",
				map[string]string{"server": safeAddParam(server), "field": field})
		}
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			return nil, addError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeAddParam(server), "field": field})
		}
		out[key] = text
	}
	return out, nil
}

func containsReferencesInput(value string) bool {
	return strings.Contains(value, "${input:")
}

func containsMalformedAfterDefaults(value string) bool {
	preview := defaultExtractPattern.ReplaceAllString(value, "${$1}")
	preview = replaceEnvRefs(preview)
	return HasMalformedRef(preview)
}

func stripWindowsCommand(command string, args []string) (string, []string, bool) {
	lower := strings.ToLower(command)
	if lower == "cmd" || lower == "cmd.exe" {
		if len(args) >= 2 && strings.EqualFold(args[0], "/c") {
			next := strings.ToLower(args[1])
			if next == "npx" || next == "pnpm" || next == "yarn" {
				return args[1], append([]string(nil), args[2:]...), true
			}
		}
		return command, args, false
	}
	fields := strings.Fields(command)
	if len(fields) >= 3 && (strings.EqualFold(fields[0], "cmd") || strings.EqualFold(fields[0], "cmd.exe")) &&
		strings.EqualFold(fields[1], "/c") {
		next := strings.ToLower(fields[2])
		if next == "npx" || next == "pnpm" || next == "yarn" {
			rest := append([]string(nil), fields[3:]...)
			rest = append(rest, args...)
			return fields[2], rest, true
		}
	}
	return command, args, false
}

func checkAddOAuth(raw json.RawMessage, server string) error {
	trimmed := bytes.TrimSpace(raw)
	if string(trimmed) == "false" {
		return nil
	}
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return addError(failure.CodeMCPField, "error.mcp.field.oauth",
			map[string]string{"server": safeAddParam(server)})
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return addError(failure.CodeMCPField, "error.mcp.field.oauth",
			map[string]string{"server": safeAddParam(server)})
	}
	var walk func(any, bool) error
	walk = func(item any, secretKey bool) error {
		switch typed := item.(type) {
		case nil:
			return addError(failure.CodeMCPField, "error.mcp.field.null",
				map[string]string{"server": safeAddParam(server), "field": "oauth"})
		case string:
			if valueHasLiteralSecret(typed) {
				return addError(failure.CodeMCPSecret, "error.mcp.secret",
					map[string]string{"server": safeAddParam(server), "field": "oauth"})
			}
			normalized := defaultExtractPattern.ReplaceAllString(typed, "${$1}")
			if secretKey && !isRef(normalized) && !isNonSecretValue(normalized) {
				return addError(failure.CodeMCPSecret, "error.mcp.secret",
					map[string]string{"server": safeAddParam(server), "field": "oauth"})
			}
			if containsReferencesInput(typed) {
				return addError(failure.CodeMCPField, "error.mcp.field.input",
					map[string]string{"server": safeAddParam(server), "field": "oauth"})
			}
		case []any:
			for _, entry := range typed {
				if err := walk(entry, false); err != nil {
					return err
				}
			}
		case map[string]any:
			for key, entry := range typed {
				if valueHasLiteralSecret(key) {
					return addError(failure.CodeMCPSecret, "error.mcp.secret",
						map[string]string{"server": safeAddParam(server), "field": "oauth"})
				}
				if err := walk(entry, isSensitiveName(key)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(value, false)
}

func collectOAuthDefaults(defaults *defaultCollector, server string, raw json.RawMessage) error {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil
	}
	var walk func(any, string, bool) error
	walk = func(item any, key string, secret bool) error {
		switch typed := item.(type) {
		case string:
			return defaults.scan(server, "oauth", typed, secret || isSensitiveName(key))
		case []any:
			for _, entry := range typed {
				if err := walk(entry, key, secret); err != nil {
					return err
				}
			}
		case map[string]any:
			for childKey, entry := range typed {
				if err := walk(entry, childKey, isSensitiveName(childKey)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(value, "", false)
}

func scanOAuthOrURLDefaults(defaults *defaultCollector, server, field, value string, secretFor func(string) bool) error {
	for _, match := range defaultExtractPattern.FindAllStringSubmatch(value, -1) {
		if strings.Contains(match[2], "${") {
			return addError(failure.CodeMCPField, "error.mcp.field.nested_default",
				map[string]string{"server": safeAddParam(server), "field": field})
		}
		defaults.record(match[1], match[2], secretFor(match[1]))
	}
	return nil
}
