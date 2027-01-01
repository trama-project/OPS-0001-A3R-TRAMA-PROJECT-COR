package ops_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

func addPoolSkill(t *testing.T, root, id string) {
	t.Helper()
	loom := filepath.Join(root, "loom")
	write(t, loom, "skills/"+id+"/SKILL.md", "---\nname: "+id+"\ndescription: "+id+"\n---\n")
	manifest := readManifest(t, root)
	if manifest.Skills == nil {
		manifest.Skills = map[string]format.Skill{}
	}
	manifest.Skills[id] = format.Skill{Source: "path", Path: filepath.Join(loom, "skills", id)}
	writeManifest(t, root, manifest)
}

func setMainSkills(t *testing.T, root string, skills []string) {
	t.Helper()
	path := filepath.Join(root, "loom", "knowledge", "main", "knowledge.json")
	var value format.Knowledge
	if err := store.ReadJSON(path, &value); err != nil {
		t.Fatal(err)
	}
	value.Skills = append([]string{}, skills...)
	if err := store.WriteJSON(path, value); err != nil {
		t.Fatal(err)
	}
}

func setLayerSkills(t *testing.T, root, layer string, skills []string) {
	t.Helper()
	path := filepath.Join(root, "loom", "knowledge", layer, "knowledge.json")
	var value format.Knowledge
	if err := store.ReadJSON(path, &value); err != nil {
		t.Fatal(err)
	}
	value.Skills = append([]string{}, skills...)
	if err := store.WriteJSON(path, value); err != nil {
		t.Fatal(err)
	}
}

func newSegregateProject(t *testing.T) (string, gitx.Runner) {
	t.Helper()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	for _, id := range []string{"alpha", "beta", "gamma"} {
		addPoolSkill(t, root, id)
	}
	addLayer(t, root, "backend", format.Knowledge{
		Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
		Expose: format.Expose{Documents: []string{}, Tools: []string{}},
	}, map[string]string{"AGENTS.md": "# backend\n"})
	return root, r
}

func TestSegregateSkillsMainWildcard(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	for _, id := range []string{"alpha", "beta", "gamma"} {
		addPoolSkill(t, root, id)
	}
	addLayer(t, root, "backend", format.Knowledge{
		Format: formatid.Legacy(1), Skills: []string{"alpha"}, Agents: []string{"claude"},
		Expose: format.Expose{Documents: []string{}, Tools: []string{}},
	}, map[string]string{"AGENTS.md": "# backend\n"})
	assignKnowledge(t, root, "api", "backend")
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Mode: "repo", Repos: "all", Missing: "abort", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "bot", ".claude", "skills", "alpha")); err != nil {
		t.Fatalf("alpha was not materialized before segregation: %v", err)
	}

	result, err := ops.SegregateSkills(r, root, false, allowFile)
	if err != nil {
		t.Fatalf("SegregateSkills: %v", err)
	}
	if result.Knowledge != "main" || !result.Changed {
		t.Errorf("result = %+v, want main changed", result)
	}
	if want := []string{"beta", "gamma"}; !reflect.DeepEqual(result.Skills, want) {
		t.Errorf("skills = %v, want %v", result.Skills, want)
	}
	if result.Status != "segregated" {
		t.Errorf("status = %q, want segregated", result.Status)
	}
	if len(result.RemovedByRepo) != 1 || result.RemovedByRepo[0].Repo != "bot" ||
		!reflect.DeepEqual(result.RemovedByRepo[0].Skills, []string{"alpha"}) {
		t.Errorf("removedByRepo = %+v, want bot [alpha]", result.RemovedByRepo)
	}
	var main format.Knowledge
	if err := store.ReadJSON(filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"), &main); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(main.Skills, []string{"beta", "gamma"}) {
		t.Errorf("main skills = %v", main.Skills)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "bot", ".claude", "skills", "alpha")); !os.IsNotExist(err) {
		t.Errorf("bot still has alpha after segregation: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", ".claude", "skills", "alpha")); err != nil {
		t.Errorf("api lost alpha selected by its layer: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "bot", ".claude", "skills", "beta")); err != nil {
		t.Errorf("bot lost beta after segregation: %v", err)
	}
}

