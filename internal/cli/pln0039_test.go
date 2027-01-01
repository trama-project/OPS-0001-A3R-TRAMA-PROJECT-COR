package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

type p7FileType struct {
	name string
	rel  string
	git  string // "loom", "repo" or ""
}

var p7FileTypes = []p7FileType{
	{name: "manifest", rel: "loom/loom.json", git: "loom"},
	{name: "knowledge-main", rel: "loom/knowledge/main/knowledge.json", git: "loom"},
	{name: "knowledge-other", rel: "loom/knowledge/backend/knowledge.json", git: "loom"},
	{name: "mcp", rel: "loom/knowledge/main/mcp/db.json", git: "loom"},
	{name: "pointer", rel: "repos/api/.trama-loomref.json", git: "repo"},
	{name: "state", rel: ".trama/state.json"},
	{name: "ledger", rel: "loom/knowledge/main/context/imported/ledger.json", git: "loom"},
}

const p7LedgerEntry = "knowledge/main/context/imported/seed/notes.md"

func p7RunAt(t *testing.T, dir string, env func(string) string, args ...string) (string, string, int) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(old) }()
	var stdout, stderr bytes.Buffer
	code := runWithPolicy(args, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
	return stdout.String(), stderr.String(), code
}

func p7Write(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func p7SeedBare(t *testing.T, r gitx.Runner, scratch, bare, name string) {
	t.Helper()
	seed := filepath.Join(scratch, name)
	runGit(t, r, scratch, "init", "-b", "main", seed)
	p7Write(t, seed, "README.md", "base\n")
	runGit(t, r, seed, "add", "-A")
	runGit(t, r, seed, "commit", "-m", "base")
	runGit(t, r, seed, "remote", "add", "origin", "--", bare)
	runGit(t, r, seed, "push", "-u", "origin", "main")
}

// p7BuildTemplate builds one project with a cloned repo, a layer, a skill, an
// MCP server, an import ledger and a project-mode agent, and commits the loom.
func p7BuildTemplate(t *testing.T, env func(string) string, r gitx.Runner) string {
	t.Helper()
	template := t.TempDir()
	remotes := filepath.Join(template, "remotes")
	if err := os.MkdirAll(remotes, 0o755); err != nil {
		t.Fatal(err)
	}
	scratch := t.TempDir()
	for _, name := range []string{"loom", "api", "extra"} {
		bare := filepath.Join(remotes, name+".git")
		runGit(t, r, remotes, "init", "--bare", "-b", "main", bare)
		if name != "loom" {
			p7SeedBare(t, r, scratch, bare, "seed-"+name)
		}
	}
	loomBare := filepath.Join(remotes, "loom.git")
	apiBare := filepath.Join(remotes, "api.git")

	res, err := ops.NewProject(r, ops.ProjectNewOptions{
		Name: "demo", Dir: template, LoomRemote: fileURLOf(loomBare),
		Version: "test", URLPolicy: urlnorm.Policy{AllowFile: true},
	})
	if err != nil {
		t.Fatalf("NewProject: %v", err)
	}
	root := res.Root
	project := root

	sources := filepath.Join(template, "sources")
	p7Write(t, sources, "skill1/SKILL.md", "---\nname: demo\ndescription: Demo skill\n---\n# Demo\n")
	p7Write(t, sources, "skill2/SKILL.md", "---\nname: demo2\ndescription: Second skill\n---\n# Demo2\n")
	p7Write(t, sources, "importsrc/notes.md", "imported notes\n")
	p7Write(t, sources, "mcpnew.json", `{"mcpServers":{"mcpnew":{"url":"https://example.com/new"}}}`)

	commands := [][]string{
		{"repo", ":add", fileURLOf(apiBare)},
		{"knowledge", ":new", "backend"},
		{"skill", ":add", "--from", "path", filepath.Join(sources, "skill1")},
	}
	for _, args := range commands {
		stdout, stderr, code := p7RunAt(t, project, env, args...)
		if code != 0 {
			t.Fatalf("fixture %v = %q/%q/%d", args, stdout, stderr, code)
		}
	}
	p7Write(t, project, "loom/knowledge/main/mcp/db.json",
		`{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp"}`)
	ledger := `{"format":"cherenkov-1","entries":[{"path":"` + p7LedgerEntry +
		`","source":"seed","from":"path","kind":"imported","sha256":"00","imported_at":"2027-01-01T00:00:00Z","trama":"test","status":"pending"}]}`
	p7Write(t, project, "loom/knowledge/main/context/imported/ledger.json", ledger)
	commands = [][]string{
		{"agent", ":add", "--mode", "project", "claude"},
		{"loom", ":push"},
	}
	for _, args := range commands {
		stdout, stderr, code := p7RunAt(t, project, env, args...)
		if code != 0 {
			t.Fatalf("fixture %v = %q/%q/%d", args, stdout, stderr, code)
		}
	}
	return template
}

// p7Cell copies the project of the template; its remotes stay in the
// template path and are restored after each cell.
func p7Cell(t *testing.T, template string) string {
	t.Helper()
	cell := t.TempDir()
	if err := copyDirTree(filepath.Join(template, "demo"), filepath.Join(cell, "demo")); err != nil {
		t.Fatal(err)
	}
	return cell
}

func p7Inject(t *testing.T, cell string, ft p7FileType, r gitx.Runner) {
	t.Helper()
	project := filepath.Join(cell, "demo")
	path := filepath.Join(project, filepath.FromSlash(ft.rel))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, unknownFormatContent(t, raw), 0o644); err != nil {
		t.Fatal(err)
	}
	switch ft.git {
	case "loom":
		loom := filepath.Join(project, "loom")
		runGit(t, r, loom, "add", "-A")
		runGit(t, r, loom, "commit", "-m", "unknown format")
	case "repo":
		repo := filepath.Join(project, "repos", "api")
		runGit(t, r, repo, "add", "-A")
		runGit(t, r, repo, "commit", "-m", "unknown format")
	}
}

