package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestHiddenCompleteIsIntercepted(t *testing.T) {
	t.Chdir(t.TempDir())
	env := envFrom(map[string]string{})
	var stdout, stderr bytes.Buffer
	code := Run([]string{"__complete", "project", ""}, env, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("__complete = %q/%q/%d", stdout.String(), stderr.String(), code)
	}
	lines := strings.Split(strings.TrimRight(stdout.String(), "\n"), "\n")
	if len(lines) < 2 {
		t.Fatalf("__complete output = %q", stdout.String())
	}
	if lines[len(lines)-1] != ":none" {
		t.Errorf("last line = %q, want :none", lines[len(lines)-1])
	}
	if !strings.HasPrefix(lines[0], ":new\t") {
		t.Errorf("first suggestion = %q, want :new with a description", lines[0])
	}

	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"__complete", "repo", ":remove", ""}, env, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 || stdout.String() != ":none\n" {
		t.Errorf("__complete outside a project = %q/%q/%d, want only :none", stdout.String(), stderr.String(), code)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"--help"}, env, &stdout, &stderr); code != 0 {
		t.Fatalf("--help = %d", code)
	}
	if strings.Contains(stdout.String(), "__complete") {
		t.Error("global help mentions the hidden __complete command")
	}
	stdout.Reset()
	if code := Run([]string{"config", "--help"}, env, &stdout, &stderr); code != 0 {
		t.Fatalf("config --help = %d", code)
	}
	if !strings.Contains(stdout.String(), ":completion") || strings.Contains(stdout.String(), "__complete") {
		t.Errorf("config help = %q, want :completion and no hidden command", stdout.String())
	}
}
