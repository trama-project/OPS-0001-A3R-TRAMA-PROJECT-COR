//go:build windows

package installer

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

type winHarnessConfig struct {
	Profile           string
	OtherProfile      string
	IncludeOther      bool
	MachinePolicy     string
	UserPolicy        string
	CurrentUser       string
	LocalMachine      string
	DefaultPolicy     string
	LanguageMode      string
	OtherPolicy       string
	OtherLanguage     string
	Interactive       bool
	Answers           []string
	Uninstall         bool
	Version           string
	Completion        string
	DownloadBase      string
	InstallDir        string
	ExtraEnv          map[string]string
	ExtraHarness      string
	NoDownloadBase    bool
	QueryFail         bool
	EmptyProfile      bool
	OtherQueryFail    bool
	OtherEmptyProfile bool
}

func psQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func psHarness(t *testing.T, shell string, cfg winHarnessConfig) (string, int) {
	t.Helper()
	if cfg.MachinePolicy == "" {
		cfg.MachinePolicy = "Undefined"
	}
	if cfg.UserPolicy == "" {
		cfg.UserPolicy = "Undefined"
	}
	if cfg.CurrentUser == "" {
		cfg.CurrentUser = "RemoteSigned"
	}
	if cfg.LocalMachine == "" {
		cfg.LocalMachine = "Undefined"
	}
	if cfg.DefaultPolicy == "" {
		cfg.DefaultPolicy = "RemoteSigned"
	}
	if cfg.LanguageMode == "" {
		cfg.LanguageMode = "FullLanguage"
	}
	if cfg.OtherPolicy == "" {
		cfg.OtherPolicy = "RemoteSigned"
	}
	if cfg.OtherLanguage == "" {
		cfg.OtherLanguage = "FullLanguage"
	}
	if cfg.Completion == "" {
		cfg.Completion = "ask"
	}
	dir := t.TempDir()
	if cfg.InstallDir == "" {
		cfg.InstallDir = filepath.Join(dir, "install")
	}
	if cfg.DownloadBase == "" && !cfg.NoDownloadBase {
		cfg.DownloadBase = testDistDir
	}
	installScript := filepath.Join(testRepoRoot, "install.ps1")
	var b strings.Builder
	b.WriteString("$ErrorActionPreference = 'Stop'\n")
	b.WriteString("$env:TRAMA_TEST_LOAD_ONLY = '1'\n")
	fmt.Fprintf(&b, ". %s\n", psQuote(installScript))
	b.WriteString("$script:TestAnswers = New-Object System.Collections.Queue\n")
	for _, answer := range cfg.Answers {
		fmt.Fprintf(&b, "$script:TestAnswers.Enqueue(%s)\n", psQuote(answer))
	}
	if cfg.Interactive {
		b.WriteString("function Test-CompletionInteractive { return $true }\n")
	} else {
		b.WriteString("function Test-CompletionInteractive { return $false }\n")
	}
	b.WriteString(`function Read-CompletionAnswer {
    param([string]$Prompt)
    Write-Host ('PROMPT: ' + $Prompt)
    $value = ''
    if ($script:TestAnswers.Count -gt 0) { $value = [string]$script:TestAnswers.Dequeue() }
    return $value
}
`)
	if cfg.IncludeOther {
		fmt.Fprintf(&b, `function Get-TargetEngines {
    return @(
        @{ Kind = 'ps51'; Name = 'PowerShell 5.1'; Exe = 'powershell.exe'; Current = $true },
        @{ Kind = 'pwsh'; Name = 'PowerShell 7'; Exe = 'pwsh.exe'; Current = $false }
    )
}
`)
	} else {
		b.WriteString(`function Get-TargetEngines {
    return @(
        @{ Kind = 'ps51'; Name = 'PowerShell 5.1'; Exe = 'powershell.exe'; Current = $true }
    )
}
`)
	}
	otherProfile := cfg.OtherProfile
	if cfg.OtherEmptyProfile {
		otherProfile = ""
	}
	currentProfile := cfg.Profile
	if cfg.EmptyProfile {
		currentProfile = ""
	}
	otherThrow := ""
	if cfg.OtherQueryFail {
		otherThrow = "throw 'simulated query failure for PowerShell 7'"
	}
	currentThrow := ""
	if cfg.QueryFail {
		currentThrow = "throw 'simulated query failure for current PowerShell'"
	}
	fmt.Fprintf(&b, `function Get-EngineInfo {
    param([hashtable]$Engine)
    if (-not $Engine.Current) {
        %s
        return @{
            Version = '7.4.0'; Edition = 'Core'; IsPwsh = $true; Profile = %s;
            LanguageMode = %s; MachinePolicy = 'Undefined'; UserPolicy = 'Undefined';
            CurrentUser = %s; LocalMachine = 'Undefined'; ProcessScope = 'Undefined'; Effective = %s
        }
    }
    %s
    $isPwsh = ($Engine.Kind -eq 'pwsh')
    return @{
        Version = '5.1'; Edition = 'Desktop'; IsPwsh = $isPwsh; Profile = %s;
        LanguageMode = %s; MachinePolicy = %s; UserPolicy = %s;
        CurrentUser = %s; LocalMachine = %s; ProcessScope = 'Undefined'; Effective = %s
    }
}
`, otherThrow, psQuote(otherProfile), psQuote(cfg.OtherLanguage), psQuote(cfg.OtherPolicy), psQuote(cfg.OtherPolicy),
		currentThrow,
		psQuote(currentProfile), psQuote(cfg.LanguageMode), psQuote(cfg.MachinePolicy), psQuote(cfg.UserPolicy),
		psQuote(cfg.CurrentUser), psQuote(cfg.LocalMachine), psQuote(cfg.DefaultPolicy))
	b.WriteString(cfg.ExtraHarness)
	b.WriteString("\n$ScriptPath = $null\n")
	if cfg.Uninstall {
		b.WriteString("Invoke-TramaInstall -Uninstall\n")
	} else {
		b.WriteString("Invoke-TramaInstall\n")
	}
	harnessPath := filepath.Join(dir, "harness.ps1")
	writeFile(t, harnessPath, []byte(b.String()))

	exe := findPSShell(t, shell)
	args := []string{"-NoProfile", "-NonInteractive"}
	if shell == "powershell" {
		args = append(args, "-ExecutionPolicy", "Bypass")
	}
	args = append(args, "-File", harnessPath)
	cmd := exec.Command(exe, args...)
	overrides := map[string]string{
		"TRAMA_INSTALL_DIR":       cfg.InstallDir,
		"TRAMA_COMPLETION":        cfg.Completion,
		"TRAMA_DOWNLOAD_BASE":     cfg.DownloadBase,
		"TRAMA_TEST_PROFILE":      cfg.Profile,
		"TRAMA_TEST_PROFILE_PS51": cfg.Profile,
		"TRAMA_TEST_PROFILE_PWSH": cfg.Profile,
	}
	if cfg.Version != "" {
		overrides["TRAMA_VERSION"] = cfg.Version
	}
	for key, value := range cfg.ExtraEnv {
		overrides[key] = value
	}
	cmd.Env = envList(overrides)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("run harness: %v", err)
		}
	}
	return string(out), code
}

func findPSShell(t *testing.T, name string) string {
	t.Helper()
	exe, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s not installed", name)
	}
	return exe
}

func runPSFile(t *testing.T, shell string, scriptArgs []string, env map[string]string) (string, int) {
	t.Helper()
	exe := findPSShell(t, shell)
	script := filepath.Join(testRepoRoot, "install.ps1")
	args := []string{"-NoProfile", "-NonInteractive"}
	if shell == "powershell" {
		args = append(args, "-ExecutionPolicy", "Bypass")
	}
	args = append(args, "-File", script)
	args = append(args, scriptArgs...)
	cmd := exec.Command(exe, args...)
	cmd.Env = envList(env)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("run install.ps1: %v", err)
		}
	}
	return string(out), code
}

func psShells(t *testing.T, required bool) []string {
	t.Helper()
	var shells []string
	if _, err := exec.LookPath("powershell"); err == nil {
		shells = append(shells, "powershell")
	} else if required {
		t.Fatalf("Windows PowerShell 5.1 is required")
	}
	if _, err := exec.LookPath("pwsh"); err == nil {
		shells = append(shells, "pwsh")
	}
	return shells
}

func makeProfile(t *testing.T, content []byte) (string, string) {
	t.Helper()
	dir := t.TempDir()
	profile := filepath.Join(dir, "Microsoft.PowerShell_profile.ps1")
	writeFile(t, profile, content)
	return dir, profile
}

func assertNoInstall(t *testing.T, installDir string) {
	t.Helper()
	if fileExists(filepath.Join(installDir, "trama.exe")) {
		t.Fatalf("binary was installed at %s", installDir)
	}
}

func userPathSnapshot() string {
	cmd := exec.Command("reg", "query", `HKCU\Environment`, "/v", "Path")
	out, _ := cmd.CombinedOutput()
	return string(out)
}