func p7Snapshot(t *testing.T, cell, template string) map[string]string {
	t.Helper()
	out := map[string]string{}
	project := filepath.Join(cell, "demo")
	for k, v := range snapshotTree(t, project) {
		out["project:"+k] = v
	}
	for k, v := range snapshotTree(t, filepath.Join(template, "remotes")) {
		out["remotes:"+k] = v
	}
	for _, rel := range []string{
		"demo/loom/.git/HEAD", "demo/loom/.git/config", "demo/loom/.git/refs/heads/main", "demo/loom/.git/packed-refs",
		"demo/repos/api/.git/HEAD", "demo/repos/api/.git/config", "demo/repos/api/.git/refs/heads/main", "demo/repos/api/.git/packed-refs",
	} {
		data, err := os.ReadFile(filepath.Join(cell, filepath.FromSlash(rel)))
		if err == nil {
			out["git:"+rel] = string(data)
		}
	}
	return out
}

type p7Command struct {
	name   string
	args   func(cell string, ft p7FileType) []string
	stopOn map[string]bool // file type names that stop with E_FORMAT_NEWER
}

func p7Commands(template string) []p7Command {
	all := map[string]bool{}
	for _, ft := range p7FileTypes {
		all[ft.name] = true
	}
	only := func(names ...string) map[string]bool {
		m := map[string]bool{}
		for _, name := range names {
			m[name] = true
		}
		return m
	}
	return []p7Command{
		{name: "project link", args: func(string, p7FileType) []string { return []string{"project", ":link"} }, stopOn: only("state")},
		{name: "project unlink", args: func(string, p7FileType) []string { return []string{"project", ":unlink"} }, stopOn: only("state")},
		{name: "project status", args: func(string, p7FileType) []string { return []string{"project", ":status"} }},
		{name: "project doctor", args: func(string, p7FileType) []string { return []string{"project", ":doctor"} }},
		{name: "project migrate", args: func(string, p7FileType) []string { return []string{"project", ":migrate"} }, stopOn: all},
		{name: "project builtins list", args: func(string, p7FileType) []string { return []string{"project", ":builtins"} }},
		{name: "project builtins toggle", args: func(string, p7FileType) []string {
			return []string{"project", ":builtins", "--disable", "cmd-trama-normalize"}
		}, stopOn: only("state")},
		{name: "loom pull", args: func(string, p7FileType) []string { return []string{"loom", ":pull"} }, stopOn: only("state")},
		{name: "loom push", args: func(string, p7FileType) []string { return []string{"loom", ":push"} }, stopOn: all},
		{name: "loom relocate", args: func(string, p7FileType) []string {
			return []string{"loom", ":relocate", fileURLOf(filepath.Join(template, "remotes", "loom2.git"))}
		}, stopOn: only("state", "pointer")},
		{name: "repo add", args: func(string, p7FileType) []string {
			return []string{"repo", ":add", fileURLOf(filepath.Join(template, "remotes", "extra.git"))}
		}, stopOn: only("manifest")},
		{name: "repo fetch", args: func(string, p7FileType) []string { return []string{"repo", ":fetch"} }},
		{name: "repo remove", args: func(string, p7FileType) []string { return []string{"repo", ":remove", "api"} }, stopOn: only("manifest", "pointer")},
		{name: "repo list", args: func(string, p7FileType) []string { return []string{"repo", ":list"} }},
		{name: "repo check", args: func(string, p7FileType) []string { return []string{"repo", ":check"} }},
		{name: "repo relocate", args: func(string, p7FileType) []string {
			return []string{"repo", ":relocate", "--name", "api", fileURLOf(filepath.Join(template, "remotes", "extra.git"))}
		}, stopOn: only("manifest")},
		{name: "agent add", args: func(string, p7FileType) []string {
			return []string{"agent", ":add", "--mode", "project", "opencode"}
		}, stopOn: only("state")},
		{name: "agent remove", args: func(string, p7FileType) []string { return []string{"agent", ":remove", "claude"} }, stopOn: only("state")},
		{name: "agent list", args: func(string, p7FileType) []string { return []string{"agent", ":list"} }},
		{name: "skill add", args: func(string, p7FileType) []string {
			return []string{"skill", ":add", "--from", "path", filepath.Join(template, "sources", "skill2")}
		}, stopOn: only("manifest", "knowledge-main", "state")},
		{name: "skill update", args: func(string, p7FileType) []string { return []string{"skill", ":update", "demo"} }, stopOn: only("manifest", "state")},
		{name: "skill remove", args: func(string, p7FileType) []string { return []string{"skill", ":remove", "demo"} }, stopOn: only("manifest", "state")},
		{name: "skill list", args: func(string, p7FileType) []string { return []string{"skill", ":list"} }},
		{name: "skill enable", args: func(string, p7FileType) []string { return []string{"skill", ":enable", "demo"} }, stopOn: only("knowledge-main", "state")},
		{name: "skill disable other", args: func(string, p7FileType) []string {
			return []string{"skill", ":disable", "--knowledge", "backend", "demo"}
		}, stopOn: only("knowledge-other", "state")},
		{name: "skill segregate", args: func(string, p7FileType) []string { return []string{"skill", ":segregate"} }, stopOn: only("knowledge-main", "state")},
		{name: "knowledge import", args: func(string, p7FileType) []string {
			return []string{"knowledge", ":import", "--from", "path", filepath.Join(template, "sources", "importsrc")}
		}, stopOn: only("manifest", "knowledge-main", "state", "ledger")},
		{name: "knowledge imports", args: func(string, p7FileType) []string { return []string{"knowledge", ":imports"} }},
		{name: "knowledge settle", args: func(string, p7FileType) []string {
			return []string{"knowledge", ":settle", p7LedgerEntry}
		}, stopOn: only("ledger")},
		{name: "knowledge new", args: func(string, p7FileType) []string { return []string{"knowledge", ":new", "backend2"} }},
		{name: "knowledge assign", args: func(string, p7FileType) []string {
			return []string{"knowledge", ":assign", "--to", "backend", "api"}
		}, stopOn: only("manifest", "state")},
		{name: "knowledge list", args: func(string, p7FileType) []string { return []string{"knowledge", ":list"} }},
		{name: "knowledge remove", args: func(string, p7FileType) []string { return []string{"knowledge", ":remove", "backend"} }, stopOn: only("knowledge-other")},
		{name: "mcp add", args: func(string, p7FileType) []string {
			return []string{"mcp", ":add", "--file", filepath.Join(template, "sources", "mcpnew.json")}
		}},
		{name: "mcp show", args: func(string, p7FileType) []string { return []string{"mcp", ":show"} }},
		{name: "mcp remove", args: func(string, p7FileType) []string { return []string{"mcp", ":remove", "db"} }, stopOn: only("mcp")},
		{name: "mcp list", args: func(string, p7FileType) []string { return []string{"mcp", ":list"} }},
		{name: "mcp disable", args: func(string, p7FileType) []string { return []string{"mcp", ":disable", "db"} }, stopOn: only("state")},
		{name: "mcp enable", args: func(string, p7FileType) []string { return []string{"mcp", ":enable", "db"} }, stopOn: only("state")},
	}
}

