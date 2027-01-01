package ops

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/loompath"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// MCPShowOptions are the inputs of mcp :show.
type MCPShowOptions struct {
	Root string
	Name string
	// Layer filters one knowledge layer; empty means every layer. --main is
	// the "main" layer.
	Layer string
	// Reveal shows variable values and removes the *** mask from the shown
	// definition and translations. The CLI rejects it with --json or without a
	// real terminal.
	Reveal    bool
	MCP       MCPOptions
	URLPolicy urlnorm.Policy
}

// MCPShowVariable reports whether a referenced variable is defined, whether it
// has a non-empty value, its fixed status label and, only with Reveal, the
// value itself.
type MCPShowVariable struct {
	Name    string
	Defined bool
	Set     bool
	State   string
	Value   string
}

// MCPShowEntry is one server in one layer.
type MCPShowEntry struct {
	Name              string
	Layer             string
	Path              string
	Valid             bool
	Reason            string
	Definition        mcp.Definition
	DefinitionBytes   []byte
	DisplayDefinition []byte
	Systems           []string
	Repos             []string
	Trusted           bool
	Disabled          bool
	Variables         []MCPShowVariable
	Claude            []byte
	OpenCode          []byte
	DisplayClaude     []byte
	DisplayOpenCode   []byte
}

// MCPShowResult is the result of mcp :show.
type MCPShowResult struct {
	Name    string
	Entries []MCPShowEntry
}

// mcpShowValueFunc resolves the variable lookup of mcp :show. EnvValue wins;
// otherwise an injected EnvPresent yields presence with an empty value; else
// os.LookupEnv.
func mcpShowValueFunc(opts MCPOptions) func(string) (string, bool) {
	if opts.EnvValue != nil {
		return opts.EnvValue
	}
	if opts.EnvPresent != nil {
		present := opts.EnvPresent
		return func(name string) (string, bool) {
			return "", present(name)
		}
	}
	return os.LookupEnv
}

// mcpVarState returns the fixed, untranslated status label of a variable.
func mcpVarState(defined, set bool) string {
	switch {
	case defined && set:
		return "[DEFINED - SET]"
	case defined:
		return "[DEFINED - UNSET]"
	default:
		return "[UNDEFINED - UNSET]"
	}
}

