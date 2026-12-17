package builtin

import (
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/canonical"
)

func TestNormalizeCommand(t *testing.T) {
	command, ok := Lookup("cmd-trama-normalize")
	if !ok {
		t.Fatal("cmd-trama-normalize is not embedded")
	}
	if command.Version == "" || command.Doc.Source != "builtin" {
		t.Errorf("command = %+v", command)
	}
	if command.Doc.Description == "" || command.FileName != "cmd-trama-normalize.md" {
		t.Errorf("doc = %+v", command.Doc)
	}
	rendered, err := canonical.Parse(command.Data)
	if err != nil || rendered.Name != command.Name {
		t.Fatalf("canonical parse = %+v %v", rendered, err)
	}
	for _, needle := range []string{
		"trama knowledge :imports", "trama knowledge :settle", "Never rewrite",
		"Never touch `repos/`", "trama project :link", "loom :push",
	} {
		if !strings.Contains(command.Doc.Body, needle) {
			t.Errorf("body does not mention %q", needle)
		}
	}
	if !strings.Contains(command.Doc.Body, "{{loom-absolute-path}}") {
		t.Error("normalize builtin does not use the loom absolute path marker")
	}
}

func TestADRBuiltin(t *testing.T) {
	command, ok := Lookup("cmd-create-new-adr")
	if !ok {
		t.Fatal("cmd-create-new-adr is not embedded")
	}
	if command.Version != "1.4.0" || command.Doc.Source != "builtin" {
		t.Errorf("command = %+v", command)
	}
	body := command.Doc.Body
	for _, needle := range []string{
		"{{loom-absolute-path}}/knowledge/main/context/decisions/",
		"{{loom-absolute-path}}/knowledge/main/templates/ADR.md",
		"{{ask-tool}}",
		"Nygard", "MADR", "Y-statement",
	} {
		if !strings.Contains(body, needle) {
			t.Errorf("ADR body does not mention %q", needle)
		}
	}
	for agent, tool := range map[string]string{"claude": "AskUserQuestion", "opencode": "question"} {
		rendered, err := command.Doc.Render(agent, false)
		if err != nil {
			t.Fatalf("Render(%s): %v", agent, err)
		}
		text := string(rendered)
		if !strings.Contains(text, "`"+tool+"`") {
			t.Errorf("%s render does not name %s:\n%s", agent, tool, text)
		}
		if strings.Contains(text, "{{ask-tool}}") {
			t.Errorf("%s render left the question tool placeholder", agent)
		}
		other := map[string]string{"claude": "question", "opencode": "AskUserQuestion"}[agent]
		if strings.Contains(text, "`"+other+"`") || strings.Contains(text, other) {
			t.Errorf("%s render names the other driver's tool %q", agent, other)
		}
	}
}