func p7SetStdin(t *testing.T, reader string) {
	t.Helper()
	stdinIsTerminal = func() bool { return true }
	stdinReader = strings.NewReader(reader)
}

func TestUnknownFamilyMatrixText(t *testing.T) {
	skipShort(t)
	oldTerminal, oldReader := stdinIsTerminal, stdinReader
	oldProbe := doctorProbe
	t.Cleanup(func() {
		stdinIsTerminal, stdinReader = oldTerminal, oldReader
		doctorProbe = oldProbe
	})
	doctorProbe = func(driver.Probe) (string, error) { return "", errors.New("not installed") }
	stdinIsTerminal = func() bool { return false }

	env := knowledgeTestEnv(t)
	r, err := gitx.New(os.Environ)
	if err != nil {
		t.Skip("git is not available")
	}
	template := p7BuildTemplate(t, env, r)
	pristine := filepath.Join(t.TempDir(), "remotes")
	if err := copyDirTree(filepath.Join(template, "remotes"), pristine); err != nil {
		t.Fatal(err)
	}
	restoreRemotes := func() {
		_ = os.RemoveAll(filepath.Join(template, "remotes"))
		if err := copyDirTree(pristine, filepath.Join(template, "remotes")); err != nil {
			t.Fatal(err)
		}
	}
	commands := p7Commands(template)

	for _, ft := range p7FileTypes {
		for _, cmd := range commands {
			name := fmt.Sprintf("%s/%s", ft.name, cmd.name)
			t.Run(name, func(t *testing.T) {
				cell := p7Cell(t, template)
				defer os.RemoveAll(cell)
				defer restoreRemotes()
				p7Inject(t, cell, ft, r)
				project := filepath.Join(cell, "demo")
				before := p7Snapshot(t, cell, template)
				p7SetStdin(t, "y\n")

				args := cmd.args(template, ft)
				stdout, stderr, code := p7RunAt(t, project, env, args...)
				stopped := cmd.stopOn[ft.name]
				if stopped {
					if code != 1 || !strings.Contains(stderr, "[error] ") ||
						!strings.Contains(stderr, "casimir-1 of unknown family casimir") ||
						strings.Contains(stderr, "[warn]") {
						t.Errorf("%v = %q/%q/%d, want E_FORMAT_NEWER without a warning", args, stdout, stderr, code)
					}
					requireSameSnapshot(t, name, before, p7Snapshot(t, cell, template))
					return
				}
				warning := warnLine(i18n.T("en", "warn.format.family_unknown", map[string]string{
					"files": ft.rel, "family": "casimir", "supported": "cherenkov-1",
				}))
				if code != 0 {
					t.Errorf("%v = %q/%q/%d, want success with warning %q", args, stdout, stderr, code, warning)
				}
				if got := strings.Count(stderr, warning); got != 1 {
					t.Errorf("%v warning count = %d, want 1; stderr %q", args, got, stderr)
				}
			})
		}
	}
}