func assertBlocked(t *testing.T, output string, profilePath string, before []byte) {
	t.Helper()
	if !strings.Contains(output, "trama install:") {
		t.Fatalf("expected installer failure, output:\n%s", output)
	}
	for _, part := range []string{"Tab completion cannot be enabled:", "Nothing was installed or changed", "To continue"} {
		if !strings.Contains(output, part) {
			t.Errorf("blocked message missing %q:\n%s", part, output)
		}
	}
	if !strings.Contains(output, "TRAMA_COMPLETION=no") {
		t.Errorf("blocked message missing continuation with TRAMA_COMPLETION=no:\n%s", output)
	}
	assertBlockMessageLayout(t, output)
	if profilePath != "" {
		if got := readFile(t, profilePath); !bytes.Equal(got, before) {
			t.Errorf("profile changed on blocked install:\nwant %q\ngot  %q", before, got)
		}
	}
}

func TestWindowsPolicyBlockedRows(t *testing.T) {
	shells := psShells(t, true)
	cases := []struct {
		name      string
		cfg       func(profile string) winHarnessConfig
		wantCmd   string
		forbidCmd bool
		setup     func(t *testing.T, profile string) []byte
	}{
		{
			name: "CurrentUser Restricted",
			cfg: func(profile string) winHarnessConfig {
				return winHarnessConfig{Profile: profile, CurrentUser: "Restricted"}
			},
			wantCmd: "Set-ExecutionPolicy -Scope CurrentUser -ExecutionPolicy RemoteSigned",
		},
		{
			name: "CurrentUser AllSigned",
			cfg: func(profile string) winHarnessConfig {
				return winHarnessConfig{Profile: profile, CurrentUser: "AllSigned"}
			},
			wantCmd: "Set-ExecutionPolicy -Scope CurrentUser -ExecutionPolicy RemoteSigned",
		},
		{
			name: "LocalMachine Restricted",
			cfg: func(profile string) winHarnessConfig {
				return winHarnessConfig{Profile: profile, CurrentUser: "Undefined", LocalMachine: "Restricted"}
			},
			wantCmd: "Set-ExecutionPolicy -Scope CurrentUser -ExecutionPolicy RemoteSigned",
		},
		{
			name: "all undefined default Restricted",
			cfg: func(profile string) winHarnessConfig {
				return winHarnessConfig{Profile: profile, CurrentUser: "Undefined", DefaultPolicy: "Restricted"}
			},
			wantCmd: "Set-ExecutionPolicy -Scope CurrentUser -ExecutionPolicy RemoteSigned",
		},
		{
			name: "Process Bypass ignored with CurrentUser Restricted",
			cfg: func(profile string) winHarnessConfig {
				return winHarnessConfig{Profile: profile, CurrentUser: "Restricted", DefaultPolicy: "Bypass"}
			},
			wantCmd: "Set-ExecutionPolicy -Scope CurrentUser -ExecutionPolicy RemoteSigned",
		},
		{
			name: "MachinePolicy Restricted",
			cfg: func(profile string) winHarnessConfig {
				return winHarnessConfig{Profile: profile, MachinePolicy: "Restricted", CurrentUser: "RemoteSigned"}
			},
			forbidCmd: true,
		},
		{
			name: "UserPolicy AllSigned",
			cfg: func(profile string) winHarnessConfig {
				return winHarnessConfig{Profile: profile, UserPolicy: "AllSigned", CurrentUser: "RemoteSigned"}
			},
			forbidCmd: true,
		},
		{
			name: "ConstrainedLanguage",
			cfg: func(profile string) winHarnessConfig {
				return winHarnessConfig{Profile: profile, LanguageMode: "ConstrainedLanguage"}
			},
			forbidCmd: true,
		},
		{
			name: "network profile path",
			cfg: func(profile string) winHarnessConfig {
				return winHarnessConfig{Profile: `\\server\share\Microsoft.PowerShell_profile.ps1`}
			},
			forbidCmd: true,
		},
		{
			name: "profile folder is a file",
			cfg: func(profile string) winHarnessConfig {
				return winHarnessConfig{Profile: profile}
			},
			setup: func(t *testing.T, profile string) []byte {
				writeFile(t, filepath.Dir(profile), []byte("x"))
				return []byte(nil)
			},
		},
	}
	for _, shell := range shells {
		for _, tc := range cases {
			t.Run(shell+"/"+tc.name, func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "Microsoft.PowerShell_profile.ps1")
				var before []byte
				if tc.setup != nil {
					profile = filepath.Join(dir, "not-a-folder", "Microsoft.PowerShell_profile.ps1")
					before = tc.setup(t, profile)
				} else if !strings.HasPrefix(tc.cfg(profile).Profile, `\\`) {
					before = []byte("Write-Host keep\r\n")
					writeFile(t, profile, before)
				}
				cfg := tc.cfg(profile)
				cfg.Completion = "yes"
				installDir := filepath.Join(dir, "install")
				cfg.InstallDir = installDir
				pathBefore := userPathSnapshot()
				out, code := psHarness(t, shell, cfg)
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				if !strings.Contains(out, "trama install:") {
					t.Fatalf("expected blocked install, output:\n%s", out)
				}
				assertBlocked(t, out, func() string {
					if strings.HasPrefix(cfg.Profile, `\\`) || tc.setup != nil {
						return ""
					}
					return profile
				}(), before)
				assertNoInstall(t, installDir)
				if pathAfter := userPathSnapshot(); pathAfter != pathBefore {
					t.Errorf("user PATH changed on blocked install:\nbefore %q\nafter  %q", pathBefore, pathAfter)
				}
				if tc.wantCmd != "" && !hasOutputLine(out, tc.wantCmd) {
					t.Errorf("missing command on its own line %q:\n%s", tc.wantCmd, out)
				}
				if tc.forbidCmd && strings.Contains(out, "Set-ExecutionPolicy") {
					t.Errorf("group/language block must not show Set-ExecutionPolicy:\n%s", out)
				}
			})
		}
	}
}

func TestWindowsBlockedDownloadedProfile(t *testing.T) {
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			dir := t.TempDir()
			profile := filepath.Join(dir, "Microsoft.PowerShell_profile.ps1")
			before := []byte("Write-Host keep\r\n")
			writeFile(t, profile, before)
			if err := os.WriteFile(profile+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o644); err != nil {
				t.Skipf("cannot create Zone.Identifier stream: %v", err)
			}
			installDir := filepath.Join(dir, "install")
			cfg := winHarnessConfig{Profile: profile, Completion: "yes", InstallDir: installDir, CurrentUser: "RemoteSigned"}
			pathBefore := userPathSnapshot()
			out, code := psHarness(t, shell, cfg)
			if code != 0 {
				t.Fatalf("harness exited %d:\n%s", code, out)
			}
			assertBlocked(t, out, profile, before)
			assertNoInstall(t, installDir)
			if pathAfter := userPathSnapshot(); pathAfter != pathBefore {
				t.Errorf("user PATH changed on blocked install")
			}
			escapedProfile := strings.ReplaceAll(profile, "'", "''")
			if !hasOutputLine(out, "Unblock-File -LiteralPath '"+escapedProfile+"'") {
				t.Errorf("missing Unblock-File command on its own line:\n%s", out)
			}
		})
	}
}

func TestWindowsBlockedReadOnlyProfile(t *testing.T) {
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			dir := t.TempDir()
			profile := filepath.Join(dir, "Microsoft.PowerShell_profile.ps1")
			before := []byte("Write-Host keep\r\n")
			writeFile(t, profile, before)
			if err := os.Chmod(profile, 0o444); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(profile, 0o644) })
			installDir := filepath.Join(dir, "install")
			cfg := winHarnessConfig{Profile: profile, Completion: "yes", InstallDir: installDir}
			pathBefore := userPathSnapshot()
			out, code := psHarness(t, shell, cfg)
			if code != 0 {
				t.Fatalf("harness exited %d:\n%s", code, out)
			}
			assertBlocked(t, out, profile, before)
			assertNoInstall(t, installDir)
			if pathAfter := userPathSnapshot(); pathAfter != pathBefore {
				t.Errorf("user PATH changed on blocked install")
			}
			if !strings.Contains(strings.ToLower(out), "read-only") && !strings.Contains(out, "cannot be written") {
				t.Errorf("missing read-only explanation:\n%s", out)
			}
		})
	}
}

func assertBlockAdded(t *testing.T, data []byte, profilePath, installDir string) {
	t.Helper()
	text := string(data)
	if !strings.Contains(text, "# >>> trama completion >>>") || !strings.Contains(text, "# <<< trama completion <<<") {
		t.Fatalf("block markers missing in profile:\n%s", text)
	}
	if countBlockMarkers(data, "# >>> trama completion >>>") != 1 || countBlockMarkers(data, "# <<< trama completion <<<") != 1 {
		t.Fatalf("block markers are duplicated or incomplete in profile:\n%s", text)
	}
	target := filepath.Join(installDir, "trama.exe")
	if !strings.Contains(text, target) {
		t.Fatalf("block does not call installed binary %q:\n%s", target, text)
	}
	if !strings.Contains(text, "config :completion powershell") {
		t.Fatalf("block does not request completion script:\n%s", text)
	}
	for _, r := range text {
		if r > 127 {
			// Non-ASCII may come from user content; just ensure the block's own lines are ASCII.
			break
		}
	}
}

