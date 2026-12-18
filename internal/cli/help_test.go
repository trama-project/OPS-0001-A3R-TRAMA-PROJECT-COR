package cli

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
)

func requireKey(t *testing.T, lang, key string) string {
	t.Helper()
	got := i18n.T(lang, key, nil)
	if got == key || got == "" {
		t.Errorf("%s is missing %s", lang, key)
	}
	return got
}

func TestHelpCoverage(t *testing.T) {
	for lang := range map[string]bool{"en": true, "es": true} {
		for subject, actions := range grammar.Commands {
			requireKey(t, lang, "help.subject."+subject)
			requireKey(t, lang, "help.subject.example."+subject)
			for action, spec := range actions {
				base := subject + "." + action
				requireKey(t, lang, "help.action."+base)
				requireKey(t, lang, "help.long."+base)
				if spec.Arg != grammar.ArgNone {
					requireKey(t, lang, "help.arg."+base)
				}
				for mod := range spec.Modifiers {
					requireKey(t, lang, "help.mod."+base+"."+mod)
				}
				examples := requireKey(t, lang, "help.examples."+base)
				count := 0
				for _, line := range strings.Split(examples, "\n") {
					if strings.TrimSpace(line) != "" {
						count++
					}
				}
				if count < 2 {
					t.Errorf("%s help.examples.%s has %d examples, want at least 2", lang, base, count)
				}
				requireKey(t, lang, "help.related."+base)
			}
		}
		for _, topic := range grammar.HelpTopics {
			requireKey(t, lang, "help.action.help."+topic)
			requireKey(t, lang, "help.topic."+topic)
			requireKey(t, lang, "help.topic."+topic+".body")
			requireKey(t, lang, "help.topic."+topic+".docs")
		}
	}
}

func splitExampleWords(line string) ([]string, error) {
	var words []string
	var current strings.Builder
	quote := byte(0)
	hasToken := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			if c == quote {
				quote = 0
				continue
			}
			current.WriteByte(c)
			hasToken = true
			continue
		}
		switch c {
		case ' ', '\t':
			if hasToken {
				words = append(words, current.String())
				current.Reset()
				hasToken = false
			}
		case '"', '\'':
			quote = c
			hasToken = true
		default:
			current.WriteByte(c)
			hasToken = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote in %q", line)
	}
	if hasToken {
		words = append(words, current.String())
	}
	return words, nil
}

func TestHelpExamplesParse(t *testing.T) {
	check := func(lang, key, value string) {
		for _, line := range strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			words, err := splitExampleWords(line)
			if err != nil {
				t.Errorf("%s %s example %q: %v", lang, key, line, err)
				continue
			}
			if len(words) == 0 || words[0] != "trama" {
				t.Errorf("%s %s example %q does not start with trama", lang, key, line)
				continue
			}
			if _, err := grammar.Parse(words[1:]); err != nil {
				t.Errorf("%s %s example %q does not parse: %v", lang, key, line, err)
			}
		}
	}

	for _, lang := range []string{"en", "es"} {
		for subject, actions := range grammar.Commands {
			key := "help.subject.example." + subject
			check(lang, key, i18n.T(lang, key, nil))
			for action := range actions {
				key := "help.examples." + subject + "." + action
				check(lang, key, i18n.T(lang, key, nil))
			}
		}
	}
}