func TestUnknownFamilyMatrixJSON(t *testing.T) {
	skipShort(t)
	oldTerminal, oldReader := stdinIsTerminal, stdinReader
	oldProbe := doctorProbe
	t.Cleanup(func() {
		stdinIsTerminal, stdinReader = oldTerminal, oldReader
		doctorProbe = oldProbe
	})
	doctorProbe = func(driver.Probe) (string, error) { return "", errors.New("not installed") }
	stdinIsTerminal = func() bool { return false }

	env := knowledgeTestEnv(t)
	r, err := gitx.New(os.Environ)
	if err != nil {
		t.Skip("git is not available")
	}
	template := p7BuildTemplate(t, env, r)
	pristine := filepath.Join(t.TempDir(), "remotes")
	if err := copyDirTree(filepath.Join(template, "remotes"), pristine); err != nil {
		t.Fatal(err)
	}
	restoreRemotes := func() {
		_ = os.RemoveAll(filepath.Join(template, "remotes"))
		if err := copyDirTree(pristine, filepath.Join(template, "remotes")); err != nil {
			t.Fatal(err)
		}
	}
	all := p7Commands(template)
	names := []string{
		"project status", "project link", "loom push", "repo remove",
		"skill enable", "knowledge remove", "mcp remove",
	}
	var commands []p7Command
	for _, name := range names {
		for _, cmd := range all {
			if cmd.name == name {
				commands = append(commands, cmd)
			}
		}
	}

	for _, ft := range p7FileTypes {
		for _, cmd := range commands {
			name := fmt.Sprintf("%s/%s", ft.name, cmd.name)
			t.Run(name, func(t *testing.T) {
				cell := p7Cell(t, template)
				defer os.RemoveAll(cell)
				defer restoreRemotes()
				p7Inject(t, cell, ft, r)
				project := filepath.Join(cell, "demo")
				before := p7Snapshot(t, cell, template)
				p7SetStdin(t, "y\n")

				args := append([]string{"--json"}, cmd.args(template, ft)...)
				stdout, stderr, code := p7RunAt(t, project, env, args...)
				if stderr != "" {
					t.Fatalf("%v stderr = %q, want empty", args, stderr)
				}
				var envelope struct {
					OK    bool `json:"ok"`
					Error *struct {
						Code    string            `json:"code"`
						Params  map[string]string `json:"params"`
						Message string            `json:"message"`
					} `json:"error"`
					Warnings []struct {
						Code    string            `json:"code"`
						Params  map[string]string `json:"params"`
						Message string            `json:"message"`
					} `json:"warnings"`
				}
				if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
					t.Fatalf("%v json: %v\n%s", args, err, stdout)
				}
				stopped := cmd.stopOn[ft.name]
				if stopped {
					if code != 1 || envelope.OK || envelope.Error == nil ||
						envelope.Error.Code != "E_FORMAT_NEWER" ||
						envelope.Error.Params["family"] != "casimir" ||
						!strings.HasSuffix(filepath.ToSlash(envelope.Error.Params["file"]), ft.rel) ||
						!strings.Contains(envelope.Error.Message, "unknown family casimir") ||
						len(envelope.Warnings) != 0 {
						t.Errorf("%v envelope = %+v code %d, want E_FORMAT_NEWER without warnings", args, envelope, code)
					}
					requireSameSnapshot(t, name, before, p7Snapshot(t, cell, template))
					return
				}
				if code != 0 || !envelope.OK || envelope.Error != nil {
					t.Errorf("%v envelope = %+v code %d, want success", args, envelope, code)
				}
				params := map[string]string{"files": ft.rel, "family": "casimir", "supported": "cherenkov-1"}
				message := i18n.T("en", "warn.format.family_unknown", params)
				count := 0
				for _, warning := range envelope.Warnings {
					if warning.Code != WarningFormatFamilyUnknown {
						continue
					}
					count++
					if !reflect.DeepEqual(warning.Params, params) || warning.Message != message {
						t.Errorf("%v warning = %+v, want %+v %q", args, warning, params, message)
					}
				}
				if count != 1 {
					t.Errorf("%v warnings = %+v, want one W_FORMAT_FAMILY_UNKNOWN", args, envelope.Warnings)
				}
			})
		}
	}
}

