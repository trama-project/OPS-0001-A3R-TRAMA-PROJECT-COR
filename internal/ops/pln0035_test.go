package ops

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func pln0035Project(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		filepath.Join("loom", "loom.json"):                           `{"format":"cherenkov-1","name":"demo","repos":[{"name":"api","url":"https://github.com/x/api","branch":"main","knowledge":"main"}],"skills":{}}`,
		filepath.Join("loom", "knowledge", "main", "knowledge.json"): `{"format":"cherenkov-1","skills":["*"],"agents":["claude"],"expose":{"documents":[],"tools":[]}}`,
		filepath.Join(".trama", "state.json"):                        `{"format":"cherenkov-1","createdWith":"test","agents":{},"materialized":[],"excludeBlocks":[]}`,
		filepath.Join("repos", "api", ".trama-loomref.json"):         `{"format":"cherenkov-1","loom":"https://github.com/x/loom"}`,
	}
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// pln0035AddResult runs mcp :add in dry-run mode and returns the chosen shell
// and the definition command of varName.
func pln0035AddResult(t *testing.T, root, goos, shell, varName string) (string, string) {
	t.Helper()
	input := `{"mcpServers":{"srv":{"command":"npx","env":{"` + varName + `":"${` + varName + `}"}}}}`
	result, err := AddMCP(MCPAddOptions{
		Root:   root,
		Stdin:  strings.NewReader(input),
		DryRun: true,
		MCP: MCPOptions{
			GOOS:       goos,
			Shell:      shell,
			EnvPresent: func(string) bool { return false },
		},
	})
	if err != nil {
		t.Fatalf("AddMCP(%s, %q): %v", goos, shell, err)
	}
	for _, variable := range result.Variables {
		if variable.Name != varName {
			continue
		}
		if variable.SetCommand == "" {
			t.Fatalf("variable %s has no definition command", varName)
		}
		return result.Shell, variable.SetCommand
	}
	t.Fatalf("variable %s not reported; variables = %+v", varName, result.Variables)
	return "", ""
}

func TestPln0035ShellChoiceAndExactCommands(t *testing.T) {
	const name = "TRAMA_PLN0035_API_KEY"
	bash := "read -rsp '" + name + ": ' v && echo && printf 'export " + name + "=%q\\n' \"$v\" >> ~/.bashrc && export " + name + "=\"$v\" && unset v"
	zsh := "read -rs 'v?" + name + ": ' && echo && printf 'export " + name + "=%q\\n' \"$v\" >> \"${ZDOTDIR:-$HOME}/.zshrc\" && export " + name + "=\"$v\" && unset v"
	fish := "read -s -P '" + name + ": ' v && set -Ux " + name + " \"$v\" && set -e v"
	powershell := "$v = (New-Object System.Net.NetworkCredential('', (Read-Host '" + name + "' -AsSecureString))).Password; [Environment]::SetEnvironmentVariable('" + name + "', $v, 'User'); $env:" + name + " = $v; Remove-Variable v"

	cases := []struct {
		name, goos, shell string
		wantShell         string
		wantCommand       string
	}{
		{"windows zsh", "windows", "zsh", "powershell", powershell},
		{"windows bash", "windows", "/bin/bash", "powershell", powershell},
		{"windows zsh path", "windows", "/usr/bin/zsh", "powershell", powershell},
		{"windows fish path", "windows", "/usr/local/bin/fish", "powershell", powershell},
		{"windows sh", "windows", "/bin/sh", "powershell", powershell},
		{"windows empty", "windows", "", "powershell", powershell},
		{"linux bash", "linux", "/bin/bash", "bash", bash},
		{"linux zsh path", "linux", "/usr/bin/zsh", "zsh", zsh},
		{"linux zsh bare", "linux", "zsh", "zsh", zsh},
		{"linux fish path", "linux", "/usr/local/bin/fish", "fish", fish},
		{"linux fish bare", "linux", "fish", "fish", fish},
		{"linux sh", "linux", "/bin/sh", "bash", bash},
		{"linux ksh", "linux", "/usr/bin/ksh", "bash", bash},
		{"linux empty", "linux", "", "bash", bash},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := pln0035Project(t)
			gotShell, gotCommand := pln0035AddResult(t, root, tc.goos, tc.shell, name)
			if gotShell != tc.wantShell {
				t.Errorf("shell choice for %s %q = %q, want %q", tc.goos, tc.shell, gotShell, tc.wantShell)
			}
			if gotCommand != tc.wantCommand {
				t.Errorf("command for %s %q = %q, want %q", tc.goos, tc.shell, gotCommand, tc.wantCommand)
			}
		})
	}
}