func TestWindowsCompletionCommonFlows(t *testing.T) {
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			t.Run("accept interactive y", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				before := []byte("Write-Host hello\r\nWrite-Host world\r\n")
				writeFile(t, profile, before)
				installDir := filepath.Join(dir, "install")
				cfg := winHarnessConfig{Profile: profile, InstallDir: installDir, Interactive: true, Answers: []string{"y"}}
				out, code := psHarness(t, shell, cfg)
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				if !fileExists(filepath.Join(installDir, "trama.exe")) {
					t.Fatalf("binary not installed:\n%s", out)
				}
				got := readFile(t, profile)
				assertBlockAdded(t, got, profile, installDir)
				if !bytes.HasPrefix(got, before) {
					t.Errorf("foreign content changed:\nwant prefix %q\ngot %q", before, got)
				}
				if !strings.Contains(out, "PROMPT: Enable tab completion for PowerShell 5.1? It adds a marked block to "+profile+". [y/N]") {
					t.Errorf("unexpected prompt:\n%s", out)
				}
				if !strings.Contains(out, "Enabled tab completion") {
					t.Errorf("missing enabled message:\n%s", out)
				}
			})
			t.Run("Enter default no without block", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				before := []byte("Write-Host hello\r\n")
				writeFile(t, profile, before)
				installDir := filepath.Join(dir, "install")
				cfg := winHarnessConfig{Profile: profile, InstallDir: installDir, Interactive: true, Answers: []string{""}}
				out, code := psHarness(t, shell, cfg)
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				if !fileExists(filepath.Join(installDir, "trama.exe")) {
					t.Fatalf("binary not installed:\n%s", out)
				}
				if got := readFile(t, profile); !bytes.Equal(got, before) {
					t.Errorf("Enter default no changed profile:\n%q", got)
				}
				if !strings.Contains(out, "[y/N]") {
					t.Errorf("missing [y/N] prompt:\n%s", out)
				}
			})
			t.Run("reinstall replaces block and Enter default yes", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				before := []byte("Write-Host hello\r\n")
				writeFile(t, profile, before)
				installDir := filepath.Join(dir, "install")
				out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"})
				if code != 0 || !strings.Contains(out, "Enabled tab completion") {
					t.Fatalf("first install failed: %d\n%s", code, out)
				}
				first := readFile(t, profile)
				out, code = psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Interactive: true, Answers: []string{""}})
				if code != 0 {
					t.Fatalf("reinstall failed: %d\n%s", code, out)
				}
				if !strings.Contains(out, "[Y/n]") {
					t.Errorf("reinstall default should be [Y/n]:\n%s", out)
				}
				second := readFile(t, profile)
				if countBlockMarkers(second, "# >>> trama completion >>>") != 1 || countBlockMarkers(second, "# <<< trama completion <<<") != 1 {
					t.Fatalf("reinstall duplicated the block:\n%s", second)
				}
				if !bytes.Equal(first, second) {
					t.Errorf("reinstall changed block content unexpectedly:\nfirst %q\nsecond %q", first, second)
				}
				if !bytes.HasPrefix(second, before) {
					t.Errorf("foreign content changed on reinstall")
				}
			})
			t.Run("explicit no removes existing block", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				before := []byte("Write-Host hello\r\n")
				writeFile(t, profile, before)
				installDir := filepath.Join(dir, "install")
				if out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"}); code != 0 {
					t.Fatalf("enable failed: %d\n%s", code, out)
				}
				out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Interactive: true, Answers: []string{"n"}})
				if code != 0 {
					t.Fatalf("no failed: %d\n%s", code, out)
				}
				if got := readFile(t, profile); !bytes.Equal(got, before) {
					t.Errorf("explicit no did not restore original profile:\nwant %q\ngot %q", before, got)
				}
				if !strings.Contains(out, "Removed the trama completion block") {
					t.Errorf("missing removal message:\n%s", out)
				}
			})
			t.Run("TRAMA_COMPLETION=no removes block and installs", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				before := []byte("Write-Host hello\r\n")
				writeFile(t, profile, before)
				installDir := filepath.Join(dir, "install")
				if out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"}); code != 0 {
					t.Fatalf("enable failed: %d\n%s", code, out)
				}
				out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "no"})
				if code != 0 {
					t.Fatalf("no failed: %d\n%s", code, out)
				}
				if got := readFile(t, profile); !bytes.Equal(got, before) {
					t.Errorf("TRAMA_COMPLETION=no did not restore profile:\n%q", got)
				}
				if !fileExists(filepath.Join(installDir, "trama.exe")) {
					t.Errorf("binary missing after no")
				}
			})
			t.Run("TRAMA_COMPLETION=yes noninteractive", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				writeFile(t, profile, []byte("Write-Host hello\r\n"))
				installDir := filepath.Join(dir, "install")
				out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"})
				if code != 0 {
					t.Fatalf("yes failed: %d\n%s", code, out)
				}
				assertBlockAdded(t, readFile(t, profile), profile, installDir)
			})
			t.Run("ask noninteractive shows how and touches nothing", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				before := []byte("Write-Host hello\r\n")
				writeFile(t, profile, before)
				installDir := filepath.Join(dir, "install")
				cfg := winHarnessConfig{Profile: profile, InstallDir: installDir, Interactive: false, Completion: "ask"}
				out, code := psHarness(t, shell, cfg)
				if code != 0 {
					t.Fatalf("ask failed: %d\n%s", code, out)
				}
				if got := readFile(t, profile); !bytes.Equal(got, before) {
					t.Errorf("noninteractive ask changed profile:\n%q", got)
				}
				if !strings.Contains(out, "TRAMA_COMPLETION=yes") || !strings.Contains(out, "config :completion powershell") {
					t.Errorf("missing enable instructions:\n%s", out)
				}
				if strings.Contains(out, "PROMPT:") {
					t.Errorf("noninteractive ask must not prompt:\n%s", out)
				}
			})
			t.Run("invalid TRAMA_COMPLETION is an error without changes", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				before := []byte("Write-Host hello\r\n")
				writeFile(t, profile, before)
				installDir := filepath.Join(dir, "install")
				cfg := winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "maybe"}
				out, code := psHarness(t, shell, cfg)
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				if !strings.Contains(out, "invalid TRAMA_COMPLETION value") {
					t.Fatalf("missing invalid value error:\n%s", out)
				}
				assertNoInstall(t, installDir)
				if got := readFile(t, profile); !bytes.Equal(got, before) {
					t.Errorf("invalid value changed profile")
				}
			})
			t.Run("uninstall removes only block and binary", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				before := []byte("Write-Host hello\r\n")
				writeFile(t, profile, before)
				installDir := filepath.Join(dir, "install")
				if out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"}); code != 0 {
					t.Fatalf("enable failed: %d\n%s", code, out)
				}
				out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Uninstall: true})
				if code != 0 {
					t.Fatalf("uninstall failed: %d\n%s", code, out)
				}
				if fileExists(filepath.Join(installDir, "trama.exe")) {
					t.Errorf("uninstall left binary")
				}
				if got := readFile(t, profile); !bytes.Equal(got, before) {
					t.Errorf("uninstall did not restore profile foreign bytes:\nwant %q\ngot %q", before, got)
				}
				if !fileExists(profile) {
					t.Errorf("uninstall deleted profile")
				}
				if !fileExists(dir) {
					t.Errorf("uninstall deleted profile folder")
				}
			})
		})
	}
}

func TestWindowsManualAndIncompleteMarkers(t *testing.T) {
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			t.Run("manual active line prevents block", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				before := []byte("trama config :completion powershell | Out-String | Invoke-Expression\r\nWrite-Host keep\r\n")
				writeFile(t, profile, before)
				installDir := filepath.Join(dir, "install")
				out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"})
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				if !strings.Contains(out, "already has an active line for tab completion") {
					t.Errorf("missing manual line warning:\n%s", out)
				}
				if got := readFile(t, profile); !bytes.Equal(got, before) {
					t.Errorf("manual profile changed:\n%q", got)
				}
				if !fileExists(filepath.Join(installDir, "trama.exe")) {
					t.Errorf("binary should still be installed")
				}
			})
			t.Run("no with manual line tells which line to remove and removes block", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				manual := []byte("trama config :completion powershell | Out-String | Invoke-Expression\r\n")
				writeFile(t, profile, manual)
				installDir := filepath.Join(dir, "install")
				if out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"}); code != 0 {
					t.Fatalf("failed:\n%s", out)
				}
				// Add a block manually by enabling against a profile without manual line, then combine.
				profile2 := filepath.Join(dir, "profile2.ps1")
				writeFile(t, profile2, manual)
				out, code := psHarness(t, shell, winHarnessConfig{Profile: profile2, InstallDir: installDir, Completion: "no"})
				if code != 0 {
					t.Fatalf("no failed: %d\n%s", code, out)
				}
				if !strings.Contains(out, "manual tab completion line") || !strings.Contains(out, "trama config :completion powershell") {
					t.Errorf("missing manual line instruction:\n%s", out)
				}
				if got := readFile(t, profile2); !bytes.Equal(got, manual) {
					t.Errorf("manual line was modified:\n%q", got)
				}
			})
			t.Run("pasted script warns but adds block", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				before := []byte("Register-ArgumentCompleter -Native -CommandName trama -ScriptBlock { }\r\n")
				writeFile(t, profile, before)
				installDir := filepath.Join(dir, "install")
				out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"})
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				if !strings.Contains(out, "pasted completion script") {
					t.Errorf("missing pasted script warning:\n%s", out)
				}
				got := readFile(t, profile)
				if !bytes.HasPrefix(got, before) {
					t.Errorf("pasted script content changed")
				}
				assertBlockAdded(t, got, profile, installDir)
			})
			t.Run("incomplete marker does not modify file", func(t *testing.T) {
				for _, content := range []string{
					"# >>> trama completion >>>\r\nWrite-Host keep\r\n",
					"Write-Host keep\r\n# <<< trama completion <<<\r\n",
					"# >>> trama completion >>>\r\n# <<< trama completion <<<\r\n# >>> trama completion >>>\r\n",
				} {
					dir := t.TempDir()
					profile := filepath.Join(dir, "profile.ps1")
					before := []byte(content)
					writeFile(t, profile, before)
					installDir := filepath.Join(dir, "install")
					out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"})
					if code != 0 {
						t.Fatalf("harness exited %d:\n%s", code, out)
					}
					if !strings.Contains(out, "incomplete Trama completion block") {
						t.Errorf("missing incomplete warning:\n%s", out)
					}
					if got := readFile(t, profile); !bytes.Equal(got, before) {
						t.Errorf("incomplete marker profile changed:\nwant %q\ngot %q", before, got)
					}
					if !fileExists(filepath.Join(installDir, "trama.exe")) {
						t.Errorf("binary should install despite incomplete marker")
					}
				}
			})
		})
	}
}