func TestUnreadableUnknownMCPStopsAndKeepsMaterialized(t *testing.T) {
	skipShort(t)
	env, _ := formatTestEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/db.json",
		`{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp"}`)
	if stdout, stderr, code := run("agent", ":add", "--mode", "project", "claude"); code != 0 {
		t.Fatalf("agent :add = %q/%q/%d", stdout, stderr, code)
	}
	mcpTarget := filepath.Join(root, ".mcp.json")
	beforeTarget, err := os.ReadFile(mcpTarget)
	if err != nil {
		t.Fatalf("materialized MCP target missing: %v", err)
	}

	writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/db.json",
		`{"format":"casimir-1","type":"remote","url":"https://example.com/mcp","extra":true}`)
	before := snapshotTree(t, root)
	stdout, stderr, code := run("project", ":link")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "[error] ") ||
		!strings.Contains(stderr, "casimir-1 of unknown family casimir") ||
		strings.Contains(stderr, "[warn]") {
		t.Fatalf("project :link = %q/%q/%d, want E_FORMAT_NEWER without warning", stdout, stderr, code)
	}
	requireSameSnapshot(t, "unreadable MCP link", before, snapshotTree(t, root))
	afterTarget, err := os.ReadFile(mcpTarget)
	if err != nil || !bytes.Equal(beforeTarget, afterTarget) {
		t.Errorf("materialized MCP target changed or disappeared: %q, %v", afterTarget, err)
	}

	stdout, stderr, code = run("mcp", ":list")
	if code != 1 || !strings.Contains(stderr, "casimir-1 of unknown family casimir") || strings.Contains(stderr, "[warn]") {
		t.Errorf("mcp :list = %q/%q/%d, want E_FORMAT_NEWER without warning", stdout, stderr, code)
	}
	requireSameSnapshot(t, "unreadable MCP list", before, snapshotTree(t, root))
}

