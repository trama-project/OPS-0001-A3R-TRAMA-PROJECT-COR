package ops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// addLayer creates knowledge/<name> with one descriptor and the given files.
func addLayer(t *testing.T, root, name string, value format.Knowledge, files map[string]string) {
	t.Helper()
	loom := filepath.Join(root, "loom")
	dir := filepath.Join(loom, "knowledge", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteJSON(filepath.Join(dir, "knowledge.json"), value); err != nil {
		t.Fatal(err)
	}
	for rel, content := range files {
		write(t, loom, filepath.Join("knowledge", name, filepath.FromSlash(rel)), content)
	}
}

// assignKnowledge changes repos[].knowledge in the manifest.
func assignKnowledge(t *testing.T, root, repo, name string) {
	t.Helper()
	path := filepath.Join(root, "loom", "loom.json")
	var manifest format.Manifest
	if err := store.ReadJSON(path, &manifest); err != nil {
		t.Fatal(err)
	}
	for i := range manifest.Repos {
		if manifest.Repos[i].Name == repo {
			manifest.Repos[i].Knowledge = name
		}
	}
	if err := store.WriteJSON(path, manifest); err != nil {
		t.Fatal(err)
	}
}

func TestLayersPerRepo(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	api := newBare(t, r, "api")
	bot := newBare(t, r, "bot")
	for name, bare := range map[string]string{"api": api, "bot": bot} {
		if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: name, URL: fileURL(bare), URLPolicy: allowFile}); err != nil {
			t.Fatalf("AddRepo %s: %v", name, err)
		}
	}

	// main selects alpha; the backend layer selects beta and redefines review.
	mainPath := filepath.Join(root, "loom", "knowledge", "main", "knowledge.json")
	var mainKnowledge format.Knowledge
	if err := store.ReadJSON(mainPath, &mainKnowledge); err != nil {
		t.Fatal(err)
	}
	mainKnowledge.Skills = []string{"alpha"}
	if err := store.WriteJSON(mainPath, mainKnowledge); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "loom"), "skills/alpha/SKILL.md", "---\nname: alpha\ndescription: Alpha\n---\n")
	write(t, filepath.Join(root, "loom"), "skills/beta/SKILL.md", "---\nname: beta\ndescription: Beta\n---\n")
	write(t, filepath.Join(root, "loom"), "knowledge/main/commands/review.md",
		"---\nname: review\ndescription: Main review\n---\nmain body\n")
	addLayer(t, root, "backend", format.Knowledge{
		Format: formatid.Legacy(1), Skills: []string{"beta"}, Agents: []string{"claude"},
		Expose: format.Expose{Documents: []string{}, Tools: []string{}},
	}, map[string]string{
		"AGENTS.md":               "# backend\n",
		"commands/review.md":      "---\nname: review\ndescription: Backend review\n---\nbackend body\n",
		"adapters/claude/role.md": "# backend claude\n",
	})
	assignKnowledge(t, root, "bot", "backend")

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Mode: "repo", Repos: "all", Missing: "abort", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}

	apiGuide := string(readFile(t, filepath.Join(root, "repos", "api", "CLAUDE.md")))
	if strings.Contains(apiGuide, "knowledge/backend") {
		t.Errorf("api loaded the backend layer:\n%s", apiGuide)
	}
	if !strings.Contains(apiGuide, "knowledge/main/AGENTS.md") {
		t.Errorf("api did not load main:\n%s", apiGuide)
	}
	botGuide := string(readFile(t, filepath.Join(root, "repos", "bot", "CLAUDE.md")))
	for _, want := range []string{
		"knowledge/main/AGENTS.md",
		"knowledge/backend/AGENTS.md",
		"knowledge/backend/adapters/claude/role.md",
	} {
		if !strings.Contains(botGuide, want) {
			t.Errorf("bot guide does not contain %s:\n%s", want, botGuide)
		}
	}

	apiReview := string(readFile(t, filepath.Join(root, "repos", "api", ".claude", "commands", "review.md")))
	if !strings.Contains(apiReview, "main body") {
		t.Errorf("api review = %q, want the main body", apiReview)
	}
	botReview := string(readFile(t, filepath.Join(root, "repos", "bot", ".claude", "commands", "review.md")))
	if !strings.Contains(botReview, "backend body") {
		t.Errorf("bot review = %q, want the layer body", botReview)
	}

	if _, err := os.Stat(filepath.Join(root, "repos", "api", ".claude", "skills", "beta")); !os.IsNotExist(err) {
		t.Error("api received the beta skill of another layer")
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "bot", ".claude", "skills", "beta")); err != nil {
		t.Errorf("bot did not receive the beta skill: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", ".claude", "skills", "alpha")); err != nil {
		t.Errorf("api did not receive main's alpha skill: %v", err)
	}
}