type pln0035ValueCase struct {
	name  string
	value string
}

func pln0035Values() []pln0035ValueCase {
	return []pln0035ValueCase{
		{"internal spaces", "alpha beta gamma"},
		{"quotes", `it's a "test"`},
		{"literal home", "$HOME"},
		{"separators", "a&b|c;d"},
		{"backslash", `back\slash`},
		{"bang", "bang!here"},
		{"accents", "acentos áéíóú ñ ¿¡"},
		{"wildcards", "wild*card?[a-z]"},
	}
}

type pln0035Dirs struct {
	env     []string
	home    string
	zdotdir string
	config  string
}

func pln0035IsolatedEnv(t *testing.T, varName string, withZdotdir bool) pln0035Dirs {
	t.Helper()
	home := t.TempDir()
	zdotdir := t.TempDir()
	config := t.TempDir()
	base := os.Environ()
	env := make([]string, 0, len(base)+8)
	for _, kv := range base {
		key, _, _ := strings.Cut(kv, "=")
		switch key {
		case "HOME", "USERPROFILE", "ZDOTDIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", varName:
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"HOME="+home,
		"USERPROFILE="+home,
		"XDG_CONFIG_HOME="+config,
		"XDG_DATA_HOME="+filepath.Join(config, "data"),
		"XDG_CACHE_HOME="+filepath.Join(config, "cache"),
	)
	if withZdotdir {
		env = append(env, "ZDOTDIR="+zdotdir)
	}
	return pln0035Dirs{env: env, home: home, zdotdir: zdotdir, config: config}
}

func pln0035Run(t *testing.T, exe string, args, env []string, input string) (string, string) {
	t.Helper()
	cmd := exec.Command(exe, args...)
	cmd.Env = env
	cmd.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s %v: %v\nstdout=%q\nstderr=%q", exe, args, err, stdout.String(), stderr.String())
	}
	return stdout.String(), stderr.String()
}