func TestCherenkovTwoStillStopsReadAndWrite(t *testing.T) {
	skipShort(t)
	cases := []struct {
		name string
		rel  string
	}{
		{"manifest", "loom/loom.json"},
		{"knowledge", "loom/knowledge/main/knowledge.json"},
		{"state", ".trama/state.json"},
		{"mcp", "loom/knowledge/main/mcp/db.json"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env, _ := formatTestEnv(t)
			_, root, run := newCLIMCPProject(t, env)
			writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/db.json",
				`{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp"}`)
			path := filepath.Join(root, filepath.FromSlash(tc.rel))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(raw), `"cherenkov-1"`, `"cherenkov-2"`, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			before := snapshotTree(t, root)
			stdout, stderr, code := run("project", ":status")
			if code != 1 || !strings.Contains(stderr, "uses format cherenkov-2, newer than supported") || strings.Contains(stderr, "[warn]") {
				t.Errorf("project :status = %q/%q/%d, want E_FORMAT_NEWER error.format.newer", stdout, stderr, code)
			}
			requireSameSnapshot(t, "cherenkov-2 "+tc.name, before, snapshotTree(t, root))
		})
	}
}

func TestConfigUnknownFamilyDoesNotAddFormatNotice(t *testing.T) {
	skipShort(t)
	env, _ := formatTestEnv(t)
	cfgDir, err := config.Dir(runtime.GOOS, env)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	configPath := config.Path(cfgDir)
	content := []byte(`{"format":"casimir-1","lang":"es"}`)
	if err := os.WriteFile(configPath, content, 0o644); err != nil {
		t.Fatal(err)
	}
	_, root, run := newCLIMCPProject(t, env)
	stdout, stderr, code := run("project", ":status")
	if code != 0 {
		t.Fatalf("project :status = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stderr, "ignoring configuration") {
		t.Errorf("stderr = %q, want the config ignored warning", stderr)
	}
	if strings.Contains(stderr, "unknown family") || strings.Contains(stderr, "W_FORMAT_FAMILY_UNKNOWN") {
		t.Errorf("stderr = %q, want no W_FORMAT_FAMILY_UNKNOWN notice", stderr)
	}
	after, err := os.ReadFile(configPath)
	if err != nil || !bytes.Equal(after, content) {
		t.Errorf("config changed: %q, %v", after, err)
	}
	_ = root
}
