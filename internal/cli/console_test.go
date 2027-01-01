package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
)

func TestMCPAddWithDevNullDoesNotPrompt(t *testing.T) {
	env := v2CLIEnv(t)
	_, root, run := newCLIMCPProject(t, env)

	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	oldStdin, oldTerminal, oldReader := os.Stdin, stdinIsTerminal, stdinReader
	os.Stdin = devNull
	stdinIsTerminal = terminalStdin
	stdinReader = os.Stdin
	t.Cleanup(func() {
		os.Stdin = oldStdin
		stdinIsTerminal = oldTerminal
		stdinReader = oldReader
		_ = devNull.Close()
	})
	if stdinIsTerminal() {
		t.Fatalf("%s was treated as a terminal", os.DevNull)
	}

	// No --file: /dev/null is not a terminal, so there is no paste hint and no
	// question; the empty input is rejected.
	stdout, stderr, code := run("mcp", ":add")
	if code == 0 {
		t.Fatalf("mcp :add with %s succeeded: %q/%q", os.DevNull, stdout, stderr)
	}
	for _, key := range []string{"cli.mcp.add.hint_unix", "cli.mcp.add.hint_windows"} {
		if strings.Contains(stdout+stderr, i18n.T("en", key, nil)) {
			t.Errorf("paste hint %s was printed without a terminal: %q/%q", key, stdout, stderr)
		}
	}

	// A server.json with an optional variable must not ask with /dev/null; the
	// optional variable is omitted and listed.
	file := writeTempServerJSON(t, `{"name":"io.example/devnull","packages":[{"registryType":"npm","identifier":"pkg","version":"1.0.0","transport":{"type":"stdio"},"environmentVariables":[{"name":"OPT","default":"x"}]}]}`)
	stdout, stderr, code = run("mcp", ":add", "--file", file)
	if code != 0 {
		t.Fatalf("mcp :add --file with %s = %q/%q/%d", os.DevNull, stdout, stderr, code)
	}
	if !strings.Contains(stdout, "omitted optional OPT") {
		t.Errorf("optional variable was not omitted without a terminal:\n%s", stdout)
	}
	for _, key := range []string{"cli.mcp.add.hint_unix", "cli.mcp.add.hint_windows"} {
		if strings.Contains(stdout+stderr, i18n.T("en", key, nil)) {
			t.Errorf("paste hint %s was printed without a terminal: %q/%q", key, stdout, stderr)
		}
	}
	if strings.Contains(stderr, "Include OPT?") {
		t.Errorf("optional variable was asked without a terminal: %q", stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "main", "mcp", "devnull.json")); err != nil {
		t.Errorf("file was not written: %v", err)
	}
}