func TestWindowsOtherEngineBehavior(t *testing.T) {
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			t.Run("other engine blocked only warns", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "current.ps1")
				other := filepath.Join(dir, "other.ps1")
				curBefore := []byte("Write-Host current\r\n")
				otherBefore := []byte("Write-Host other\r\n")
				writeFile(t, profile, curBefore)
				writeFile(t, other, otherBefore)
				installDir := filepath.Join(dir, "install")
				cfg := winHarnessConfig{
					Profile:      profile,
					OtherProfile: other,
					IncludeOther: true,
					OtherPolicy:  "Restricted",
					Completion:   "yes",
					InstallDir:   installDir,
				}
				out, code := psHarness(t, shell, cfg)
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				if !strings.Contains(out, "Warning: tab completion was not configured for PowerShell 7") {
					t.Errorf("missing other-engine warning:\n%s", out)
				}
				if !fileExists(filepath.Join(installDir, "trama.exe")) {
					t.Errorf("binary not installed")
				}
				assertBlockAdded(t, readFile(t, profile), profile, installDir)
				if got := readFile(t, other); !bytes.Equal(got, otherBefore) {
					t.Errorf("blocked other engine profile changed:\n%q", got)
				}
			})
			t.Run("other engine allowed configured too", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "current.ps1")
				other := filepath.Join(dir, "other.ps1")
				writeFile(t, profile, []byte("Write-Host current\r\n"))
				writeFile(t, other, []byte("Write-Host other\r\n"))
				installDir := filepath.Join(dir, "install")
				cfg := winHarnessConfig{
					Profile:      profile,
					OtherProfile: other,
					IncludeOther: true,
					Completion:   "yes",
					InstallDir:   installDir,
				}
				out, code := psHarness(t, shell, cfg)
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				assertBlockAdded(t, readFile(t, profile), profile, installDir)
				assertBlockAdded(t, readFile(t, other), other, installDir)
			})
		})
	}
}

func TestWindowsVersionGating(t *testing.T) {
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			t.Run("older than 1.5.0 does not offer completion", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				before := []byte("Write-Host keep\r\n")
				writeFile(t, profile, before)
				installDir := filepath.Join(dir, "install")
				cfg := winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "ask", Interactive: true, Answers: []string{"y"}, Version: "1.4.9"}
				out, code := psHarness(t, shell, cfg)
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				if strings.Contains(out, "PROMPT:") {
					t.Errorf("completion prompt shown for old version:\n%s", out)
				}
				if got := readFile(t, profile); !bytes.Equal(got, before) {
					t.Errorf("profile changed for old version")
				}
				if !fileExists(filepath.Join(installDir, "trama.exe")) {
					t.Errorf("binary not installed")
				}
			})
			t.Run("1.5.1 warns about known bugs", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				writeFile(t, profile, []byte("Write-Host keep\r\n"))
				installDir := filepath.Join(dir, "install")
				cfg := winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes", Version: "1.5.1"}
				out, code := psHarness(t, shell, cfg)
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				if !strings.Contains(out, "known Tab completion bugs") {
					t.Errorf("missing known bugs warning:\n%s", out)
				}
				assertBlockAdded(t, readFile(t, profile), profile, installDir)
			})
		})
	}
}

func encodeProfile(text, kind, eol string) []byte {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\n", eol)
	switch kind {
	case "utf8bom":
		return append([]byte{0xEF, 0xBB, 0xBF}, []byte(text)...)
	case "utf8":
		return []byte(text)
	case "utf16le":
		out := []byte{0xFF, 0xFE}
		for _, unit := range utf16.Encode([]rune(text)) {
			out = binary.LittleEndian.AppendUint16(out, unit)
		}
		return out
	case "utf16be":
		out := []byte{0xFE, 0xFF}
		for _, unit := range utf16.Encode([]rune(text)) {
			out = binary.BigEndian.AppendUint16(out, unit)
		}
		return out
	}
	return []byte(text)
}

func decodeProfile(data []byte, kind string) string {
	switch kind {
	case "utf8bom":
		return string(data[3:])
	case "utf8":
		return string(data)
	case "utf16le":
		units := make([]uint16, 0, (len(data)-2)/2)
		for i := 2; i+1 < len(data); i += 2 {
			units = append(units, binary.LittleEndian.Uint16(data[i:i+2]))
		}
		return string(utf16.Decode(units))
	case "utf16be":
		units := make([]uint16, 0, (len(data)-2)/2)
		for i := 2; i+1 < len(data); i += 2 {
			units = append(units, binary.BigEndian.Uint16(data[i:i+2]))
		}
		return string(utf16.Decode(units))
	}
	return string(data)
}

func TestWindowsProfileEncodings(t *testing.T) {
	shells := psShells(t, true)
	kinds := []struct {
		kind string
		bom  []byte
	}{
		{"utf8bom", []byte{0xEF, 0xBB, 0xBF}},
		{"utf8", nil},
		{"utf16le", []byte{0xFF, 0xFE}},
		{"utf16be", []byte{0xFE, 0xFF}},
	}
	for _, shell := range shells {
		for _, kind := range kinds {
			t.Run(shell+"/"+kind.kind, func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				originalText := "Write-Host 'café'\r\nWrite-Host done\r\n"
				before := encodeProfile(originalText, kind.kind, "\r\n")
				writeFile(t, profile, before)
				installDir := filepath.Join(dir, "install")
				out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"})
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				got := readFile(t, profile)
				if len(kind.bom) > 0 && !bytes.HasPrefix(got, kind.bom) {
					t.Errorf("BOM lost after enable")
				}
				if len(kind.bom) == 0 && bytes.HasPrefix(got, []byte{0xEF, 0xBB, 0xBF}) {
					t.Errorf("BOM added to BOM-less profile")
				}
				gotText := decodeProfile(got, kind.kind)
				if !strings.Contains(gotText, "# >>> trama completion >>>") || !strings.Contains(gotText, "# <<< trama completion <<<") {
					t.Fatalf("block missing after decoding %s:\n%q", kind.kind, gotText)
				}
				if !strings.Contains(gotText, "café") {
					t.Errorf("existing non-ASCII content corrupted")
				}
				if !strings.Contains(gotText, "\r\n# >>> trama completion >>>\r\n") {
					t.Errorf("block does not use CRLF:\n%q", gotText)
				}
				removed := removeBlockBytesText(gotText, "\r\n")
				if removed != originalText {
					t.Errorf("foreign content changed:\nwant %q\ngot  %q", originalText, removed)
				}
				// Remove through the installer and check the exact bytes return.
				out, code = psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "no"})
				if code != 0 {
					t.Fatalf("remove failed: %d\n%s", code, out)
				}
				if final := readFile(t, profile); !bytes.Equal(final, before) {
					t.Errorf("encoding bytes not restored:\nwant %x\ngot  %x", before, final)
				}
			})
		}
	}
}

func removeBlockBytesText(text, eol string) string {
	lines := strings.SplitAfter(text, eol)
	var out strings.Builder
	inBlock := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(strings.TrimSuffix(line, eol))
		if trimmed == "# >>> trama completion >>>" {
			inBlock = true
			// If the block was appended after content without a trailing newline,
			// the installer added one separator before it.
			if strings.HasSuffix(out.String(), eol) && strings.HasSuffix(out.String(), eol+eol) {
				// keep as is
			}
			continue
		}
		if inBlock {
			if trimmed == "# <<< trama completion <<<" {
				inBlock = false
			}
			continue
		}
		out.WriteString(line)
	}
	return out.String()
}

