package ops

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formaterr"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/loompath"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// MCP warning and doctor finding codes of SPEC §17.
const (
	WMCPInvalid           = "W_MCP_INVALID"
	WMCPMigrationPending  = "W_MCP_MIGRATION_PENDING"
	WMCPUntrusted         = "W_MCP_UNTRUSTED"
	WMCPVarMissing        = "W_MCP_VAR_MISSING"
	WMCPVarChars          = "W_MCP_VAR_CHARS"
	WMCPExeMissing        = "W_MCP_EXE_MISSING"
	WMCPOptionUnsupported = "W_MCP_OPTION_UNSUPPORTED"
	WMCPArgsRef           = "W_MCP_ARGS_REF"
	WMCPSecret            = "W_MCP_SECRET"
	DoctorMCPInvalid      = "mcp.invalid"
	DoctorMCPRestart      = "mcp.restart"
)

// MCPOptions are the decisions the caller injects: the trust prompt, the
// OpenCode layout detection, variable presence and Windows command resolution.
type MCPOptions struct {
	Confirm       mcp.Confirmer
	OpenCodeMajor int
	GOOS          string
	// Shell is the login shell path (SHELL); empty means Bash. Windows always
	// uses PowerShell.
	Shell    string
	LookPath func(string) (string, error)
	// EnvPresent checks only whether a variable is defined. Nil uses
	// os.LookupEnv.
	EnvPresent func(string) bool
	// EnvValue reads a variable's value and whether it exists. It is only used
	// by mcp :show to know whether the variable is empty and, with Reveal, to
	// show it. When nil and EnvPresent is injected, defined comes from
	// EnvPresent and the value is empty; otherwise os.LookupEnv is used.
	EnvValue func(string) (string, bool)
}

type mcpAgent struct {
	Name  string
	Mode  string
	Repos []string
}

type mcpPlan struct {
	Project []mcp.Definition
	ByRepo  map[string][]mcp.Definition
}

func (p mcpPlan) selection(agent mcpAgent, repo string, opts MCPOptions) materialize.MCPSelection {
	defs := p.Project
	if agent.Mode != "project" {
		defs = p.ByRepo[repo]
	}
	return materialize.MCPSelection{
		Definitions:   defs,
		OpenCodeMajor: opts.OpenCodeMajor,
		GOOS:          opts.GOOS,
		LookPath:      opts.LookPath,
	}
}

// layeredDefinition is one canonical server with the knowledge that holds it.
type layeredDefinition struct {
	Layer  string
	Def    mcp.Definition
	Secret bool
}

// loadMCP reads every canonical definition of every knowledge layer. A broken
// file becomes a warning and never fails the caller.
func loadMCP(root string) ([]layeredDefinition, []materialize.Warning, error) {
	loom := filepath.Join(root, "loom")
	names, err := knowledgeListDir(loom)
	if err != nil {
		return nil, nil, err
	}
	var defs []layeredDefinition
	var warnings []materialize.Warning
	for _, name := range names {
		found, invalid, err := mcp.LoadEntries(loompath.File(loom, name, "mcp"))
		if err != nil {
			return nil, nil, err
		}
		for _, item := range invalid {
			code := WMCPInvalid
			params := map[string]string{"name": item.Name, "reason": item.Reason}
			if item.File != "" {
				params["path"] = "loom/" + loompath.RelFile(name, "mcp", item.File)
			}
			if item.MigrationPending {
				code = WMCPMigrationPending
				params = map[string]string{"name": item.Name}
			}
			warnings = append(warnings, materialize.Warning{Code: code, Params: params})
		}
		for _, entry := range found {
			def := entry.Def
			secret := true
			if marshalled, err := mcp.Marshal(def); err == nil {
				secret = mcp.HasLiteralSecret(entry.Data) || mcp.HasLiteralSecret(marshalled)
			}
			rel := "loom/" + loompath.RelFile(name, "mcp", entry.File)
			if secret {
				warnings = append(warnings, materialize.Warning{Code: WMCPSecret,
					Params: map[string]string{"name": def.Name, "path": rel}})
			}
			defs = append(defs, layeredDefinition{Layer: name, Def: def, Secret: secret})
		}
	}
	return defs, warnings, nil
}

