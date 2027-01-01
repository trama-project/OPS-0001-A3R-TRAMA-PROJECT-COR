package cli

import (
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
)

func TestPln0035CLIMCPAddCommandAndNoticeByShell(t *testing.T) {
	const varName = "TRAMA_PLN0035_CLI_MISSING_KEY"
	if _, ok := os.LookupEnv(varName); ok {
		t.Skip("test variable is already defined in the environment")
	}
	bashCommandPrefix := "read -rsp '"
	zshCommand := "read -rs 'v?" + varName + ": ' && echo && printf 'export " + varName + "=%q\\n' \"$v\" >> \"${ZDOTDIR:-$HOME}/.zshrc\" && export " + varName + "=\"$v\" && unset v"
	fishCommand := "read -s -P '" + varName + ": ' v && set -Ux " + varName + " \"$v\" && set -e v"
	powershellCommand := "$v = (New-Object System.Net.NetworkCredential('', (Read-Host '" + varName + "' -AsSecureString))).Password; [Environment]::SetEnvironmentVariable('" + varName + "', $v, 'User'); $env:" + varName + " = $v; Remove-Variable v"
	plaintextNotices := []string{
		i18n.T("en", "cli.mcp.add.bash_plaintext", nil),
		i18n.T("en", "cli.mcp.add.zsh_plaintext", nil),
		i18n.T("en", "cli.mcp.add.fish_plaintext", nil),
	}
	cases := []struct {
		name      string
		shell     string
		command   string
		noticeKey string
		otherKeys []string
		otherPref string
	}{
		{
			name:      "zsh",
			shell:     "/usr/bin/zsh",
			command:   zshCommand,
			noticeKey: "cli.mcp.add.zsh_plaintext",
			otherKeys: []string{"cli.mcp.add.bash_plaintext", "cli.mcp.add.fish_plaintext"},
			otherPref: "set -Ux " + varName,
		},
		{
			name:      "fish",
			shell:     "/usr/local/bin/fish",
			command:   fishCommand,
			noticeKey: "cli.mcp.add.fish_plaintext",
			otherKeys: []string{"cli.mcp.add.bash_plaintext", "cli.mcp.add.zsh_plaintext"},
			otherPref: "read -rs 'v?",
		},
	}
	input := `{"mcpServers":{"db":{"command":"npx","env":{"` + varName + `":"${` + varName + `}"}}}}`
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SHELL", tc.shell)
			env := v2CLIEnv(t)
			_, _, run := newCLIMCPProject(t, env)
			setCLIStdin(t, false, input)
			stdout, stderr, code := run("mcp", ":add")
			if code != 0 || stderr != "" {
				t.Fatalf("mcp :add = %q/%q/%d", stdout, stderr, code)
			}
			if runtime.GOOS == "windows" {
				if !strings.Contains(stdout, powershellCommand) {
					t.Errorf("output missing PowerShell command %q:\n%s", powershellCommand, stdout)
				}
				for _, command := range []string{bashCommandPrefix, zshCommand, fishCommand} {
					if strings.Contains(stdout, command) {
						t.Errorf("output included non-PowerShell command %q:\n%s", command, stdout)
					}
				}
				for _, notice := range plaintextNotices {
					if strings.Contains(stdout, notice) {
						t.Errorf("output included plaintext notice %q:\n%s", notice, stdout)
					}
				}

				_, _, runJSON := newCLIMCPProject(t, v2CLIEnv(t))
				setCLIStdin(t, false, input)
				stdout, stderr, code = runJSON("--json", "mcp", ":add")
				if code != 0 || stderr != "" {
					t.Fatalf("--json mcp :add = %q/%q/%d", stdout, stderr, code)
				}
				if !strings.Contains(stdout, powershellCommand) {
					t.Errorf("json output missing PowerShell command %q:\n%s", powershellCommand, stdout)
				}
				for _, command := range []string{bashCommandPrefix, zshCommand, fishCommand} {
					if strings.Contains(stdout, command) {
						t.Errorf("json output included non-PowerShell command %q:\n%s", command, stdout)
					}
				}
				for _, notice := range plaintextNotices {
					if strings.Contains(stdout, notice) {
						t.Errorf("json output included plaintext notice %q:\n%s", notice, stdout)
					}
				}
				var envelope struct {
					OK   bool       `json:"ok"`
					Data mcpAddData `json:"data"`
				}
				if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
					t.Fatalf("json add: %v\n%s", err, stdout)
				}
				found := false
				for _, variable := range envelope.Data.Variables {
					if variable.Name != varName {
						continue
					}
					found = true
					if variable.SetCommand != powershellCommand {
						t.Errorf("json set_command = %q, want %q", variable.SetCommand, powershellCommand)
					}
				}
				if !found {
					t.Errorf("json variables missing %s: %+v", varName, envelope.Data.Variables)
				}
				return
			}
			if !strings.Contains(stdout, tc.command) {
				t.Errorf("output missing %s command %q:\n%s", tc.name, tc.command, stdout)
			}
			if !strings.Contains(stdout, i18n.T("en", tc.noticeKey, nil)) {
				t.Errorf("output missing %s notice:\n%s", tc.name, stdout)
			}
			if strings.Contains(stdout, bashCommandPrefix) {
				t.Errorf("output included the Bash command:\n%s", stdout)
			}
			if strings.Contains(stdout, tc.otherPref) {
				t.Errorf("output included another shell's command:\n%s", stdout)
			}
			for _, key := range tc.otherKeys {
				if strings.Contains(stdout, i18n.T("en", key, nil)) {
					t.Errorf("output included another shell's notice %s:\n%s", key, stdout)
				}
			}

			_, _, runJSON := newCLIMCPProject(t, v2CLIEnv(t))
			setCLIStdin(t, false, input)
			stdout, stderr, code = runJSON("--json", "mcp", ":add")
			if code != 0 || stderr != "" {
				t.Fatalf("--json mcp :add = %q/%q/%d", stdout, stderr, code)
			}
			var envelope struct {
				OK   bool       `json:"ok"`
				Data mcpAddData `json:"data"`
			}
			if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
				t.Fatalf("json add: %v\n%s", err, stdout)
			}
			found := false
			for _, variable := range envelope.Data.Variables {
				if variable.Name != varName {
					continue
				}
				found = true
				if variable.SetCommand != tc.command {
					t.Errorf("json set_command = %q, want %q", variable.SetCommand, tc.command)
				}
			}
			if !found {
				t.Errorf("json variables missing %s: %+v", varName, envelope.Data.Variables)
			}
			if strings.Contains(stdout, bashCommandPrefix) || strings.Contains(stdout, tc.otherPref) {
				t.Errorf("json output included another shell's command:\n%s", stdout)
			}
			var raw struct {
				Data map[string]json.RawMessage `json:"data"`
			}
			if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
				t.Fatal(err)
			}
			if _, ok := raw.Data["shell"]; ok {
				t.Errorf("json data gained a shell field: %s", stdout)
			}
			if _, ok := raw.Data["chosen_shell"]; ok {
				t.Errorf("json data gained a chosen_shell field: %s", stdout)
			}
		})
	}
}