func TestDoctorReportsShadowedKnowledge(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	api := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: "api", URL: fileURL(api), URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "loom"), "knowledge/main/commands/review.md",
		"---\nname: review\ndescription: Main\n---\n")
	addLayer(t, root, "backend", format.Knowledge{
		Format: formatid.Legacy(1), Skills: []string{"*"}, Agents: []string{"claude"},
		Expose: format.Expose{Documents: []string{}, Tools: []string{}},
	}, map[string]string{
		"AGENTS.md":          "# backend\n",
		"commands/review.md": "---\nname: review\ndescription: Layer\n---\n",
	})
	assignKnowledge(t, root, "api", "backend")

	report, err := ops.Doctor(r, ops.DoctorOptions{
		Root: root, URLPolicy: allowFile,
		Probe: func(driver.Probe) (string, error) { return "", os.ErrNotExist },
	})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	shadowed, skillsAll := false, false
	for _, finding := range report.Findings {
		switch finding.Code {
		case ops.DoctorKnowledgeShadowed:
			if finding.Params["kind"] == "command" && finding.Params["name"] == "review" &&
				finding.Params["layer"] == "backend" {
				shadowed = true
			}
		case "W_KNOWLEDGE_SKILLS_ALL":
			skillsAll = true
		}
	}
	if !shadowed {
		t.Errorf("doctor did not report knowledge.shadowed: %+v", report.Findings)
	}
	if !skillsAll {
		t.Errorf("doctor did not report W_KNOWLEDGE_SKILLS_ALL: %+v", report.Findings)
	}
}

func TestProjectIndexOnlyWithLayers(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	api := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: "api", URL: fileURL(api), URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Mode: "project", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent project: %v", err)
	}
	indexPath := filepath.Join(root, ".trama", "knowledge-index.md")
	if _, err := os.Stat(indexPath); !os.IsNotExist(err) {
		t.Fatal("the index exists with only main")
	}
	if guide := string(readFile(t, filepath.Join(root, "CLAUDE.md"))); strings.Contains(guide, "knowledge-index") {
		t.Errorf("main-only CLAUDE.md references the index:\n%s", guide)
	}

	addLayer(t, root, "backend", format.Knowledge{
		Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
		Expose: format.Expose{Documents: []string{}, Tools: []string{}},
	}, map[string]string{"AGENTS.md": "# backend\n"})
	assignKnowledge(t, root, "api", "backend")
	if _, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, URLPolicy: allowFile}); err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	index := string(readFile(t, indexPath))
	for _, want := range []string{"| main |", "| backend |", "api", "loom/knowledge/backend/"} {
		if !strings.Contains(index, want) {
			t.Errorf("index does not contain %q:\n%s", want, index)
		}
	}
	guide := string(readFile(t, filepath.Join(root, "CLAUDE.md")))
	if !strings.Contains(guide, "knowledge-index.md") {
		t.Errorf("CLAUDE.md does not reference the index:\n%s", guide)
	}

	assignKnowledge(t, root, "api", "main")
	if err := os.RemoveAll(filepath.Join(root, "loom", "knowledge", "backend")); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, URLPolicy: allowFile}); err != nil {
		t.Fatalf("LinkProject back to main: %v", err)
	}
	if _, err := os.Stat(indexPath); !os.IsNotExist(err) {
		t.Error("the index was not removed when only main remains")
	}
}