// effectiveMCP returns the servers that reach one destination: main first and
// the repository layer last, so an added layer wins a name clash.
func effectiveMCP(layers []layeredDefinition, layer string) map[string]layeredDefinition {
	out := map[string]layeredDefinition{}
	for _, item := range layers {
		if item.Layer == loompath.Main {
			out[item.Def.Name] = item
		}
	}
	if layer != loompath.Main {
		for _, item := range layers {
			if item.Layer == layer {
				out[item.Def.Name] = item
			}
		}
	}
	return out
}

func usableDefinitions(layered map[string]layeredDefinition) map[string]mcp.Definition {
	out := make(map[string]mcp.Definition, len(layered))
	for name, item := range layered {
		if item.Secret {
			continue
		}
		out[name] = item.Def
	}
	return out
}

// buildMCPPlan applies selection, personal opt-out and trust. Trust is stored
// in state before the caller saves it. A local server without an injected
// confirmer is not trusted and is reported, never materialized.
func buildMCPPlan(root string, st *format.State, manifest format.Manifest, agents []mcpAgent, opts MCPOptions) (mcpPlan, []materialize.Warning, error) {
	layers, warnings, err := loadMCP(root)
	if err != nil {
		return mcpPlan{}, warnings, err
	}
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	var usable []layeredDefinition
	for _, item := range layers {
		if item.Def.AppliesToOS(goos) {
			usable = append(usable, item)
		}
	}

	repoLayer := map[string]string{}
	for _, repo := range manifest.Repos {
		repoLayer[repo.Name] = repo.KnowledgeName()
	}
	mainDefs := usableDefinitions(effectiveMCP(usable, loompath.Main))
	byRepoDefs := map[string]map[string]mcp.Definition{}
	for _, repo := range manifest.Repos {
		byRepoDefs[repo.Name] = usableDefinitions(effectiveMCP(usable, repoLayer[repo.Name]))
	}

	disabled := make(map[string]bool, len(st.MCPDisabled))
	for _, name := range st.MCPDisabled {
		disabled[name] = true
	}

	reaches := func(def mcp.Definition) bool {
		for _, agent := range agents {
			if agent.Mode == "project" {
				if _, ok := mainDefs[def.Name]; ok {
					return true
				}
				continue
			}
			for _, repo := range agent.Repos {
				if current, ok := byRepoDefs[repo][def.Name]; ok && current.Name == def.Name {
					return true
				}
			}
		}
		return false
	}

	var untrusted []string
	seenUntrusted := map[string]bool{}
	for _, item := range usable {
		def := item.Def
		if item.Secret || disabled[def.Name] || def.Type != mcp.TypeLocal || !reaches(def) {
			continue
		}
		hash := mcp.TrustHash(def)
		if st.MCPTrust[def.Name] == hash || seenUntrusted[def.Name] {
			continue
		}
		trusted := false
		if opts.Confirm != nil {
			loomDir := filepath.Join(root, "loom")
			resolved := mcp.ResolveLoom(def, loomDir)
			ok, err := opts.Confirm(mcp.TrustRequest{
				Name:    def.Name,
				Command: resolved.Command,
				Args:    append([]string(nil), resolved.Args...),
				Vars:    def.References(),
			})
			if err != nil {
				return mcpPlan{}, warnings, err
			}
			trusted = ok
		}
		if trusted {
			if st.MCPTrust == nil {
				st.MCPTrust = map[string]string{}
			}
			st.MCPTrust[def.Name] = hash
			continue
		}
		untrusted = append(untrusted, def.Name)
		seenUntrusted[def.Name] = true
	}
	sort.Strings(untrusted)
	if len(untrusted) > 0 {
		warnings = append(warnings, materialize.Warning{Code: WMCPUntrusted,
			Params: map[string]string{"names": strings.Join(untrusted, ", ")}})
	}

	loomDir := filepath.Join(root, "loom")
	allowed := func(def mcp.Definition) bool {
		if disabled[def.Name] {
			return false
		}
		return def.Type != mcp.TypeLocal || st.MCPTrust[def.Name] == mcp.TrustHash(def)
	}
	plan := mcpPlan{ByRepo: map[string][]mcp.Definition{}}
	for _, repo := range manifest.Repos {
		for _, def := range sortedDefinitions(byRepoDefs[repo.Name]) {
			if allowed(def) {
				plan.ByRepo[repo.Name] = append(plan.ByRepo[repo.Name], mcp.ResolveLoom(def, loomDir))
			}
		}
	}
	for _, def := range sortedDefinitions(mainDefs) {
		if allowed(def) {
			plan.Project = append(plan.Project, mcp.ResolveLoom(def, loomDir))
		}
	}
	warnings = appendMCPMaterializeWarnings(warnings, plan, agents, opts)
	return plan, warnings, nil
}

