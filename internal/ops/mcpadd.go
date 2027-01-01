package ops

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/loompath"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// WMCPVarClaudeEmpty warns that Claude Code reads a variable as empty in a
// remote server URL or headers.
const WMCPVarClaudeEmpty = "W_MCP_VAR_CLAUDE_EMPTY"

var claudeEmptyVars = map[string]bool{
	"ANTHROPIC_API_KEY":        true,
	"ANTHROPIC_AUTH_TOKEN":     true,
	"AWS_BEARER_TOKEN_BEDROCK": true,
	"HTTPS_PROXY":              true,
	"NPM_TOKEN":                true,
}

func safeMCPParam(value string) string {
	if strings.ContainsAny(value, "{\n\r") || mcp.ValueHasLiteralSecret(value) {
		return "?"
	}
	return value
}

// MCPAddOptions are the inputs of mcp :add.
type MCPAddOptions struct {
	Root               string
	Layer              string
	Name               string
	File               string
	Stdin              io.Reader
	Interactive        bool
	ChooseBlock        func([]mcp.BlockChoice) (int, error)
	ChooseServerOption func([]mcp.ServerJSONChoice) (int, error)
	AskOptional        func(mcp.OptionalQuestion) (bool, error)
	DryRun             bool
	MCP                MCPOptions
	URLPolicy          urlnorm.Policy
}

// MCPAddOmitted describes one omitted optional variable.
type MCPAddOmitted struct {
	Name    string
	Used    []string
	Secret  bool
	Choices []string
}

// MCPAddServer describes one added definition.
type MCPAddServer struct {
	Name             string
	Type             string
	Layer            string
	Path             string
	OtherLayers      []string
	Winner           string
	Disabled         bool
	CmdStripped      bool
	NameDerived      bool
	ChosenOption     string
	OmittedOptions   []string
	OmittedOptionals []MCPAddOmitted
	RepeatedArgs     []string
	Definition       []byte
	Def              mcp.Definition
}

// MCPAddVariable describes one variable used by the added definitions.
type MCPAddVariable struct {
	Name       string
	Used       []string
	Defined    bool
	Suggested  string
	FullHeader bool
	Secret     bool
	Choices    []string
	SetCommand string
}

// MCPAddResult is the result of mcp :add.
type MCPAddResult struct {
	Form          string
	SchemaVersion string
	SchemaAssumed bool
	DryRun        bool
	Servers       []MCPAddServer
	Variables     []MCPAddVariable
	NextCommand   string
	Warnings      []materialize.Warning
	GOOS          string
	HasAgents     bool
}

func mcpAddError(code, key string, params map[string]string) *failure.Error {
	return failure.New(code, key, params)
}

func readMCPAddFile(file string) ([]byte, error) {
	safe := safeMCPParam(file)
	info, err := os.Lstat(file)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, mcpAddError(failure.CodeMCPInput, "error.mcp.input.file_missing",
				map[string]string{"path": safe})
		}
		return nil, mcpAddError(failure.CodeMCPInput, "error.mcp.input.read", nil)
	}
	if !info.Mode().IsRegular() || linkfs.IsLink(info) {
		return nil, mcpAddError(failure.CodeMCPInput, "error.mcp.input.file_regular",
			map[string]string{"path": safe})
	}
	if info.Size() > mcp.MaxInputSize {
		return nil, mcpAddError(failure.CodeMCPInput, "error.mcp.input.too_large",
			map[string]string{"max": "1048576"})
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, mcpAddError(failure.CodeMCPInput, "error.mcp.input.read", nil)
	}
	return data, nil
}

func mcpLayerDirExists(loom, layer string) bool {
	if layer == loompath.Main {
		return true
	}
	if !isSafeMCPLayer(layer) {
		return false
	}
	_, err := os.Stat(loompath.File(loom, layer, "knowledge.json"))
	return err == nil
}

