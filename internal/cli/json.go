package cli

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formaterr"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/version"
)

type jsonError struct {
	Code    string            `json:"code"`
	Params  map[string]string `json:"params,omitempty"`
	Message string            `json:"message"`
}

type jsonWarning struct {
	Code    string            `json:"code"`
	Params  map[string]string `json:"params,omitempty"`
	Message string            `json:"message"`
}

type jsonEnvelope struct {
	Schema   int           `json:"schema"`
	OK       bool          `json:"ok"`
	Command  string        `json:"command"`
	Data     any           `json:"data,omitempty"`
	Error    *jsonError    `json:"error,omitempty"`
	Warnings []jsonWarning `json:"warnings"`
}

type versionData struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Date    string `json:"date"`
	Go      string `json:"go"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
}

type projectNewData struct {
	Root             string `json:"root"`
	Loom             string `json:"loom"`
	RemoteConfigured bool   `json:"remote_configured"`
}

type repoFetchData struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Cloned bool   `json:"cloned"`
	Error  string `json:"error,omitempty"`
}

type projectJoinData struct {
	Root        string          `json:"root"`
	Destination string          `json:"destination"`
	Loom        string          `json:"loom"`
	Repos       []repoFetchData `json:"repos"`
}

type linkData struct {
	Agents  int `json:"agents"`
	Entries int `json:"entries"`
}

type statusRepoData struct {
	Name    string `json:"name"`
	Present bool   `json:"present"`
}

type statusAgentData struct {
	Name    string `json:"name"`
	OK      int    `json:"ok"`
	Missing int    `json:"missing"`
	Edited  int    `json:"edited"`
	Broken  int    `json:"broken"`
}

type projectStatusData struct {
	Branch string            `json:"branch"`
	Dirty  bool              `json:"dirty"`
	Repos  []statusRepoData  `json:"repos"`
	Agents []statusAgentData `json:"agents"`
}

type doctorVersionData struct {
	Name   string `json:"name"`
	Found  string `json:"found"`
	Status string `json:"status"`
}

type doctorFindingData struct {
	Code   string            `json:"code"`
	Params map[string]string `json:"params,omitempty"`
}

type doctorData struct {
	LinkDir  bool                `json:"link_dir"`
	LinkFile bool                `json:"link_file"`
	Versions []doctorVersionData `json:"versions"`
	Builtins []builtinData       `json:"builtins"`
	Findings []doctorFindingData `json:"findings"`
}

type builtinData struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Disabled    bool   `json:"disabled"`
	Overridden  bool   `json:"overridden"`
}

type builtinToggleData struct {
	Name     string `json:"name"`
	Disabled bool   `json:"disabled"`
	Enabled  bool   `json:"enabled"`
	Agents   int    `json:"agents"`
	Entries  int    `json:"entries"`
}

type migrateFileData struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
	From string `json:"from"`
	To   string `json:"to"`
}

type migrateData struct {
	Backup          string            `json:"backup,omitempty"`
	Files           []migrateFileData `json:"files"`
	Migrated        int               `json:"migrated"`
	UpToDate        bool              `json:"up_to_date"`
	Agents          int               `json:"agents"`
	Entries         int               `json:"entries"`
	NetworkPending  bool              `json:"network_pending"`
	LoomUnpublished bool              `json:"loom_unpublished"`
}

type repoData struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Branch  string `json:"branch,omitempty"`
	URL     string `json:"url,omitempty"`
	Clone   bool   `json:"clone,omitempty"`
	Adopted bool   `json:"adopted,omitempty"`
	Kept    bool   `json:"clone_kept,omitempty"`
	Removed bool   `json:"pointer_removed,omitempty"`
}

type repoCheckData struct {
	OK    bool                  `json:"ok"`
	Repos []repoCheckStatusData `json:"repos"`
}

type repoCheckStatusData struct {
	Name   string `json:"name"`
	Branch string `json:"branch"`
	State  string `json:"state"`
	Loom   string `json:"loom,omitempty"`
}

type agentData struct {
	Name     string   `json:"name"`
	Mode     string   `json:"mode,omitempty"`
	Repos    []string `json:"repos,omitempty"`
	Declared bool     `json:"declared"`
	Active   bool     `json:"active"`
}

type skillData struct {
	ID       string   `json:"id"`
	Source   string   `json:"source"`
	Ref      string   `json:"ref,omitempty"`
	Selected bool     `json:"selected"`
	Agents   []string `json:"agents"`
}

type skillUpdateData struct {
	ID        string `json:"id"`
	Source    string `json:"source,omitempty"`
	OldCommit string `json:"old_commit,omitempty"`
	NewCommit string `json:"new_commit,omitempty"`
	Ref       string `json:"ref,omitempty"`
	Changed   bool   `json:"changed"`
	Pinned    bool   `json:"pinned"`
	UpToDate  bool   `json:"up_to_date"`
	Agents    int    `json:"agents"`
	Entries   int    `json:"entries"`
}

type mcpData struct {
	Name       string   `json:"name"`
	Layer      string   `json:"layer"`
	Type       string   `json:"type"`
	OS         []string `json:"os"`
	Repos      []string `json:"repos"`
	Target     string   `json:"target"`
	References []string `json:"references"`
	Trusted    bool     `json:"trusted"`
	Disabled   bool     `json:"disabled"`
	Agents     []string `json:"agents"`
}

type mcpToggleData struct {
	Name     string `json:"name"`
	Disabled bool   `json:"disabled"`
	Enabled  bool   `json:"enabled"`
	Agents   int    `json:"agents"`
	Entries  int    `json:"entries"`
}

type mcpAddOmittedData struct {
	Name    string   `json:"name"`
	Used    []string `json:"used_in"`
	Secret  bool     `json:"secret"`
	Choices []string `json:"choices"`
}

type mcpAddServerData struct {
	Name             string              `json:"name"`
	Type             string              `json:"type"`
	Layer            string              `json:"layer"`
	Path             string              `json:"path"`
	OtherLayers      []string            `json:"other_layers"`
	Winner           string              `json:"winner,omitempty"`
	Disabled         bool                `json:"disabled"`
	CmdStripped      bool                `json:"command_stripped"`
	NameDerived      bool                `json:"name_derived"`
	ChosenOption     string              `json:"chosen_option,omitempty"`
	OmittedOptions   []string            `json:"omitted_options"`
	OmittedOptionals []mcpAddOmittedData `json:"omitted_optionals"`
	RepeatedArgs     []string            `json:"repeated_args"`
	Definition       json.RawMessage     `json:"definition"`
	DryRun           bool                `json:"-"`
}

type mcpAddVarData struct {
	Name       string   `json:"name"`
	Used       []string `json:"used_in"`
	Defined    bool     `json:"defined"`
	Suggested  string   `json:"suggested,omitempty"`
	FullHeader bool     `json:"full_header"`
	Secret     bool     `json:"secret"`
	Choices    []string `json:"choices"`
	SetCommand string   `json:"set_command,omitempty"`
}

type mcpAddData struct {
	Form          string             `json:"form"`
	SchemaVersion string             `json:"schema_version,omitempty"`
	SchemaAssumed bool               `json:"schema_assumed"`
	DryRun        bool               `json:"dry_run"`
	Servers       []mcpAddServerData `json:"servers"`
	Variables     []mcpAddVarData    `json:"variables"`
	NextCommand   string             `json:"next_command"`
}

type mcpShowVarData struct {
	Name    string `json:"name"`
	Defined bool   `json:"defined"`
	Set     bool   `json:"set"`
}

type mcpShowEntryData struct {
	Name       string           `json:"name"`
	Layer      string           `json:"layer"`
	Path       string           `json:"path"`
	Valid      bool             `json:"valid"`
	Reason     string           `json:"reason,omitempty"`
	Definition json.RawMessage  `json:"definition,omitempty"`
	Systems    []string         `json:"systems"`
	Repos      []string         `json:"repos"`
	Trusted    bool             `json:"trusted"`
	Disabled   bool             `json:"disabled"`
	Variables  []mcpShowVarData `json:"variables"`
	Claude     json.RawMessage  `json:"claude,omitempty"`
	OpenCode   json.RawMessage  `json:"opencode,omitempty"`
}

type mcpShowData struct {
	Name    string             `json:"name"`
	Servers []mcpShowEntryData `json:"servers"`
}

type mcpRemoveData struct {
	Name      string `json:"name"`
	Layer     string `json:"layer"`
	Path      string `json:"path"`
	Removed   bool   `json:"removed"`
	Cancelled bool   `json:"cancelled"`
}

type loomPushData struct {
	Changes   []string `json:"changes"`
	Subject   string   `json:"subject"`
	Branch    string   `json:"branch"`
	Remote    string   `json:"remote,omitempty"`
	Committed bool     `json:"committed"`
	Pushed    bool     `json:"pushed"`
	UpToDate  bool     `json:"up_to_date"`
}

type loomPullData struct {
	Branch       string   `json:"branch"`
	Updated      bool     `json:"updated"`
	UpToDate     bool     `json:"up_to_date"`
	Agents       int      `json:"agents"`
	Entries      int      `json:"entries"`
	NewRepos     []string `json:"new_repos"`
	RemovedRepos []string `json:"removed_repos"`
}

type loomRelocateData struct {
	URL     string   `json:"url"`
	From    string   `json:"from,omitempty"`
	Repos   []string `json:"repos"`
	Missing []string `json:"missing"`
	Changed bool     `json:"changed"`
	DryRun  bool     `json:"dry_run"`
}

type repoRelocateData struct {
	Name    string `json:"name"`
	OldURL  string `json:"old_url"`
	NewURL  string `json:"new_url"`
	Clone   bool   `json:"clone"`
	Changed bool   `json:"changed"`
}

type importEntryData struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Action string `json:"action"`
}

type importLedgerEntryData struct {
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	Source     string `json:"source"`
	ImportedAt string `json:"imported_at"`
	Status     string `json:"status"`
	File       string `json:"file"`
}

type settleData struct {
	Path    string `json:"path,omitempty"`
	All     bool   `json:"all"`
	Settled int    `json:"settled"`
}

type knowledgeInfoData struct {
	Name      string   `json:"name"`
	Path      string   `json:"path"`
	Repos     []string `json:"repos"`
	Skills    []string `json:"skills"`
	Commands  int      `json:"commands"`
	Subagents int      `json:"subagents"`
	MCP       int      `json:"mcp"`
	Agents    int      `json:"agents,omitempty"`
	Entries   int      `json:"entries,omitempty"`
}

type knowledgeAssignData struct {
	Repo      string `json:"repo"`
	Knowledge string `json:"knowledge"`
	Agents    int    `json:"agents"`
	Entries   int    `json:"entries"`
}

type knowledgeRemoveData struct {
	Knowledge string   `json:"knowledge"`
	Files     []string `json:"files"`
	Removed   int      `json:"removed"`
	Cancelled bool     `json:"cancelled"`
	Agents    int      `json:"agents,omitempty"`
	Entries   int      `json:"entries,omitempty"`
}

type skillToggleData struct {
	Skill     string `json:"skill"`
	Knowledge string `json:"knowledge"`
	Enabled   bool   `json:"enabled"`
	Changed   bool   `json:"changed"`
	Agents    int    `json:"agents"`
	Entries   int    `json:"entries"`
}

type removedSkillsData struct {
	Repo   string   `json:"repo"`
	Skills []string `json:"skills"`
}

type skillSegregateData struct {
	Knowledge     string              `json:"knowledge"`
	Skills        []string            `json:"skills"`
	Changed       bool                `json:"changed"`
	RemovedByRepo []removedSkillsData `json:"removedByRepo"`
}

type importData struct {
	Source     string            `json:"source"`
	Copied     int               `json:"copied"`
	Identical  int               `json:"identical"`
	Conflicts  int               `json:"conflicts"`
	Excluded   int               `json:"excluded"`
	Skills     int               `json:"skills"`
	MCP        []string          `json:"mcp"`
	MCPVars    []string          `json:"mcp_vars"`
	Cleanup    []string          `json:"cleanup"`
	Committed  bool              `json:"cleanup_commit"`
	PushReason string            `json:"push_skipped,omitempty"`
	DryRun     bool              `json:"dry_run"`
	Plan       []importEntryData `json:"plan"`
}

type configLangData struct {
	Lang   string `json:"lang"`
	Origin string `json:"origin,omitempty"`
	Saved  bool   `json:"saved"`
}

// nonNilSlice turns a nil slice into an empty slice so JSON encodes [] instead
// of null.
func nonNilSlice[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}

// writeJSONEnvelope writes one envelope and returns the exit code.
func writeJSONEnvelope(stdout io.Writer, ok bool, command string, data any, err error, lang string, warnings []jsonWarning) int {
	if failure.Is(err, failure.CodeFormatNewer) {
		formaterr.Drain()
	} else {
		warnings = append(warnings, formatNoticesJSON(lang)...)
	}
	env := jsonEnvelope{Schema: 1, OK: ok, Command: command, Data: data, Warnings: nonNilSlice(warnings)}
	code := 0
	if err != nil {
		env.Error = toJSONError(lang, err)
		code = 1
		var ferr *failure.Error
		if errors.As(err, &ferr) {
			code = exitCode(ferr)
		}
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetEscapeHTML(false)
	if encodeErr := encoder.Encode(env); encodeErr != nil {
		return 1
	}
	return code
}

// runJSON handles every command in JSON mode. It writes one object to stdout
// and nothing to stderr.
func runJSON(inv grammar.Invocation, lang string, dir string, dirErr, loadErr error, configPath string, cfg config.Config, origin config.Origin, stdout io.Writer, policy urlnorm.Policy) int {
	command := jsonCommand(inv)
	write := func(ok bool, data any, err error, warnings []jsonWarning) int {
		return writeJSONEnvelope(stdout, ok, command, data, err, lang, warnings)
	}
	fail := func(err error) int { return write(false, nil, err, nil) }

	if inv.Global.Version {
		return write(true, versionData{
			Version: version.Version, Commit: version.Commit, Date: version.Date,
			Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		}, nil, nil)
	}
	if inv.Subject == "" || len(inv.Actions) == 0 {
		return write(true, map[string]any{}, nil, nil)
	}
	action := inv.Actions[0]

	// project :new and :join work outside a project.
	if inv.Subject == "project" && (action.Name == "new" || action.Name == "join") {
		runner, err := gitx.New(os.Environ)
		if err != nil {
			return fail(err)
		}
		cwd, _ := os.Getwd()
		if action.Name == "new" {
			created, err := ops.NewProject(runner, ops.ProjectNewOptions{
				Name: *action.Arg, Dir: cwd, LoomRemote: action.Mod("loom-remote"), Version: version.Version, URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, projectNewData{Root: created.Root, Loom: created.Loom, RemoteConfigured: created.RemoteConfigured}, nil, nil)
		}
		dirPath := action.Mod("dir")
		if !filepath.IsAbs(dirPath) {
			dirPath = filepath.Join(cwd, dirPath)
		}
		joined, err := ops.JoinProject(runner, ops.JoinProjectOptions{
			URL: *action.Arg, Dir: dirPath, From: action.Mod("from"), Transport: action.Mod("transport"), Version: version.Version, URLPolicy: policy,
		})
		if err != nil {
			return fail(err)
		}
		data := projectJoinData{Root: joined.Root, Destination: joined.Root, Loom: joined.Loom}
		warnings := opsWarnings(lang, joined.Warnings)
		failed := false
		for _, repo := range joined.Repos {
			item := repoFetchData{Name: repo.Name, Path: repo.Path, Cloned: repo.Cloned}
			if repo.Err != nil {
				item.Error = toJSONError(lang, repo.Err).Message
				warnings = append(warnings, jsonWarning{Code: "E_REPO_FETCH_FAILED", Message: item.Error})
				failed = true
			}
			data.Repos = append(data.Repos, item)
		}
		data.Repos = nonNilSlice(data.Repos)
		code := write(true, data, nil, warnings)
		if failed {
			return 1
		}
		return code
	}

	if inv.Subject == "mcp" && action.Name == "show" {
		if err := mcpShowRevealError(action, stdout, true); err != nil {
			return fail(err)
		}
	}
	if err := pendingGuard(inv.Subject, action.Name); err != nil {
		return fail(err)
	}

	switch inv.Subject {
	case "project":
		runner, root, err := openProject()
		if err != nil {
			return fail(err)
		}
		if root == "" {
			return fail(err)
		}
		switch action.Name {
		case "status":
			status, err := ops.StatusProject(runner, root, policy)
			if err != nil {
				return fail(err)
			}
			data := projectStatusData{Branch: status.Branch, Dirty: status.Dirty}
			for _, repo := range status.Repos {
				data.Repos = append(data.Repos, statusRepoData{Name: repo.Name, Present: repo.Present})
			}
			for _, agent := range status.Agents {
				data.Agents = append(data.Agents, statusAgentData{
					Name: agent.Name, OK: agent.OK, Missing: agent.Missing, Edited: agent.Edited, Broken: agent.Broken,
				})
			}
			data.Repos = nonNilSlice(data.Repos)
			data.Agents = nonNilSlice(data.Agents)
			warnings, err := pendingWarnings(lang, root)
			if err != nil {
				return fail(err)
			}
			return write(true, data, nil, warnings)
		case "doctor":
			report, err := ops.Doctor(runner, ops.DoctorOptions{Root: root, ConfigPath: configPath, URLPolicy: policy, Probe: doctorProbe, EnvValue: os.LookupEnv, GOOS: runtime.GOOS})
			if err != nil {
				return fail(err)
			}
			data := doctorData{LinkDir: report.LinkDir, LinkFile: report.LinkFile}
			for _, item := range report.Versions {
				data.Versions = append(data.Versions, doctorVersionData{Name: item.Name, Found: item.Found, Status: item.Status})
			}
			for _, item := range report.Builtins {
				data.Builtins = append(data.Builtins, builtinData{Name: item.Name, Version: item.Version,
					Disabled: item.Disabled, Overridden: item.Overridden})
			}
			for _, finding := range report.Findings {
				data.Findings = append(data.Findings, doctorFindingData{Code: finding.Code, Params: finding.Params})
			}
			data.Versions = nonNilSlice(data.Versions)
			data.Builtins = nonNilSlice(data.Builtins)
			data.Findings = nonNilSlice(data.Findings)
			return write(true, data, nil, nil)
		case "link":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if err := preflightWritable(cliStatePath(root)); err != nil {
				return fail(err)
			}
			result, err := ops.LinkProject(runner, ops.ProjectLinkOptions{Root: root, Missing: action.Mod("missing"), MCP: mcpOptions(lang, nil, false), URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			return write(true, linkData{Agents: result.Agents, Entries: result.Entries}, nil, materializeWarnings(lang, result.Warnings))
		case "unlink":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if err := preflightWritable(cliStatePath(root)); err != nil {
				return fail(err)
			}
			result, err := ops.UnlinkProject(runner, root)
			if err != nil {
				return fail(err)
			}
			return write(true, linkData{Agents: result.Agents}, nil, materializeWarnings(lang, result.Warnings))
		case "migrate":
			result, err := ops.MigrateProject(runner, ops.MigrateOptions{
				Root: root, DryRun: action.Mod("dry-run") == "true", URLPolicy: policy, ConfigPath: configPath,
			})
			if err != nil {
				return fail(err)
			}
			data := migrateData{Backup: result.Backup, Migrated: result.Migrated, UpToDate: result.UpToDate, Agents: result.Agents, Entries: result.Entries, NetworkPending: result.NetworkPending, LoomUnpublished: result.LoomUnpublished}
			for _, file := range result.Files {
				data.Files = append(data.Files, migrateFileData{Kind: file.Kind, Path: file.Path, From: file.From.String(), To: file.To.String()})
			}
			data.Files = nonNilSlice(data.Files)
			warnings := materializeWarnings(lang, result.Warnings)
			warnings = append(warnings, pushWarningsJSON(lang, result.PushWarnings)...)
			return write(true, data, nil, warnings)
		case "builtins":
			disable, hasDisable := action.Modifiers["disable"]
			enable, hasEnable := action.Modifiers["enable"]
			if hasDisable && hasEnable {
				return fail(failure.New(failure.CodeCLIFlagConflict, "error.cli.flag_conflict", nil))
			}
			if hasDisable || hasEnable {
				if err := migrate.EnsureNoPending(root); err != nil {
					return fail(err)
				}
				if err := preflightWritable(cliStatePath(root)); err != nil {
					return fail(err)
				}
				name := disable
				if hasEnable {
					name = enable
				}
				status, linked, err := ops.SetBuiltinEnabled(runner, root, name, hasEnable, policy)
				if err != nil {
					return fail(err)
				}
				return write(true, builtinToggleData{Name: status.Name, Disabled: status.Disabled, Enabled: !status.Disabled,
					Agents: linked.Agents, Entries: linked.Entries}, nil, materializeWarnings(lang, linked.Warnings))
			}
			statuses, err := ops.ListBuiltins(root)
			if err != nil {
				return fail(err)
			}
			var data []builtinData
			for _, status := range statuses {
				data = append(data, builtinData{Name: status.Name, Version: status.Version, Description: status.Description,
					Disabled: status.Disabled, Overridden: status.Overridden})
			}
			return write(true, nonNilSlice(data), nil, nil)
		case "new":
			cwd, _ := os.Getwd()
			created, err := ops.NewProject(runner, ops.ProjectNewOptions{
				Name: *action.Arg, Dir: cwd, LoomRemote: action.Mod("loom-remote"), Version: version.Version, URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, projectNewData{Root: created.Root, Loom: created.Loom, RemoteConfigured: created.RemoteConfigured}, nil, nil)
		case "join":
			cwd, _ := os.Getwd()
			dirPath := action.Mod("dir")
			if !filepath.IsAbs(dirPath) {
				dirPath = filepath.Join(cwd, dirPath)
			}
			joined, err := ops.JoinProject(runner, ops.JoinProjectOptions{
				URL: *action.Arg, Dir: dirPath, From: action.Mod("from"), Transport: action.Mod("transport"), Version: version.Version, URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			data := projectJoinData{Root: joined.Root, Destination: joined.Root, Loom: joined.Loom}
			warnings := opsWarnings(lang, joined.Warnings)
			for _, repo := range joined.Repos {
				item := repoFetchData{Name: repo.Name, Path: repo.Path, Cloned: repo.Cloned}
				if repo.Err != nil {
					item.Error = toJSONError(lang, repo.Err).Message
					warnings = append(warnings, jsonWarning{Code: "E_REPO_FETCH_FAILED", Message: item.Error})
				}
				data.Repos = append(data.Repos, item)
			}
			data.Repos = nonNilSlice(data.Repos)
			return write(true, data, nil, warnings)
		}
		return fail(failure.New(failure.CodeCLINotImplemented, "error.cli.not_implemented",
			map[string]string{"subject": inv.Subject, "action": ":" + action.Name}))
	case "repo":
		runner, root, err := openProject()
		if err != nil {
			return fail(err)
		}
		switch action.Name {
		case "list":
			repos, err := ops.ListRepos(ops.RepoOptions{Root: root, URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			var data []repoData
			for _, repo := range repos {
				data = append(data, repoData{Name: repo.Name, URL: repo.URL, Branch: repo.Branch, Clone: repo.Clone})
			}
			return write(true, nonNilSlice(data), nil, nil)
		case "add":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			result, err := ops.AddRepo(runner, ops.AddRepoOptions{Root: root, Name: action.Mod("name"), URL: *action.Arg, URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			return write(true, repoData{Name: result.Name, Path: result.Path, Branch: result.Branch, Adopted: result.Adopted}, nil,
				opsWarnings(lang, result.Warnings))
		case "fetch":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			results, transportWarnings, err := ops.FetchRepos(runner, ops.RepoOptions{Root: root, Transport: action.Mod("transport"), URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			var data []repoFetchData
			warnings := opsWarnings(lang, transportWarnings)
			failed := false
			for _, repo := range results {
				item := repoFetchData{Name: repo.Name, Path: repo.Path, Cloned: repo.Cloned}
				if repo.Err != nil {
					item.Error = toJSONError(lang, repo.Err).Message
					warnings = append(warnings, jsonWarning{Code: "E_REPO_FETCH_FAILED", Message: item.Error})
					failed = true
				}
				data = append(data, item)
			}
			data = nonNilSlice(data)
			code := write(true, data, nil, warnings)
			if failed {
				return 1
			}
			return code
		case "remove":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if err := preflightWritable(cliManifestPath(root)); err != nil {
				return fail(err)
			}
			result, err := ops.RemoveRepo(runner, ops.RepoOptions{Root: root, Name: *action.Arg, URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			return write(true, repoData{Name: result.Name, Path: result.Path, Kept: result.CloneKept, Removed: result.PointerRemoved}, nil,
				opsWarnings(lang, result.Warnings))
		case "relocate":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if err := preflightWritable(cliManifestPath(root)); err != nil {
				return fail(err)
			}
			name := action.Mod("name")
			if name == "" {
				return fail(failure.New(failure.CodeCLIMissingValue, "error.cli.missing_value",
					map[string]string{"flag": "--name"}))
			}
			result, err := ops.RelocateRepo(runner, ops.RepoRelocateOptions{
				Root: root, Name: name, URL: *action.Arg, URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, repoRelocateData{Name: result.Name, OldURL: result.OldURL, NewURL: result.NewURL,
				Clone: result.Clone, Changed: result.Changed}, nil, nil)
		case "check":
			result, err := ops.CheckRepos(runner, ops.RepoCheckOptions{Root: root, URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			data := repoCheckData{OK: result.OK}
			for _, repo := range result.Repos {
				data.Repos = append(data.Repos, repoCheckStatusData{Name: repo.Name, Branch: repo.Branch, State: repo.State, Loom: repo.Loom})
			}
			data.Repos = nonNilSlice(data.Repos)
			code := write(true, data, nil, nil)
			if !result.OK {
				return 1
			}
			return code
		}
	case "agent":
		runner, root, err := openProject()
		if err != nil {
			return fail(err)
		}
		switch action.Name {
		case "list":
			agents, err := ops.ListAgents(root)
			if err != nil {
				return fail(err)
			}
			var data []agentData
			for _, agent := range agents {
				data = append(data, agentData{Name: agent.Name, Declared: agent.Declared, Active: agent.Active, Mode: agent.Mode, Repos: splitRepos(agent.Repos)})
			}
			return write(true, nonNilSlice(data), nil, nil)
		case "add":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if err := preflightWritable(cliStatePath(root)); err != nil {
				return fail(err)
			}
			_, reposSet := action.Modifiers["repos"]
			result, err := ops.AddAgent(runner, ops.AgentAddOptions{
				Root: root, Name: *action.Arg, Mode: action.Mod("mode"), Repos: action.Mod("repos"), ReposSet: reposSet,
				Missing: action.Mod("missing"), MCP: mcpOptions(lang, nil, false), URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, agentData{Name: result.Name, Mode: result.Mode, Repos: result.Repos, Active: true},
				nil, materializeWarnings(lang, result.Warnings))
		case "remove":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if err := preflightWritable(cliStatePath(root)); err != nil {
				return fail(err)
			}
			result, err := ops.RemoveAgent(runner, root, *action.Arg)
			if err != nil {
				return fail(err)
			}
			return write(true, agentData{Name: result.Name, Active: false}, nil, materializeWarnings(lang, result.Warnings))
		}
	case "skill":
		runner, root, err := openProject()
		if err != nil {
			return fail(err)
		}
		switch action.Name {
		case "list":
			skills, err := ops.ListSkills(root, policy)
			if err != nil {
				return fail(err)
			}
			var data []skillData
			for _, skill := range skills {
				data = append(data, skillData{ID: skill.ID, Source: skill.Source, Ref: skill.Ref, Selected: skill.Selected, Agents: nonNilSlice(skill.Agents)})
			}
			return write(true, nonNilSlice(data), nil, nil)
		case "add":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if err := preflightWritable(
				cliStatePath(root),
				cliManifestPath(root),
				cliKnowledgePath(root, action.Mod("knowledge")),
			); err != nil {
				return fail(err)
			}
			result, err := ops.AddSkill(runner, ops.SkillAddOptions{
				Root: root, Origin: *action.Arg, From: action.Mod("from"), Path: action.Mod("path"),
				Ref: action.Mod("ref"), Knowledge: action.Mod("knowledge"), URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, linkData{Agents: result.Agents, Entries: result.Entries}, nil, materializeWarnings(lang, result.Warnings))
		case "update":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if err := preflightWritable(cliStatePath(root), cliManifestPath(root)); err != nil {
				return fail(err)
			}
			result, err := ops.UpdateSkill(runner, ops.SkillUpdateOptions{
				Root: root, ID: *action.Arg, Ref: action.Mod("ref"), URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, skillUpdateData{
				ID: result.ID, Source: result.Source, OldCommit: result.OldCommit, NewCommit: result.NewCommit,
				Ref: result.Ref, Changed: result.Changed, Pinned: result.Pinned, UpToDate: result.UpToDate,
				Agents: result.Agents, Entries: result.Entries,
			}, nil, materializeWarnings(lang, result.Warnings))
		case "remove":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if err := preflightWritable(cliStatePath(root), cliManifestPath(root)); err != nil {
				return fail(err)
			}
			result, err := ops.RemoveSkill(runner, root, *action.Arg, policy)
			if err != nil {
				return fail(err)
			}
			return write(true, map[string]string{"skill": result.ID}, nil, materializeWarnings(lang, result.Warnings))
		case "enable", "disable":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if err := preflightWritable(cliKnowledgePath(root, action.Mod("knowledge")), cliStatePath(root)); err != nil {
				return fail(err)
			}
			enable := action.Name == "enable"
			result, err := ops.SetSkillSelection(runner, root, action.Mod("knowledge"), *action.Arg, enable, policy)
			if err != nil {
				return fail(err)
			}
			return write(true, skillToggleData{Skill: result.Skill, Knowledge: result.Knowledge,
				Enabled: result.Enabled, Changed: result.Changed, Agents: result.Agents, Entries: result.Entries},
				nil, materializeWarnings(lang, result.Warnings))
		case "segregate":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if action.Mod("dry-run") != "true" {
				if err := preflightWritable(cliKnowledgePath(root, "main"), cliStatePath(root)); err != nil {
					return fail(err)
				}
			}
			result, err := ops.SegregateSkills(runner, root, action.Mod("dry-run") == "true", policy)
			if err != nil {
				return fail(err)
			}
			removed := make([]removedSkillsData, 0, len(result.RemovedByRepo))
			for _, item := range result.RemovedByRepo {
				removed = append(removed, removedSkillsData{Repo: item.Repo, Skills: nonNilSlice(item.Skills)})
			}
			return write(true, skillSegregateData{
				Knowledge: result.Knowledge, Skills: nonNilSlice(result.Skills),
				Changed: result.Changed, RemovedByRepo: removed,
			}, nil, materializeWarnings(lang, result.Warnings))
		}
	case "loom":
		runner, root, err := openProject()
		if err != nil {
			return fail(err)
		}
		switch action.Name {
		case "push":
			if err := pendingFormatNewer(root); err != nil {
				return fail(err)
			}
			result, err := ops.PushLoom(runner, ops.LoomPushOptions{Root: root, Message: action.Mod("message")})
			if err != nil {
				return fail(err)
			}
			warnings, err := pendingWarnings(lang, root)
			if err != nil {
				return fail(err)
			}
			return write(true, loomPushData{Changes: nonNilSlice(result.Changes), Subject: result.Subject, Branch: result.Branch, Remote: result.Remote,
				Committed: result.Committed, Pushed: result.Pushed, UpToDate: result.UpToDate}, nil, warnings)
		case "pull":
			if err := preflightWritable(cliStatePath(root)); err != nil {
				return fail(err)
			}
			result, err := ops.PullLoom(runner, ops.LoomPullOptions{Root: root, MCP: mcpOptions(lang, nil, false), URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			return write(true, loomPullData{Branch: result.Branch, Updated: result.Updated, UpToDate: result.UpToDate,
				Agents: result.Agents, Entries: result.Entries, NewRepos: nonNilSlice(result.NewRepos), RemovedRepos: nonNilSlice(result.RemovedRepos)},
				nil, materializeWarnings(lang, result.Warnings))
		case "relocate":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if action.Mod("dry-run") != "true" {
				if err := preflightWritable(cliStatePath(root)); err != nil {
					return fail(err)
				}
			}
			result, err := ops.RelocateLoom(runner, ops.LoomRelocateOptions{
				Root: root, URL: *action.Arg, From: action.Mod("from"),
				DryRun: action.Mod("dry-run") == "true", URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, loomRelocateData{URL: result.URL, From: result.From, Repos: nonNilSlice(result.Repos), Missing: nonNilSlice(result.Missing),
				Changed: result.Changed, DryRun: result.DryRun}, nil, opsWarnings(lang, result.Warnings))
		}
	case "knowledge":
		runner, root, err := openProject()
		if err != nil {
			return fail(err)
		}
		switch action.Name {
		case "new":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			info, err := ops.NewKnowledge(root, *action.Arg)
			if err != nil {
				return fail(err)
			}
			linked, err := ops.LinkProject(runner, ops.ProjectLinkOptions{Root: root, MCP: mcpOptions(lang, nil, false), URLPolicy: policy})
			if err != nil {
				return fail(err)
			}
			return write(true, knowledgeInfoData{Name: info.Name, Path: info.Path,
				Repos: nonNilSlice([]string(nil)), Skills: nonNilSlice([]string(nil)),
				Agents: linked.Agents, Entries: linked.Entries}, nil, materializeWarnings(lang, linked.Warnings))
		case "assign":
			to := action.Mod("to")
			if to == "" {
				return fail(failure.New(failure.CodeCLIMissingValue, "error.cli.missing_value",
					map[string]string{"flag": "--to"}))
			}
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if err := preflightWritable(cliManifestPath(root), cliStatePath(root)); err != nil {
				return fail(err)
			}
			result, err := ops.AssignKnowledge(runner, root, *action.Arg, to, policy)
			if err != nil {
				return fail(err)
			}
			return write(true, knowledgeAssignData{Repo: result.Repo, Knowledge: result.Knowledge,
				Agents: result.Agents, Entries: result.Entries}, nil, materializeWarnings(lang, result.Warnings))
		case "list":
			infos, err := ops.ListKnowledge(root, policy)
			if err != nil {
				return fail(err)
			}
			var data []knowledgeInfoData
			for _, info := range infos {
				data = append(data, knowledgeInfoData{
					Name: info.Name, Path: info.Path, Repos: nonNilSlice(info.Repos), Skills: nonNilSlice(info.Skills),
					Commands: info.Commands, Subagents: info.Agents, MCP: info.MCP,
				})
			}
			return write(true, nonNilSlice(data), nil, nil)
		case "remove":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			result, err := ops.RemoveKnowledge(root, *action.Arg, func([]string) (bool, error) { return false, nil }, policy)
			if err != nil {
				return fail(err)
			}
			data := knowledgeRemoveData{Knowledge: result.Name, Files: nonNilSlice(result.Files),
				Removed: result.Removed, Cancelled: result.Removed == 0}
			if result.Removed > 0 {
				linked, err := ops.LinkProject(runner, ops.ProjectLinkOptions{Root: root, MCP: mcpOptions(lang, nil, false), URLPolicy: policy})
				if err != nil {
					return fail(err)
				}
				data.Agents, data.Entries = linked.Agents, linked.Entries
				return write(true, data, nil, materializeWarnings(lang, linked.Warnings))
			}
			return write(true, data, nil, nil)
		case "imports":
			entries, err := ops.ListImports(root, action.Mod("all") == "true")
			if err != nil {
				return fail(err)
			}
			var data []importLedgerEntryData
			for _, entry := range entries {
				data = append(data, importLedgerEntryData{
					Path: entry.Path, Kind: entry.Kind, Source: entry.Source,
					ImportedAt: entry.ImportedAt, Status: entry.Status, File: entry.File,
				})
			}
			return write(true, nonNilSlice(data), nil, nil)
		case "settle":
			all := action.Mod("all") == "true"
			path := ""
			if action.Arg != nil {
				path = *action.Arg
			}
			if path == "" && !all {
				return fail(failure.New(failure.CodeCLIMissingArg, "error.cli.missing_arg",
					map[string]string{"subject": "knowledge", "action": ":settle"}))
			}
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if err := preflightWritable(cliLedgerPath(root)); err != nil {
				return fail(err)
			}
			settledPath, count, err := ops.SettleImport(root, path, all)
			if err != nil {
				return fail(err)
			}
			return write(true, settleData{Path: settledPath, All: all, Settled: count}, nil, nil)
		case "import":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if action.Mod("dry-run") != "true" {
				into := action.Mod("into")
				if into == "" {
					into = "main"
				}
				if err := preflightWritable(
					cliStatePath(root),
					cliManifestPath(root),
					cliKnowledgePath(root, into),
					cliLedgerPath(root),
				); err != nil {
					return fail(err)
				}
			}
			result, err := ops.ApplyImport(runner, ops.ImportOptions{
				Root: root, Source: *action.Arg, From: action.Mod("from"), As: action.Mod("as"),
				Into: action.Mod("into"), Clean: action.Mod("clean"), DryRun: action.Mod("dry-run") == "true", URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			data := importData{Source: result.Plan.SourceName, Copied: result.Copied, Identical: result.Identical,
				Conflicts: result.Conflicts, Excluded: result.Excluded, Skills: result.SkillsAdded,
				MCP: nonNilSlice(result.MCP), MCPVars: nonNilSlice(result.MCPVars),
				Cleanup: nonNilSlice(result.Cleanup), Committed: result.CleanupCommit, PushReason: result.PushWarning,
				DryRun: action.Mod("dry-run") == "true"}
			for _, entry := range result.Plan.Entries {
				data.Plan = append(data.Plan, importEntryData{Source: entry.Source, Target: entry.Target, Action: entry.Action})
			}
			data.Plan = nonNilSlice(data.Plan)
			return write(true, data, nil, materializeWarnings(lang, result.Warnings))
		}
	case "mcp":
		runner, root, err := openProject()
		if err != nil {
			return fail(err)
		}
		switch action.Name {
		case "add":
			file, _ := action.Modifiers["file"]
			layer := action.Mod("knowledge")
			result, err := ops.AddMCP(ops.MCPAddOptions{
				Root: root, Layer: layer, Name: action.Modifiers["name"], File: file,
				Stdin: stdinReader, Interactive: false, DryRun: action.Mod("dry-run") == "true",
				MCP: mcpOptions(lang, nil, false), URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			data := mcpAddData{
				Form: result.Form, SchemaVersion: result.SchemaVersion, SchemaAssumed: result.SchemaAssumed,
				DryRun:  result.DryRun,
				Servers: []mcpAddServerData{}, Variables: []mcpAddVarData{},
				NextCommand: result.NextCommand,
			}
			for _, server := range result.Servers {
				omitted := []mcpAddOmittedData{}
				for _, item := range server.OmittedOptionals {
					omitted = append(omitted, mcpAddOmittedData{
						Name: item.Name, Used: nonNilSlice(item.Used), Secret: item.Secret,
						Choices: nonNilSlice(item.Choices),
					})
				}
				data.Servers = append(data.Servers, mcpAddServerData{
					Name: server.Name, Type: server.Type, Layer: server.Layer, Path: server.Path,
					OtherLayers: nonNilSlice(server.OtherLayers), Winner: server.Winner,
					Disabled: server.Disabled, CmdStripped: server.CmdStripped,
					NameDerived: server.NameDerived, ChosenOption: server.ChosenOption,
					OmittedOptions: nonNilSlice(server.OmittedOptions), OmittedOptionals: omitted,
					RepeatedArgs: nonNilSlice(server.RepeatedArgs),
					Definition:   json.RawMessage(server.Definition),
				})
			}
			for _, variable := range result.Variables {
				data.Variables = append(data.Variables, mcpAddVarData{
					Name: variable.Name, Used: nonNilSlice(variable.Used), Defined: variable.Defined,
					Suggested: variable.Suggested, FullHeader: variable.FullHeader,
					Secret: variable.Secret, Choices: nonNilSlice(variable.Choices), SetCommand: variable.SetCommand,
				})
			}
			return write(true, data, nil, materializeWarnings(lang, result.Warnings))
		case "show":
			name := ""
			if action.Arg != nil {
				name = *action.Arg
			}
			result, err := ops.ShowMCP(ops.MCPShowOptions{
				Root: root, Name: name, Layer: mcpShowLayer(action),
				MCP: mcpOptions(lang, nil, false), URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			data := mcpShowData{Name: result.Name, Servers: []mcpShowEntryData{}}
			for _, entry := range result.Entries {
				item := mcpShowEntryData{
					Name: entry.Name, Layer: entry.Layer, Path: entry.Path, Valid: entry.Valid, Reason: entry.Reason,
					Systems: nonNilSlice(entry.Systems), Repos: nonNilSlice(entry.Repos),
					Trusted: entry.Trusted, Disabled: entry.Disabled,
					Variables: []mcpShowVarData{},
				}
				if entry.Valid {
					item.Definition = json.RawMessage(entry.DefinitionBytes)
					if len(entry.Claude) > 0 {
						item.Claude = json.RawMessage(entry.Claude)
					}
					if len(entry.OpenCode) > 0 {
						item.OpenCode = json.RawMessage(entry.OpenCode)
					}
				}
				for _, variable := range entry.Variables {
					item.Variables = append(item.Variables, mcpShowVarData{
						Name: variable.Name, Defined: variable.Defined, Set: variable.Set,
					})
				}
				data.Servers = append(data.Servers, item)
			}
			return write(true, data, nil, nil)
		case "remove":
			name := ""
			if action.Arg != nil {
				name = *action.Arg
			}
			layer, hasLayer := action.Modifiers["knowledge"]
			result, err := ops.RemoveMCP(ops.MCPRemoveOptions{
				Root: root, Name: name, Layer: layer, HasLayer: hasLayer,
				Confirm: func(string) (bool, error) { return false, nil }, URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, mcpRemoveData{
				Name: result.Name, Layer: result.Layer, Path: result.Path,
				Removed: result.Removed, Cancelled: result.Cancelled,
			}, nil, nil)
		case "list":
			statuses, warnings, err := ops.ListMCP(root, policy)
			if err != nil {
				return fail(err)
			}
			var data []mcpData
			for _, status := range statuses {
				data = append(data, mcpData{
					Name: status.Name, Layer: status.Layer, Type: status.Type, OS: nonNilSlice(status.OS), Repos: nonNilSlice(status.Repos), Target: status.Target,
					References: nonNilSlice(status.References), Trusted: status.Trusted, Disabled: status.Disabled,
					Agents: nonNilSlice(status.Agents),
				})
			}
			return write(true, nonNilSlice(data), nil, materializeWarnings(lang, warnings))
		case "disable", "enable":
			if err := migrate.EnsureNoPending(root); err != nil {
				return fail(err)
			}
			if err := preflightWritable(cliStatePath(root)); err != nil {
				return fail(err)
			}
			enable := action.Name == "enable"
			result, err := ops.SetMCPEnabled(runner, ops.MCPStateOptions{
				Root: root, Name: *action.Arg, Enable: enable, MCP: mcpOptions(lang, nil, false), URLPolicy: policy,
			})
			if err != nil {
				return fail(err)
			}
			return write(true, mcpToggleData{Name: result.Name, Disabled: result.Disabled, Enabled: !result.Disabled,
				Agents: result.Agents, Entries: result.Entries}, nil, materializeWarnings(lang, result.Warnings))
		}
	case "config":
		if action.Name == "completion" {
			shell := ""
			if action.Arg != nil {
				shell = *action.Arg
			}
			script, ok := completionScript(shell)
			if !ok {
				return fail(failure.New(failure.CodeCLIInvalidValue, "error.cli.invalid_value",
					map[string]string{"flag": "config :completion", "value": shell}))
			}
			return write(true, map[string]string{"shell": shell, "script": script}, nil, nil)
		}
		if action.Name != "lang" {
			break
		}
		value := ""
		if action.Arg != nil {
			value = *action.Arg
		}
		if value == "" {
			return write(true, configLangData{Lang: lang, Origin: string(origin)}, nil, nil)
		}
		if !i18n.Supported(value) {
			return fail(failure.New(failure.CodeConfigInvalidLang, "error.config.invalid_lang", map[string]string{"lang": value}))
		}
		if loadErr != nil {
			if failure.Is(loadErr, failure.CodeFormatNewer) {
				return fail(loadErr)
			}
			return fail(failure.New(failure.CodeConfigUnreadable, "error.config.unreadable", map[string]string{"file": configPath}))
		}
		if cfg.Format.IsZero() {
			cfg.Format = config.SupportedFormat
		}
		cfg.Lang = value
		if err := config.Save(dir, cfg); err != nil {
			return fail(err)
		}
		return write(true, configLangData{Lang: value, Saved: true}, nil, nil)
	}

	return fail(failure.New(failure.CodeCLINotImplemented, "error.cli.not_implemented",
		map[string]string{"subject": inv.Subject, "action": ":" + action.Name}))
}

func jsonCommand(inv grammar.Invocation) string {
	if inv.Global.Version {
		return "--version"
	}
	if inv.Subject == "" {
		return ""
	}
	if len(inv.Actions) == 0 {
		return inv.Subject
	}
	return inv.Subject + " :" + inv.Actions[0].Name
}

func splitRepos(value string) []string {
	if value == "" || value == "all" {
		return nil
	}
	return strings.Split(value, ",")
}

func toJSONError(lang string, err error) *jsonError {
	var ferr *failure.Error
	if errors.As(err, &ferr) {
		params := errorDisplayParams(ferr)
		return &jsonError{Code: ferr.Code, Params: params, Message: i18n.T(lang, ferr.Key, params)}
	}
	return &jsonError{Code: failure.CodeGitFailed, Message: err.Error()}
}

func materializeWarnings(lang string, warnings []materialize.Warning) []jsonWarning {
	var out []jsonWarning
	for _, warning := range warnings {
		out = append(out, jsonWarning{Code: warning.Code, Params: warning.Params, Message: warningMessage(lang, warning)})
	}
	return out
}

func opsWarnings(lang string, warnings []ops.Warning) []jsonWarning {
	var out []jsonWarning
	for _, warning := range warnings {
		params := map[string]string{}
		for key, value := range warning.Params {
			params[key] = value
		}
		if warning.Reason != "" {
			params["reason"] = warning.Reason
		}
		out = append(out, jsonWarning{Code: warning.Code, Params: params, Message: warningMessage(lang, materialize.Warning{Code: warning.Code, Params: params})})
	}
	return out
}

func pushWarningsJSON(lang string, warnings []ops.Warning) []jsonWarning {
	return opsWarnings(lang, warnings)
}

// pendingFormatNewer refuses only files newer than this binary understands.
// Pending migrations are reported as warnings instead (loom :push).
func pendingFormatNewer(root string) error {
	files, err := migrate.Default().PendingProject(root)
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Status == migrate.Newer || file.Status == migrate.Unknown {
			return formaterr.Newer(file.Path, file.Found, file.Supported)
		}
	}
	return nil
}

func pendingWarnings(lang, root string) ([]jsonWarning, error) {
	files, err := migrate.Default().PendingProject(root)
	if err != nil {
		return nil, err
	}
	var out []jsonWarning
	for _, file := range files {
		if file.Status == migrate.NeedsMigration {
			out = append(out, jsonWarning{Code: "W_MIGRATE_PENDING", Params: map[string]string{"path": file.Path},
				Message: i18n.T(lang, "cli.project.status.migration_pending", map[string]string{
					"path": file.Path, "kind": file.Kind, "found": file.Found.String(), "supported": file.Supported.String(),
				})})
		}
	}
	return out, nil
}

// warningMessage translates a warning code, mirroring the text output.
func warningMessage(lang string, warning materialize.Warning) string {
	params := warning.Params
	switch warning.Code {
	case materialize.WTargetTracked:
		return i18n.T(lang, "warn.target.tracked", params)
	case materialize.WTargetExists:
		return i18n.T(lang, "warn.target.exists", params)
	case materialize.WLocalEdit:
		return i18n.T(lang, "warn.local_edit", params)
	case materialize.WStrategyFallback:
		return i18n.T(lang, "warn.strategy.fallback", params)
	case materialize.WCanonicalInvalid:
		return i18n.T(lang, "warn.canonical.invalid", params)
	case materialize.WAdapterKeyIgnored:
		return i18n.T(lang, "warn.adapter.key_ignored", params)
	case materialize.WAdapterInvalid:
		return i18n.T(lang, "warn.adapter.invalid", params)
	case materialize.WSkillScripts:
		return i18n.T(lang, "warn.skill.scripts", params)
	case materialize.WSkillLocalSource:
		return i18n.T(lang, "warn.skill.local_source", params)
	case materialize.WSkillLinkSkipped:
		return i18n.T(lang, "warn.skill.link_skipped", params)
	case ops.WImportConflict:
		return i18n.T(lang, "warn.import.conflict", params)
	case ops.WImportLinkSkipped:
		return i18n.T(lang, "warn.import.link_skipped", params)
	case ops.WImportTooLarge:
		return i18n.T(lang, "warn.import.too_large", params)
	case ops.WImportSecretSkipped:
		return i18n.T(lang, "warn.import.secret_skipped", params)
	case ops.WImportSkillInvalid:
		return i18n.T(lang, "warn.import.skill_invalid", params)
	case ops.WImportJSONCInvalid:
		return i18n.T(lang, "warn.import.jsonc_invalid", params)
	case ops.WImportLegacyAdapter:
		if params["keys"] != "" {
			return i18n.T(lang, "warn.import.legacy_adapter_keys", params)
		}
		return i18n.T(lang, "warn.import.legacy_adapter", params)
	case ops.WImportPermissions:
		return i18n.T(lang, "warn.import.permissions", params)
	case ops.WImportCleanupSkipped:
		return i18n.T(lang, "warn.import.cleanup_skipped", nil)
	case ops.WImportNothing:
		return i18n.T(lang, "warn.import.nothing", nil)
	case ops.WImportMCPDefault:
		return i18n.T(lang, "warn.import.mcp_default", params)
	case ops.WImportMCPField:
		return i18n.T(lang, "warn.import.mcp_field", params)
	case ops.WImportMCPSkipped:
		if strings.Contains(params["field"], "cwd") {
			return i18n.T(lang, "warn.import.mcp_skipped_cwd", params)
		}
		return i18n.T(lang, "warn.import.mcp_skipped", params)
	case ops.WKnowledgeSkillsAll:
		return i18n.T(lang, "warn.knowledge.skills_all", params)
	case ops.WKnowledgeLayerSkillsAll:
		return i18n.T(lang, "warn.knowledge.layer_skills_all", params)
	case ops.WMCPInvalid:
		return i18n.T(lang, "warn.mcp.invalid", params)
	case ops.WMCPMigrationPending:
		return i18n.T(lang, "warn.mcp.migration_pending", params)
	case ops.WMCPUntrusted:
		return i18n.T(lang, "warn.mcp.untrusted", params)
	case ops.WMCPVarMissing:
		return i18n.T(lang, "warn.mcp.var_missing", params)
	case ops.WMCPVarChars:
		return i18n.T(lang, "warn.mcp.var_chars", params)
	case ops.WMCPVarClaudeEmpty:
		return i18n.T(lang, "warn.mcp.var_claude_empty", params)
	case ops.WMCPOptionUnsupported:
		return i18n.T(lang, "warn.mcp.option_unsupported", params)
	case ops.WMCPArgsRef:
		return i18n.T(lang, "warn.mcp.args_ref", params)
	case ops.WMCPPlaceholder:
		return i18n.T(lang, "warn.mcp.placeholder", params)
	case ops.WMCPSecret:
		return i18n.T(lang, "warn.mcp.secret", params)
	case ops.WMCPExeMissing:
		return i18n.T(lang, "warn.mcp.exe_missing", params)
	case ops.WarningConfigWrite:
		return i18n.T(lang, "warn.config.write_failed", params)
	case "W_PUSH_SKIPPED":
		reason := params["reason"]
		switch reason {
		case "no-upstream":
			reason = i18n.T(lang, "warn.push.reason.no_upstream", nil)
		case "foreign-commits":
			reason = i18n.T(lang, "warn.push.reason.foreign_commits", nil)
		}
		if repo := params["repo"]; repo != "" {
			return i18n.T(lang, "warn.push_skipped_repo", map[string]string{"repo": repo, "reason": reason})
		}
		return i18n.T(lang, "warn.push_skipped", map[string]string{"reason": reason})
	case "W_PUSH_FAILED":
		return i18n.T(lang, "warn.push_failed", params)
	case "W_PUBLIC_REPO_PRIVATE_LOOM":
		return i18n.T(lang, "warn.public_repo_private_loom", nil)
	case ops.WarningTransportUnchanged:
		return i18n.T(lang, "warn.transport.unchanged", params)
	case WarningFormatFamilyUnknown:
		return i18n.T(lang, "warn.format.family_unknown", params)
	}
	return warning.Code
}