// appendMCPMaterializeWarnings adds one W_MCP_VAR_MISSING per undefined
// reference of every server reaching an active agent, and
// W_MCP_OPTION_UNSUPPORTED for options OpenCode 1.x cannot express. It never
// reads a value and never repeats a warning.
func appendMCPMaterializeWarnings(warnings []materialize.Warning, plan mcpPlan, agents []mcpAgent, opts MCPOptions) []materialize.Warning {
	present := opts.EnvPresent
	if present == nil {
		present = func(name string) bool {
			_, ok := os.LookupEnv(name)
			return ok
		}
	}
	projectActive := false
	projectOpenCode := false
	repoActive := map[string]bool{}
	repoOpenCode := map[string]bool{}
	for _, agent := range agents {
		if agent.Mode == "project" {
			projectActive = true
			if agent.Name == "opencode" {
				projectOpenCode = true
			}
			continue
		}
		for _, repo := range agent.Repos {
			repoActive[repo] = true
			if agent.Name == "opencode" {
				repoOpenCode[repo] = true
			}
		}
	}
	seenVar := map[string]bool{}
	seenOption := map[string]bool{}
	process := func(def mcp.Definition, opencode bool) {
		for _, variable := range def.References() {
			key := def.Name + "\x00" + variable
			if seenVar[key] {
				continue
			}
			seenVar[key] = true
			if !present(variable) {
				warnings = append(warnings, materialize.Warning{Code: WMCPVarMissing,
					Params: map[string]string{"name": def.Name, "var": variable}})
			}
		}
		if !opencode || opts.OpenCodeMajor != 1 {
			return
		}
		addOption := func(option string) {
			key := def.Name + "\x00" + option
			if seenOption[key] {
				return
			}
			seenOption[key] = true
			warnings = append(warnings, materialize.Warning{Code: WMCPOptionUnsupported,
				Params: map[string]string{"name": def.Name, "option": option}})
		}
		if def.OpenCodeUsesAuthServerMetadata() {
			addOption("oauth.authServerMetadataUrl")
		}
		if def.OpenCodeTimeoutIsObject() {
			addOption("opencode.timeout")
		}
	}
	if projectActive {
		for _, def := range plan.Project {
			process(def, projectOpenCode)
		}
	}
	var repos []string
	for repo := range repoActive {
		repos = append(repos, repo)
	}
	sort.Strings(repos)
	for _, repo := range repos {
		for _, def := range plan.ByRepo[repo] {
			process(def, repoOpenCode[repo])
		}
	}
	return warnings
}

// sortedDefinitions returns the values of a name→definition map in name order.
func sortedDefinitions(values map[string]mcp.Definition) []mcp.Definition {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]mcp.Definition, 0, len(names))
	for _, name := range names {
		out = append(out, values[name])
	}
	return out
}

// mcpKeepTargets returns the .mcp.json targets the plan wants to keep, so the
// materialization can remove stale ones.
func mcpKeepTargets(entries []materialize.Entry) map[string]bool {
	keep := map[string]bool{}
	for _, entry := range entries {
		if path.Base(entry.Target) == ".mcp.json" {
			keep[entry.Target] = true
		}
	}
	return keep
}

