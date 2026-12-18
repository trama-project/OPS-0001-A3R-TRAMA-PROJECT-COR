package builtin

import (
	"regexp"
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
		"trama --json knowledge :imports", "trama knowledge :settle", "Never rewrite",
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

func builtinCodeUnits(content string) []string {
	var units []string
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	inFence := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			units = append(units, line)
		}
	}
	inline := regexp.MustCompile("`([^`\\n]+)`")
	for _, match := range inline.FindAllStringSubmatch(content, -1) {
		units = append(units, match[1])
	}
	return units
}

var builtinTramaWord = regexp.MustCompile(`\btrama\b`)

func builtinTramaCommands(content string) []string {
	var commands []string
	for _, unit := range builtinCodeUnits(content) {
		for _, line := range strings.Split(strings.ReplaceAll(unit, "\r\n", "\n"), "\n") {
			locs := builtinTramaWord.FindAllStringIndex(line, -1)
			for i, loc := range locs {
				end := len(line)
				if i+1 < len(locs) {
					end = locs[i+1][0]
				}
				rest := strings.TrimSpace(line[loc[1]:end])
				if rest != "" {
					commands = append(commands, "trama "+rest)
				}
			}
		}
	}
	return commands
}

func builtinNormalizeToken(token string) string {
	token = strings.TrimLeft(token, "(`\"'[{")
	return strings.TrimRight(token, ".,;:!?`\"'()]{}")
}

func builtinGlobalFlagAfterSubject(command string) string {
	fields := strings.Fields(command)
	if len(fields) == 0 || builtinNormalizeToken(fields[0]) != "trama" {
		return ""
	}
	tokens := fields[1:]
	i := 0
	for i < len(tokens) {
		token := builtinNormalizeToken(tokens[i])
		if token == "" || strings.HasPrefix(token, "#") {
			return ""
		}
		if token == "--lang" {
			i += 2
			continue
		}
		if strings.HasPrefix(token, "--lang=") || token == "--json" || token == "--colorfull" || token == "--offcolor" || token == "--version" {
			i++
			continue
		}
		if strings.HasPrefix(token, "-") || strings.HasPrefix(token, "/") {
			i++
			continue
		}
		break
	}
	if i >= len(tokens) {
		return ""
	}
	for j := i + 1; j < len(tokens); j++ {
		token := builtinNormalizeToken(tokens[j])
		if token == "" || strings.HasPrefix(token, "#") {
			break
		}
		if token == "--json" || token == "--lang" || strings.HasPrefix(token, "--lang=") ||
			token == "--colorfull" || token == "--offcolor" || token == "--version" {
			return token
		}
	}
	return ""
}

func TestBuiltinCommandsUseGlobalFlagsBeforeSubject(t *testing.T) {
	commands, err := List()
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range commands {
		for _, text := range builtinTramaCommands(string(command.Data)) {
			if flag := builtinGlobalFlagAfterSubject(text); flag != "" {
				t.Errorf("%s: command %q puts global flag %s after the subject", command.FileName, text, flag)
			}
		}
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