func TestSegregateSkillsDryRunWritesNothing(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	for _, id := range []string{"alpha", "beta"} {
		addPoolSkill(t, root, id)
	}
	addLayer(t, root, "backend", format.Knowledge{
		Format: formatid.Legacy(1), Skills: []string{"alpha"}, Agents: []string{"claude"},
		Expose: format.Expose{Documents: []string{}, Tools: []string{}},
	}, map[string]string{"AGENTS.md": "# backend\n"})
	assignKnowledge(t, root, "api", "backend")
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Mode: "repo", Repos: "all", Missing: "abort", URLPolicy: allowFile,
	}); err != nil {
		t.Fatal(err)
	}
	result, err := ops.SegregateSkills(r, root, true, allowFile)
	if err != nil {
		t.Fatalf("SegregateSkills dry-run: %v", err)
	}
	if !result.Changed || !reflect.DeepEqual(result.Skills, []string{"beta"}) {
		t.Errorf("dry result = %+v", result)
	}
	var main format.Knowledge
	if err := store.ReadJSON(filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"), &main); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(main.Skills, []string{"*"}) {
		t.Errorf("dry-run changed main to %v", main.Skills)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "bot", ".claude", "skills", "alpha")); err != nil {
		t.Errorf("dry-run changed materializations: %v", err)
	}
}

func TestSegregateSkillsNoChangeCases(t *testing.T) {
	t.Parallel()
	t.Run("main_explicit", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root, _ := newAgentProject(t, r)
		addPoolSkill(t, root, "alpha")
		addPoolSkill(t, root, "beta")
		addLayer(t, root, "backend", format.Knowledge{
			Format: formatid.Legacy(1), Skills: []string{"alpha"}, Agents: []string{"claude"},
			Expose: format.Expose{Documents: []string{}, Tools: []string{}},
		}, map[string]string{"AGENTS.md": "# backend\n"})
		setMainSkills(t, root, []string{"beta"})
		result, err := ops.SegregateSkills(r, root, false, allowFile)
		if err != nil {
			t.Fatal(err)
		}
		if result.Changed || result.Status != "explicit" || !reflect.DeepEqual(result.Skills, []string{"beta"}) {
			t.Errorf("result = %+v, want unchanged explicit", result)
		}
		var main format.Knowledge
		if err := store.ReadJSON(filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"), &main); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(main.Skills, []string{"beta"}) {
			t.Errorf("main changed to %v", main.Skills)
		}
	})
	t.Run("no_layers", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		result, err := ops.SegregateSkills(r, root, false, allowFile)
		if err != nil {
			t.Fatal(err)
		}
		if result.Changed || result.Status != "no-layers" || !reflect.DeepEqual(result.Skills, []string{"*"}) {
			t.Errorf("result = %+v, want unchanged no-layers", result)
		}
		var main format.Knowledge
		if err := store.ReadJSON(filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"), &main); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(main.Skills, []string{"*"}) {
			t.Errorf("main changed to %v", main.Skills)
		}
	})
	t.Run("layer_wildcard_warns", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root, _ := newSegregateProject(t)
		setLayerSkills(t, root, "backend", []string{"*"})
		result, err := ops.SegregateSkills(r, root, false, allowFile)
		if err != nil {
			t.Fatal(err)
		}
		if !result.Changed || !reflect.DeepEqual(result.Skills, []string{"alpha", "beta", "gamma"}) {
			t.Errorf("result = %+v", result)
		}
		if warningCodeCount(result.Warnings, ops.WKnowledgeLayerSkillsAll) != 1 ||
			result.Warnings[0].Params["knowledge"] != "backend" &&
				!hasWarningParam(result.Warnings, ops.WKnowledgeLayerSkillsAll, "knowledge", "backend") {
			t.Errorf("warnings = %+v, want layer wildcard warning for backend", result.Warnings)
		}
		if len(result.RemovedByRepo) != 0 {
			t.Errorf("removedByRepo = %+v, want none with a wildcard layer", result.RemovedByRepo)
		}
	})
	t.Run("empty_new_main", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root, _ := newSegregateProject(t)
		setLayerSkills(t, root, "backend", []string{"alpha", "beta", "gamma"})
		result, err := ops.SegregateSkills(r, root, false, allowFile)
		if err != nil {
			t.Fatal(err)
		}
		if result.Skills == nil || len(result.Skills) != 0 {
			t.Errorf("skills = %#v, want non-nil empty", result.Skills)
		}
		var main format.Knowledge
		if err := store.ReadJSON(filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"), &main); err != nil {
			t.Fatal(err)
		}
		if main.Skills == nil || len(main.Skills) != 0 {
			t.Errorf("main skills = %#v, want empty", main.Skills)
		}
	})
	t.Run("format_one_refused", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		setManifestFormat(t, root, formatid.Legacy(1))
		_, err := ops.SegregateSkills(r, root, false, allowFile)
		if !failure.Is(err, failure.CodeMigratePending) {
			t.Errorf("error = %v, want E_MIGRATE_PENDING", err)
		}
	})
}

