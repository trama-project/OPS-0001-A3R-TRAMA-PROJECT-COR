// Package mcp defines the canonical MCP server file of the loom, its strict
// validation, its translation to each agent and the conversion of an existing
// agent configuration into canonical files. It never runs an MCP command.
package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formaterr"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
)

// Supported types.
const (
	TypeLocal  = "local"
	TypeRemote = "remote"
)

// SupportedFormat is the canonical format understood by this binary.
var SupportedFormat = formatid.ID{Family: "cherenkov", Version: 1}

// LoomToken is the reserved reference that is resolved to the absolute loom
// path when a local server is materialized. It is only valid in command and
// args.
const LoomToken = "${TRAMA_LOOM}"

// LoomRef is the reference name of LoomToken.
const LoomRef = "TRAMA_LOOM"

// Supported operating systems of the optional os filter.
const (
	OSWindows = "windows"
	OSLinux   = "linux"
)

var (
	refPattern = regexp.MustCompile(`^\$\{([A-Z_][A-Z0-9_]*)\}$`)
	envRef     = regexp.MustCompile(`\{env:([A-Za-z_][A-Za-z0-9_]*)\}`)
)

// Definition is one canonical MCP server. Name is the file name and is never
// stored in the JSON.
type Definition struct {
	Name     string                     `json:"-"`
	Format   formatid.ID                `json:"format"`
	Type     string                     `json:"type"`
	Command  string                     `json:"command,omitempty"`
	Args     []string                   `json:"args,omitempty"`
	Env      map[string]string          `json:"env,omitempty"`
	URL      string                     `json:"url,omitempty"`
	Headers  map[string]string          `json:"headers,omitempty"`
	OAuth    json.RawMessage            `json:"oauth,omitempty"`
	OS       []string                   `json:"os,omitempty"`
	Claude   map[string]json.RawMessage `json:"claude,omitempty"`
	OpenCode map[string]json.RawMessage `json:"opencode,omitempty"`
}

// Invalid is one canonical file that was skipped.
type Invalid struct {
	Name   string
	File   string
	Reason string
	// MigrationPending marks a format-1 file with a concrete repos list. It
	// must not be materialized: the user has to create a layer and migrate.
	MigrationPending bool
	// Code and Params carry an import notice code instead of W_MCP_INVALID.
	Code   string
	Params map[string]string
}

// MigrationPendingError reports a format-1 definition whose repos list names
// concrete repositories. It can only be resolved by moving the file to a
// knowledge layer and running project :migrate.
type MigrationPendingError struct{}

func (MigrationPendingError) Error() string { return "mcp format 1 with a concrete repos list" }

// IsMigrationPending reports whether err is a MigrationPendingError.
func IsMigrationPending(err error) bool {
	var target MigrationPendingError
	return errors.As(err, &target)
}

// TrustRequest is what the trust prompt needs to show; it never contains a
// referenced value.
type TrustRequest struct {
	Name    string
	Command string
	Args    []string
	Vars    []string
}

// Confirmer asks the member whether a local server is trusted. It is injected;
// Trama never reads the terminal in tests.
type Confirmer func(TrustRequest) (bool, error)

