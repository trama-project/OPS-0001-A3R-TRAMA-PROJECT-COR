package ops_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func writeMarkerDocs(t *testing.T, loom string) {
	t.Helper()
	marker := materialize.LoomPathMarker
	write(t, loom, "knowledge/main/commands/path-check.md",
		"---\nname: path-check\ndescription: Check paths\n---\nRun "+marker+"/knowledge/main/AGENTS.md\n")
	write(t, loom, "knowledge/main/agents/helper.md",
		"---\nname: helper\ndescription: Helper\n---\nLoom at "+marker+"/knowledge/main/context\n")
}

func TestMarkerSubstitutedAndLinkRebuildsEditedCopy(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, loom := newAgentProject(t, r)
	writeMarkerDocs(t, loom)
	loomPath := materialize.LoomPath(loom)

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Missing: "abort", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent claude: %v", err)
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "opencode", Mode: "project", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent opencode project: %v", err)
	}

	repoCmd := filepath.Join(root, "repos", "api", ".claude", "commands", "path-check.md")
	projectCmd := filepath.Join(root, ".opencode", "commands", "path-check.md")
	repoAgent := filepath.Join(root, "repos", "api", ".claude", "agents", "helper.md")
	projectAgent := filepath.Join(root, ".opencode", "agents", "helper.md")

	for _, path := range []string{repoCmd, projectCmd, repoAgent, projectAgent} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("missing materialized file %s: %v", path, err)
		}
		text := string(data)
		if !strings.Contains(text, loomPath+"/knowledge/main/") {
			t.Errorf("%s does not contain the absolute loom path %q:\n%s", path, loomPath, text)
		}
		if strings.Contains(text, materialize.LoomPathMarker) || strings.Contains(text, "{{") {
			t.Errorf("%s still contains a placeholder:\n%s", path, text)
		}
	}
	// Both modes use the same absolute path of the local loom.
	repoData, _ := os.ReadFile(repoCmd)
	projectData, _ := os.ReadFile(projectCmd)
	if !strings.Contains(string(repoData), loomPath) || !strings.Contains(string(projectData), loomPath) {
		t.Error("repo and project mode produced different loom paths")
	}

	if err := os.WriteFile(repoCmd, []byte("LOCAL EDIT\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	for _, warning := range result.Warnings {
		if warning.Code == materialize.WLocalEdit && warning.Params["path"] == "repos/api/.claude/commands/path-check.md" {
			t.Errorf("the marked copy was treated as a local edit: %+v", warning)
		}
	}
	data, err := os.ReadFile(repoCmd)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) == "LOCAL EDIT\n" || !strings.Contains(string(data), loomPath+"/knowledge/main/AGENTS.md") {
		t.Errorf("the edited marked copy was not rebuilt: %q", data)
	}
}

func TestLoomCommandOverridesADRBuiltin(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, loom := newAgentProject(t, r)
	write(t, loom, "knowledge/main/commands/cmd-create-new-adr.md",
		"---\nname: cmd-create-new-adr\ndescription: Loom ADR\n---\nLOOM ADR BODY\n")
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Missing: "abort", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, "repos", "api", ".claude", "commands", "cmd-create-new-adr.md"))
	if err != nil {
		t.Fatalf("missing materialized override: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "LOOM ADR BODY") || strings.Contains(text, "Architecture decision records") ||
		strings.Contains(text, "AskUserQuestion") {
		t.Errorf("loom command did not override the ADR builtin:\n%s", text)
	}
}

func TestDoctorReportsStaleCopy(t *testing.T) {
	r := newRunnerWithHome(t, true)
	root, loom := newAgentProject(t, r)
	writeMarkerDocs(t, loom)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{
		Root: root, Name: "claude", Missing: "abort", URLPolicy: allowFile,
	}); err != nil {
		t.Fatalf("AddAgent: %v", err)
	}

	// The loom source changes (or the project moves) after materialization.
	write(t, loom, "knowledge/main/commands/path-check.md",
		"---\nname: path-check\ndescription: Check paths\n---\nUpdated "+materialize.LoomPathMarker+"/knowledge/main/AGENTS.md\n")

	report, err := ops.Doctor(r, ops.DoctorOptions{
		Root: root, URLPolicy: allowFile,
		Probe: func(driver.Probe) (string, error) { return "2.4.3", nil },
	})
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	found := false
	for _, finding := range report.Findings {
		if finding.Code == ops.DoctorStaleCopy &&
			finding.Params["path"] == "repos/api/.claude/commands/path-check.md" {
			found = true
		}
	}
	if !found {
		t.Errorf("doctor did not report the stale copy: %+v", report.Findings)
	}

	if _, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, URLPolicy: allowFile}); err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	report, err = ops.Doctor(r, ops.DoctorOptions{
		Root: root, URLPolicy: allowFile,
		Probe: func(driver.Probe) (string, error) { return "2.4.3", nil },
	})
	if err != nil {
		t.Fatalf("Doctor after link: %v", err)
	}
	for _, finding := range report.Findings {
		if finding.Code == ops.DoctorStaleCopy &&
			finding.Params["path"] == "repos/api/.claude/commands/path-check.md" {
			t.Errorf("doctor still reports the copy stale after link: %+v", finding)
		}
	}
}
