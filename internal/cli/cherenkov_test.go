package cli

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/config"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

var cherenkov1 = formatid.ID{Family: "cherenkov", Version: 1}

// setFileFormat rewrites only the top-level "format" value of a JSON file.
func setFileFormat(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["format"] = value
	writeJSONDocument(t, path, doc)
}

func writeJSONDocument(t *testing.T, path string, doc any) {
	t.Helper()
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(out, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func formatOfFile(t *testing.T, path string) formatid.ID {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var header struct {
		Format formatid.ID `json:"format"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return header.Format
}

func snapshotTree(t *testing.T, root string, extra ...string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = string(raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range extra {
		raw, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			files["extra:"+path] = "<absent>"
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		files["extra:"+path] = string(raw)
	}
	return files
}

func requireSameSnapshot(t *testing.T, name string, before, after map[string]string) {
	t.Helper()
	if reflect.DeepEqual(before, after) {
		return
	}
	for path, content := range before {
		if after[path] != content {
			t.Errorf("%s changed file %s", name, path)
		}
	}
	for path := range after {
		if _, ok := before[path]; !ok {
			t.Errorf("%s created file %s", name, path)
		}
	}
}

func dirEmpty(t *testing.T, dir string) bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return true
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(entries) == 0
}

type historicalProject struct {
	r          gitx.Runner
	root       string
	run        func(...string) (string, string, int)
	env        func(string) string
	configPath string
	loomURL    string
	repoURL    string
	clone      string
}

// buildHistoricalProject creates a project shaped like 1.0.0, 1.2.0 or
// 1.7.0 and publishes its loom and pointer.
func buildHistoricalProject(t *testing.T, shape string) *historicalProject {
	t.Helper()
	env := knowledgeTestEnv(t)
	r, root, run := newCLIMCPProject(t, env)
	cfgDir, err := config.Dir(runtime.GOOS, env)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	configPath := config.Path(cfgDir)
	if err := os.WriteFile(configPath, []byte(`{"format":1,"lang":"en"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	clone := filepath.Join(root, "repos", "api")
	statePath := filepath.Join(root, ".trama", "state.json")
	manifestPath := filepath.Join(root, "loom", "loom.json")
	knowledgePath := filepath.Join(root, "loom", "knowledge", "main", "knowledge.json")
	pointerPath := filepath.Join(clone, ".trama-loomref.json")

	setFileFormat(t, statePath, 1)
	setFileFormat(t, knowledgePath, 1)
	setFileFormat(t, pointerPath, 1)

	switch shape {
	case "1.0.0":
		setFileFormat(t, manifestPath, 1)
	case "1.2.0":
		setFileFormat(t, manifestPath, 1)
		writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/db.json",
			`{"format":1,"type":"remote","url":"https://example.com/mcp","repos":["*"]}`)
	case "1.7.0":
		setFileFormat(t, manifestPath, 2)
		raw, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		repos, ok := doc["repos"].([]any)
		if !ok || len(repos) == 0 {
			t.Fatalf("manifest repos = %#v", doc["repos"])
		}
		repos[0].(map[string]any)["knowledge"] = "backend"
		writeJSONDocument(t, manifestPath, doc)
		writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/backend/knowledge.json",
			`{"format":1,"skills":[],"agents":[],"expose":{"documents":[],"tools":[]}}`)
		writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/mcp/db.json",
			`{"format":2,"type":"remote","url":"https://example.com/mcp"}`)
		writeCLIFile(t, filepath.Join(root, "loom"), "knowledge/main/context/imported/ledger.json",
			`{"format":1,"entries":[]}`)
	default:
		t.Fatalf("unknown historical shape %q", shape)
	}

	runGit(t, r, clone, "add", "--", ".trama-loomref.json")
	runGit(t, r, clone, "commit", "-m", "legacy pointer")
	runGit(t, r, clone, "push", "origin", "main")
	if _, _, code := run("loom", ":push"); code != 0 {
		t.Fatalf("historical loom :push exit %d", code)
	}
	loomURL := runGit(t, r, filepath.Join(root, "loom"), "remote", "get-url", "origin")
	repoURL := runGit(t, r, clone, "remote", "get-url", "origin")
	return &historicalProject{
		r: r, root: root, run: run, env: env, configPath: configPath,
		loomURL: loomURL, repoURL: repoURL, clone: clone,
	}
}

func (p *historicalProject) assertAllFormats(t *testing.T, shape string) {
	t.Helper()
	paths := []string{
		filepath.Join(p.root, ".trama", "state.json"),
		filepath.Join(p.root, "loom", "loom.json"),
		filepath.Join(p.root, "loom", "knowledge", "main", "knowledge.json"),
		filepath.Join(p.root, "repos", "api", ".trama-loomref.json"),
		p.configPath,
	}
	if shape != "1.0.0" {
		paths = append(paths, filepath.Join(p.root, "loom", "knowledge", "main", "mcp", "db.json"))
	}
	if shape == "1.7.0" {
		paths = append(paths,
			filepath.Join(p.root, "loom", "knowledge", "backend", "knowledge.json"),
			filepath.Join(p.root, "loom", "knowledge", "main", "context", "imported", "ledger.json"))
	}
	for _, path := range paths {
		if got := formatOfFile(t, path); got != cherenkov1 {
			t.Errorf("%s format = %s, want cherenkov-1", path, got.String())
		}
	}
}

func TestMigrateHistoricalProjectsToCherenkov(t *testing.T) {
	skipShort(t)
	for _, shape := range []string{"1.0.0", "1.2.0", "1.7.0"} {
		t.Run(shape, func(t *testing.T) {
			project := buildHistoricalProject(t, shape)
			t.Chdir(project.root)

			stdout, stderr, code := project.run("--json", "project", ":migrate")
			if code != 0 || stderr != "" {
				t.Fatalf("project :migrate = %q/%q/%d", stdout, stderr, code)
			}
			var envelope struct {
				OK   bool `json:"ok"`
				Data struct {
					Files []struct {
						Kind string `json:"kind"`
					} `json:"files"`
					Migrated int    `json:"migrated"`
					UpToDate bool   `json:"up_to_date"`
					Backup   string `json:"backup"`
				} `json:"data"`
			}
			if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
				t.Fatalf("json: %v\n%s", err, stdout)
			}
			if !envelope.OK || envelope.Data.UpToDate || envelope.Data.Migrated == 0 || envelope.Data.Backup == "" {
				t.Fatalf("envelope = %+v", envelope)
			}
			kinds := map[string]bool{}
			for _, file := range envelope.Data.Files {
				kinds[file.Kind] = true
			}
			if shape == "1.7.0" {
				for _, kind := range []string{"loom", "knowledge", "mcp", "pointer", "state", "ledger", "config"} {
					if !kinds[kind] {
						t.Errorf("shape %s plan lacks kind %s: %+v", shape, kind, envelope.Data.Files)
					}
				}
			}
			if shape == "1.2.0" && !kinds["mcp"] {
				t.Errorf("shape 1.2 plan lacks mcp: %+v", envelope.Data.Files)
			}
			project.assertAllFormats(t, shape)
			if raw, err := os.ReadFile(project.configPath + ".bak"); err != nil || string(raw) != `{"format":1,"lang":"en"}` {
				t.Errorf("config backup = %q, %v", raw, err)
			}
			if shape == "1.2.0" {
				raw, err := os.ReadFile(filepath.Join(project.root, "loom", "knowledge", "main", "mcp", "db.json"))
				if err != nil {
					t.Fatal(err)
				}
				var doc map[string]any
				if err := json.Unmarshal(raw, &doc); err != nil {
					t.Fatal(err)
				}
				if _, ok := doc["repos"]; ok {
					t.Errorf("migrated 1.2 MCP still has repos: %s", raw)
				}
			}

			// The second execution changes no byte, creates no backup and no commit.
			before := snapshotTree(t, project.root, project.configPath, project.configPath+".bak")
			loomHead := runGit(t, project.r, filepath.Join(project.root, "loom"), "rev-parse", "HEAD")
			repoHead := runGit(t, project.r, project.clone, "rev-parse", "HEAD")
			stdout, stderr, code = project.run("--json", "project", ":migrate")
			if code != 0 || stderr != "" {
				t.Fatalf("second project :migrate = %q/%q/%d", stdout, stderr, code)
			}
			envelope.OK = false
			envelope.Data.UpToDate = false
			envelope.Data.Files = nil
			envelope.Data.Migrated = -1
			if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
				t.Fatalf("json second: %v\n%s", err, stdout)
			}
			if !envelope.OK || !envelope.Data.UpToDate || envelope.Data.Migrated != 0 || len(envelope.Data.Files) != 0 {
				t.Errorf("second run = %+v", envelope)
			}
			requireSameSnapshot(t, "second migrate", before,
				snapshotTree(t, project.root, project.configPath, project.configPath+".bak"))
			if got := runGit(t, project.r, filepath.Join(project.root, "loom"), "rev-parse", "HEAD"); got != loomHead {
				t.Errorf("second migrate moved loom HEAD %s -> %s", loomHead, got)
			}
			if got := runGit(t, project.r, project.clone, "rev-parse", "HEAD"); got != repoHead {
				t.Errorf("second migrate moved repo HEAD %s -> %s", repoHead, got)
			}
		})
	}
}