// dropLegacyRepos accepts the format-1 canonical file that 1.1/1.2 always
// wrote with `"repos": ["*"]`. The field is discarded. A concrete list is not
// widened or guessed: it returns MigrationPendingError so the caller can ask
// for project :migrate without materializing the server.
func dropLegacyRepos(data []byte) ([]byte, error) {
	var header struct {
		Format formatid.ID     `json:"format"`
		Repos  json.RawMessage `json:"repos"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return nil, invalidReason(err)
	}
	if header.Format.Family != "" || header.Format.Version != 1 || len(header.Repos) == 0 {
		return data, nil
	}
	var repos []string
	if err := json.Unmarshal(header.Repos, &repos); err != nil {
		return nil, errors.New("invalid repos")
	}
	if len(repos) > 0 && !(len(repos) == 1 && repos[0] == "*") {
		return nil, MigrationPendingError{}
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, invalidReason(err)
	}
	delete(doc, "repos")
	return json.Marshal(doc)
}

// Parse reads one canonical definition. Unknown fields, a newer format and any
// rule of SPEC §17.2 make it invalid.
func Parse(data []byte) (Definition, error) {
	cleaned, err := dropLegacyRepos(data)
	if err != nil {
		return Definition{}, err
	}
	var d Definition
	dec := json.NewDecoder(bytes.NewReader(cleaned))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return Definition{}, invalidReason(err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Definition{}, errors.New("trailing data after the JSON object")
	}
	if err := d.Validate(); err != nil {
		return Definition{}, err
	}
	return d, nil
}

// ParseNamed parses data read from path. A readable file of an unknown family
// is noted; an unknown-family file that does not parse is E_FORMAT_NEWER.
func ParseNamed(path string, data []byte) (Definition, error) {
	var header struct {
		Format formatid.ID `json:"format"`
	}
	headerErr := json.Unmarshal(data, &header)
	unknown := headerErr == nil && !header.Format.IsZero() && !formatid.KnownFamily(header.Format.Family)
	def, err := Parse(data)
	if err != nil {
		if unknown {
			return Definition{}, formaterr.Newer(path, header.Format, SupportedFormat)
		}
		return Definition{}, err
	}
	if unknown {
		formaterr.Note(path, header.Format, SupportedFormat)
	}
	return def, nil
}

func invalidReason(err error) error {
	var formatErr *formatid.InvalidError
	if errors.As(err, &formatErr) {
		return fmt.Errorf("invalid value for %q", "format")
	}
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		return fmt.Errorf("invalid value for %q", typeErr.Field)
	}
	return fmt.Errorf("invalid JSON")
}

// Validate checks the type-specific fields, the references and the repo list.
func (d *Definition) Validate() error {
	if d.Format.IsZero() {
		return errors.New("missing format")
	}
	if err := formaterr.CheckRead("", d.Format, SupportedFormat); err != nil {
		return fmt.Errorf("unsupported format %s", d.Format.String())
	}
	if err := validateOS(d.OS); err != nil {
		return err
	}
	switch d.Type {
	case TypeLocal:
		if d.URL != "" || len(d.Headers) > 0 || len(bytes.TrimSpace(d.OAuth)) > 0 {
			return errors.New("a local server cannot have url, headers or oauth")
		}
		if strings.TrimSpace(d.Command) == "" || hasControl(d.Command) {
			return errors.New("missing command")
		}
		for _, arg := range d.Args {
			if hasControl(arg) {
				return errors.New("invalid argument")
			}
			if _, err := scanRefNames(arg, true); err != nil {
				return errors.New("invalid argument reference")
			}
		}
		if err := validateRefs(d.Env); err != nil {
			return err
		}
	case TypeRemote:
		if d.Command != "" || len(d.Args) > 0 || len(d.Env) > 0 {
			return errors.New("a remote server cannot have command, args or env")
		}
		if err := validateURL(d.URL); err != nil {
			return err
		}
		if err := validateHeaders(d.Headers); err != nil {
			return err
		}
		if len(bytes.TrimSpace(d.OAuth)) > 0 {
			if _, err := parseCommonOAuth(d.OAuth); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("invalid type %q", d.Type)
	}

	if err := validateOverrides("claude", d.Claude); err != nil {
		return err
	}
	return validateOverrides("opencode", d.OpenCode)
}

// allowedOverride lists the only keys an agent override may carry. They never
// change the command, its arguments, the environment, the URL or the headers.
func allowedOverride(agent, key string) bool {
	switch agent {
	case "claude":
		return key == "timeout"
	case "opencode":
		return key == "timeout" || key == "enabled" || key == "disabled" || key == "oauth"
	}
	return false
}

func validateOverrides(agent string, values map[string]json.RawMessage) error {
	if agent == "opencode" {
		_, hasEnabled := values["enabled"]
		_, hasDisabled := values["disabled"]
		if hasEnabled && hasDisabled {
			return errors.New("opencode overrides cannot use enabled and disabled together")
		}
	}
	for key, raw := range values {
		if key == "" || hasControl(key) {
			return errors.New("invalid agent override key")
		}
		if !allowedOverride(agent, key) {
			return fmt.Errorf("override %q is not allowed for %s", key, agent)
		}
		switch key {
		case "timeout":
			if agent == "opencode" {
				if err := validateOpenCodeTimeout(raw); err != nil {
					return err
				}
			} else if err := validateTimeoutNumber(raw); err != nil {
				return err
			}
		case "enabled", "disabled":
			if err := validateBool(raw); err != nil {
				return fmt.Errorf("override %q must be a boolean", key)
			}
		case "oauth":
			if err := validateOAuth(raw); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateTimeoutNumber(raw json.RawMessage) error {
	if isJSONNull(raw) {
		return errors.New("override \"timeout\" must be a number")
	}
	var number float64
	if err := json.Unmarshal(raw, &number); err != nil {
		return errors.New("override \"timeout\" must be a number")
	}
	if number < 0 {
		return errors.New("override \"timeout\" must not be negative")
	}
	return nil
}

func validateOpenCodeTimeout(raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return errors.New("override \"timeout\" must be a number or an object")
	}
	if trimmed[0] == '{' {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(raw, &object); err != nil {
			return errors.New("override \"timeout\" must be a number or an object")
		}
		if len(object) == 0 {
			return errors.New("override \"timeout\" object must have at least one of startup, catalog or execution")
		}
		for key, value := range object {
			if key != "startup" && key != "catalog" && key != "execution" {
				return fmt.Errorf("override \"timeout\" has unknown field %q", key)
			}
			if isJSONNull(value) {
				return fmt.Errorf("override \"timeout\" %s must be a positive integer", key)
			}
			var number int
			if err := json.Unmarshal(value, &number); err != nil || number <= 0 {
				return fmt.Errorf("override \"timeout\" %s must be a positive integer", key)
			}
		}
		return nil
	}
	return validateTimeoutNumber(raw)
}

func validateBool(raw json.RawMessage) error {
	if isJSONNull(raw) {
		return errors.New("override must be a boolean")
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return errors.New("override must be a boolean")
	}
	return nil
}

// validateOAuth accepts false, an empty object, or an object whose string
// values are all ${NAME} references, except scope, which may be literal.
func validateOAuth(raw json.RawMessage) error {
	if isJSONNull(raw) {
		return errors.New("override \"oauth\" must be false or an object")
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return errors.New("override \"oauth\" is not valid JSON")
	}
	switch typed := value.(type) {
	case bool:
		if typed {
			return errors.New("override \"oauth\" must be false or an object")
		}
		return nil
	case map[string]any:
		for key, item := range typed {
			if key == "" || hasControl(key) {
				return errors.New("invalid oauth key")
			}
			if key == "callbackPort" {
				if number, ok := item.(float64); ok {
					if number != float64(int(number)) {
						return fmt.Errorf("oauth value for %q must be an integer", key)
					}
					continue
				}
			}
			text, ok := item.(string)
			if !ok {
				return fmt.Errorf("oauth value for %q must be a string", key)
			}
			if key == "scope" {
				if hasControl(text) {
					return errors.New("invalid oauth scope")
				}
				continue
			}
			if key == "authServerMetadataUrl" || key == "auth_server_metadata_url" {
				if isRef(text) {
					if name, _ := RefName(text); name == LoomRef {
						return fmt.Errorf("%s is only allowed in command and args", LoomToken)
					}
					continue
				}
				if err := validateMetadataURL(text, true); err != nil {
					return fmt.Errorf("oauth value for %q must be a ${NAME} reference or a clean literal https URL", key)
				}
				continue
			}
			if !isRef(text) {
				return fmt.Errorf("oauth value for %q must be a ${NAME} reference", key)
			}
			if name, _ := RefName(text); name == LoomRef {
				return fmt.Errorf("%s is only allowed in command and args", LoomToken)
			}
		}
		return nil
	default:
		return errors.New("override \"oauth\" must be false or an object")
	}
}

func isJSONNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}

func validateOS(values []string) error {
	seen := map[string]bool{}
	for _, value := range values {
		if value != OSWindows && value != OSLinux {
			return fmt.Errorf("unsupported os %q", value)
		}
		if seen[value] {
			return fmt.Errorf("duplicate os %q", value)
		}
		seen[value] = true
	}
	return nil
}

// AppliesToOS reports whether the definition applies to goos. An empty filter
// means every system.
func (d Definition) AppliesToOS(goos string) bool {
	if len(d.OS) == 0 {
		return true
	}
	for _, value := range d.OS {
		if value == goos {
			return true
		}
	}
	return false
}

func validateRefs(values map[string]string) error {
	for key, value := range values {
		if key == "" || hasControl(key) {
			return errors.New("invalid variable name")
		}
		if name, ok := RefName(value); ok && name == LoomRef {
			return fmt.Errorf("%s is only allowed in command and args", LoomToken)
		}
		if !isRef(value) {
			if strings.Contains(value, "${") {
				return fmt.Errorf("%q is not a ${NAME} reference", key)
			}
			return fmt.Errorf("%q has a literal value; only ${NAME} references are allowed", key)
		}
	}
	return nil
}

func validateHeaders(values map[string]string) error {
	for key, value := range values {
		if key == "" || hasControl(key) {
			return errors.New("invalid header name")
		}
		rest := value
		if strings.HasPrefix(value, "Bearer ") {
			rest = strings.TrimPrefix(value, "Bearer ")
		}
		if !isRef(rest) {
			if strings.Contains(value, "${") {
				return fmt.Errorf("header %q is not a ${NAME} reference", key)
			}
			return fmt.Errorf("header %q has a literal value; only ${NAME} references are allowed", key)
		}
		if name, _ := RefName(rest); name == LoomRef {
			return fmt.Errorf("%s is only allowed in command and args", LoomToken)
		}
	}
	return nil
}

// IsRef reports whether value is exactly one ${NAME} reference.
func IsRef(value string) bool { return isRef(value) }

func isRef(value string) bool { return refPattern.MatchString(value) }

func RefName(value string) (string, bool) {
	match := refPattern.FindStringSubmatch(value)
	if match == nil {
		return "", false
	}
	return match[1], true
}

// commonOAuth is the parsed common oauth block of a remote server.
type commonOAuth struct {
	ClientID              string
	HasClientID           bool
	Scope                 string
	HasScope              bool
	CallbackPort          int
	HasCallbackPort       bool
	AuthServerMetadataURL string
	HasAuthServerMetadata bool
}

func parseCommonOAuth(raw json.RawMessage) (commonOAuth, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return commonOAuth{}, errors.New("oauth must be an object")
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return commonOAuth{}, errors.New("oauth must be an object")
	}
	var out commonOAuth
	for key, value := range object {
		switch key {
		case "clientId":
			var text string
			if err := json.Unmarshal(value, &text); err != nil || hasControl(text) || strings.Contains(text, "${") {
				return commonOAuth{}, errors.New("oauth clientId must be a literal string")
			}
			out.ClientID, out.HasClientID = text, true
		case "scope":
			var text string
			if err := json.Unmarshal(value, &text); err != nil || hasControl(text) || strings.Contains(text, "${") {
				return commonOAuth{}, errors.New("oauth scope must be a literal string")
			}
			out.Scope, out.HasScope = text, true
		case "callbackPort":
			var number int
			if err := json.Unmarshal(value, &number); err != nil || number < 1 || number > 65535 {
				return commonOAuth{}, errors.New("oauth callbackPort must be an integer between 1 and 65535")
			}
			out.CallbackPort, out.HasCallbackPort = number, true
		case "authServerMetadataUrl":
			var text string
			if err := json.Unmarshal(value, &text); err != nil || hasControl(text) || strings.Contains(text, "${") {
				return commonOAuth{}, errors.New("oauth authServerMetadataUrl must be a literal https URL")
			}
			if err := validateMetadataURL(text, false); err != nil {
				return commonOAuth{}, errors.New("oauth authServerMetadataUrl must be a literal https URL")
			}
			out.AuthServerMetadataURL, out.HasAuthServerMetadata = text, true
		default:
			return commonOAuth{}, fmt.Errorf("unknown oauth field %q", key)
		}
	}
	return out, nil
}

// References returns the sorted unique variables any part of the definition
// needs, without their values.
func (d Definition) References() []string {
	seen := map[string]bool{}
	add := func(name string) {
		if name != "" && name != LoomRef {
			seen[name] = true
		}
	}
	for _, value := range d.Env {
		if name, ok := RefName(value); ok {
			add(name)
		}
	}
	for _, value := range d.Headers {
		names, _ := scanRefNames(value, false)
		for _, name := range names {
			add(name)
		}
	}
	for _, name := range d.argsRefs() {
		add(name)
	}
	names, _ := scanRefNames(d.URL, false)
	for _, name := range names {
		add(name)
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func (d Definition) argsRefs() []string {
	var out []string
	for _, arg := range d.Args {
		names, _ := scanRefNames(arg, true)
		out = append(out, names...)
	}
	return out
}

// OpenCodeUsesAuthServerMetadata reports whether the oauth block OpenCode
// receives (the override if present, otherwise the common one) carries
// authServerMetadataUrl.
func (d Definition) OpenCodeUsesAuthServerMetadata() bool {
	if raw, ok := d.OpenCode["oauth"]; ok {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(raw, &object); err != nil {
			return false
		}
		_, camel := object["authServerMetadataUrl"]
		_, snake := object["auth_server_metadata_url"]
		return camel || snake
	}
	if len(bytes.TrimSpace(d.OAuth)) > 0 {
		common, err := parseCommonOAuth(d.OAuth)
		return err == nil && common.HasAuthServerMetadata
	}
	return false
}

// OpenCodeTimeoutIsObject reports whether the opencode timeout override is an
// object instead of a number.
func (d Definition) OpenCodeTimeoutIsObject() bool {
	raw, ok := d.OpenCode["timeout"]
	if !ok {
		return false
	}
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && trimmed[0] == '{'
}

// TrustHash is the personal approval of a local server: type, command, args and
// the normalized agent overrides. Any change asks again.
func TrustHash(d Definition) string {
	value := struct {
		Type     string         `json:"type"`
		Command  string         `json:"command"`
		Args     []string       `json:"args"`
		Claude   map[string]any `json:"claude,omitempty"`
		OpenCode map[string]any `json:"opencode,omitempty"`
	}{
		Type:     d.Type,
		Command:  d.Command,
		Args:     d.Args,
		Claude:   normalizeOverrides(d.Claude),
		OpenCode: normalizeOverrides(d.OpenCode),
	}
	data, _ := json.Marshal(value)
	return linkfs.HashBytes(data)
}

// normalizeOverrides decodes the raw values so JSON map keys are sorted when
// the hash payload is marshalled.
func normalizeOverrides(values map[string]json.RawMessage) map[string]any {
	if len(values) == 0 {
		return nil
	}
	normalized := make(map[string]any, len(values))
	for key, raw := range values {
		var value any
		if err := json.Unmarshal(raw, &value); err == nil {
			normalized[key] = value
		}
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

// ResolveLoom returns a copy of d with the reserved ${TRAMA_LOOM} reference
// replaced by loomDir in command and args. The trust hash always uses the
// unresolved text.
func ResolveLoom(d Definition, loomDir string) Definition {
	if !strings.Contains(d.Command, LoomToken) && !hasLoomToken(d.Args) {
		return d
	}
	d.Command = strings.ReplaceAll(d.Command, LoomToken, loomDir)
	if len(d.Args) > 0 {
		args := make([]string, len(d.Args))
		for i, arg := range d.Args {
			args[i] = strings.ReplaceAll(arg, LoomToken, loomDir)
		}
		d.Args = args
	}
	return d
}

func hasLoomToken(values []string) bool {
	for _, value := range values {
		if strings.Contains(value, LoomToken) {
			return true
		}
	}
	return false
}

// Marshal renders one canonical file with its final newline.
func Marshal(d Definition) ([]byte, error) {
	d.Format = SupportedFormat
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// LoadedDefinition is one canonical definition together with the exact file
// name and bytes it was read from.
type LoadedDefinition struct {
	Def  Definition
	File string
	Data []byte
}

// LoadEntries reads every canonical file of dir and returns the exact file name
// and bytes that produced each definition. Invalid files are returned apart and
// never fail the caller. Symlinks and non-regular files are ignored.
func LoadEntries(dir string) ([]LoadedDefinition, []Invalid, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	var defs []LoadedDefinition
	var invalid []Invalid
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(path.Ext(entry.Name()), ".json") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), path.Ext(entry.Name()))
		if !format.SafeName(name) {
			invalid = append(invalid, Invalid{Name: entry.Name(), File: entry.Name(), Reason: "invalid server name"})
			continue
		}
		info, err := os.Lstat(filepath.Join(dir, entry.Name()))
		if err != nil || !info.Mode().IsRegular() || linkfs.IsLink(info) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			invalid = append(invalid, Invalid{Name: name, File: entry.Name(), Reason: "unreadable file"})
			continue
		}
		var header struct {
			Format formatid.ID `json:"format"`
		}
		headerErr := json.Unmarshal(data, &header)
		unknown := headerErr == nil && !header.Format.IsZero() && !formatid.KnownFamily(header.Format.Family)
		path := filepath.Join(dir, entry.Name())
		def, err := Parse(data)
		if err != nil {
			if unknown {
				return nil, nil, formaterr.Newer(path, header.Format, SupportedFormat)
			}
			invalid = append(invalid, Invalid{Name: name, File: entry.Name(), Reason: err.Error(), MigrationPending: IsMigrationPending(err)})
			continue
		}
		if unknown {
			formaterr.Note(path, header.Format, SupportedFormat)
		}
		def.Name = name
		defs = append(defs, LoadedDefinition{Def: def, File: entry.Name(), Data: data})
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i].Def.Name < defs[j].Def.Name })
	sort.Slice(invalid, func(i, j int) bool { return invalid[i].Name < invalid[j].Name })
	return defs, invalid, nil
}

// Load reads every canonical file of dir. Invalid files are returned apart and
// never fail the caller. Symlinks and non-regular files are ignored.
func Load(dir string) ([]Definition, []Invalid, error) {
	entries, invalid, err := LoadEntries(dir)
	if err != nil {
		return nil, nil, err
	}
	defs := make([]Definition, 0, len(entries))
	for _, entry := range entries {
		defs = append(defs, entry.Def)
	}
	return defs, invalid, nil
}

// HasMCPRoot reports whether an OpenCode JSON document has an mcp section.
func HasMCPRoot(data []byte) bool {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return false
	}
	_, ok := root["mcp"]
	return ok
}

// StripOpenCodeMCP removes the mcp section from an OpenCode JSON document and
// returns the rest. It reports whether a section was present.
func StripOpenCodeMCP(data []byte) ([]byte, bool, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return data, false, nil
	}
	if _, ok := root["mcp"]; !ok {
		return data, false, nil
	}
	delete(root, "mcp")
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return data, true, err
	}
	return append(out, '\n'), true, nil
}

// splitURL returns scheme, host and userinfo of an http(s) URL without using
// net/url, which rejects unescaped ${NAME}.
func splitURL(raw string) (scheme, host, userinfo string, hasUser bool) {
	idx := strings.Index(raw, "://")
	if idx <= 0 {
		return "", "", "", false
	}
	scheme = strings.ToLower(raw[:idx])
	rest := raw[idx+3:]
	end := strings.IndexAny(rest, "/?#")
	authority := rest
	if end >= 0 {
		authority = rest[:end]
	}
	if at := strings.LastIndex(authority, "@"); at >= 0 {
		userinfo = authority[:at]
		authority = authority[at+1:]
		hasUser = true
	}
	return scheme, authority, userinfo, hasUser
}

func validateURL(raw string) error {
	if hasControl(raw) {
		return errors.New("invalid url")
	}
	if strings.Contains(raw, LoomToken) {
		return fmt.Errorf("%s is only allowed in command and args", LoomToken)
	}
	if _, err := scanRefNames(raw, false); err != nil {
		return errors.New("invalid url reference")
	}
	startsRef := false
	if strings.HasPrefix(raw, "${") {
		if end := strings.IndexByte(raw, '}'); end > 0 {
			startsRef = true
			rest := raw[end+1:]
			if rest != "" && rest[0] != '/' && rest[0] != '?' && rest[0] != ':' {
				return errors.New("invalid url")
			}
		}
	}
	if !startsRef {
		scheme, host, _, _ := splitURL(raw)
		if scheme == "" || host == "" {
			return errors.New("missing or invalid url")
		}
		if scheme != "http" && scheme != "https" {
			return fmt.Errorf("unsupported url scheme %q", scheme)
		}
		if strings.ContainsAny(host, " \t") {
			return errors.New("invalid url")
		}
	}
	if idx := strings.Index(raw, "://"); idx > 0 {
		rest := raw[idx+3:]
		end := strings.IndexAny(rest, "/?#")
		authority := rest
		if end >= 0 {
			authority = rest[:end]
		}
		if at := strings.LastIndex(authority, "@"); at >= 0 {
			userinfo := authority[:at]
			for _, part := range strings.SplitN(userinfo, ":", 2) {
				if name, ok := RefName(part); ok && name == LoomRef {
					return fmt.Errorf("%s is only allowed in command and args", LoomToken)
				}
				if !isRef(part) {
					return errors.New("url credentials must be ${NAME} references")
				}
			}
		}
	}
	return nil
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7F {
			return true
		}
	}
	return false
}

// VarName derives the reference name of an imported value:
// <SERVER>_<KEY>, upper case, non-alphanumerics as underscores, never starting
// with a digit.
func VarName(server, key string) string {
	raw := strings.ToUpper(server + "_" + key)
	var b strings.Builder
	lastUnderscore := false
	for _, r := range raw {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastUnderscore = false
		case r == '_':
			if !lastUnderscore {
				b.WriteByte('_')
				lastUnderscore = true
			}
		default:
			if !lastUnderscore {
				b.WriteByte('_')
				lastUnderscore = true
			}
		}
	}
	value := strings.Trim(b.String(), "_")
	if value == "" {
		value = "MCP"
	}
	if value[0] >= '0' && value[0] <= '9' {
		value = "MCP_" + value
	}
	return value
}

// uniqueVar keeps the generated names distinct inside one server.
func uniqueVar(base string, used map[string]bool) string {
	name := base
	for i := 2; used[name]; i++ {
		name = fmt.Sprintf("%s_%d", base, i)
	}
	used[name] = true
	return name
}

// toReference converts one literal imported value into a ${NAME} reference.
func toReference(server, key, value string, used map[string]bool, vars *[]string) string {
	if IsRef(value) {
		return value
	}
	if match := envRef.FindStringSubmatch(value); match != nil {
		return "${" + match[1] + "}"
	}
	name := uniqueVar(VarName(server, key), used)
	*vars = append(*vars, name)
	return "${" + name + "}"
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
