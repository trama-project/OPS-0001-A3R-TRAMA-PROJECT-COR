package materialize_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	klayers "github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/knowledge"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
)

// layerSet is a base layer plus one added layer.
func layerSet(mainSkills, layerSkills []string) klayers.Set {
	return klayers.Set{Layers: []klayers.Layer{
		{Name: "main", Skills: mainSkills},
		{Name: "backend", Skills: layerSkills},
	}}
}

func TestPlanLayers(t *testing.T) {
	r := runner(t)
	root, loom, _, _ := fixture(t, r)

	writeFile(t, loom, "knowledge/main/commands/review.md",
		"---\nname: review\ndescription: Main review\n---\nmain body\n")
	writeFile(t, loom, "knowledge/backend/knowledge.json",
		`{"format":1,"skills":["beta"],"agents":["claude"],"expose":{"documents":[],"tools":[]}}`)
	writeFile(t, loom, "knowledge/backend/AGENTS.md", "# backend\n")
	writeFile(t, loom, "knowledge/backend/commands/review.md",
		"---\nname: review\ndescription: Layer review\n---\nlayer body\n")
	writeFile(t, loom, "knowledge/backend/commands/extra.md",
		"---\nname: extra\ndescription: Layer command\n---\nextra body\n")
	writeFile(t, loom, "knowledge/main/adapters/claude/settings.json",
		`{"permissions":{"allow":["Read"],"deny":["Bash"]}}`)
	writeFile(t, loom, "knowledge/backend/adapters/claude/settings.json",
		`{"permissions":{"deny":["Write"]}}`)

	claude, _ := driver.Lookup("claude")
	m := materialize.New(root, loom, r)
	entries, _, err := m.PlanLayers(claude, "repo", "repos/api", layerSet([]string{"alpha"}, []string{"beta"}))
	if err != nil {
		t.Fatalf("PlanLayers: %v", err)
	}

	contents := map[string]string{}
	for _, entry := range entries {
		if len(entry.Content) > 0 {
			contents[entry.Target] = string(entry.Content)
		}
	}

	guide := contents["repos/api/CLAUDE.md"]
	for _, want := range []string{"knowledge/main/AGENTS.md", "knowledge/backend/AGENTS.md"} {
		if !strings.Contains(guide, want) {
			t.Errorf("CLAUDE.md does not reference %s:\n%s", want, guide)
		}
	}
	if !strings.Contains(contents["repos/api/.claude/commands/review.md"], "layer body") {
		t.Errorf("review = %q, want the layer body", contents["repos/api/.claude/commands/review.md"])
	}
	if !strings.Contains(contents["repos/api/.claude/commands/extra.md"], "extra body") {
		t.Error("the layer command was not materialized")
	}

	settings := contents["repos/api/.claude/settings.json"]
	var parsed struct {
		Permissions map[string][]string `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(settings), &parsed); err != nil {
		t.Fatalf("settings.json: %v\n%s", err, settings)
	}
	if len(parsed.Permissions["allow"]) != 1 || parsed.Permissions["allow"][0] != "Read" {
		t.Errorf("merged allow = %v, want [Read]", parsed.Permissions["allow"])
	}
	if len(parsed.Permissions["deny"]) != 1 || parsed.Permissions["deny"][0] != "Write" {
		t.Errorf("merged deny = %v, want [Write]", parsed.Permissions["deny"])
	}

	count := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Target, "repos/api/.claude/skills/") {
			count++
		}
	}
	if count != 2 {
		t.Errorf("skills materialized = %d, want 2 (alpha and beta)", count)
	}
}