// ShowMCP describes one server in every layer that holds it, or every server of
// every layer grouped by layer when Name is empty. It masks secrets by default
// and never writes.
func ShowMCP(opts MCPShowOptions) (MCPShowResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return MCPShowResult{}, err
	}
	if err := migrate.EnsureNoPending(root); err != nil {
		return MCPShowResult{}, err
	}
	if opts.Name != "" && !formatSafeMCPServerName(opts.Name) {
		return MCPShowResult{}, mcpUnknown(safeMCPParam(opts.Name))
	}
	loom := filepath.Join(root, "loom")
	manifest, err := readLoom(loom, opts.URLPolicy)
	if err != nil {
		return MCPShowResult{}, err
	}
	st, err := loadState(root)
	if err != nil {
		return MCPShowResult{}, err
	}
	if opts.Layer != "" && !mcpLayerDirExists(loom, opts.Layer) {
		return MCPShowResult{}, mcpShowKnowledgeUnknown(safeMCPParam(opts.Layer))
	}
	var layers []string
	if opts.Layer != "" {
		layers = []string{opts.Layer}
	} else {
		layers, err = knowledgeListDir(loom)
		if err != nil {
			return MCPShowResult{}, err
		}
	}
	disabledSet := map[string]bool{}
	for _, name := range st.MCPDisabled {
		disabledSet[name] = true
	}
	valueFn := mcpShowValueFunc(opts.MCP)
	goos := opts.MCP.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	reposForLayer := func(layer string) []string {
		var repos []string
		for _, repo := range manifest.Repos {
			if layer == loompath.Main || repo.KnowledgeName() == layer {
				repos = append(repos, repo.Name)
			}
		}
		sort.Strings(repos)
		return repos
	}

	result := MCPShowResult{Name: opts.Name}
	for _, layer := range layers {
		dir := mcpDir(loom, layer)
		dirInfo, err := os.Lstat(dir)
		if err != nil || linkfs.IsLink(dirInfo) || !dirInfo.IsDir() {
			continue
		}
		if opts.Name != "" {
			target := filepath.Join(dir, opts.Name+".json")
			info, err := os.Lstat(target)
			if err != nil {
				continue
			}
			rel := "loom/" + loompath.RelFile(layer, "mcp", opts.Name+".json")
			entry := newMCPShowEntry(opts.Name, layer, rel)
			if linkfs.IsLink(info) || !info.Mode().IsRegular() {
				entry.Reason = "not a regular file"
				result.Entries = append(result.Entries, entry)
				continue
			}
			data, err := os.ReadFile(target)
			if err != nil {
				entry.Reason = "unreadable file"
				result.Entries = append(result.Entries, entry)
				continue
			}
			def, err := mcp.ParseNamed(target, data)
			if err != nil {
				if failure.Is(err, failure.CodeFormatNewer) {
					return MCPShowResult{}, err
				}
				entry.Reason = mcp.MaskReason(err.Error())
				result.Entries = append(result.Entries, entry)
				continue
			}
			def.Name = opts.Name
			built := buildMCPShowEntry(opts, loom, entry, def, reposForLayer(layer),
				st.MCPTrust[def.Name] == mcp.TrustHash(def), disabledSet[def.Name], valueFn, goos)
			result.Entries = append(result.Entries, built)
			continue
		}

		dirEntries, err := os.ReadDir(dir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return MCPShowResult{}, err
		}
		var entries []MCPShowEntry
		for _, item := range dirEntries {
			if !strings.EqualFold(path.Ext(item.Name()), ".json") {
				continue
			}
			base := strings.TrimSuffix(item.Name(), path.Ext(item.Name()))
			rel := "loom/" + loompath.RelFile(layer, "mcp", item.Name())
			entry := newMCPShowEntry(base, layer, rel)
			if !formatSafeMCPServerName(base) {
				entry.Reason = "invalid server name"
				entries = append(entries, entry)
				continue
			}
			info, err := os.Lstat(filepath.Join(dir, item.Name()))
			if err != nil {
				entry.Reason = "unreadable file"
				entries = append(entries, entry)
				continue
			}
			if linkfs.IsLink(info) || !info.Mode().IsRegular() {
				entry.Reason = "not a regular file"
				entries = append(entries, entry)
				continue
			}
			target := filepath.Join(dir, item.Name())
			data, err := os.ReadFile(target)
			if err != nil {
				entry.Reason = "unreadable file"
				entries = append(entries, entry)
				continue
			}
			def, err := mcp.ParseNamed(target, data)
			if err != nil {
				if failure.Is(err, failure.CodeFormatNewer) {
					return MCPShowResult{}, err
				}
				entry.Reason = mcp.MaskReason(err.Error())
				entries = append(entries, entry)
				continue
			}
			def.Name = base
			built := buildMCPShowEntry(opts, loom, entry, def, reposForLayer(layer),
				st.MCPTrust[def.Name] == mcp.TrustHash(def), disabledSet[def.Name], valueFn, goos)
			entries = append(entries, built)
		}
		sort.SliceStable(entries, func(i, j int) bool {
			if entries[i].Name != entries[j].Name {
				return entries[i].Name < entries[j].Name
			}
			return entries[i].Path < entries[j].Path
		})
		result.Entries = append(result.Entries, entries...)
	}
	if opts.Name != "" && len(result.Entries) == 0 {
		return MCPShowResult{}, mcpUnknown(safeMCPParam(opts.Name))
	}
	return result, nil
}

func newMCPShowEntry(name, layer, rel string) MCPShowEntry {
	return MCPShowEntry{
		Name:      name,
		Layer:     layer,
		Path:      rel,
		Systems:   []string{},
		Repos:     []string{},
		Variables: []MCPShowVariable{},
	}
}