func TestLoomPushUnclosedQuoteRejectsBeforeAnyCommit(t *testing.T) {
	env := v2CLIEnv(t)
	r, root, run := newCLIMCPProject(t, env)
	loom := filepath.Join(root, "loom")
	runGit(t, r, loom, "add", "-A")
	runGit(t, r, loom, "commit", "-q", "-m", "base")
	writeCLIFile(t, loom, "documents/unclosed.md", "contenido\n")
	runGit(t, r, loom, "add", "-A")

	headBefore := runGit(t, r, loom, "rev-parse", "HEAD")
	indexBefore := runGit(t, r, loom, "ls-files", "-s")
	statusBefore := runGit(t, r, loom, "status", "--porcelain")

	oldCommandLine := commandLine
	t.Cleanup(func() { commandLine = oldCommandLine })

	cases := []struct {
		name string
		raw  string
		args []string
		json bool
	}{
		{
			name: "text with value",
			raw:  `trama loom :push --message "mensaje sin cerrar`,
			args: []string{"loom", ":push", "--message", "mensaje sin cerrar"},
		},
		{
			name: "text with empty value",
			raw:  `trama loom :push --message "`,
			args: []string{"loom", ":push", "--message", ""},
		},
		{
			name: "json with value",
			raw:  `trama --json loom :push --message "mensaje sin cerrar`,
			args: []string{"--json", "loom", ":push", "--message", "mensaje sin cerrar"},
			json: true,
		},
		{
			name: "json with empty value",
			raw:  `trama --json loom :push --message "`,
			args: []string{"--json", "loom", ":push", "--message", ""},
			json: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			commandLine = func() (string, bool) { return tc.raw, true }
			stdout, stderr, code := run(tc.args...)
			if code != 2 {
				t.Fatalf("exit = %d, want 2 (%q/%q)", code, stdout, stderr)
			}
			if tc.json {
				if stderr != "" {
					t.Errorf("stderr = %q, want empty", stderr)
				}
				var envelope struct {
					OK    bool           `json:"ok"`
					Error *jsonErrorData `json:"error"`
				}
				if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
					t.Fatalf("json: %v\n%s", err, stdout)
				}
				if envelope.OK || envelope.Error == nil || envelope.Error.Code != failure.CodeCLIUnclosedQuote {
					t.Errorf("envelope = %+v", envelope)
				}
				if envelope.Error != nil && envelope.Error.Message != i18n.T("en", "error.cli.unclosed_quote", nil) {
					t.Errorf("message = %q", envelope.Error.Message)
				}
			} else {
				if stdout != "" {
					t.Errorf("stdout = %q, want empty", stdout)
				}
				if !strings.Contains(stderr, i18n.T("en", "error.cli.unclosed_quote", nil)) {
					t.Errorf("stderr = %q, want %s", stderr, failure.CodeCLIUnclosedQuote)
				}
			}
			if head := runGit(t, r, loom, "rev-parse", "HEAD"); head != headBefore {
				t.Errorf("HEAD changed from %s to %s", headBefore, head)
			}
			if index := runGit(t, r, loom, "ls-files", "-s"); index != indexBefore {
				t.Errorf("index changed:\n%s", index)
			}
			if status := runGit(t, r, loom, "status", "--porcelain"); status != statusBefore {
				t.Errorf("status changed from %q to %q", statusBefore, status)
			}
		})
	}

	// --help wins over the unclosed raw line.
	commandLine = func() (string, bool) { return `trama loom :push --help "`, true }
	stdout, stderr, code := run("loom", ":push", "--help")
	if code != 0 || stderr != "" {
		t.Fatalf("loom :push --help = %q/%q/%d", stdout, stderr, code)
	}
	if !strings.Contains(stdout, i18n.T("en", "help.long.loom.push", nil)) {
		t.Errorf("help output does not contain the long description: %q", stdout)
	}
	stdout, stderr, code = run("--json", "loom", ":push", "--help")
	if code != 2 || !strings.Contains(stdout, failure.CodeCLIFlagConflict) {
		t.Errorf("--json loom :push --help = %q/%q/%d", stdout, stderr, code)
	}

	// Only loom :push is affected; a closed line keeps the grammar error.
	commandLine = func() (string, bool) { return `trama loom :push --message`, true }
	_, stderr, code = run("loom", ":push", "--message")
	if code != 2 || !strings.Contains(stderr, i18n.T("en", "error.cli.missing_value", map[string]string{"flag": "--message"})) {
		t.Errorf("missing value = %q/%d, want E_CLI_MISSING_VALUE", stderr, code)
	}
	commandLine = func() (string, bool) { return `trama loom :pull --message "`, true }
	allowed, stderr, code := run("loom", ":pull", "--message", "x")
	if code != 2 || !strings.Contains(stderr, i18n.T("en", "error.cli.unknown_flag", map[string]string{"flag": "--message"})) {
		t.Errorf("other action = %q/%q/%d, want unknown flag", allowed, stderr, code)
	}
}

func TestLoomPushBlankMessageExitsTwo(t *testing.T) {
	env := v2CLIEnv(t)
	r, root, run := newCLIMCPProject(t, env)
	loom := filepath.Join(root, "loom")
	runGit(t, r, loom, "add", "-A")
	runGit(t, r, loom, "commit", "-q", "-m", "base")
	writeCLIFile(t, loom, "documents/blank.md", "contenido\n")
	headBefore := runGit(t, r, loom, "rev-parse", "HEAD")
	statusBefore := runGit(t, r, loom, "status", "--porcelain")
	stdout, stderr, code := run("loom", ":push", "--message", " \r\n\t ")
	if code != 2 || stdout != "" {
		t.Fatalf("blank message = %q/%q/%d, want exit 2", stdout, stderr, code)
	}
	if !strings.Contains(stderr, i18n.T("en", "error.cli.message_blank", nil)) {
		t.Errorf("stderr = %q, want error.cli.message_blank", stderr)
	}
	if head := runGit(t, r, loom, "rev-parse", "HEAD"); head != headBefore {
		t.Errorf("HEAD changed from %s to %s", headBefore, head)
	}
	if status := runGit(t, r, loom, "status", "--porcelain"); status != statusBefore {
		t.Errorf("status changed from %q to %q", statusBefore, status)
	}
}