func TestPln0035HiddenInputInShells(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell command execution tests run on Linux")
	}
	const varName = "TRAMA_PLN0035_SECRET"
	for _, shell := range []string{"bash", "zsh", "fish"} {
		t.Run(shell, func(t *testing.T) {
			exe, err := exec.LookPath(shell)
			if err != nil {
				t.Skipf("%s is not installed", shell)
			}
			root := pln0035Project(t)
			wantShell, command := pln0035AddResult(t, root, "linux", exe, varName)
			if wantShell != shell {
				t.Fatalf("shell choice for %q = %q, want %q", exe, wantShell, shell)
			}
			args := func(script string) []string {
				switch shell {
				case "bash":
					return []string{"--noprofile", "--norc", "-c", script}
				case "zsh":
					return []string{"-f", "-c", script}
				default:
					return []string{"-c", script}
				}
			}
			sameSession := command + "\nprintf 'BEGIN%sEND' \"$" + varName + "\""
			newSession := "printf 'BEGIN%sEND' \"$" + varName + "\""
			switch shell {
			case "bash":
				newSession = "source \"$HOME/.bashrc\"\n" + newSession
			case "zsh":
				newSession = ". \"${ZDOTDIR:-$HOME}/.zshrc\"\n" + newSession
			}
			for _, tc := range pln0035Values() {
				t.Run(tc.name, func(t *testing.T) {
					alone := pln0035IsolatedEnv(t, varName, true)
					stdout, stderr := pln0035Run(t, exe, args(command), alone.env, tc.value+"\n")
					if strings.Contains(stdout+stderr, tc.value) {
						t.Errorf("command printed the value: stdout=%q stderr=%q", stdout, stderr)
					}

					dirs := pln0035IsolatedEnv(t, varName, true)
					stdout, stderr = pln0035Run(t, exe, args(sameSession), dirs.env, tc.value+"\n")
					if !strings.Contains(stdout, "BEGIN"+tc.value+"END") {
						t.Errorf("same session got %q, want marker with %q (stderr=%q)", stdout, tc.value, stderr)
					}
					switch shell {
					case "bash":
						data, err := os.ReadFile(filepath.Join(dirs.home, ".bashrc"))
						if err != nil {
							t.Fatalf("read .bashrc: %v", err)
						}
						if !strings.Contains(string(data), "export "+varName+"=") {
							t.Errorf(".bashrc lacks export line: %q", data)
						}
					case "zsh":
						data, err := os.ReadFile(filepath.Join(dirs.zdotdir, ".zshrc"))
						if err != nil {
							t.Fatalf("read .zshrc: %v", err)
						}
						if !strings.Contains(string(data), "export "+varName+"=") {
							t.Errorf(".zshrc lacks export line: %q", data)
						}
					case "fish":
						if _, err := os.Stat(filepath.Join(dirs.config, "fish", "fish_variables")); err != nil {
							t.Errorf("fish universal variables file missing: %v", err)
						}
					}

					stdout, stderr = pln0035Run(t, exe, args(newSession), dirs.env, "")
					if !strings.Contains(stdout, "BEGIN"+tc.value+"END") {
						t.Errorf("new session got %q, want marker with %q (stderr=%q)", stdout, tc.value, stderr)
					}
				})
			}
		})
	}
}

func TestPln0035ZshWithoutZdotdirWritesHomeZshrc(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell command execution tests run on Linux")
	}
	exe, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	const varName = "TRAMA_PLN0035_ZSH_HOME"
	root := pln0035Project(t)
	_, command := pln0035AddResult(t, root, "linux", exe, varName)
	const value = "alpha beta $HOME"
	dirs := pln0035IsolatedEnv(t, varName, false)
	pln0035Run(t, exe, []string{"-f", "-c", command}, dirs.env, value+"\n")
	data, err := os.ReadFile(filepath.Join(dirs.home, ".zshrc"))
	if err != nil {
		t.Fatalf("read $HOME/.zshrc: %v", err)
	}
	if !strings.Contains(string(data), "export "+varName+"=") {
		t.Errorf("$HOME/.zshrc lacks export line: %q", data)
	}
	if _, err := os.Stat(filepath.Join(dirs.zdotdir, ".zshrc")); !os.IsNotExist(err) {
		t.Errorf("unused ZDOTDIR .zshrc exists: %v", err)
	}
	stdout, stderr := pln0035Run(t, exe, []string{"-f", "-c", ". \"${ZDOTDIR:-$HOME}/.zshrc\"\nprintf 'BEGIN%sEND' \"$" + varName + "\""}, dirs.env, "")
	if !strings.Contains(stdout, "BEGIN"+value+"END") {
		t.Errorf("new zsh session got %q, want marker with %q (stderr=%q)", stdout, value, stderr)
	}
}

func pln0035PowerShellEnvs(extra map[string]string) []string {
	base := os.Environ()
	env := make([]string, 0, len(base)+len(extra))
	for _, kv := range base {
		key, _, _ := strings.Cut(kv, "=")
		if _, replace := extra[key]; replace {
			continue
		}
		env = append(env, kv)
	}
	for key, value := range extra {
		env = append(env, key+"="+value)
	}
	return env
}

