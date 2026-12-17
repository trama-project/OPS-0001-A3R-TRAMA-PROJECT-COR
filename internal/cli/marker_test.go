package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
)

func TestDoctorSuggestsLinkForStaleCopy(t *testing.T) {
	_, root, run := newCLIMCPProject(t, knowledgeTestEnv(t))
	oldProbe := doctorProbe
	doctorProbe = func(driver.Probe) (string, error) { return "2.4.3", nil }
	t.Cleanup(func() { doctorProbe = oldProbe })

	loom := filepath.Join(root, "loom")
	command := "knowledge/main/commands/path-check.md"
	writeCLIFile(t, loom, command,
		"---\nname: path-check\ndescription: Check\n---\nFirst "+materialize.LoomPathMarker+"/knowledge/main/AGENTS.md\n")
	if stdout, stderr, code := run("agent", ":add", "--missing", "abort", "claude"); code != 0 {
		t.Fatalf("agent :add = %q/%q/%d", stdout, stderr, code)
	}
	writeCLIFile(t, loom, command,
		"---\nname: path-check\ndescription: Check\n---\nSecond "+materialize.LoomPathMarker+"/knowledge/main/AGENTS.md\n")

	stdout, stderr, code := run("project", ":doctor")
	if code != 0 {
		t.Fatalf("project :doctor = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, "materialization.stale") || !strings.Contains(stdout, "trama project :link") {
		t.Errorf("doctor output does not report the stale copy and suggest project :link:\n%s", stdout)
	}

	if stdout, stderr, code := run("project", ":link"); code != 0 || stderr != "" {
		t.Fatalf("project :link = %q/%q/%d", stdout, stderr, code)
	}
	stdout, stderr, code = run("project", ":doctor")
	if code != 0 || strings.Contains(stdout, "materialization.stale") {
		t.Errorf("doctor after link = %q/%q/%d, want no stale copy", stdout, stderr, code)
	}
}