func TestMCPLayerReachesOnlyItsRepos(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	api := newBare(t, r, "api")
	bot := newBare(t, r, "bot")
	for _, item := range []struct{ name, url string }{{"api", fileURL(api)}, {"bot", fileURL(bot)}} {
		if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: item.name, URL: item.url, URLPolicy: allowFile}); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(root, "loom"), "knowledge/main/mcp/shared.json",
		`{"format":2,"type":"remote","url":"https://shared.example.com/mcp"}`)
	addLayer(t, root, "backend", format.Knowledge{
		Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
		Expose: format.Expose{Documents: []string{}, Tools: []string{}},
	}, map[string]string{
		"AGENTS.md":   "# backend\n",
		"mcp/db.json": `{"format":2,"type":"remote","url":"https://db.example.com/mcp"}`,
	})
	assignKnowledge(t, root, "bot", "backend")

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Mode: "repo", Repos: "all", Missing: "abort", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}

	apiMCP := string(readFile(t, filepath.Join(root, "repos", "api", ".mcp.json")))
	if !strings.Contains(apiMCP, "shared") || strings.Contains(apiMCP, `"db"`) {
		t.Errorf("api MCP = %s, want only shared", apiMCP)
	}
	botMCP := string(readFile(t, filepath.Join(root, "repos", "bot", ".mcp.json")))
	if !strings.Contains(botMCP, "shared") || !strings.Contains(botMCP, `"db"`) {
		t.Errorf("bot MCP = %s, want shared and db", botMCP)
	}
}

func TestSkillSelectionPerKnowledge(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, loom := newAgentProject(t, r)

	manifest := readManifest(t, root)
	manifest.Skills["alpha"] = format.Skill{Source: "path", Path: filepath.Join(loom, "skills", "alpha")}
	if err := store.WriteJSON(filepath.Join(loom, "loom.json"), manifest); err != nil {
		t.Fatal(err)
	}
	knowledgePath := filepath.Join(loom, "knowledge", "main", "knowledge.json")
	var mainKnowledge format.Knowledge
	if err := store.ReadJSON(knowledgePath, &mainKnowledge); err != nil {
		t.Fatal(err)
	}
	mainKnowledge.Skills = []string{"alpha"}
	if err := store.WriteJSON(knowledgePath, mainKnowledge); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Mode: "repo", Repos: "api", Missing: "abort", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	link := filepath.Join(root, "repos", "api", ".claude", "skills", "alpha", "SKILL.md")
	if _, err := os.Stat(link); err != nil {
		t.Fatalf("alpha was not materialized: %v", err)
	}

	if _, err := ops.SetSkillSelection(r, root, "main", "alpha", false, allowFile); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", ".claude", "skills", "alpha")); !os.IsNotExist(err) {
		t.Error("alpha was not removed after disabling it")
	}
	if _, err := ops.SetSkillSelection(r, root, "main", "alpha", true, allowFile); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if _, err := os.Stat(link); err != nil {
		t.Errorf("alpha was not restored: %v", err)
	}
}

func setManifestFormat(t *testing.T, root string, value formatid.ID) {
	t.Helper()
	path := filepath.Join(root, "loom", "loom.json")
	var manifest format.Manifest
	if err := store.ReadJSON(path, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Format = value
	if err := store.WriteJSON(path, manifest); err != nil {
		t.Fatal(err)
	}
}

func TestLayersRequireFormatTwo(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root := newLoomProject(t, r, newEmptyBare(t, r))
	api := newBare(t, r, "api")
	if _, err := ops.AddRepo(r, ops.AddRepoOptions{Root: root, Name: "api", URL: fileURL(api), URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	setManifestFormat(t, root, formatid.Legacy(1))

	if _, err := ops.NewKnowledge(root, "backend"); !failure.Is(err, failure.CodeMigratePending) {
		t.Errorf("NewKnowledge on format 1 = %v, want E_MIGRATE_PENDING", err)
	}
	if _, err := ops.AssignKnowledge(r, root, "api", "backend", allowFile); !failure.Is(err, failure.CodeMigratePending) {
		t.Errorf("AssignKnowledge on format 1 = %v, want E_MIGRATE_PENDING", err)
	}
	if _, err := ops.SetSkillSelection(r, root, "main", "alpha", true, allowFile); !failure.Is(err, failure.CodeMigratePending) {
		t.Errorf("SetSkillSelection on format 1 = %v, want E_MIGRATE_PENDING", err)
	}
	if _, err := ops.PlanImport(r, ops.ImportOptions{
		Root: root, Source: "elsewhere", From: "path", Into: "backend", URLPolicy: allowFile,
	}); !failure.Is(err, failure.CodeMigratePending) {
		t.Errorf("Import --into on format 1 = %v, want E_MIGRATE_PENDING", err)
	}
}