func hasWarningParam(warnings []materialize.Warning, code, key, value string) bool {
	for _, warning := range warnings {
		if warning.Code == code && warning.Params[key] == value {
			return true
		}
	}
	return false
}

func skillSourceDir(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	write(t, dir, "SKILL.md", "---\nname: "+name+"\ndescription: "+name+"\n---\n")
	return dir
}

func TestSkillsAllWarningsOnAssign(t *testing.T) {
	t.Parallel()
	t.Run("import_into_layer_with_skills", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		addLayer(t, root, "backend", format.Knowledge{
			Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
			Expose: format.Expose{Documents: []string{}, Tools: []string{}},
		}, map[string]string{})
		source := filepath.Join(t.TempDir(), "known")
		write(t, source, "AGENTS.md", "# old\n")
		write(t, source, "skills/alpha/SKILL.md", skillDoc)
		result := applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: "backend"})
		if warningCodeCount(result.Warnings, ops.WKnowledgeSkillsAll) != 1 {
			t.Errorf("warnings = %+v, want %s once", result.Warnings, ops.WKnowledgeSkillsAll)
		}
	})
	t.Run("import_dest_main_or_explicit", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		source := filepath.Join(t.TempDir(), "known")
		write(t, source, "AGENTS.md", "# old\n")
		write(t, source, "skills/alpha/SKILL.md", skillDoc)
		result := applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path"})
		if warningCodeCount(result.Warnings, ops.WKnowledgeSkillsAll) != 0 {
			t.Errorf("destination main warned: %+v", result.Warnings)
		}
		root2 := newProject(t, r, "")
		setMainSkills(t, root2, []string{})
		addLayer(t, root2, "backend", format.Knowledge{
			Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
			Expose: format.Expose{Documents: []string{}, Tools: []string{}},
		}, map[string]string{})
		result2 := applyImport(t, r, root2, ops.ImportOptions{Source: source, From: "path", Into: "backend"})
		if warningCodeCount(result2.Warnings, ops.WKnowledgeSkillsAll) != 0 {
			t.Errorf("explicit main warned: %+v", result2.Warnings)
		}
	})
	t.Run("import_without_skills", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		addLayer(t, root, "backend", format.Knowledge{
			Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
			Expose: format.Expose{Documents: []string{}, Tools: []string{}},
		}, map[string]string{})
		source := filepath.Join(t.TempDir(), "known")
		write(t, source, "AGENTS.md", "# old\n")
		write(t, source, "context/a.md", "a\n")
		result := applyImport(t, r, root, ops.ImportOptions{Source: source, From: "path", Into: "backend"})
		if warningCodeCount(result.Warnings, ops.WKnowledgeSkillsAll) != 0 {
			t.Errorf("import without skills warned: %+v", result.Warnings)
		}
	})
	t.Run("skill_add", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		addLayer(t, root, "backend", format.Knowledge{
			Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
			Expose: format.Expose{Documents: []string{}, Tools: []string{}},
		}, map[string]string{})
		add, err := ops.AddSkill(r, ops.SkillAddOptions{
			Root: root, Origin: skillSourceDir(t, "beta"), From: "path", Knowledge: "backend", URLPolicy: allowFile,
		})
		if err != nil {
			t.Fatal(err)
		}
		if warningCodeCount(add.Warnings, ops.WKnowledgeSkillsAll) != 1 {
			t.Errorf("add warnings = %+v, want %s once", add.Warnings, ops.WKnowledgeSkillsAll)
		}
		root2 := newProject(t, r, "")
		addMain, err := ops.AddSkill(r, ops.SkillAddOptions{
			Root: root2, Origin: skillSourceDir(t, "gamma"), From: "path", URLPolicy: allowFile,
		})
		if err != nil {
			t.Fatal(err)
		}
		if warningCodeCount(addMain.Warnings, ops.WKnowledgeSkillsAll) != 0 {
			t.Errorf("skill :add to main warned: %+v", addMain.Warnings)
		}
		root3 := newProject(t, r, "")
		setMainSkills(t, root3, []string{})
		addLayer(t, root3, "backend", format.Knowledge{
			Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
			Expose: format.Expose{Documents: []string{}, Tools: []string{}},
		}, map[string]string{})
		addExplicit, err := ops.AddSkill(r, ops.SkillAddOptions{
			Root: root3, Origin: skillSourceDir(t, "delta"), From: "path", Knowledge: "backend", URLPolicy: allowFile,
		})
		if err != nil {
			t.Fatal(err)
		}
		if warningCodeCount(addExplicit.Warnings, ops.WKnowledgeSkillsAll) != 0 {
			t.Errorf("skill :add with explicit main warned: %+v", addExplicit.Warnings)
		}
	})
	t.Run("skill_enable", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root := newProject(t, r, "")
		addPoolSkill(t, root, "alpha")
		addLayer(t, root, "backend", format.Knowledge{
			Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
			Expose: format.Expose{Documents: []string{}, Tools: []string{}},
		}, map[string]string{})
		enabled, err := ops.SetSkillSelection(r, root, "backend", "alpha", true, allowFile)
		if err != nil {
			t.Fatal(err)
		}
		if warningCodeCount(enabled.Warnings, ops.WKnowledgeSkillsAll) != 1 {
			t.Errorf("enable warnings = %+v, want %s once", enabled.Warnings, ops.WKnowledgeSkillsAll)
		}
		root2 := newProject(t, r, "")
		addPoolSkill(t, root2, "beta")
		enabledMain, err := ops.SetSkillSelection(r, root2, "main", "beta", true, allowFile)
		if err != nil {
			t.Fatal(err)
		}
		if warningCodeCount(enabledMain.Warnings, ops.WKnowledgeSkillsAll) != 0 {
			t.Errorf("enable on main warned: %+v", enabledMain.Warnings)
		}
		root3 := newProject(t, r, "")
		addPoolSkill(t, root3, "gamma")
		setMainSkills(t, root3, []string{})
		addLayer(t, root3, "backend", format.Knowledge{
			Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
			Expose: format.Expose{Documents: []string{}, Tools: []string{}},
		}, map[string]string{})
		enabledExplicit, err := ops.SetSkillSelection(r, root3, "backend", "gamma", true, allowFile)
		if err != nil {
			t.Fatal(err)
		}
		if warningCodeCount(enabledExplicit.Warnings, ops.WKnowledgeSkillsAll) != 0 {
			t.Errorf("enable with explicit main warned: %+v", enabledExplicit.Warnings)
		}
	})
	t.Run("knowledge_assign", func(t *testing.T) {
		t.Parallel()
		r := newRunnerWithHome(t, true)
		root, _ := newAgentProject(t, r)
		addLayer(t, root, "backend", format.Knowledge{
			Format: formatid.Legacy(1), Skills: []string{}, Agents: []string{"claude"},
			Expose: format.Expose{Documents: []string{}, Tools: []string{}},
		}, map[string]string{})
		assigned, err := ops.AssignKnowledge(r, root, "api", "backend", allowFile)
		if err != nil {
			t.Fatal(err)
		}
		if warningCodeCount(assigned.Warnings, ops.WKnowledgeSkillsAll) != 1 {
			t.Errorf("assign warnings = %+v, want %s once", assigned.Warnings, ops.WKnowledgeSkillsAll)
		}
		assignedMain, err := ops.AssignKnowledge(r, root, "api", "main", allowFile)
		if err != nil {
			t.Fatal(err)
		}
		if warningCodeCount(assignedMain.Warnings, ops.WKnowledgeSkillsAll) != 0 {
			t.Errorf("assign to main warned: %+v", assignedMain.Warnings)
		}
		setMainSkills(t, root, []string{})
		assignedExplicit, err := ops.AssignKnowledge(r, root, "api", "backend", allowFile)
		if err != nil {
			t.Fatal(err)
		}
		if warningCodeCount(assignedExplicit.Warnings, ops.WKnowledgeSkillsAll) != 0 {
			t.Errorf("assign with explicit main warned: %+v", assignedExplicit.Warnings)
		}
	})
}

func TestToolsWarningsTextRemedy(t *testing.T) {
	t.Parallel()
	// The remedy is also consumed by CLI/i18n tests; keep this compile-time check
	// that the shared warning code constant exists.
	if ops.WKnowledgeSkillsAll == "" || !strings.HasPrefix(ops.WKnowledgeSkillsAll, "W_") {
		t.Fatal("bad warning code")
	}
}