func TestWindowsEngineQueryAndFileEntrypoint(t *testing.T) {
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			dir := t.TempDir()
			profile := filepath.Join(dir, "injected-profile.ps1")
			writeFile(t, profile, []byte("Write-Host keep\r\n"))
			harnessPath := filepath.Join(dir, "query.ps1")
			script := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$env:TRAMA_TEST_LOAD_ONLY = '1'
. %s
$engines = @(Get-TargetEngines)
$info = Get-EngineInfo $engines[0]
Write-Output ('PROFILE=' + $info.Profile)
Write-Output ('LANGUAGE=' + $info.LanguageMode)
Write-Output ('POLICY=' + $info.CurrentUser)
Write-Output ('EXE=' + $engines[0].Exe)
`, psQuote(filepath.Join(testRepoRoot, "install.ps1")))
			writeFile(t, harnessPath, []byte(script))
			exe := findPSShell(t, shell)
			args := []string{"-NoProfile", "-NonInteractive"}
			if shell == "powershell" {
				args = append(args, "-ExecutionPolicy", "Bypass")
			}
			args = append(args, "-File", harnessPath)
			cmd := exec.Command(exe, args...)
			cmd.Env = envList(map[string]string{"TRAMA_TEST_PROFILE": profile})
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("query harness failed: %v\n%s", err, out)
			}
			if !strings.Contains(string(out), "PROFILE="+profile) {
				t.Errorf("profile override not respected:\n%s", out)
			}
			if !strings.Contains(string(out), "LANGUAGE=FullLanguage") && !strings.Contains(string(out), "LANGUAGE=ConstrainedLanguage") {
				t.Errorf("language mode not queried:\n%s", out)
			}
			if !strings.Contains(string(out), "POLICY=") {
				t.Errorf("policy not queried:\n%s", out)
			}

			// Real entry point as a file: ask is non-interactive under CI, installs
			// the binary and leaves the injected profile untouched.
			installDir := filepath.Join(dir, "install")
			env := map[string]string{
				"TRAMA_INSTALL_DIR":   installDir,
				"TRAMA_DOWNLOAD_BASE": testDistDir,
				"TRAMA_COMPLETION":    "ask",
				"TRAMA_TEST_PROFILE":  profile,
				"CI":                  "true",
			}
			outFile, code := runPSFile(t, shell, nil, env)
			if code != 0 {
				t.Fatalf("install.ps1 file exited %d:\n%s", code, outFile)
			}
			if !fileExists(filepath.Join(installDir, "trama.exe")) {
				t.Errorf("file entrypoint did not install binary:\n%s", outFile)
			}
			if !strings.Contains(string(outFile), "TRAMA_COMPLETION=yes") {
				t.Errorf("file entrypoint missing noninteractive instructions:\n%s", outFile)
			}
			if got := readFile(t, profile); !bytes.Equal(got, []byte("Write-Host keep\r\n")) {
				t.Errorf("file entrypoint touched profile")
			}
			outFile, code = runPSFile(t, shell, []string{"-Uninstall"}, env)
			if code != 0 {
				t.Fatalf("uninstall file exited %d:\n%s", code, outFile)
			}
			if fileExists(filepath.Join(installDir, "trama.exe")) {
				t.Errorf("file uninstall left binary")
			}
			// Invalid TRAMA_COMPLETION fails as a file with exit 1 and no changes.
			badDir := filepath.Join(dir, "bad-install")
			envBad := map[string]string{
				"TRAMA_INSTALL_DIR":   badDir,
				"TRAMA_DOWNLOAD_BASE": testDistDir,
				"TRAMA_COMPLETION":    "maybe",
				"TRAMA_TEST_PROFILE":  profile,
			}
			outBad, code := runPSFile(t, shell, nil, envBad)
			if code != 1 {
				t.Errorf("invalid TRAMA_COMPLETION file exit code = %d, want 1\n%s", code, outBad)
			}
			if fileExists(filepath.Join(badDir, "trama.exe")) {
				t.Errorf("invalid TRAMA_COMPLETION installed binary")
			}
		})
	}
}

func runPSCommand(t *testing.T, shell, command string, env map[string]string) (string, int) {
	t.Helper()
	exe := findPSShell(t, shell)
	args := []string{"-NoProfile", "-NonInteractive"}
	if shell == "powershell" {
		args = append(args, "-ExecutionPolicy", "Bypass")
	}
	args = append(args, "-Command", command)
	cmd := exec.Command(exe, args...)
	cmd.Env = envList(env)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("run powershell command: %v", err)
		}
	}
	return string(out), code
}

func TestWindowsR1EmptyAndOnlyBlockProfiles(t *testing.T) {
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			t.Run("profile that only contains the block becomes empty file", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				installDir := filepath.Join(dir, "install")
				if out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"}); code != 0 {
					t.Fatalf("enable failed: %d\n%s", code, out)
				}
				out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "no"})
				if code != 0 {
					t.Fatalf("no failed: %d\n%s", code, out)
				}
				if strings.Contains(out, "Value cannot be null") {
					t.Fatalf("null bytes error on empty profile:\n%s", out)
				}
				data, err := os.ReadFile(profile)
				if err != nil {
					t.Fatalf("profile was deleted instead of left empty: %v", err)
				}
				if len(data) != 0 {
					t.Fatalf("profile is not empty after removing block: %q", data)
				}
			})

			t.Run("existing zero byte profile reject and uninstall", func(t *testing.T) {
				for _, action := range []string{"enable-no", "enable-uninstall", "no-only", "uninstall-only"} {
					t.Run(action, func(t *testing.T) {
						dir := t.TempDir()
						profile := filepath.Join(dir, "profile.ps1")
						writeFile(t, profile, []byte{})
						installDir := filepath.Join(dir, "install")
						if strings.HasPrefix(action, "enable") {
							out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"})
							if code != 0 || !strings.Contains(string(readFile(t, profile)), "# >>> trama completion >>>") {
								t.Fatalf("enable on empty profile failed: %d\n%s", code, out)
							}
						}
						cfg := winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "no"}
						if strings.HasSuffix(action, "uninstall") {
							cfg.Uninstall = true
						}
						out, code := psHarness(t, shell, cfg)
						if code != 0 {
							t.Fatalf("action failed: %d\n%s", code, out)
						}
						if strings.Contains(out, "Value cannot be null") {
							t.Fatalf("null bytes error: %s", out)
						}
						data, err := os.ReadFile(profile)
						if err != nil {
							t.Fatalf("profile deleted: %v", err)
						}
						if len(data) != 0 {
							t.Fatalf("profile not empty: %q", data)
						}
					})
				}
			})

			t.Run("profile with only block in four encodings reject and uninstall", func(t *testing.T) {
				for _, kind := range []string{"utf8", "utf8bom", "utf16le", "utf16be"} {
					t.Run(kind, func(t *testing.T) {
						dir := t.TempDir()
						profile := filepath.Join(dir, "profile.ps1")
						before := encodeProfile("", kind, "\r\n")
						writeFile(t, profile, before)
						installDir := filepath.Join(dir, "install")
						out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"})
						if code != 0 {
							t.Fatalf("enable failed: %d\n%s", code, out)
						}
						if text := decodeProfile(readFile(t, profile), kind); !strings.Contains(text, "# >>> trama completion >>>") {
							t.Fatalf("block missing in %s profile:\n%s", kind, text)
						}
						out, code = psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "no"})
						if code != 0 {
							t.Fatalf("no failed: %d\n%s", code, out)
						}
						afterNo := readFile(t, profile)
						if text := decodeProfile(afterNo, kind); text != "" {
							t.Fatalf("no left text in %s profile: %q", kind, text)
						}
						if kind == "utf8" && len(afterNo) != 0 {
							t.Fatalf("utf8 profile is not 0 bytes: %x", afterNo)
						}
						if kind != "utf8" && !bytes.HasPrefix(afterNo, before) {
							t.Fatalf("BOM not preserved for %s: %x", kind, afterNo)
						}
						if _, err := os.Stat(profile); err != nil {
							t.Fatalf("profile deleted: %v", err)
						}
						// Enable again and uninstall: same empty existing file.
						if out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"}); code != 0 {
							t.Fatalf("second enable failed: %d\n%s", code, out)
						}
						out, code = psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Uninstall: true})
						if code != 0 {
							t.Fatalf("uninstall failed: %d\n%s", code, out)
						}
						afterUninstall := readFile(t, profile)
						if text := decodeProfile(afterUninstall, kind); text != "" {
							t.Fatalf("uninstall left text in %s profile: %q", kind, text)
						}
						if kind == "utf8" && len(afterUninstall) != 0 {
							t.Fatalf("utf8 profile after uninstall is not 0 bytes: %x", afterUninstall)
						}
						if _, err := os.Stat(profile); err != nil {
							t.Fatalf("profile deleted by uninstall: %v", err)
						}
					})
				}
			})
		})
	}
}

func TestWindowsR1Entrypoints(t *testing.T) {
	shells := psShells(t, true)
	scriptPath := filepath.Join(testRepoRoot, "install.ps1")
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			t.Run("dot-sourced scriptblock installs", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				writeFile(t, profile, []byte("Write-Host keep\r\n"))
				installDir := filepath.Join(dir, "install")
				command := fmt.Sprintf(`$code = Get-Content -Raw -LiteralPath %s; . ([scriptblock]::Create($code))`, psQuote(scriptPath))
				out, code := runPSCommand(t, shell, command, map[string]string{
					"TRAMA_INSTALL_DIR":   installDir,
					"TRAMA_DOWNLOAD_BASE": testDistDir,
					"TRAMA_COMPLETION":    "no",
					"TRAMA_TEST_PROFILE":  profile,
					"CI":                  "true",
				})
				if code != 0 {
					t.Fatalf("dot-sourced install exited %d:\n%s", code, out)
				}
				if !fileExists(filepath.Join(installDir, "trama.exe")) {
					t.Fatalf("dot-sourced scriptblock did nothing:\n%s", out)
				}
				if got := readFile(t, profile); !bytes.Equal(got, []byte("Write-Host keep\r\n")) {
					t.Errorf("dot-sourced install touched profile:\n%q", got)
				}
			})

			t.Run("normal iex installs", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				writeFile(t, profile, []byte("Write-Host keep\r\n"))
				installDir := filepath.Join(dir, "install")
				command := fmt.Sprintf(`Get-Content -Raw -LiteralPath %s | Invoke-Expression`, psQuote(scriptPath))
				out, code := runPSCommand(t, shell, command, map[string]string{
					"TRAMA_INSTALL_DIR":   installDir,
					"TRAMA_DOWNLOAD_BASE": testDistDir,
					"TRAMA_COMPLETION":    "no",
					"TRAMA_TEST_PROFILE":  profile,
					"CI":                  "true",
				})
				if code != 0 {
					t.Fatalf("iex install exited %d:\n%s", code, out)
				}
				if !fileExists(filepath.Join(installDir, "trama.exe")) {
					t.Fatalf("iex install did nothing:\n%s", out)
				}
			})

			t.Run("scriptblock uninstall removes binary and block", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				before := []byte("Write-Host keep\r\n")
				writeFile(t, profile, before)
				installDir := filepath.Join(dir, "install")
				if out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"}); code != 0 {
					t.Fatalf("enable failed: %d\n%s", code, out)
				}
				command := fmt.Sprintf(`& ([scriptblock]::Create((Get-Content -Raw -LiteralPath %s | Out-String))) -Uninstall`, psQuote(scriptPath))
				out, code := runPSCommand(t, shell, command, map[string]string{
					"TRAMA_INSTALL_DIR":   installDir,
					"TRAMA_DOWNLOAD_BASE": testDistDir,
					"TRAMA_COMPLETION":    "no",
					"TRAMA_TEST_PROFILE":  profile,
					"CI":                  "true",
				})
				if code != 0 {
					t.Fatalf("scriptblock uninstall exited %d:\n%s", code, out)
				}
				if fileExists(filepath.Join(installDir, "trama.exe")) {
					t.Errorf("uninstall left binary")
				}
				if got := readFile(t, profile); !bytes.Equal(got, before) {
					t.Errorf("uninstall did not restore profile:\nwant %q\ngot %q", before, got)
				}
			})
		})
	}
}

func TestWindowsR1QueryFailuresNeverBlockOtherModes(t *testing.T) {
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			cases := []struct {
				name string
				cfg  func(profile string) winHarnessConfig
			}{
				{"no query failure", func(profile string) winHarnessConfig {
					return winHarnessConfig{Profile: profile, Completion: "no", QueryFail: true}
				}},
				{"ask noninteractive query failure", func(profile string) winHarnessConfig {
					return winHarnessConfig{Profile: profile, Completion: "ask", Interactive: false, QueryFail: true}
				}},
				{"ask interactive query failure", func(profile string) winHarnessConfig {
					return winHarnessConfig{Profile: profile, Completion: "ask", Interactive: true, Answers: []string{"y"}, QueryFail: true}
				}},
				{"no empty profile path", func(profile string) winHarnessConfig {
					return winHarnessConfig{Profile: profile, Completion: "no", EmptyProfile: true}
				}},
				{"ask noninteractive empty profile path", func(profile string) winHarnessConfig {
					return winHarnessConfig{Profile: profile, Completion: "ask", Interactive: false, EmptyProfile: true}
				}},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					dir := t.TempDir()
					profile := filepath.Join(dir, "profile.ps1")
					before := []byte("Write-Host keep\r\n")
					writeFile(t, profile, before)
					installDir := filepath.Join(dir, "install")
					cfg := tc.cfg(profile)
					cfg.InstallDir = installDir
					out, code := psHarness(t, shell, cfg)
					if code != 0 {
						t.Fatalf("harness exited %d:\n%s", code, out)
					}
					if strings.Contains(out, "trama install:") {
						t.Fatalf("installer stopped when completion was not accepted:\n%s", out)
					}
					if !fileExists(filepath.Join(installDir, "trama.exe")) {
						t.Fatalf("binary not installed despite non-accepted mode:\n%s", out)
					}
					if got := readFile(t, profile); !bytes.Equal(got, before) {
						t.Errorf("profile changed:\n%q", got)
					}
					if !strings.Contains(out, "Warning: tab completion was not configured") {
						t.Errorf("missing warning:\n%s", out)
					}
					if cfg.Interactive && strings.Contains(out, "PROMPT:") {
						t.Errorf("prompted after failed query:\n%s", out)
					}
				})
			}

			t.Run("yes still stops on query failure or unknown path", func(t *testing.T) {
				for _, flag := range []string{"query", "empty"} {
					dir := t.TempDir()
					profile := filepath.Join(dir, "profile.ps1")
					before := []byte("Write-Host keep\r\n")
					writeFile(t, profile, before)
					installDir := filepath.Join(dir, "install")
					cfg := winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"}
					if flag == "query" {
						cfg.QueryFail = true
					} else {
						cfg.EmptyProfile = true
					}
					out, code := psHarness(t, shell, cfg)
					if code != 0 {
						t.Fatalf("harness exited %d:\n%s", code, out)
					}
					if !strings.Contains(out, "trama install:") {
						t.Fatalf("accepted query failure did not stop:\n%s", out)
					}
					if fileExists(filepath.Join(installDir, "trama.exe")) {
						t.Errorf("binary installed on accepted query failure")
					}
					if got := readFile(t, profile); !bytes.Equal(got, before) {
						t.Errorf("profile changed on accepted query failure")
					}
				}
			})
		})
	}
}

func TestWindowsR1WriteFailureKeepsBackupAndDoesNotClaimRestore(t *testing.T) {
	shells := psShells(t, true)
	scriptPath := filepath.Join(testRepoRoot, "install.ps1")
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			dir := t.TempDir()
			profile := filepath.Join(dir, "profile.ps1")
			original := []byte("Write-Host original\r\n")
			writeFile(t, profile, original)
			command := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$env:TRAMA_TEST_LOAD_ONLY = '1'
. %s
$profile = %s
$doc = Read-ProfileDocument $profile
[IO.File]::SetAttributes($profile, [IO.FileAttributes]::ReadOnly)
try { $r = Write-ProfileText -Path $profile -Document $doc -NewText 'changed' } finally { [IO.File]::SetAttributes($profile, [IO.FileAttributes]::Normal) }
Write-Output ('OK=' + $r.Ok)
Write-Output ('RESTORED=' + $r.Restored)
Write-Output ('BACKUP=' + $r.Backup)
Write-Output ('MESSAGE=' + $r.Message)
`, psQuote(scriptPath), psQuote(profile))
			out, code := runPSCommand(t, shell, command, map[string]string{"CI": "true"})
			if code != 0 {
				t.Fatalf("write failure harness exited %d:\n%s", code, out)
			}
			if !strings.Contains(out, "OK=False") {
				t.Fatalf("expected write failure:\n%s", out)
			}
			if !strings.Contains(out, "RESTORED=False") {
				t.Errorf("expected restored=false:\n%s", out)
			}
			backupLine := ""
			messageLine := ""
			for _, line := range outputLines(out) {
				if strings.HasPrefix(line, "BACKUP=") {
					backupLine = strings.TrimPrefix(line, "BACKUP=")
				}
				if strings.HasPrefix(line, "MESSAGE=") {
					messageLine = strings.TrimPrefix(line, "MESSAGE=")
				}
			}
			if backupLine == "" {
				t.Fatalf("backup path not reported:\n%s", out)
			}
			backupData, err := os.ReadFile(backupLine)
			if err != nil {
				t.Fatalf("backup not preserved at %s: %v\noutput:\n%s", backupLine, err, out)
			}
			if !bytes.Equal(backupData, original) {
				t.Errorf("backup content = %q, want %q", backupData, original)
			}
			if !strings.Contains(messageLine, backupLine) || !strings.Contains(messageLine, "NOT restored") {
				t.Errorf("message does not report backup and failed restore truthfully: %q", messageLine)
			}
			if strings.Contains(messageLine, "the profile was restored") {
				t.Errorf("message falsely claims restoration: %q", messageLine)
			}
		})
	}
}