func TestAgentActiveMessageCommandsParse(t *testing.T) {
	for _, lang := range []string{"en", "es"} {
		msg := i18n.T(lang, "error.agent.active", map[string]string{"agent": "claude", "mode": "repo"})
		msg = strings.ReplaceAll(msg, "<repo|project>", "repo")
		var commands []string
		for _, parts := range strings.Split(msg, `"`) {
			if strings.HasPrefix(strings.TrimSpace(parts), "trama ") {
				commands = append(commands, strings.TrimSpace(parts))
			}
		}
		if len(commands) != 2 {
			t.Fatalf("%s error.agent.active has %d quoted commands in %q, want 2", lang, len(commands), msg)
		}
		for _, command := range commands {
			words, err := splitExampleWords(command)
			if err != nil {
				t.Errorf("%s %q: %v", lang, command, err)
				continue
			}
			if len(words) == 0 || words[0] != "trama" {
				t.Errorf("%s command %q does not start with trama", lang, command)
				continue
			}
			if _, err := grammar.Parse(words[1:]); err != nil {
				t.Errorf("%s command %q does not parse: %v", lang, command, err)
			}
		}
	}
}

func TestHelpOutput(t *testing.T) {
	env := envFrom(map[string]string{})
	run := func(args ...string) string {
		var stdout, stderr bytes.Buffer
		if code := Run(args, env, &stdout, &stderr); code != 0 {
			t.Fatalf("%v exit = %d (%s)", args, code, stderr.String())
		}
		return stdout.String()
	}

	global := run("--help")
	for subject := range grammar.Commands {
		if !strings.Contains(global, subject) {
			t.Errorf("global help does not mention %s", subject)
		}
	}

	subject := run("project", "--help")
	for action := range grammar.Commands["project"] {
		if !strings.Contains(subject, ":"+action) {
			t.Errorf("project help does not mention :%s", action)
		}
	}

	action := run("project", ":new", "--help")
	if !strings.Contains(action, "trama project :new <arg>") || !strings.Contains(action, "--loom-remote") {
		t.Errorf("action help = %q", action)
	}
	for _, want := range []string{
		i18n.T("en", "help.long.project.new", nil),
		i18n.T("en", "help.argument", nil),
		i18n.T("en", "help.arg.project.new", nil),
		i18n.T("en", "help.mod.project.new.loom-remote", nil),
		i18n.T("en", "help.examples", nil),
		i18n.T("en", "help.related", nil),
		i18n.T("en", "help.related.project.new", nil),
	} {
		if !strings.Contains(action, want) {
			t.Errorf("action help does not contain %q:\n%s", want, action)
		}
	}
	for _, example := range strings.Split(i18n.T("en", "help.examples.project.new", nil), "\n") {
		if !strings.Contains(action, strings.TrimSpace(example)) {
			t.Errorf("action help does not show example %q", example)
		}
	}

	if !strings.Contains(subject, i18n.T("en", "help.subject.example.project", nil)) {
		t.Errorf("subject help does not show its typical example:\n%s", subject)
	}

	topics := run("help")
	for _, topic := range grammar.HelpTopics {
		if !strings.Contains(topics, ":"+topic) {
			t.Errorf("help does not list topic %s:\n%s", topic, topics)
		}
	}
	topic := run("help", ":layers")
	if !strings.Contains(topic, "docs/en/knowledge-layers.md") ||
		!strings.Contains(topic, i18n.T("en", "help.topic.layers.body", nil)) {
		t.Errorf("help :layers = %q", topic)
	}
}

func TestHelpAliasJSONConflictAndTrailing(t *testing.T) {
	env := envFrom(map[string]string{})
	var stdout, stderr bytes.Buffer
	code := Run([]string{"--json", "-h"}, env, &stdout, &stderr)
	if code != 2 || !strings.Contains(stdout.String(), failure.CodeCLIFlagConflict) || stderr.Len() != 0 {
		t.Errorf("--json -h = %q/%q/%d, want E_CLI_FLAG_CONFLICT in JSON", stdout.String(), stderr.String(), code)
	}

	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"-h", "--json"}, env, &stdout, &stderr)
	want := errLine(i18n.T("en", "error.cli.help_trailing", map[string]string{"suggestion": "trama --help"}))
	if code != 2 || stdout.Len() != 0 || stderr.String() != want {
		t.Errorf("-h --json = %q/%q/%d, want /%q/2", stdout.String(), stderr.String(), code, want)
	}
}