// MCPStatus is one row of mcp :list.
type MCPStatus struct {
	Name       string
	Layer      string
	Type       string
	OS         []string
	Repos      []string
	Target     string
	References []string
	Trusted    bool
	Disabled   bool
	Agents     []string
}

// ListMCP describes every valid definition, its personal state and the active
// agents that receive it.
func ListMCP(root string, policy urlnorm.Policy) ([]MCPStatus, []materialize.Warning, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return nil, nil, err
	}
	st, err := loadState(dir)
	if err != nil {
		return nil, nil, err
	}
	manifest, err := readLoom(filepath.Join(dir, "loom"), policy)
	if err != nil {
		return nil, nil, err
	}
	layers, warnings, err := loadMCP(dir)
	if err != nil {
		return nil, nil, err
	}

	disabled := map[string]bool{}
	for _, name := range st.MCPDisabled {
		disabled[name] = true
	}
	agents := mcpAgentList(dir, st, policy)
	repoLayer := map[string]string{}
	for _, repo := range manifest.Repos {
		repoLayer[repo.Name] = repo.KnowledgeName()
	}

	statuses := make([]MCPStatus, 0, len(layers))
	loomDir := filepath.Join(dir, "loom")
	for _, item := range layers {
		def := item.Def
		var repos []string
		for _, repo := range manifest.Repos {
			if item.Layer == loompath.Main || repoLayer[repo.Name] == item.Layer {
				repos = append(repos, repo.Name)
			}
		}
		status := MCPStatus{
			Name:       def.Name,
			Layer:      item.Layer,
			Type:       def.Type,
			OS:         append([]string(nil), def.OS...),
			Repos:      repos,
			References: def.References(),
			Trusted:    def.Type != mcp.TypeLocal || st.MCPTrust[def.Name] == mcp.TrustHash(def),
			Disabled:   disabled[def.Name],
		}
		masked := mcp.MaskDefinition(def)
		if def.Type == mcp.TypeLocal {
			resolved := mcp.ResolveLoom(masked, loomDir)
			status.Target = strings.Join(append([]string{resolved.Command}, resolved.Args...), " ")
		} else {
			status.Target = masked.URL
		}
		if !item.Secret && !status.Disabled && status.Trusted {
			for _, agent := range agents {
				if agent.Mode == "project" {
					if item.Layer == loompath.Main {
						status.Agents = append(status.Agents, agent.Name)
					}
					continue
				}
				for _, repo := range agent.Repos {
					if repoLayer[repo] == item.Layer {
						status.Agents = append(status.Agents, agent.Name)
						break
					}
				}
			}
		}
		statuses = append(statuses, status)
	}
	return statuses, warnings, nil
}

// mcpAgentList resolves the active agents and their repos without failing on a
// missing repo.
func mcpAgentList(root string, st format.State, policy urlnorm.Policy) []mcpAgent {
	var agents []mcpAgent
	for _, name := range sortedAgentNames(st) {
		state := st.Agents[name]
		agent := mcpAgent{Name: name, Mode: state.Mode}
		if state.Mode != "project" {
			repos, err := resolveAgentReposTolerant(root, state.Repos, policy)
			if err != nil {
				continue
			}
			agent.Repos = repos
		}
		agents = append(agents, agent)
	}
	return agents
}

// MCPStateOptions are the inputs of mcp :disable and mcp :enable.
type MCPStateOptions struct {
	Root      string
	Name      string
	Enable    bool
	MCP       MCPOptions
	URLPolicy urlnorm.Policy
}

// MCPStateResult reports the opt-out change and the re-materialization.
type MCPStateResult struct {
	Name     string
	Disabled bool
	Agents   int
	Entries  int
	Warnings []materialize.Warning
}