func isSafeMCPLayer(layer string) bool {
	if layer == "" || strings.ContainsAny(layer, `/\`) || layer == "." || layer == ".." {
		return false
	}
	return true
}

func mcpTargetRel(layer, name string) string {
	return "loom/" + loompath.RelFile(layer, "mcp", name+".json")
}

func mcpDir(loom, layer string) string {
	return loompath.File(loom, layer, "mcp")
}

func findCaseInsensitiveFile(dir, fileName string) (string, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), fileName) {
			return entry.Name(), true
		}
	}
	return "", false
}

func mcpOtherLayers(loom, layer, name string) []string {
	layers, err := knowledgeListDir(loom)
	if err != nil {
		return nil
	}
	var out []string
	for _, other := range layers {
		if other == layer {
			continue
		}
		if _, ok := findCaseInsensitiveFile(mcpDir(loom, other), name+".json"); ok {
			out = append(out, other)
		}
	}
	sort.Strings(out)
	return out
}

func nextMCPCommand(st format.State) string {
	if len(st.Agents) > 0 {
		return "trama project :link"
	}
	return "trama agent :add <agent>"
}

func bashSetCommand(name string) string {
	return "read -rsp '" + name + ": ' v && echo && printf 'export " + name + "=%q\\n' \"$v\" >> ~/.bashrc && export " +
		name + "=\"$v\" && unset v"
}

func powershellSetCommand(name string) string {
	return "$v = Read-Host '" + name + "'; [Environment]::SetEnvironmentVariable('" + name + "', $v, 'User'); $env:" +
		name + " = $v; Remove-Variable v"
}

func mcpVarSetCommand(goos, name string) string {
	if goos == "windows" {
		return powershellSetCommand(name)
	}
	return bashSetCommand(name)
}

func presentFunc(opts MCPOptions) func(string) bool {
	if opts.EnvPresent != nil {
		return opts.EnvPresent
	}
	return func(name string) bool {
		_, ok := os.LookupEnv(name)
		return ok
	}
}

func claudeEmptyWarnings(servers []ParsedServerPair, goos string) []materialize.Warning {
	var warnings []materialize.Warning
	seen := map[string]bool{}
	for _, item := range servers {
		def := item.Def
		if def.Type != mcp.TypeRemote {
			continue
		}
		used := map[string]bool{}
		if names, err := scanRemoteRefs(def.URL); err == nil {
			for _, name := range names {
				used[name] = true
			}
		}
		for _, value := range def.Headers {
			if names, err := scanHeaderOrURLRefs(value); err == nil {
				for _, name := range names {
					used[name] = true
				}
			}
		}
		var vars []string
		for name := range used {
			if claudeEmptyVars[name] {
				vars = append(vars, name)
			}
		}
		sort.Strings(vars)
		for _, name := range vars {
			key := def.Name + "\x00" + name
			if seen[key] {
				continue
			}
			seen[key] = true
			warnings = append(warnings, materialize.Warning{
				Code:   WMCPVarClaudeEmpty,
				Params: map[string]string{"name": def.Name, "var": name},
			})
		}
	}
	return warnings
}

// ParsedServerPair carries the final definition of a parsed server for
// warning computation.
type ParsedServerPair struct {
	Def mcp.Definition
}

func scanRemoteRefs(value string) ([]string, error) {
	var out []string
	for i := 0; i < len(value); {
		idx := strings.Index(value[i:], "${")
		if idx < 0 {
			break
		}
		start := i + idx
		j := start + 2
		if j >= len(value) || !(value[j] == '_' || (value[j] >= 'A' && value[j] <= 'Z')) {
			return out, nil
		}
		j++
		for j < len(value) && (value[j] == '_' || (value[j] >= 'A' && value[j] <= 'Z') || (value[j] >= '0' && value[j] <= '9')) {
			j++
		}
		if j >= len(value) || value[j] != '}' {
			return out, nil
		}
		name := value[start+2 : j]
		if name != mcp.LoomRef {
			out = append(out, name)
		}
		i = j + 1
	}
	return out, nil
}

func scanHeaderOrURLRefs(value string) ([]string, error) {
	return scanRemoteRefs(value)
}

// AddMCP parses the input and writes the canonical definitions.
func AddMCP(opts MCPAddOptions) (MCPAddResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return MCPAddResult{}, err
	}
	if err := migrate.EnsureNoPending(root); err != nil {
		return MCPAddResult{}, err
	}
	layer := opts.Layer
	if layer == "" {
		layer = loompath.Main
	}
	loom := filepath.Join(root, "loom")
	if !mcpLayerDirExists(loom, layer) {
		return MCPAddResult{}, knowledgeUnknown(safeMCPParam(layer), "")
	}

	var raw []byte
	if opts.File != "" {
		raw, err = readMCPAddFile(opts.File)
	} else {
		raw, err = mcp.ReadAllInput(opts.Stdin, opts.Interactive)
	}
	if err != nil {
		return MCPAddResult{}, err
	}
	prepared, err := mcp.PrepareInput(raw, opts.Interactive, opts.ChooseBlock)
	if err != nil {
		return MCPAddResult{}, err
	}

	existingDefs, _, err := loadMCP(root)
	if err != nil {
		return MCPAddResult{}, err
	}
	var existingVars []string
	for _, item := range existingDefs {
		existingVars = append(existingVars, item.Def.References()...)
	}
	parsed, err := mcp.ParseAdd(prepared, mcp.AddParseOptions{
		Name:               opts.Name,
		ExistingVars:       existingVars,
		Interactive:        opts.Interactive,
		ChooseServerOption: opts.ChooseServerOption,
		AskOptional:        opts.AskOptional,
	})
	if err != nil {
		return MCPAddResult{}, err
	}

	st, err := loadState(root)
	if err != nil {
		return MCPAddResult{}, err
	}
	disabledSet := map[string]bool{}
	for _, name := range st.MCPDisabled {
		disabledSet[name] = true
	}

	result := MCPAddResult{
		Form:          parsed.Form,
		SchemaVersion: parsed.SchemaVersion,
		SchemaAssumed: parsed.SchemaAssumed,
		DryRun:        opts.DryRun,
		NextCommand:   nextMCPCommand(st),
		GOOS:          opts.MCP.GOOS,
	}
	if result.GOOS == "" {
		result.GOOS = runtime.GOOS
	}
	if len(st.Agents) > 0 {
		result.HasAgents = true
	}

	dir := mcpDir(loom, layer)
	dirInfo, dirErr := os.Lstat(dir)
	if dirErr == nil {
		if linkfs.IsLink(dirInfo) || !dirInfo.IsDir() {
			return MCPAddResult{}, failure.New(failure.CodeGuardPath, "error.guard.path",
				map[string]string{"path": "loom/" + loompath.RelFile(layer, "mcp", "")})
		}
	} else if !os.IsNotExist(dirErr) {
		return MCPAddResult{}, failure.New(failure.CodeStoreRead, "error.store.read", map[string]string{"file": dir})
	}

	var toWrite []struct {
		path string
		data []byte
	}
	var serverPairs []ParsedServerPair
	for _, server := range parsed.Servers {
		targetName := server.Name + ".json"
		if existingName, ok := findCaseInsensitiveFile(dir, targetName); ok {
			return MCPAddResult{}, failure.New(failure.CodeMCPExists, "error.mcp.exists",
				map[string]string{"layer": layer, "name": safeMCPParam(server.Name),
					"path": safeMCPParam("loom/" + loompath.RelFile(layer, "mcp", existingName))})
		}
		data, err := mcp.Marshal(server.Def)
		if err != nil {
			return MCPAddResult{}, err
		}
		if _, err := mcp.Parse(data); err != nil {
			return MCPAddResult{}, mcpAddError(failure.CodeMCPField, "error.mcp.field.invalid",
				map[string]string{"server": safeMCPParam(server.Name), "field": "definition"})
		}
		if mcp.HasLiteralSecret(data) {
			return MCPAddResult{}, mcpAddError(failure.CodeMCPSecret, "error.mcp.secret",
				map[string]string{"server": safeMCPParam(server.Name), "field": "definition"})
		}
		other := mcpOtherLayers(loom, layer, server.Name)
		winner := layer
		if layer == loompath.Main && len(other) > 0 {
			winner = strings.Join(other, ", ")
		}
		var omitted []MCPAddOmitted
		for _, item := range server.OmittedOptionals {
			choices := append([]string(nil), item.Choices...)
			if item.Secret {
				choices = nil
			}
			omitted = append(omitted, MCPAddOmitted{
				Name: item.Name, Used: append([]string(nil), item.Used...),
				Secret: item.Secret, Choices: choices,
			})
		}
		entry := MCPAddServer{
			Name:             server.Name,
			Type:             server.Def.Type,
			Layer:            layer,
			Path:             mcpTargetRel(layer, server.Name),
			OtherLayers:      other,
			Winner:           winner,
			Disabled:         disabledSet[server.Name],
			CmdStripped:      server.CmdStripped,
			NameDerived:      server.NameDerived,
			ChosenOption:     server.ChosenOption,
			OmittedOptions:   append([]string(nil), server.OmittedOptions...),
			OmittedOptionals: omitted,
			RepeatedArgs:     append([]string(nil), server.RepeatedArgs...),
			Definition:       data,
			Def:              server.Def,
		}
		result.Servers = append(result.Servers, entry)
		serverPairs = append(serverPairs, ParsedServerPair{Def: server.Def})
		if !opts.DryRun {
			toWrite = append(toWrite, struct {
				path string
				data []byte
			}{filepath.Join(dir, targetName), data})
		}
	}

	// Variables are aggregated by name across the added servers.
	present := presentFunc(opts.MCP)
	type aggVar struct {
		name       string
		used       map[string]bool
		suggested  string
		fullHeader bool
		secret     bool
		choices    []string
	}
	vars := map[string]*aggVar{}
	multi := len(parsed.Servers) > 1
	for _, server := range parsed.Servers {
		for _, item := range server.Vars {
			current := vars[item.Name]
			if current == nil {
				current = &aggVar{name: item.Name, used: map[string]bool{}}
				vars[item.Name] = current
			}
			for _, where := range item.Used {
				label := where
				if multi {
					label = server.Name + ":" + where
				}
				current.used[label] = true
			}
			if current.suggested == "" && item.Suggested != "" {
				current.suggested = item.Suggested
			}
			if item.FullHeader {
				current.fullHeader = true
			}
			if item.Secret {
				current.secret = true
			}
			if len(current.choices) == 0 && len(item.Choices) > 0 {
				current.choices = append([]string(nil), item.Choices...)
			}
		}
	}
	names := make([]string, 0, len(vars))
	for name := range vars {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		item := vars[name]
		places := make([]string, 0, len(item.used))
		for place := range item.used {
			places = append(places, place)
		}
		sort.Strings(places)
		entry := MCPAddVariable{
			Name:       name,
			Used:       places,
			Defined:    present(name),
			Suggested:  item.suggested,
			FullHeader: item.fullHeader,
			Secret:     item.secret,
			Choices:    item.choices,
		}
		if !entry.Defined {
			entry.SetCommand = mcpVarSetCommand(result.GOOS, name)
		}
		result.Variables = append(result.Variables, entry)
	}

	warnings := claudeEmptyWarnings(serverPairs, result.GOOS)
	result.Warnings = warnings

	if opts.DryRun {
		return result, nil
	}
	if len(toWrite) > 0 {
		if _, err := os.Lstat(dir); os.IsNotExist(err) {
			if err := os.Mkdir(dir, 0o755); err != nil {
				return result, failure.New(failure.CodeStoreWrite, "error.store.write",
					map[string]string{"file": mcpTargetRel(layer, parsed.Servers[0].Name)})
			}
		}
		var created []string
		fail := func(err error) (MCPAddResult, error) {
			for _, file := range created {
				_ = os.Remove(file)
			}
			return result, err
		}
		for i, item := range toWrite {
			f, err := os.OpenFile(item.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if err != nil {
				if os.IsExist(err) {
					return fail(failure.New(failure.CodeMCPExists, "error.mcp.exists",
						map[string]string{"layer": layer, "name": safeMCPParam(parsed.Servers[i].Name),
							"path": safeMCPParam(mcpTargetRel(layer, parsed.Servers[i].Name))}))
				}
				return fail(failure.New(failure.CodeStoreWrite, "error.store.write",
					map[string]string{"file": safeMCPParam(item.path)}))
			}
			created = append(created, item.path)
			if _, err := f.Write(item.data); err != nil {
				_ = f.Close()
				return fail(failure.New(failure.CodeStoreWrite, "error.store.write",
					map[string]string{"file": safeMCPParam(item.path)}))
			}
			if err := f.Sync(); err != nil {
				_ = f.Close()
				return fail(failure.New(failure.CodeStoreWrite, "error.store.write",
					map[string]string{"file": safeMCPParam(item.path)}))
			}
			if err := f.Close(); err != nil {
				return fail(failure.New(failure.CodeStoreWrite, "error.store.write",
					map[string]string{"file": safeMCPParam(item.path)}))
			}
		}
	}
	return result, nil
}

// MCPShowOptions are the inputs of mcp :show.
type MCPShowOptions struct {
	Root      string
	Name      string
	MCP       MCPOptions
	URLPolicy urlnorm.Policy
}

// MCPShowVariable reports whether a referenced variable is defined.
type MCPShowVariable struct {
	Name    string
	Defined bool
}

// MCPShowEntry is one layer that holds the requested server.
type MCPShowEntry struct {
	Layer           string
	Path            string
	Valid           bool
	Reason          string
	Definition      mcp.Definition
	DefinitionBytes []byte
	Systems         []string
	Repos           []string
	Trusted         bool
	Disabled        bool
	Variables       []MCPShowVariable
	Claude          []byte
	OpenCode        []byte
}

// MCPShowResult is the result of mcp :show.
type MCPShowResult struct {
	Name    string
	Entries []MCPShowEntry
}

// ShowMCP describes a server in every layer that holds it, masking secrets.
func ShowMCP(opts MCPShowOptions) (MCPShowResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return MCPShowResult{}, err
	}
	if err := migrate.EnsureNoPending(root); err != nil {
		return MCPShowResult{}, err
	}
	if !formatSafeMCPServerName(opts.Name) {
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
	layers, err := knowledgeListDir(loom)
	if err != nil {
		return MCPShowResult{}, err
	}
	disabledSet := map[string]bool{}
	for _, name := range st.MCPDisabled {
		disabledSet[name] = true
	}
	present := presentFunc(opts.MCP)
	goos := opts.MCP.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}

	result := MCPShowResult{Name: opts.Name}
	for _, layer := range layers {
		dir := mcpDir(loom, layer)
		dirInfo, err := os.Lstat(dir)
		if err != nil || linkfs.IsLink(dirInfo) || !dirInfo.IsDir() {
			continue
		}
		target := filepath.Join(dir, opts.Name+".json")
		info, err := os.Lstat(target)
		if err != nil {
			continue
		}
		rel := "loom/" + loompath.RelFile(layer, "mcp", opts.Name+".json")
		entry := MCPShowEntry{
			Layer:     layer,
			Path:      rel,
			Systems:   []string{},
			Repos:     []string{},
			Variables: []MCPShowVariable{},
		}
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
		def, err := mcp.Parse(data)
		if err != nil {
			entry.Reason = mcp.MaskReason(err.Error())
			result.Entries = append(result.Entries, entry)
			continue
		}
		def.Name = opts.Name
		entry.Valid = true
		masked := mcp.MaskDefinition(def)
		masked.Name = opts.Name
		maskedBytes, err := mcp.Marshal(masked)
		if err != nil {
			entry.Valid = false
			entry.Reason = "invalid definition"
			result.Entries = append(result.Entries, entry)
			continue
		}
		entry.Definition = masked
		entry.DefinitionBytes = maskedBytes
		if len(def.OS) > 0 {
			entry.Systems = append(entry.Systems, def.OS...)
		}
		for _, repo := range manifest.Repos {
			if layer == loompath.Main || repo.KnowledgeName() == layer {
				entry.Repos = append(entry.Repos, repo.Name)
			}
		}
		sort.Strings(entry.Repos)
		entry.Trusted = def.Type != mcp.TypeLocal || st.MCPTrust[def.Name] == mcp.TrustHash(def)
		entry.Disabled = disabledSet[def.Name]
		for _, name := range def.References() {
			entry.Variables = append(entry.Variables, MCPShowVariable{Name: name, Defined: present(name)})
		}
		renderDef := mcp.ResolveLoom(masked, filepath.Join(root, "loom"))
		claude, err := mcp.RenderClaude([]mcp.Definition{renderDef}, mcp.Options{GOOS: goos, LookPath: opts.MCP.LookPath})
		if err != nil {
			entry.Valid = false
			entry.Reason = "translation failed"
			entry.Claude, entry.OpenCode = nil, nil
		} else {
			entry.Claude = claude
			open, err := mcp.RenderOpenCode([]mcp.Definition{renderDef}, mcp.Options{OpenCodeMajor: opts.MCP.OpenCodeMajor})
			if err != nil {
				entry.Valid = false
				entry.Reason = "translation failed"
				entry.Claude, entry.OpenCode = nil, nil
			} else {
				entry.OpenCode = open
			}
		}
		result.Entries = append(result.Entries, entry)
	}
	if len(result.Entries) == 0 {
		return MCPShowResult{}, mcpUnknown(safeMCPParam(opts.Name))
	}
	return result, nil
}

func formatSafeMCPServerName(name string) bool {
	return format.SafeName(name)
}

// MCPRemoveOptions are the inputs of mcp :remove.
type MCPRemoveOptions struct {
	Root      string
	Name      string
	Layer     string
	HasLayer  bool
	Confirm   func(path string) (bool, error)
	URLPolicy urlnorm.Policy
}

// MCPRemoveResult is the result of mcp :remove.
type MCPRemoveResult struct {
	Name      string
	Layer     string
	Path      string
	Removed   bool
	Cancelled bool
}

// RemoveMCP removes one canonical definition after confirmation.
func RemoveMCP(opts MCPRemoveOptions) (MCPRemoveResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return MCPRemoveResult{}, err
	}
	if err := migrate.EnsureNoPending(root); err != nil {
		return MCPRemoveResult{}, err
	}
	if !formatSafeMCPServerName(opts.Name) {
		return MCPRemoveResult{}, mcpUnknown(safeMCPParam(opts.Name))
	}
	loom := filepath.Join(root, "loom")
	var candidates []string
	if opts.HasLayer {
		if !mcpLayerDirExists(loom, opts.Layer) {
			return MCPRemoveResult{}, knowledgeUnknown(safeMCPParam(opts.Layer), "")
		}
		dir := mcpDir(loom, opts.Layer)
		if dirInfo, err := os.Lstat(dir); err == nil {
			if linkfs.IsLink(dirInfo) || !dirInfo.IsDir() {
				return MCPRemoveResult{}, failure.New(failure.CodeGuardPath, "error.guard.path",
					map[string]string{"path": safeMCPParam("loom/" + loompath.RelFile(opts.Layer, "mcp", ""))})
			}
		}
		target := filepath.Join(dir, opts.Name+".json")
		if _, err := os.Lstat(target); err != nil {
			return MCPRemoveResult{}, mcpUnknown(safeMCPParam(opts.Name))
		}
		candidates = []string{opts.Layer}
	} else {
		layers, err := knowledgeListDir(loom)
		if err != nil {
			return MCPRemoveResult{}, err
		}
		for _, layer := range layers {
			dir := mcpDir(loom, layer)
			dirInfo, err := os.Lstat(dir)
			if err != nil || linkfs.IsLink(dirInfo) || !dirInfo.IsDir() {
				continue
			}
			target := filepath.Join(dir, opts.Name+".json")
			if _, err := os.Lstat(target); err == nil {
				candidates = append(candidates, layer)
			}
		}
		if len(candidates) == 0 {
			return MCPRemoveResult{}, mcpUnknown(safeMCPParam(opts.Name))
		}
		if len(candidates) > 1 {
			return MCPRemoveResult{}, failure.New(failure.CodeMCPAmbiguous, "error.mcp.ambiguous",
				map[string]string{"name": safeMCPParam(opts.Name), "layers": strings.Join(candidates, ", ")})
		}
	}
	layer := candidates[0]
	dir := mcpDir(loom, layer)
	dirInfo, err := os.Lstat(dir)
	if err == nil {
		if linkfs.IsLink(dirInfo) || !dirInfo.IsDir() {
			return MCPRemoveResult{}, failure.New(failure.CodeGuardPath, "error.guard.path",
				map[string]string{"path": safeMCPParam("loom/" + loompath.RelFile(layer, "mcp", ""))})
		}
	}
	target := filepath.Join(dir, opts.Name+".json")
	rel := mcpTargetRel(layer, opts.Name)
	info, err := os.Lstat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return MCPRemoveResult{}, mcpUnknown(safeMCPParam(opts.Name))
		}
		return MCPRemoveResult{}, failure.New(failure.CodeStoreRead, "error.store.read",
			map[string]string{"file": safeMCPParam(rel)})
	}
	if linkfs.IsLink(info) || !info.Mode().IsRegular() {
		return MCPRemoveResult{}, failure.New(failure.CodeMCPNotRegular, "error.mcp.remove_not_regular",
			map[string]string{"path": safeMCPParam(rel)})
	}
	result := MCPRemoveResult{Name: opts.Name, Layer: layer, Path: rel}
	if opts.Confirm == nil {
		return result, failure.New(failure.CodeCLIInvalidValue, "error.mcp.confirm", nil)
	}
	ok, err := opts.Confirm(rel)
	if err != nil {
		return result, err
	}
	if !ok {
		result.Cancelled = true
		return result, nil
	}
	if err := os.Remove(target); err != nil {
		return result, failure.New(failure.CodeStoreWrite, "error.store.write",
			map[string]string{"file": safeMCPParam(rel)})
	}
	result.Removed = true
	return result, nil
}