func buildMCPShowEntry(opts MCPShowOptions, loom string, entry MCPShowEntry,
	def mcp.Definition, repos []string, trusted, disabled bool,
	valueFn func(string) (string, bool), goos string) MCPShowEntry {
	entry.Definition = mcp.MaskDefinition(def)
	entry.Definition.Name = def.Name
	definitionBytes, err := mcp.Marshal(entry.Definition)
	if err != nil {
		entry.Valid = false
		entry.Reason = "invalid definition"
		return entry
	}
	entry.DefinitionBytes = definitionBytes
	entry.Valid = true
	entry.Systems = append(entry.Systems, def.OS...)
	if len(entry.Systems) == 0 {
		entry.Systems = []string{}
	}
	entry.Repos = append(entry.Repos, repos...)
	if len(entry.Repos) == 0 {
		entry.Repos = []string{}
	}
	entry.Trusted = trusted
	entry.Disabled = disabled

	refs := def.References()
	replace := make(map[string]string, len(refs))
	for _, name := range refs {
		value, defined := valueFn(name)
		set := defined && value != ""
		state := mcpVarState(defined, set)
		variable := MCPShowVariable{Name: name, Defined: defined, Set: set, State: state}
		if opts.Reveal {
			variable.Value = value
		}
		entry.Variables = append(entry.Variables, variable)
		if opts.Reveal && set {
			replace[name] = value
		} else {
			replace[name] = name + " " + state
		}
	}

	shown := def
	if !opts.Reveal {
		shown = entry.Definition
	}
	shown = replaceMCPDefinitionRefs(shown, replace)
	displayDefinition, err := marshalMCPDefinitionDisplay(shown)
	if err != nil {
		entry.Valid = false
		entry.Reason = "invalid definition"
		return entry
	}
	entry.DisplayDefinition = displayDefinition

	if opts.Name == "" {
		return entry
	}

	failTranslation := func() MCPShowEntry {
		entry.Valid = false
		entry.Reason = "translation failed"
		entry.Claude, entry.OpenCode = nil, nil
		entry.DisplayClaude, entry.DisplayOpenCode = nil, nil
		return entry
	}
	maskedRender := mcp.ResolveLoom(entry.Definition, loom)
	claude, err := mcp.RenderClaude([]mcp.Definition{maskedRender}, mcp.Options{GOOS: goos, LookPath: opts.MCP.LookPath})
	if err != nil {
		return failTranslation()
	}
	openCode, err := mcp.RenderOpenCode([]mcp.Definition{maskedRender}, mcp.Options{OpenCodeMajor: opts.MCP.OpenCodeMajor})
	if err != nil {
		return failTranslation()
	}
	entry.Claude, entry.OpenCode = claude, openCode
	displayClaude, err := reencodeMCPDisplay(claude, true)
	if err != nil {
		return failTranslation()
	}
	displayOpenCode, err := reencodeMCPDisplay(openCode, true)
	if err != nil {
		return failTranslation()
	}
	if !opts.Reveal {
		entry.DisplayClaude, entry.DisplayOpenCode = displayClaude, displayOpenCode
		return entry
	}

	// Revealed translations come from the unmasked definition but keep
	// references: values and state labels never replace them.
	revealedRender := mcp.ResolveLoom(def, loom)
	revealedClaude, err := mcp.RenderClaude([]mcp.Definition{revealedRender}, mcp.Options{GOOS: goos, LookPath: opts.MCP.LookPath})
	if err != nil {
		return failTranslation()
	}
	revealedOpenCode, err := mcp.RenderOpenCode([]mcp.Definition{revealedRender}, mcp.Options{OpenCodeMajor: opts.MCP.OpenCodeMajor})
	if err != nil {
		return failTranslation()
	}
	displayClaude, err = reencodeMCPDisplay(revealedClaude, true)
	if err != nil {
		return failTranslation()
	}
	displayOpenCode, err = reencodeMCPDisplay(revealedOpenCode, true)
	if err != nil {
		return failTranslation()
	}
	entry.DisplayClaude, entry.DisplayOpenCode = displayClaude, displayOpenCode
	return entry
}

// mcpShowKnowledgeUnknown reports an unknown layer filter of mcp :show without
// naming a repository.
func mcpShowKnowledgeUnknown(name string) *failure.Error {
	return failure.New(failure.CodeKnowledgeUnknown, "error.knowledge.missing",
		map[string]string{"knowledge": name})
}

func isMCPRefStart(r byte) bool {
	return r == '_' || (r >= 'A' && r <= 'Z')
}

func isMCPRefChar(r byte) bool {
	return isMCPRefStart(r) || (r >= '0' && r <= '9')
}

// replaceRefsString replaces ${NAME} references in one pass. Inserted values
// are never scanned again.
func replaceRefsString(value string, replace func(string) (string, bool)) string {
	if !strings.Contains(value, "${") {
		return value
	}
	var b strings.Builder
	for i := 0; i < len(value); {
		idx := strings.Index(value[i:], "${")
		if idx < 0 {
			b.WriteString(value[i:])
			break
		}
		start := i + idx
		b.WriteString(value[i:start])
		j := start + 2
		if j < len(value) && isMCPRefStart(value[j]) {
			k := j + 1
			for k < len(value) && isMCPRefChar(value[k]) {
				k++
			}
			if k < len(value) && value[k] == '}' {
				name := value[j:k]
				if replacement, ok := replace(name); ok {
					b.WriteString(replacement)
				} else {
					b.WriteString(value[start : k+1])
				}
				i = k + 1
				continue
			}
		}
		b.WriteString("${")
		i = start + 2
	}
	return b.String()
}