// SetMCPEnabled records the personal opt-out or removes it and re-materializes
// every active agent.
func SetMCPEnabled(r gitx.Runner, opts MCPStateOptions) (MCPStateResult, error) {
	root, err := absoluteRoot(opts.Root)
	if err != nil {
		return MCPStateResult{}, err
	}
	defs, _, err := loadMCP(root)
	if err != nil {
		return MCPStateResult{}, err
	}
	found := false
	for _, item := range defs {
		if item.Def.Name == opts.Name {
			found = true
			break
		}
	}
	if !found {
		return MCPStateResult{}, mcpUnknown(opts.Name)
	}

	st, err := loadState(root)
	if err != nil {
		return MCPStateResult{}, err
	}
	disabled := make(map[string]bool, len(st.MCPDisabled))
	for _, name := range st.MCPDisabled {
		disabled[name] = true
	}
	if opts.Enable {
		delete(disabled, opts.Name)
	} else {
		disabled[opts.Name] = true
	}
	st.MCPDisabled = make([]string, 0, len(disabled))
	for name := range disabled {
		st.MCPDisabled = append(st.MCPDisabled, name)
	}
	sort.Strings(st.MCPDisabled)
	if err := store.EnsureWritable(stateFilePath(root)); err != nil {
		return MCPStateResult{}, err
	}
	if err := saveState(root, st); err != nil {
		return MCPStateResult{}, err
	}

	linked, err := LinkProject(r, ProjectLinkOptions{
		Root:      root,
		MCP:       opts.MCP,
		URLPolicy: opts.URLPolicy,
	})
	result := MCPStateResult{Name: opts.Name, Disabled: !opts.Enable}
	if err != nil {
		result.Warnings = linked.Warnings
		return result, err
	}
	result.Agents = linked.Agents
	result.Entries = linked.Entries
	result.Warnings = linked.Warnings
	return result, nil
}

// DetectOpenCodeMajor returns the major version of the installed OpenCode (1 for
// a 1.x), or 0 when it cannot be detected. Unknown versions use the V2 layout.
func DetectOpenCodeMajor(probe func(driver.Probe) (string, error)) int {
	if probe == nil {
		return 0
	}
	d, ok := driver.Lookup("opencode")
	if !ok {
		return 0
	}
	output, err := probe(d.Version)
	if err != nil {
		return 0
	}
	found := versionPattern.FindString(output)
	if found == "" {
		return 0
	}
	major, _ := strconv.Atoi(strings.SplitN(found, ".", 2)[0])
	return major
}

// mcpUnknown returns the E_MCP_UNKNOWN failure.
func mcpUnknown(name string) *failure.Error {
	return failure.New(failure.CodeMCPUnknown, "error.mcp.unknown", map[string]string{"name": safeMCPParam(name)})
}

// mcpSecretSuspects returns the changed canonical definitions that carry a
// literal value in env or headers, or literal credentials in their URL. A
// canonical definition lives in knowledge/<layer>/mcp/<name>.json.
func mcpSecretSuspects(loom string, changes []string) ([]string, error) {
	var suspects []string
	seen := map[string]bool{}
	for _, change := range changes {
		names := []string{change}
		if old, new, ok := strings.Cut(change, " -> "); ok {
			names = []string{old, new}
		}
		for _, name := range names {
			clean := filepath.ToSlash(name)
			if seen[clean] || !isMCPPath(clean) {
				continue
			}
			seen[clean] = true
			data, err := os.ReadFile(filepath.Join(loom, filepath.FromSlash(clean)))
			if err != nil {
				if os.IsNotExist(err) {
					continue
				}
				return nil, err
			}
			if !json.Valid(data) {
				return nil, formaterr.Invalid("loom/" + clean)
			}
			if err := mcp.Review(data); err != nil {
				return nil, formaterr.Invalid("loom/" + clean)
			}
			if mcp.HasLiteralSecret(data) {
				suspects = append(suspects, name)
			}
		}
	}
	return suspects, nil
}

// isMCPPath reports knowledge/<layer>/mcp/<name>.json, matching the .json
// extension regardless of case like mcp.Load.
func isMCPPath(clean string) bool {
	parts := strings.Split(clean, "/")
	return len(parts) == 4 && parts[0] == loompath.Root && parts[2] == "mcp" &&
		format.SafeName(parts[1]) && strings.EqualFold(path.Ext(parts[3]), ".json")
}