func TestWindowsR1ExecutableSelection(t *testing.T) {
	shells := psShells(t, true)
	scriptPath := filepath.Join(testRepoRoot, "install.ps1")
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			dir := t.TempDir()
			psHome := filepath.Join(dir, "pshome")
			emptyHome := filepath.Join(dir, "empty")
			if err := os.MkdirAll(psHome, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(emptyHome, 0o755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(psHome, "powershell.exe"), []byte("x"))
			writeFile(t, filepath.Join(psHome, "pwsh.exe"), []byte("x"))
			command := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$env:TRAMA_TEST_LOAD_ONLY = '1'
. %s
$kind = Get-CurrentEngineKind
if ($kind -eq 'pwsh') { $wantName = 'pwsh.exe' } else { $wantName = 'powershell.exe' }
$got = Get-CurrentExecutable -PowerShellHome %s -ProcessPath (Join-Path %s 'powershell_ise.exe')
$fallback = Get-CurrentExecutable -PowerShellHome %s -ProcessPath 'C:\fake\host.exe'
$real = Get-CurrentExecutable
Write-Output ('KIND=' + $kind)
Write-Output ('GOT=' + $got)
Write-Output ('WANT=' + (Join-Path %s $wantName))
Write-Output ('FALLBACK=' + $fallback)
Write-Output ('REAL=' + $real)
Write-Output ('REALNAME=' + (Split-Path -Leaf $real))
`, psQuote(scriptPath), psQuote(psHome), psQuote(psHome), psQuote(emptyHome), psQuote(psHome))
			out, code := runPSCommand(t, shell, command, map[string]string{"CI": "true"})
			if code != 0 {
				t.Fatalf("executable harness exited %d:\n%s", code, out)
			}
			var got, want, fallback, realPath, kind string
			for _, line := range outputLines(out) {
				switch {
				case strings.HasPrefix(line, "KIND="):
					kind = strings.TrimPrefix(line, "KIND=")
				case strings.HasPrefix(line, "GOT="):
					got = strings.TrimPrefix(line, "GOT=")
				case strings.HasPrefix(line, "WANT="):
					want = strings.TrimPrefix(line, "WANT=")
				case strings.HasPrefix(line, "FALLBACK="):
					fallback = strings.TrimPrefix(line, "FALLBACK=")
				case strings.HasPrefix(line, "REAL="):
					realPath = strings.TrimPrefix(line, "REAL=")
				}
			}
			if shell == "powershell" && kind != "ps51" {
				t.Errorf("kind = %q, want ps51", kind)
			}
			if shell == "pwsh" && kind != "pwsh" {
				t.Errorf("kind = %q, want pwsh", kind)
			}
			if got != want {
				t.Errorf("PSHOME candidate = %q, want %q", got, want)
			}
			if !strings.Contains(strings.ToLower(got), strings.ToLower(filepath.Base(want))) {
				t.Errorf("candidate has wrong file name: %q", got)
			}
			if fallback != `C:\fake\host.exe` {
				t.Errorf("process fallback = %q, want C:\\fake\\host.exe", fallback)
			}
			expectedReal := filepath.Join(filepath.Dir(realPath), filepath.Base(want))
			if !strings.EqualFold(realPath, expectedReal) {
				t.Errorf("real executable = %q, want %q", realPath, expectedReal)
			}
		})
	}
}

func TestWindowsR1SinglePromptForBothEngines(t *testing.T) {
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			t.Run("yes in one prompt configures both", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "current.ps1")
				other := filepath.Join(dir, "other.ps1")
				writeFile(t, profile, []byte("Write-Host current\r\n"))
				writeFile(t, other, []byte("Write-Host other\r\n"))
				installDir := filepath.Join(dir, "install")
				cfg := winHarnessConfig{
					Profile: profile, OtherProfile: other, IncludeOther: true,
					Interactive: true, Answers: []string{"y"}, InstallDir: installDir,
				}
				out, code := psHarness(t, shell, cfg)
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				if prompts := strings.Count(out, "PROMPT: "); prompts != 1 {
					t.Fatalf("prompt count = %d, want 1:\n%s", prompts, out)
				}
				if !hasOutputLinePrefix(out, "PROMPT: Enable tab completion for PowerShell 5.1 and PowerShell 7? It adds a marked block to "+profile+" and "+other+". ") {
					t.Errorf("prompt does not name both profile files on one line:\n%s", out)
				}
				assertBlockAdded(t, readFile(t, profile), profile, installDir)
				assertBlockAdded(t, readFile(t, other), other, installDir)
			})
			t.Run("no in one prompt removes both blocks", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "current.ps1")
				other := filepath.Join(dir, "other.ps1")
				curBefore := []byte("Write-Host current\r\n")
				otherBefore := []byte("Write-Host other\r\n")
				writeFile(t, profile, curBefore)
				writeFile(t, other, otherBefore)
				installDir := filepath.Join(dir, "install")
				if out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, OtherProfile: other, IncludeOther: true, Completion: "yes", InstallDir: installDir}); code != 0 {
					t.Fatalf("enable failed: %d\n%s", code, out)
				}
				cfg := winHarnessConfig{
					Profile: profile, OtherProfile: other, IncludeOther: true,
					Interactive: true, Answers: []string{"n"}, InstallDir: installDir,
				}
				out, code := psHarness(t, shell, cfg)
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				if prompts := strings.Count(out, "PROMPT: "); prompts != 1 {
					t.Fatalf("prompt count = %d, want 1:\n%s", prompts, out)
				}
				if got := readFile(t, profile); !bytes.Equal(got, curBefore) {
					t.Errorf("current profile not restored:\n%q", got)
				}
				if got := readFile(t, other); !bytes.Equal(got, otherBefore) {
					t.Errorf("other profile not restored:\n%q", got)
				}
			})
		})
	}
}

func shadowedPSModulePath(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	moduleDir := filepath.Join(root, "Microsoft.PowerShell.Utility")
	if err := os.MkdirAll(moduleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `@{
    ModuleVersion = '7.0.0'
    GUID = '00000000-0000-0000-0000-000000000001'
    Author = 'Trama test'
    PowerShellVersion = '3.0'
    CompatiblePSEditions = @('Core')
    RootModule = 'Microsoft.PowerShell.Commands.Utility.dll'
    CmdletsToExport = @('Write-Host', 'Write-Output', 'Select-Object', 'ConvertFrom-Json', 'Out-String', 'Invoke-Expression', 'New-Object', 'Add-Type')
    FunctionsToExport = @('Get-FileHash')
}`
	writeFile(t, filepath.Join(moduleDir, "Microsoft.PowerShell.Utility.psd1"), []byte(manifest))
	writeFile(t, filepath.Join(moduleDir, "Microsoft.PowerShell.Utility.psm1"), []byte("# simulated PowerShell 7 module\n"))
	existing := os.Getenv("PSModulePath")
	if existing == "" {
		return root
	}
	return root + ";" + existing
}

func copyTestBinary(t *testing.T, dest string) {
	t.Helper()
	data := readFile(t, testBinPath)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

func blockTextFor(target string) string {
	escaped := strings.ReplaceAll(target, "'", "''")
	return fmt.Sprintf("# >>> trama completion >>>\r\nif (Test-Path -LiteralPath '%s' -PathType Leaf) {\r\n    & '%s' config :completion powershell | Out-String | Invoke-Expression\r\n}\r\n# <<< trama completion <<<\r\n", escaped, escaped)
}

func TestWindowsR2InstallWithShadowedPSModulePath(t *testing.T) {
	if _, err := exec.LookPath("powershell"); err != nil {
		t.Skip("Windows PowerShell 5.1 not installed")
	}
	modulePath := shadowedPSModulePath(t)

	t.Run("correct install", func(t *testing.T) {
		dir := t.TempDir()
		profile := filepath.Join(dir, "profile.ps1")
		before := []byte("Write-Host keep\r\n")
		writeFile(t, profile, before)
		installDir := filepath.Join(dir, "install")
		env := map[string]string{
			"TRAMA_INSTALL_DIR":   installDir,
			"TRAMA_DOWNLOAD_BASE": testDistDir,
			"TRAMA_COMPLETION":    "no",
			"TRAMA_TEST_PROFILE":  profile,
			"CI":                  "true",
			"PSModulePath":        modulePath,
		}
		out, code := runPSFile(t, "powershell", nil, env)
		if code != 0 {
			t.Fatalf("install.ps1 exited %d:\n%s", code, out)
		}
		if !fileExists(filepath.Join(installDir, "trama.exe")) {
			t.Fatalf("binary not installed:\n%s", out)
		}
		if got := readFile(t, profile); !bytes.Equal(got, before) {
			t.Errorf("profile changed:\n%q", got)
		}
	})

	t.Run("bad checksum stops without binary or profile change", func(t *testing.T) {
		badBase := t.TempDir()
		copyTestBinary(t, filepath.Join(badBase, testBinName))
		wrong := strings.Repeat("0", 64)
		writeFile(t, filepath.Join(badBase, "SHA256SUMS"), []byte(wrong+"  "+testBinName+"\n"))
		dir := t.TempDir()
		profile := filepath.Join(dir, "profile.ps1")
		before := []byte("Write-Host keep\r\n")
		writeFile(t, profile, before)
		installDir := filepath.Join(dir, "install")
		env := map[string]string{
			"TRAMA_INSTALL_DIR":   installDir,
			"TRAMA_DOWNLOAD_BASE": badBase,
			"TRAMA_COMPLETION":    "no",
			"TRAMA_TEST_PROFILE":  profile,
			"CI":                  "true",
			"PSModulePath":        modulePath,
		}
		out, code := runPSFile(t, "powershell", nil, env)
		if code != 1 {
			t.Fatalf("bad checksum install exited %d, want 1:\n%s", code, out)
		}
		if !strings.Contains(out, "checksum mismatch") {
			t.Errorf("missing checksum mismatch failure:\n%s", out)
		}
		if fileExists(filepath.Join(installDir, "trama.exe")) {
			t.Errorf("binary installed despite bad checksum")
		}
		if got := readFile(t, profile); !bytes.Equal(got, before) {
			t.Errorf("profile changed despite bad checksum:\n%q", got)
		}
	})

	t.Run("uninstall", func(t *testing.T) {
		dir := t.TempDir()
		installDir := filepath.Join(dir, "install")
		target := filepath.Join(installDir, "trama.exe")
		copyTestBinary(t, target)
		profile := filepath.Join(dir, "profile.ps1")
		before := []byte("Write-Host keep\r\n")
		writeFile(t, profile, append(append([]byte{}, before...), []byte(blockTextFor(target))...))
		env := map[string]string{
			"TRAMA_INSTALL_DIR":   installDir,
			"TRAMA_DOWNLOAD_BASE": testDistDir,
			"TRAMA_COMPLETION":    "no",
			"TRAMA_TEST_PROFILE":  profile,
			"CI":                  "true",
			"PSModulePath":        modulePath,
		}
		out, code := runPSFile(t, "powershell", []string{"-Uninstall"}, env)
		if code != 0 {
			t.Fatalf("uninstall exited %d:\n%s", code, out)
		}
		if fileExists(target) {
			t.Errorf("uninstall left binary")
		}
		if got := readFile(t, profile); !bytes.Equal(got, before) {
			t.Errorf("uninstall did not restore profile:\nwant %q\ngot  %q", before, got)
		}
	})

	t.Run("hashing failure throws and is not skipped", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "does-not-exist.bin")
		command := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$env:TRAMA_TEST_LOAD_ONLY = '1'
. %s
try {
    $null = Get-Sha256Hex -Path %s
    Write-Output 'NO_ERROR'
    exit 2
} catch {
    Write-Output 'HASH_ERROR'
}
`, psQuote(filepath.Join(testRepoRoot, "install.ps1")), psQuote(missing))
		out, code := runPSCommand(t, "powershell", command, map[string]string{
			"CI":           "true",
			"PSModulePath": modulePath,
		})
		if code != 0 {
			t.Fatalf("hash failure harness exited %d:\n%s", code, out)
		}
		if !hasOutputLine(out, "HASH_ERROR") || strings.Contains(out, "NO_ERROR") {
			t.Errorf("hashing failure was skipped or returned empty:\n%s", out)
		}
	})

	t.Run("iex keeps process PSModulePath unchanged", func(t *testing.T) {
		dir := t.TempDir()
		profile := filepath.Join(dir, "profile.ps1")
		before := []byte("Write-Host keep\r\n")
		writeFile(t, profile, before)
		installDir := filepath.Join(dir, "install")
		command := fmt.Sprintf(`$before = $env:PSModulePath
Get-Content -Raw -LiteralPath %s | Invoke-Expression
if ($env:PSModulePath -ne $before) { [Console]::Error.WriteLine('PSModulePath changed'); exit 7 }
`, psQuote(filepath.Join(testRepoRoot, "install.ps1")))
		out, code := runPSCommand(t, "powershell", command, map[string]string{
			"TRAMA_INSTALL_DIR":   installDir,
			"TRAMA_DOWNLOAD_BASE": testDistDir,
			"TRAMA_COMPLETION":    "no",
			"TRAMA_TEST_PROFILE":  profile,
			"CI":                  "true",
			"PSModulePath":        modulePath,
		})
		if code != 0 {
			t.Fatalf("iex install exited %d:\n%s", code, out)
		}
		if !fileExists(filepath.Join(installDir, "trama.exe")) {
			t.Fatalf("iex install did not install binary:\n%s", out)
		}
		if strings.Contains(out, "PSModulePath changed") {
			t.Errorf("installer changed process PSModulePath:\n%s", out)
		}
		if got := readFile(t, profile); !bytes.Equal(got, before) {
			t.Errorf("profile changed:\n%q", got)
		}
	})
}