func replaceMCPDefinitionRefs(d mcp.Definition, replace map[string]string) mcp.Definition {
	fn := func(name string) (string, bool) {
		value, ok := replace[name]
		return value, ok
	}
	out := d
	out.Command = replaceRefsString(d.Command, fn)
	if d.Args != nil {
		out.Args = make([]string, len(d.Args))
		for i, arg := range d.Args {
			out.Args[i] = replaceRefsString(arg, fn)
		}
	}
	if d.Env != nil {
		out.Env = make(map[string]string, len(d.Env))
		for key, value := range d.Env {
			out.Env[replaceRefsString(key, fn)] = replaceRefsString(value, fn)
		}
	}
	out.URL = replaceRefsString(d.URL, fn)
	if d.Headers != nil {
		out.Headers = make(map[string]string, len(d.Headers))
		for key, value := range d.Headers {
			out.Headers[replaceRefsString(key, fn)] = replaceRefsString(value, fn)
		}
	}
	if len(d.OAuth) > 0 {
		out.OAuth = replaceRefsRaw(d.OAuth, fn)
	}
	if d.Claude != nil {
		out.Claude = make(map[string]json.RawMessage, len(d.Claude))
		for key, raw := range d.Claude {
			out.Claude[key] = replaceRefsRaw(raw, fn)
		}
	}
	if d.OpenCode != nil {
		out.OpenCode = make(map[string]json.RawMessage, len(d.OpenCode))
		for key, raw := range d.OpenCode {
			out.OpenCode[key] = replaceRefsRaw(raw, fn)
		}
	}
	return out
}

func replaceRefsRaw(raw json.RawMessage, replace func(string) (string, bool)) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return raw
	}
	value = replaceRefsJSONValue(value, replace)
	data, err := marshalJSONNoHTML(value)
	if err != nil {
		return raw
	}
	return json.RawMessage(data)
}

func replaceRefsJSONValue(value any, replace func(string) (string, bool)) any {
	switch typed := value.(type) {
	case string:
		return replaceRefsString(typed, replace)
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			out[replaceRefsString(key, replace)] = replaceRefsJSONValue(item, replace)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = replaceRefsJSONValue(item, replace)
		}
		return out
	default:
		return value
	}
}

func marshalJSONNoHTML(value any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func marshalMCPDefinitionDisplay(d mcp.Definition) ([]byte, error) {
	d.Format = mcp.SupportedFormat
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	data := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	data = escapeJSONFormatChars(data)
	return append(data, '\n'), nil
}

// reencodeMCPDisplay re-encodes rendered JSON without HTML escaping and
// escapes control and format characters as JSON escapes.
func reencodeMCPDisplay(raw []byte, indent bool) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if indent {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	data := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	data = escapeJSONFormatChars(data)
	return append(data, '\n'), nil
}

// escapeJSONFormatChars turns raw Cc and Cf characters inside JSON strings into
// JSON escapes so they never reach the terminal and the JSON stays valid.
func escapeJSONFormatChars(data []byte) []byte {
	var b bytes.Buffer
	inString := false
	for i := 0; i < len(data); {
		c := data[i]
		if !inString {
			b.WriteByte(c)
			if c == '"' {
				inString = true
			}
			i++
			continue
		}
		if c == '"' {
			inString = false
			b.WriteByte(c)
			i++
			continue
		}
		if c == '\\' {
			b.WriteByte(c)
			i++
			if i >= len(data) {
				break
			}
			if data[i] == 'u' && i+4 < len(data) {
				b.Write(data[i : i+5])
				i += 5
				continue
			}
			b.WriteByte(data[i])
			i++
			continue
		}
		r, size := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && size == 1 {
			b.WriteString(`\ufffd`)
			i++
			continue
		}
		if unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) {
			writeJSONEscape(&b, r)
			i += size
			continue
		}
		b.Write(data[i : i+size])
		i += size
	}
	return b.Bytes()
}

func writeJSONEscape(b *bytes.Buffer, r rune) {
	switch r {
	case '\n':
		b.WriteString(`\n`)
	case '\r':
		b.WriteString(`\r`)
	case '\t':
		b.WriteString(`\t`)
	case '\b':
		b.WriteString(`\b`)
	case '\f':
		b.WriteString(`\f`)
	default:
		if r <= 0xFFFF {
			fmt.Fprintf(b, `\u%04x`, r)
			return
		}
		r -= 0x10000
		hi := 0xD800 + (r >> 10)
		lo := 0xDC00 + (r & 0x3FF)
		fmt.Fprintf(b, `\u%04x\u%04x`, hi, lo)
	}
}
