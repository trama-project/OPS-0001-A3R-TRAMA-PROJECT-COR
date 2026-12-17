package materialize_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
)

func entryContents(entries []materialize.Entry) map[string]materialize.Entry {
	out := make(map[string]materialize.Entry, len(entries))
	for _, entry := range entries {
		out[entry.Target] = entry
	}
	return out
}

func TestLoomPathMarkerSubstitution(t *testing.T) {
	r := runner(t)
	root, loom, _, _ := fixture(t, r)
	marker := materialize.LoomPathMarker
	loomPath := materialize.LoomPath(loom)

	writeFile(t, loom, "knowledge/main/commands/review.md",
		"---\nname: review\ndescription: Review\n---\nRead "+marker+"/knowledge/main/AGENTS.md\n")
	writeFile(t, loom, "knowledge/main/commands/plain.md",
		"---\nname: plain\ndescription: Plain\n---\nNo path here\n")
	writeFile(t, loom, "knowledge/main/agents/audit.md",
		"---\nname: audit\ndescription: Audit\n---\nUse "+marker+"/knowledge/main/context/conventions.md\n")
	writeFile(t, loom, "knowledge/backend/knowledge.json",
		`{"format":1,"skills":[],"agents":["claude"],"expose":{"documents":[],"tools":[]}}`)
	writeFile(t, loom, "knowledge/backend/commands/layer-cmd.md",
		"---\nname: layer-cmd\ndescription: Layer\n---\nLayer "+marker+"/knowledge/backend/AGENTS.md\n")
	writeFile(t, loom, "knowledge/backend/agents/layer-audit.md",
		"---\nname: layer-audit\ndescription: Layer audit\n---\nLoom "+marker+"/knowledge/backend/AGENTS.md\n")
	writeFile(t, loom, "knowledge/backend/adapters/claude/commands/layer-cmd.md",
		"OVERRIDE "+marker+"/knowledge/backend/AGENTS.md\n")

	claude, _ := driver.Lookup("claude")
	openCode, _ := driver.Lookup("opencode")
	m := materialize.New(root, loom, r)
	set := layerSet(nil, nil)

	repoEntries, _, err := m.PlanLayers(claude, "repo", "repos/api", set)
	if err != nil {
		t.Fatalf("PlanLayers repo: %v", err)
	}
	repo := entryContents(repoEntries)
	projectEntries, _, err := m.PlanLayers(claude, "project", ".", set)
	if err != nil {
		t.Fatalf("PlanLayers project: %v", err)
	}
	project := entryContents(projectEntries)

	for _, check := range []struct {
		entries map[string]materialize.Entry
		target  string
		wants   []string
	}{
		{repo, "repos/api/.claude/commands/review.md", []string{loomPath + "/knowledge/main/AGENTS.md"}},
		{repo, "repos/api/.claude/commands/layer-cmd.md", []string{"OVERRIDE " + loomPath + "/knowledge/backend/AGENTS.md"}},
		{repo, "repos/api/.claude/agents/audit.md", []string{loomPath + "/knowledge/main/context/conventions.md"}},
		{repo, "repos/api/.claude/agents/layer-audit.md", []string{loomPath + "/knowledge/backend/AGENTS.md"}},
		{project, ".claude/commands/review.md", []string{loomPath + "/knowledge/main/AGENTS.md"}},
		{project, ".claude/commands/layer-cmd.md", []string{loomPath + "/knowledge/backend/AGENTS.md"}},
		{project, ".claude/agents/audit.md", []string{loomPath + "/knowledge/main/context/conventions.md"}},
	} {
		entry, ok := check.entries[check.target]
		if !ok {
			t.Errorf("missing planned entry %s", check.target)
			continue
		}
		content := string(entry.Content)
		if strings.Contains(content, marker) || strings.Contains(content, "{{") {
			t.Errorf("%s still contains a placeholder:\n%s", check.target, content)
		}
		for _, want := range check.wants {
			if !strings.Contains(content, want) {
				t.Errorf("%s = %q, want %q", check.target, content, want)
			}
		}
		if entry.Strategy != linkfs.Copy {
			t.Errorf("%s strategy = %q, want copy", check.target, entry.Strategy)
		}
	}

	// Repo mode and project mode produce the same absolute loom path.
	repoPath := string(repo["repos/api/.claude/commands/review.md"].Content)
	projectPath := string(project[".claude/commands/review.md"].Content)
	if repoPath != projectPath {
		t.Errorf("repo and project content differ:\n%q\n%q", repoPath, projectPath)
	}
	if filepath.VolumeName(loom) != "" && !strings.Contains(repoPath, strings.ReplaceAll(loom, `\`, "/")) {
		t.Errorf("Windows swap: %q does not contain the slash path of %q", repoPath, loom)
	}

	// OpenCode renders the same substitution for its own command files.
	openEntries, _, err := m.PlanLayers(openCode, "repo", "repos/api", set)
	if err != nil {
		t.Fatalf("PlanLayers opencode: %v", err)
	}
	open := entryContents(openEntries)
	if got := string(open["repos/api/.opencode/commands/review.md"].Content); !strings.Contains(got, loomPath+"/knowledge/main/AGENTS.md") ||
		strings.Contains(got, marker) {
		t.Errorf("opencode command = %q", got)
	}

	// A file without the marker keeps the current materialization untouched.
	plain, ok := repo["repos/api/.claude/commands/plain.md"]
	if !ok {
		t.Fatal("plain command was not planned")
	}
	if strings.Contains(string(plain.Content), loomPath) || !strings.Contains(string(plain.Content), "No path here") {
		t.Errorf("plain command changed unexpectedly: %q", plain.Content)
	}
	if plain.Strategy != linkfs.Copy {
		t.Errorf("plain command strategy = %q, want copy as before", plain.Strategy)
	}

	// Builtins are rendered per driver: the ADR command names the real
	// question tool and the loom path marker is gone from every builtin copy.
	adrClaude, ok := repo["repos/api/.claude/commands/cmd-create-new-adr.md"]
	if !ok {
		t.Fatal("ADR builtin was not planned for Claude")
	}
	adrClaudeText := string(adrClaude.Content)
	if !strings.Contains(adrClaudeText, "`AskUserQuestion`") || strings.Contains(adrClaudeText, "`question`") {
		t.Errorf("claude ADR does not name AskUserQuestion correctly:\n%s", adrClaudeText)
	}
	if strings.Contains(adrClaudeText, "{{") || !strings.Contains(adrClaudeText, loomPath+"/knowledge/main/context/decisions/") {
		t.Errorf("claude ADR has unresolved markers or the wrong path:\n%s", adrClaudeText)
	}
	adrOpen, ok := open["repos/api/.opencode/commands/cmd-create-new-adr.md"]
	if !ok {
		t.Fatal("ADR builtin was not planned for OpenCode")
	}
	adrOpenText := string(adrOpen.Content)
	if !strings.Contains(adrOpenText, "`question`") || strings.Contains(adrOpenText, "AskUserQuestion") {
		t.Errorf("opencode ADR does not name question correctly:\n%s", adrOpenText)
	}
	if strings.Contains(adrOpenText, "{{") || !strings.Contains(adrOpenText, loomPath+"/knowledge/main/context/decisions/") {
		t.Errorf("opencode ADR has unresolved markers or the wrong path:\n%s", adrOpenText)
	}
	normalize := string(repo["repos/api/.claude/commands/cmd-trama-normalize.md"].Content)
	if strings.Contains(normalize, "{{") || !strings.Contains(normalize, loomPath+"/knowledge/main/") {
		t.Errorf("normalize builtin does not use the absolute loom path:\n%s", normalize)
	}
}