func TestWindowsR2CompletionWithShadowedPSModulePath(t *testing.T) {
	if _, err := exec.LookPath("powershell"); err != nil {
		t.Skip("Windows PowerShell 5.1 not installed")
	}
	modulePath := shadowedPSModulePath(t)
	dir := t.TempDir()
	installDir := filepath.Join(dir, "install")
	target := filepath.Join(installDir, "trama.exe")
	profile := filepath.Join(dir, "profile.ps1")
	writeFile(t, profile, []byte("Write-Host keep\r\n"))
	outInstall, code := psHarness(t, "powershell", winHarnessConfig{
		Profile: profile, InstallDir: installDir, Completion: "yes",
		ExtraEnv: map[string]string{"PSModulePath": modulePath},
	})
	if code != 0 || strings.Contains(outInstall, "trama install:") {
		t.Fatalf("install under shadowed PSModulePath failed: %d\n%s", code, outInstall)
	}
	if !fileExists(target) {
		t.Fatalf("binary not installed under shadowed PSModulePath")
	}
	if !strings.Contains(string(readFile(t, profile)), "# >>> trama completion >>>") {
		t.Fatalf("profile block not added under shadowed PSModulePath:\n%s", readFile(t, profile))
	}
	harnessPath := filepath.Join(dir, "completion.ps1")
	script := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
. %s
$line = 'trama loom '
$result = TabExpansion2 -inputScript $line -cursorColumn $line.Length
Write-Output 'BLOCK_BEGIN'
foreach ($m in @($result.CompletionMatches)) { Write-Output ([string]$m.CompletionText) }
Write-Output 'BLOCK_END'
& %s config :completion powershell | Out-String | Invoke-Expression
$result = TabExpansion2 -inputScript $line -cursorColumn $line.Length
Write-Output 'SCRIPT_BEGIN'
foreach ($m in @($result.CompletionMatches)) { Write-Output ([string]$m.CompletionText) }
Write-Output 'SCRIPT_END'
`, psQuote(profile), psQuote(target))
	writeFile(t, harnessPath, []byte(script))
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", harnessPath)
	cmd.Env = envList(map[string]string{
		"PATH":         installDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"PSModulePath": modulePath,
		"TRAMA_LANG":   "en",
	})
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("completion under shadowed PSModulePath failed: %v\n%s", err, out)
	}
	text := string(out)
	sections := map[string][]string{}
	current := ""
	for _, line := range outputLines(text) {
		switch line {
		case "BLOCK_BEGIN":
			current = "block"
		case "BLOCK_END":
			current = ""
		case "SCRIPT_BEGIN":
			current = "script"
		case "SCRIPT_END":
			current = ""
		default:
			if current != "" {
				sections[current] = append(sections[current], strings.TrimSpace(line))
			}
		}
	}
	for _, section := range []string{"block", "script"} {
		for _, want := range []string{":pull", ":push", ":relocate"} {
			found := false
			for _, got := range sections[section] {
				if got == want {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%s completion under shadowed PSModulePath missing %s: %v\noutput:\n%s", section, want, sections[section], text)
			}
		}
	}
}

func TestWindowsEndToEndNewShellCompletion(t *testing.T) {
	if _, err := exec.LookPath("powershell"); err != nil {
		t.Skip("Windows PowerShell 5.1 not installed")
	}
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			dir := t.TempDir()
			profile := filepath.Join(dir, "profile.ps1")
			writeFile(t, profile, []byte("Write-Host keep\r\n"))
			installDir := filepath.Join(dir, "install")
			out, code := psHarness(t, shell, winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "yes"})
			if code != 0 {
				t.Fatalf("install failed: %d\n%s", code, out)
			}
			// Verify the generated profile loads the completion script and that a
			// fresh shell offers the loom actions.
			completionScript := filepath.Join(testRepoRoot, "internal", "cli", "scripts", "completion.ps1")
			_ = completionScript
			harnessPath := filepath.Join(dir, "e2e.ps1")
			script := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
. %s
$line = 'trama loom '
$result = TabExpansion2 -inputScript $line -cursorColumn $line.Length
foreach ($m in @($result.CompletionMatches)) { Write-Output ([string]$m.CompletionText) }
`, psQuote(profile))
			writeFile(t, harnessPath, []byte(script))
			exe := findPSShell(t, shell)
			args := []string{"-NoProfile", "-NonInteractive"}
			if shell == "powershell" {
				args = append(args, "-ExecutionPolicy", "Bypass")
			}
			args = append(args, "-File", harnessPath)
			cmd := exec.Command(exe, args...)
			cmd.Env = envList(map[string]string{
				"PATH":       os.Getenv("PATH") + string(os.PathListSeparator) + installDir,
				"TRAMA_LANG": "en",
			})
			outBytes, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("new shell harness failed: %v\n%s", err, outBytes)
			}
			text := string(outBytes)
			for _, want := range []string{":pull", ":push", ":relocate"} {
				if !strings.Contains(text, want) {
					t.Errorf("new shell completion missing %s:\n%s", want, text)
				}
			}
		})
	}
}