func pln0035RunPowerShell(t *testing.T, exe, script string, extra map[string]string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	scriptPath := filepath.Join(dir, "run.ps1")
	content := "\xef\xbb\xbf" + strings.ReplaceAll(script, "\n", "\r\n")
	if err := os.WriteFile(scriptPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write script: %v", err)
	}
	cmd := exec.Command(exe, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", scriptPath)
	cmd.Env = pln0035PowerShellEnvs(extra)
	if exe == "powershell" {
		// A PowerShell 7 parent (as on the CI runner) leaves its module path in
		// the environment, and Windows PowerShell 5.1 cannot load those modules.
		// Without the variable, 5.1 builds its own default.
		cmd.Env = slices.DeleteFunc(cmd.Env, func(kv string) bool {
			key, _, _ := strings.Cut(kv, "=")
			return strings.EqualFold(key, "PSModulePath")
		})
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s -File %s: %v\nstdout=%q\nstderr=%q", exe, scriptPath, err, stdout.String(), stderr.String())
	}
	return stdout.String(), stderr.String()
}

func TestPln0035PowerShellCommand(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("PowerShell checks run only on Windows")
	}
	const name = "TRAMA_PLN0035_PS_KEY"
	root := pln0035Project(t)
	_, command := pln0035AddResult(t, root, "windows", "/usr/bin/zsh", name)
	if !strings.Contains(command, "(Read-Host '"+name+"' -AsSecureString)") {
		t.Fatalf("PowerShell command lacks hidden Read-Host: %q", command)
	}
	first, _, found := strings.Cut(command, "; ")
	if !found {
		t.Fatalf("PowerShell command has no statements: %q", command)
	}
	if strings.Contains(first, "SetEnvironmentVariable") || strings.Contains(first, "Remove-Variable") || strings.Contains(first, "$env:") {
		t.Fatalf("first statement would touch the environment: %q", first)
	}
	const replacement = "(ConvertTo-SecureString -String $env:TRAMA_PLN0035_TEST_VALUE -AsPlainText -Force)"
	old := "(Read-Host '" + name + "' -AsSecureString)"
	if !strings.Contains(first, old) {
		t.Fatalf("first statement lacks %q: %q", old, first)
	}
	first = strings.Replace(first, old, replacement, 1)

	var shells []string
	for _, exe := range []string{"powershell", "pwsh"} {
		if _, err := exec.LookPath(exe); err == nil {
			shells = append(shells, exe)
		}
	}
	if len(shells) == 0 {
		t.Skip("PowerShell is not installed")
	}
	for _, exe := range shells {
		t.Run(exe, func(t *testing.T) {
			parserScript := `$ErrorActionPreference = 'Stop'
$tokens = $null
$errors = $null
[System.Management.Automation.Language.Parser]::ParseInput($env:TRAMA_PLN0035_COMMAND, [ref]$tokens, [ref]$errors) | Out-Null
if ($errors.Count -gt 0) {
  $errors | ForEach-Object { Write-Output $_.Message }
  exit 1
}
`
			stdout, stderr := pln0035RunPowerShell(t, exe, parserScript, map[string]string{"TRAMA_PLN0035_COMMAND": command})
			if strings.TrimSpace(stdout+stderr) != "" {
				t.Errorf("PowerShell parser reported errors: %q / %q", stdout, stderr)
			}
			for _, tc := range pln0035Values() {
				t.Run(tc.name, func(t *testing.T) {
					out := filepath.Join(t.TempDir(), "value.txt")
					script := `$ErrorActionPreference = 'Stop'
Invoke-Expression $env:TRAMA_PLN0035_FIRST
[System.IO.File]::WriteAllText($env:TRAMA_PLN0035_OUT, [string]$v, (New-Object System.Text.UTF8Encoding($false)))
`
					if stdout, stderr := pln0035RunPowerShell(t, exe, script, map[string]string{
						"TRAMA_PLN0035_FIRST":      first,
						"TRAMA_PLN0035_TEST_VALUE": tc.value,
						"TRAMA_PLN0035_OUT":        out,
					}); strings.TrimSpace(stdout+stderr) != "" {
						t.Logf("PowerShell output: %q / %q", stdout, stderr)
					}
					data, err := os.ReadFile(out)
					if err != nil {
						t.Fatalf("read value: %v", err)
					}
					if string(data) != tc.value {
						t.Errorf("first statement stored %q, want %q", string(data), tc.value)
					}
				})
			}
		})
	}
}