func TestBinaryWritesCherenkovInEveryFileType(t *testing.T) {
	skipShort(t)
	env := knowledgeTestEnv(t)
	r, root, run := newCLIMCPProject(t, env)
	t.Chdir(root)

	// A second knowledge layer created by the binary.
	stdout, stderr, code := run("knowledge", ":new", "extra")
	if code != 0 || stderr != "" {
		t.Fatalf("knowledge :new = %q/%q/%d", stdout, stderr, code)
	}
	if got := formatOfFile(t, filepath.Join(root, "loom", "knowledge", "extra", "knowledge.json")); got != cherenkov1 {
		t.Errorf("new knowledge format = %s, want cherenkov-1", got)
	}

	// Importing a repository with a canonical MCP source writes the MCP file
	// and the ledger.
	clone := filepath.Join(root, "repos", "api")
	writeRepoFile(t, clone, ".mcp.json", `{"mcpServers":{"remote":{"type":"http","url":"https://example.com/mcp"}}}`)
	if err := os.MkdirAll(filepath.Join(clone, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeRepoFile(t, filepath.Join(clone, ".claude"), "settings.json", `{}`)
	stdout, stderr, code = run("knowledge", ":import", "--from", "repo", "--clean", "no", "api")
	if code != 0 {
		t.Fatalf("knowledge :import = %q/%q/%d", stdout, stderr, code)
	}
	mcpPath := filepath.Join(root, "loom", "knowledge", "main", "mcp", "remote.json")
	if _, err := os.Stat(mcpPath); err != nil {
		t.Fatalf("imported MCP file missing: %v", err)
	}
	if got := formatOfFile(t, mcpPath); got != cherenkov1 {
		t.Errorf("MCP format = %s, want cherenkov-1", got)
	}
	ledgerPath := filepath.Join(root, "loom", "knowledge", "main", "context", "imported", "ledger.json")
	if _, err := os.Stat(ledgerPath); err != nil {
		t.Fatalf("ledger missing: %v", err)
	}
	if got := formatOfFile(t, ledgerPath); got != cherenkov1 {
		t.Errorf("ledger format = %s, want cherenkov-1", got)
	}

	// config :lang writes the global configuration in cherenkov-1.
	stdout, stderr, code = run("config", ":lang", "es")
	if code != 0 || stderr != "" {
		t.Fatalf("config :lang = %q/%q/%d", stdout, stderr, code)
	}
	cfgDir, err := config.Dir(runtime.GOOS, env)
	if err != nil {
		t.Fatal(err)
	}
	if got := formatOfFile(t, config.Path(cfgDir)); got != cherenkov1 {
		t.Errorf("config format = %s, want cherenkov-1", got)
	}

	for _, path := range []string{
		filepath.Join(root, ".trama", "state.json"),
		filepath.Join(root, "loom", "loom.json"),
		filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"),
		filepath.Join(root, "repos", "api", ".trama-loomref.json"),
	} {
		if got := formatOfFile(t, path); got != cherenkov1 {
			t.Errorf("%s format = %s, want cherenkov-1", path, got.String())
		}
	}
	_ = r
}

func expectedPendingError(t *testing.T, root string) string {
	t.Helper()
	files, err := migrate.Default().PendingProject(root)
	if err != nil {
		t.Fatal(err)
	}
	var pending []string
	for _, file := range files {
		if file.Status == migrate.NeedsMigration {
			pending = append(pending, file.Path+" ("+file.Found.String()+"->"+file.Supported.String()+")")
		}
	}
	return errLine(i18n.T("en", "error.migrate.pending", map[string]string{"files": strings.Join(pending, ", ")}))
}

func TestOldProjectCommandsBlockedAndExceptions(t *testing.T) {
	skipShort(t)
	project := buildHistoricalProject(t, "1.7.0")
	t.Chdir(project.root)
	before := snapshotTree(t, project.root, project.configPath, project.configPath+".bak")
	loomHead := runGit(t, project.r, filepath.Join(project.root, "loom"), "rev-parse", "HEAD")
	repoHead := runGit(t, project.r, project.clone, "rev-parse", "HEAD")
	wantPending := expectedPendingError(t, project.root)

	blocked := [][]string{
		{"repo", ":list"},
		{"repo", ":check"},
		{"repo", ":fetch"},
		{"repo", ":remove", "api"},
		{"agent", ":list"},
		{"agent", ":add", "--mode", "project", "claude"},
		{"skill", ":list"},
		{"skill", ":remove", "missing"},
		{"knowledge", ":list"},
		{"knowledge", ":imports"},
		{"knowledge", ":settle", "--all"},
		{"mcp", ":list"},
		{"mcp", ":disable", "db"},
		{"project", ":builtins"},
		{"project", ":builtins", "--disable", "cmd-trama-normalize"},
		{"project", ":link"},
		{"project", ":unlink"},
	}
	for _, args := range blocked {
		stdout, stderr, code := project.run(args...)
		if code != 1 || stdout != "" || stderr != wantPending {
			t.Errorf("%v = %q/%q/%d, want pending error /%q/1", args, stdout, stderr, code, wantPending)
		}
		jsonOut, jsonErr, jsonCode := project.run(append([]string{"--json"}, args...)...)
		if jsonCode != 1 || jsonErr != "" {
			t.Errorf("--json %v = %q/%q/%d", args, jsonOut, jsonErr, jsonCode)
		}
		var envelope struct {
			OK    bool `json:"ok"`
			Error struct {
				Code   string            `json:"code"`
				Params map[string]string `json:"params"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(jsonOut), &envelope); err != nil {
			t.Fatalf("--json %v: %v\n%s", args, err, jsonOut)
		}
		if envelope.OK || envelope.Error.Code != "E_MIGRATE_PENDING" {
			t.Errorf("--json %v envelope = %+v", args, envelope)
		}
	}

	// status and doctor warn and keep exit code 0.
	stdout, stderr, code := project.run("project", ":status")
	if code != 0 || stdout == "" || !strings.Contains(stderr, "pending migration:") {
		t.Errorf("project :status = %q/%q/%d", stdout, stderr, code)
	}
	stdout, stderr, code = project.run("project", ":doctor")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "migration.pending") {
		t.Errorf("project :doctor = %q/%q/%d", stdout, stderr, code)
	}
	for _, tc := range []struct {
		args []string
		code string
	}{
		{[]string{"--json", "project", ":status"}, `"W_MIGRATE_PENDING"`},
		{[]string{"--json", "project", ":doctor"}, `"migration.pending"`},
	} {
		out, errOut, code := project.run(tc.args...)
		if code != 0 || errOut != "" || !strings.Contains(out, tc.code) {
			t.Errorf("%v = %q/%q/%d, want %s", tc.args, out, errOut, code, tc.code)
		}
	}

	// help, version, config and completion are exempt.
	for _, args := range [][]string{
		{"--version"},
		{"help"},
		{"config", ":lang"},
		{"config", ":completion", "bash"},
	} {
		out, errOut, code := project.run(args...)
		if code != 0 || out == "" || errOut != "" {
			t.Errorf("%v = %q/%q/%d, want success", args, out, errOut, code)
		}
	}

	requireSameSnapshot(t, "blocked commands", before,
		snapshotTree(t, project.root, project.configPath, project.configPath+".bak"))
	if got := runGit(t, project.r, filepath.Join(project.root, "loom"), "rev-parse", "HEAD"); got != loomHead {
		t.Errorf("loom HEAD moved %s -> %s", loomHead, got)
	}
	if got := runGit(t, project.r, project.clone, "rev-parse", "HEAD"); got != repoHead {
		t.Errorf("repo HEAD moved %s -> %s", repoHead, got)
	}
	if !dirEmpty(t, filepath.Join(project.root, ".trama", "backup")) {
		t.Error("blocked commands created a backup")
	}
}

func TestLoomPullOnOldAndMigratedProjects(t *testing.T) {
	skipShort(t)
	for _, mode := range []string{"old", "migrated"} {
		t.Run(mode, func(t *testing.T) {
			var project *historicalProject
			if mode == "old" {
				project = buildHistoricalProject(t, "1.7.0")
			} else {
				env := knowledgeTestEnv(t)
				r, root, run := newCLIMCPProject(t, env)
				loom := filepath.Join(root, "loom")
				if _, _, code := run("loom", ":push"); code != 0 {
					t.Fatalf("baseline loom :push exit %d", code)
				}
				project = &historicalProject{
					r: r, root: root, run: run, env: env,
					loomURL: runGit(t, r, loom, "remote", "get-url", "origin"),
					clone:   filepath.Join(root, "repos", "api"),
				}
			}
			other := filepath.Join(t.TempDir(), "other")
			runGit(t, project.r, "", "clone", "--", project.loomURL, other)
			writeRepoFile(t, other, "documents/note.md", "note\n")
			runGit(t, project.r, other, "add", "-A")
			runGit(t, project.r, other, "commit", "-m", "docs: note")
			runGit(t, project.r, other, "push", "origin", "main")

			manifestPath := filepath.Join(project.root, "loom", "loom.json")
			pointerPath := filepath.Join(project.clone, ".trama-loomref.json")
			manifestBefore, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			pointerBefore, err := os.ReadFile(pointerPath)
			if err != nil {
				t.Fatal(err)
			}
			t.Chdir(project.root)
			stdout, stderr, code := project.run("loom", ":pull")
			if code != 0 || stderr != "" {
				t.Fatalf("loom :pull = %q/%q/%d", stdout, stderr, code)
			}
			if got := formatOfFile(t, filepath.Join(project.root, ".trama", "state.json")); got != cherenkov1 {
				t.Errorf("state format = %s, want cherenkov-1", got)
			}
			manifestAfter, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "old" && string(manifestAfter) != string(manifestBefore) {
				t.Error("loom :pull rewrote the old manifest")
			}
			pointerAfter, err := os.ReadFile(pointerPath)
			if err != nil {
				t.Fatal(err)
			}
			if string(pointerAfter) != string(pointerBefore) {
				t.Error("loom :pull rewrote the pointer")
			}
		})
	}
}

func TestProjectJoinOnOldAndMigratedProjects(t *testing.T) {
	skipShort(t)
	for _, mode := range []string{"old", "migrated"} {
		t.Run(mode, func(t *testing.T) {
			var loomURL string
			var env func(string) string
			if mode == "old" {
				project := buildHistoricalProject(t, "1.7.0")
				loomURL = project.loomURL
				env = project.env
			} else {
				env = knowledgeTestEnv(t)
				r, root, run := newCLIMCPProject(t, env)
				if _, _, code := run("loom", ":push"); code != 0 {
					t.Fatalf("baseline loom :push exit %d", code)
				}
				loomURL = runGit(t, r, filepath.Join(root, "loom"), "remote", "get-url", "origin")
			}
			dir := t.TempDir()
			t.Chdir(dir)
			joinRun := func(args ...string) (string, string, int) {
				var stdout, stderr bytes.Buffer
				code := runWithPolicy(args, env, &stdout, &stderr, urlnorm.Policy{AllowFile: true})
				return stdout.String(), stderr.String(), code
			}
			stdout, stderr, code := joinRun("project", ":join", "--dir", dir, loomURL)
			if code != 0 {
				t.Fatalf("project :join = %q/%q/%d", stdout, stderr, code)
			}
			root := filepath.Join(dir, "demo")
			if got := formatOfFile(t, filepath.Join(root, ".trama", "state.json")); got != cherenkov1 {
				t.Errorf("joined state format = %s, want cherenkov-1", got)
			}
			manifestFormat := formatOfFile(t, filepath.Join(root, "loom", "loom.json"))
			pointerFormat := formatOfFile(t, filepath.Join(root, "repos", "api", ".trama-loomref.json"))
			if mode == "old" {
				if manifestFormat != formatid.Legacy(2) {
					t.Errorf("old joined loom.json format = %s, want -2", manifestFormat)
				}
				if pointerFormat != formatid.Legacy(1) {
					t.Errorf("old joined pointer format = %s, want -1", pointerFormat)
				}
			} else {
				if manifestFormat != cherenkov1 || pointerFormat != cherenkov1 {
					t.Errorf("joined formats = %s/%s, want cherenkov-1", manifestFormat, pointerFormat)
				}
			}
		})
	}
}

func TestPendingPullErrorWhenPointerIsCurrentAndLoomPending(t *testing.T) {
	skipShort(t)
	env := knowledgeTestEnv(t)
	r, root, run := newCLIMCPProject(t, env)
	t.Chdir(root)
	if _, _, code := run("loom", ":push"); code != 0 {
		t.Fatalf("baseline loom :push exit %d", code)
	}
	manifestPath := filepath.Join(root, "loom", "loom.json")
	setFileFormat(t, manifestPath, 1)

	before := snapshotTree(t, root)
	loomHead := runGit(t, r, filepath.Join(root, "loom"), "rev-parse", "HEAD")
	repoHead := runGit(t, r, filepath.Join(root, "repos", "api"), "rev-parse", "HEAD")

	want := errLine(i18n.T("en", "error.migrate.pending_pull", map[string]string{"repo": "api"}))
	stdout, stderr, code := run("repo", ":list")
	if code != 1 || stdout != "" || stderr != want {
		t.Fatalf("repo :list = %q/%q/%d, want /%q/1", stdout, stderr, code, want)
	}
	jsonOut, jsonErr, jsonCode := run("--json", "repo", ":list")
	if jsonCode != 1 || jsonErr != "" {
		t.Fatalf("--json repo :list = %q/%q/%d", jsonOut, jsonErr, jsonCode)
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Error struct {
			Code    string            `json:"code"`
			Params  map[string]string `json:"params"`
			Message string            `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(jsonOut), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, jsonOut)
	}
	if envelope.OK || envelope.Error.Code != "E_MIGRATE_PENDING" || envelope.Error.Params["repo"] != "api" ||
		envelope.Error.Message != i18n.T("en", "error.migrate.pending_pull", map[string]string{"repo": "api"}) {
		t.Errorf("envelope = %+v", envelope)
	}
	requireSameSnapshot(t, "pending_pull", before, snapshotTree(t, root))
	if got := runGit(t, r, filepath.Join(root, "loom"), "rev-parse", "HEAD"); got != loomHead {
		t.Errorf("loom HEAD moved %s -> %s", loomHead, got)
	}
	if got := runGit(t, r, filepath.Join(root, "repos", "api"), "rev-parse", "HEAD"); got != repoHead {
		t.Errorf("repo HEAD moved %s -> %s", repoHead, got)
	}
	if !dirEmpty(t, filepath.Join(root, ".trama", "backup")) {
		t.Error("pending_pull created a backup")
	}
}

// lsRemoteHead returns the sha of refs/heads/main on the given remote URL.
func lsRemoteHead(t *testing.T, r gitx.Runner, remoteURL string) string {
	t.Helper()
	out := runGit(t, r, "", "ls-remote", remoteURL, "refs/heads/main")
	fields := strings.Fields(out)
	if len(fields) == 0 {
		t.Fatalf("ls-remote %s returned %q", remoteURL, out)
	}
	return fields[0]
}

func TestPointerRemoteCurrentBlocksMigrate(t *testing.T) {
	skipShort(t)
	project := buildHistoricalProject(t, "1.7.0")
	t.Chdir(project.root)

	other := filepath.Join(t.TempDir(), "other")
	runGit(t, project.r, "", "clone", "--", project.repoURL, other)
	pointer := map[string]any{"format": "cherenkov-1", "loom": project.loomURL}
	writeJSONDocument(t, filepath.Join(other, ".trama-loomref.json"), pointer)
	runGit(t, project.r, other, "add", "--", ".trama-loomref.json")
	runGit(t, project.r, other, "commit", "-m", "migrate pointer")
	runGit(t, project.r, other, "push", "origin", "main")

	before := snapshotTree(t, project.root, project.configPath, project.configPath+".bak")
	loomHead := runGit(t, project.r, filepath.Join(project.root, "loom"), "rev-parse", "HEAD")
	repoHead := runGit(t, project.r, project.clone, "rev-parse", "HEAD")
	remoteHead := lsRemoteHead(t, project.r, project.repoURL)

	t.Chdir(project.root)
	stdout, stderr, code := project.run("--json", "project", ":migrate", "--dry-run")
	if code != 0 || stderr != "" || !strings.Contains(stdout, `"kind":"config"`) {
		t.Fatalf("dry-run = %q/%q/%d", stdout, stderr, code)
	}
	requireSameSnapshot(t, "dry-run", before,
		snapshotTree(t, project.root, project.configPath, project.configPath+".bak"))
	if !dirEmpty(t, filepath.Join(project.root, ".trama", "backup")) {
		t.Error("dry-run created a backup")
	}

	want := errLine(i18n.T("en", "error.migrate.pointer_remote", map[string]string{"repo": "api"}))
	stdout, stderr, code = project.run("project", ":migrate")
	if code != 1 || stdout != "" || stderr != want {
		t.Fatalf("project :migrate = %q/%q/%d, want /%q/1", stdout, stderr, code, want)
	}
	jsonOut, jsonErr, jsonCode := project.run("--json", "project", ":migrate")
	if jsonCode != 1 || jsonErr != "" {
		t.Fatalf("--json project :migrate = %q/%q/%d", jsonOut, jsonErr, jsonCode)
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Error struct {
			Code   string            `json:"code"`
			Params map[string]string `json:"params"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(jsonOut), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, jsonOut)
	}
	if envelope.OK || envelope.Error.Code != "E_MIGRATE_PENDING" || envelope.Error.Params["repo"] != "api" {
		t.Errorf("envelope = %+v", envelope)
	}
	requireSameSnapshot(t, "pointer_remote", before,
		snapshotTree(t, project.root, project.configPath, project.configPath+".bak"))
	if got := runGit(t, project.r, filepath.Join(project.root, "loom"), "rev-parse", "HEAD"); got != loomHead {
		t.Errorf("loom HEAD moved %s -> %s", loomHead, got)
	}
	if got := runGit(t, project.r, project.clone, "rev-parse", "HEAD"); got != repoHead {
		t.Errorf("repo HEAD moved %s -> %s", repoHead, got)
	}
	if got := lsRemoteHead(t, project.r, project.repoURL); got != remoteHead {
		t.Errorf("remote HEAD moved %s -> %s", remoteHead, got)
	}
	if !dirEmpty(t, filepath.Join(project.root, ".trama", "backup")) {
		t.Error("pointer_remote created a backup")
	}
	if _, err := os.Stat(project.configPath + ".bak"); !os.IsNotExist(err) {
		t.Errorf("pointer_remote created config backup: %v", err)
	}
}

func TestConfigOnlyMigration(t *testing.T) {
	skipShort(t)
	env := knowledgeTestEnv(t)
	r, root, run := newCLIMCPProject(t, env)
	t.Chdir(root)
	if _, _, code := run("loom", ":push"); code != 0 {
		t.Fatalf("baseline loom :push exit %d", code)
	}
	cfgDir, err := config.Dir(runtime.GOOS, env)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	configPath := config.Path(cfgDir)
	original := []byte(`{"format":1,"lang":"en"}`)
	if err := os.WriteFile(configPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
	before := snapshotTree(t, root, configPath, configPath+".bak")
	loomHead := runGit(t, r, filepath.Join(root, "loom"), "rev-parse", "HEAD")

	stdout, stderr, code := run("--json", "project", ":migrate", "--dry-run")
	if code != 0 || stderr != "" {
		t.Fatalf("dry-run = %q/%q/%d", stdout, stderr, code)
	}
	var envelope struct {
		OK   bool `json:"ok"`
		Data struct {
			Files []struct {
				Kind string `json:"kind"`
				Path string `json:"path"`
				From string `json:"from"`
				To   string `json:"to"`
			} `json:"files"`
			Migrated int  `json:"migrated"`
			UpToDate bool `json:"up_to_date"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if !envelope.OK || envelope.Data.UpToDate || envelope.Data.Migrated != 1 || len(envelope.Data.Files) != 1 ||
		envelope.Data.Files[0].Kind != "config" || envelope.Data.Files[0].From != "-1" || envelope.Data.Files[0].To != "cherenkov-1" {
		t.Errorf("dry-run envelope = %+v", envelope)
	}
	requireSameSnapshot(t, "config dry-run", before, snapshotTree(t, root, configPath, configPath+".bak"))

	stdout, stderr, code = run("project", ":migrate")
	if code != 0 || stderr != "" {
		t.Fatalf("project :migrate = %q/%q/%d", stdout, stderr, code)
	}
	if strings.Contains(stdout, i18n.T("en", "cli.project.migrate.up_to_date", nil)) ||
		!strings.Contains(stdout, "migrated 1 files") {
		t.Errorf("config-only migrate output = %q, want migrated 1 and not up to date", stdout)
	}
	if got := formatOfFile(t, configPath); got != cherenkov1 {
		t.Errorf("config format = %s, want cherenkov-1", got)
	}
	if raw, err := os.ReadFile(configPath + ".bak"); err != nil || !bytes.Equal(raw, original) {
		t.Errorf("config backup = %q, %v", raw, err)
	}
	backupEntries := listBackupDirs(t, root)
	if len(backupEntries) != 1 {
		t.Fatalf("backup dirs = %v, want one", backupEntries)
	}
	backupDir := filepath.Join(root, ".trama", "backup", backupEntries[0])
	assertBackupExcludesConfig(t, backupDir)
	if got := runGit(t, r, filepath.Join(root, "loom"), "rev-parse", "HEAD"); got != loomHead {
		t.Errorf("config-only migrate moved loom HEAD %s -> %s", loomHead, got)
	}

	// Second run is up to date and changes nothing.
	configAfter, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	bakAfter, err := os.ReadFile(configPath + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = run("project", ":migrate")
	wantUpToDate := "[ok] " + i18n.T("en", "cli.project.migrate.up_to_date", nil) + "\n"
	if code != 0 || stderr != "" || stdout != wantUpToDate {
		t.Errorf("second project :migrate = %q/%q/%d, want up to date", stdout, stderr, code)
	}
	if raw, err := os.ReadFile(configPath); err != nil || !bytes.Equal(raw, configAfter) {
		t.Error("second migrate changed config.json")
	}
	if raw, err := os.ReadFile(configPath + ".bak"); err != nil || !bytes.Equal(raw, bakAfter) {
		t.Error("second migrate changed config.json.bak")
	}
	if got := listBackupDirs(t, root); !reflect.DeepEqual(got, backupEntries) {
		t.Errorf("second migrate created a backup: %v -> %v", backupEntries, got)
	}
}

func listBackupDirs(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, ".trama", "backup"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

func assertBackupExcludesConfig(t *testing.T, backupDir string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(backupDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Format int `json:"format"`
		Files  []struct {
			Source string `json:"source"`
			Backup string `json:"backup"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Format != 1 {
		t.Errorf("backup manifest format = %d, want 1 (integer)", manifest.Format)
	}
	if !strings.Contains(string(raw), `"format": 1`) {
		t.Errorf("backup manifest format is not an integer: %s", raw)
	}
	for _, file := range manifest.Files {
		if strings.Contains(file.Source, "config.json") || strings.Contains(file.Backup, "config.json") {
			t.Errorf("backup contains the global config: %+v", file)
		}
	}
	if !dirEmpty(t, filepath.Join(backupDir, "config")) {
		t.Error("backup has a config folder")
	}
}

func TestConfigTogetherWithProjectAndDryRun(t *testing.T) {
	skipShort(t)
	project := buildHistoricalProject(t, "1.7.0")
	t.Chdir(project.root)
	before := snapshotTree(t, project.root, project.configPath, project.configPath+".bak")

	stdout, stderr, code := project.run("--json", "project", ":migrate", "--dry-run")
	if code != 0 || stderr != "" {
		t.Fatalf("dry-run = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, `"kind":"config"`) || !strings.Contains(stdout, `"kind":"loom"`) {
		t.Errorf("dry-run plan lacks config or project files: %s", stdout)
	}
	requireSameSnapshot(t, "together dry-run", before,
		snapshotTree(t, project.root, project.configPath, project.configPath+".bak"))
	if !dirEmpty(t, filepath.Join(project.root, ".trama", "backup")) {
		t.Error("dry-run created a backup")
	}
	if _, err := os.Stat(project.configPath + ".bak"); !os.IsNotExist(err) {
		t.Errorf("dry-run created config.json.bak: %v", err)
	}

	stdout, stderr, code = project.run("project", ":migrate")
	if code != 0 || stderr != "" {
		t.Fatalf("project :migrate = %q/%q/%d", stdout, stderr, code)
	}
	project.assertAllFormats(t, "1.7.0")
	if got := formatOfFile(t, project.configPath); got != cherenkov1 {
		t.Errorf("config format = %s, want cherenkov-1", got)
	}
	if raw, err := os.ReadFile(project.configPath + ".bak"); err != nil || string(raw) != `{"format":1,"lang":"en"}` {
		t.Errorf("config backup = %q, %v", raw, err)
	}
	dirs := listBackupDirs(t, project.root)
	if len(dirs) != 1 {
		t.Fatalf("backup dirs = %v, want one", dirs)
	}
	assertBackupExcludesConfig(t, filepath.Join(project.root, ".trama", "backup", dirs[0]))
}

func TestDamagedOrUnknownConfigIsIgnoredByMigrate(t *testing.T) {
	skipShort(t)
	cases := []struct {
		name    string
		content string
	}{
		{"unknown field", `{"format":1,"lang":"es","extra":true}`},
		{"unknown family", `{"format":"casimir-1","lang":"es"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			project := buildHistoricalProject(t, "1.0.0")
			if err := os.WriteFile(project.configPath, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Chdir(project.root)
			stdout, stderr, code := project.run("project", ":migrate")
			if code != 0 {
				t.Fatalf("project :migrate = %q/%q/%d", stdout, stderr, code)
			}
			if !strings.Contains(stderr, "ignoring configuration") {
				t.Errorf("stderr = %q, want ignored configuration warning", stderr)
			}
			if raw, err := os.ReadFile(project.configPath); err != nil || string(raw) != tc.content {
				t.Errorf("config changed: %q, %v", raw, err)
			}
			if _, err := os.Stat(project.configPath + ".bak"); !os.IsNotExist(err) {
				t.Errorf("damaged config was backed up: %v", err)
			}
			for _, path := range []string{
				filepath.Join(project.root, ".trama", "state.json"),
				filepath.Join(project.root, "loom", "loom.json"),
				filepath.Join(project.root, "loom", "knowledge", "main", "knowledge.json"),
				filepath.Join(project.root, "repos", "api", ".trama-loomref.json"),
			} {
				if got := formatOfFile(t, path); got != cherenkov1 {
					t.Errorf("%s format = %s, want cherenkov-1", path, got)
				}
			}
		})
	}
}

func TestConfigWriteFailureWarnsAndKeepsProjectMigration(t *testing.T) {
	skipShort(t)
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions are not reliable here")
	}
	project := buildHistoricalProject(t, "1.0.0")
	t.Chdir(project.root)
	cfgDir := filepath.Dir(project.configPath)
	if err := os.Chmod(cfgDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(cfgDir, 0o755) })

	stdout, stderr, code := project.run("project", ":migrate")
	if code != 0 {
		t.Fatalf("project :migrate = %q/%q/%d, want 0 with warning", stdout, stderr, code)
	}
	wantWarn := warnLine(i18n.T("en", "warn.config.write_failed", map[string]string{"file": project.configPath}))
	if !strings.Contains(stderr, wantWarn) {
		t.Errorf("stderr = %q, want %q", stderr, wantWarn)
	}
	for _, path := range []string{
		filepath.Join(project.root, ".trama", "state.json"),
		filepath.Join(project.root, "loom", "loom.json"),
		filepath.Join(project.root, "loom", "knowledge", "main", "knowledge.json"),
		filepath.Join(project.root, "repos", "api", ".trama-loomref.json"),
	} {
		if got := formatOfFile(t, path); got != cherenkov1 {
			t.Errorf("%s format = %s, want cherenkov-1 (project migration kept)", path, got)
		}
	}
	if raw, err := os.ReadFile(project.configPath); err != nil || string(raw) != `{"format":1,"lang":"en"}` {
		t.Errorf("config changed despite write failure: %q, %v", raw, err)
	}
}

func TestConfigLangWritesCherenkovWithBackup(t *testing.T) {
	skipShort(t)
	env := knowledgeTestEnv(t)
	cfgDir, err := config.Dir(runtime.GOOS, env)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := config.Path(cfgDir)
	original := []byte(`{"format":1,"lang":"en"}`)
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{"config", ":lang", "es"}, env, &stdout, &stderr)
	if code != 0 || stderr.String() != "" {
		t.Fatalf("config :lang = %q/%q/%d", stdout.String(), stderr.String(), code)
	}
	if got := formatOfFile(t, path); got != cherenkov1 {
		t.Errorf("config format = %s, want cherenkov-1", got)
	}
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), `"lang": "es"`) {
		t.Errorf("config = %q, %v", raw, err)
	}
	if bak, err := os.ReadFile(path + ".bak"); err != nil || !bytes.Equal(bak, original) {
		t.Errorf("config backup = %q, %v", bak, err)
	}
}

func TestCherenkovTwoIsNewer(t *testing.T) {
	skipShort(t)
	env := knowledgeTestEnv(t)
	_, root, run := newCLIMCPProject(t, env)
	t.Chdir(root)
	statePath := filepath.Join(root, ".trama", "state.json")
	setFileFormat(t, statePath, "cherenkov-2")
	before := snapshotTree(t, root)
	want := errLine(i18n.T("en", "error.format.newer", map[string]string{
		"file": statePath, "found": "cherenkov-2", "supported": "cherenkov-1",
	}))
	stdout, stderr, code := run("project", ":link")
	if code != 1 || stdout != "" || stderr != want {
		t.Fatalf("project :link = %q/%q/%d, want /%q/1", stdout, stderr, code, want)
	}
	requireSameSnapshot(t, "cherenkov-2", before, snapshotTree(t, root))
}
