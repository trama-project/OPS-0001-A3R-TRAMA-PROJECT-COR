//go:build windows

package installer

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsVersionPinResolutionAndErrors(t *testing.T) {
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			resolution := []struct {
				name   string
				env    map[string]string
				expect string
			}{
				{"family cherenkov", map[string]string{"TRAMA_FAMILY": "cherenkov"}, "2.0.0"},
				{"family legacy", map[string]string{"TRAMA_FAMILY": "LeGaCy"}, "1.7.0"},
				{"loom 2", map[string]string{"TRAMA_FORMATS": "loom=2"}, "1.7.0"},
				{"loom 1", map[string]string{"TRAMA_FORMATS": "loom=1"}, "2.0.0"},
				{"legacy dash pin", map[string]string{"TRAMA_FORMATS": "loom=-2"}, "1.7.0"},
				{"named cherenkov pin", map[string]string{"TRAMA_FORMATS": "loom=cherenkov-1"}, "2.0.0"},
				{"family and format narrow", map[string]string{"TRAMA_FAMILY": "legacy", "TRAMA_FORMATS": "loom=1"}, "1.2.1"},
				{"trailing comma", map[string]string{"TRAMA_FORMATS": "loom=2,"}, "1.7.0"},
				{"version and family agree", map[string]string{"TRAMA_VERSION": "v1.7.0", "TRAMA_FAMILY": "legacy"}, "1.7.0"},
			}
			for _, tc := range resolution {
				t.Run(tc.name, func(t *testing.T) {
					dir := t.TempDir()
					profile := filepath.Join(dir, "profile.ps1")
					before := []byte("Write-Host keep\r\n")
					writeFile(t, profile, before)
					installDir := filepath.Join(dir, "install")
					cfg := winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "no"}
					cfg.ExtraEnv = tc.env
					out, code := psHarness(t, shell, cfg)
					if code != 0 {
						t.Fatalf("harness exited %d:\n%s", code, out)
					}
					if !fileExists(filepath.Join(installDir, "trama.exe")) {
						t.Fatalf("binary not installed:\n%s", out)
					}
					if !strings.Contains(out, tc.expect) || !strings.Contains(out, "family") {
						t.Errorf("output should announce selected version %s and formats:\n%s", tc.expect, out)
					}
					if got := readFile(t, profile); !bytes.Equal(got, before) {
						t.Errorf("profile changed on resolution:\n%q", got)
					}
				})
			}

			invalid := []struct {
				name string
				env  map[string]string
				want string
			}{
				{"double v", map[string]string{"TRAMA_VERSION": "vv1.7.0"}, "TRAMA_VERSION"},
				{"short version", map[string]string{"TRAMA_VERSION": "1.7"}, "TRAMA_VERSION"},
				{"bad suffix", map[string]string{"TRAMA_VERSION": "1.7.0-"}, "TRAMA_VERSION"},
				{"bad family", map[string]string{"TRAMA_FAMILY": "quantum"}, "TRAMA_FAMILY"},
				{"unknown format type", map[string]string{"TRAMA_FORMATS": "unknown=1"}, "TRAMA_FORMATS"},
				{"bad format value", map[string]string{"TRAMA_FORMATS": "loom=abc"}, "TRAMA_FORMATS"},
				{"zero version", map[string]string{"TRAMA_FORMATS": "loom=0"}, "TRAMA_FORMATS"},
				{"empty version", map[string]string{"TRAMA_FORMATS": "loom="}, "TRAMA_FORMATS"},
				{"unknown format family", map[string]string{"TRAMA_FORMATS": "loom=foo-1"}, "TRAMA_FORMATS"},
				{"conflicting duplicate", map[string]string{"TRAMA_FORMATS": "loom=1,loom=2"}, "TRAMA_FORMATS"},
				{"conflicting families", map[string]string{"TRAMA_FORMATS": "loom=cherenkov-1,mcp=legacy-1"}, "TRAMA_FORMATS"},
				{"family mismatch", map[string]string{"TRAMA_FAMILY": "cherenkov", "TRAMA_FORMATS": "mcp=-1"}, "TRAMA_FORMATS"},
			}
			for _, tc := range invalid {
				t.Run("invalid "+tc.name, func(t *testing.T) {
					dir := t.TempDir()
					profile := filepath.Join(dir, "profile.ps1")
					before := []byte("Write-Host keep\r\n")
					writeFile(t, profile, before)
					installDir := filepath.Join(dir, "install")
					cfg := winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "no"}
					cfg.ExtraEnv = tc.env
					out, code := psHarness(t, shell, cfg)
					if code != 0 {
						t.Fatalf("harness exited %d:\n%s", code, out)
					}
					if !strings.Contains(out, "trama install:") || !strings.Contains(out, tc.want) {
						t.Errorf("error should name %s:\n%s", tc.want, out)
					}
					if strings.Contains(out, "Downloading ") {
						t.Errorf("invalid pin attempted a download:\n%s", out)
					}
					assertNoInstall(t, installDir)
					if got := readFile(t, profile); !bytes.Equal(got, before) {
						t.Errorf("invalid pin changed profile")
					}
				})
			}

			impossible := []struct {
				name      string
				env       map[string]string
				wantParts []string
			}{
				{"family and format conflict", map[string]string{"TRAMA_FAMILY": "cherenkov", "TRAMA_FORMATS": "loom=2"}, []string{"cherenkov", "loom=2", "nothing was installed"}},
				{"no leader release", map[string]string{"TRAMA_FORMATS": "ledger=2"}, []string{"ledger=2", "nothing was installed"}},
				{"version conflicts with family", map[string]string{"TRAMA_VERSION": "1.7.0", "TRAMA_FAMILY": "cherenkov"}, []string{"1.7.0", "legacy", "loom 2", "nothing was installed"}},
				{"version conflicts with formats", map[string]string{"TRAMA_VERSION": "2.0.0", "TRAMA_FORMATS": "loom=2"}, []string{"2.0.0", "cherenkov", "loom 1", "nothing was installed"}},
				{"version not in table", map[string]string{"TRAMA_VERSION": "1.9.9", "TRAMA_FAMILY": "cherenkov"}, []string{"1.9.9", "release table", "nothing was installed"}},
			}
			for _, tc := range impossible {
				t.Run("impossible "+tc.name, func(t *testing.T) {
					dir := t.TempDir()
					profile := filepath.Join(dir, "profile.ps1")
					before := []byte("Write-Host keep\r\n")
					writeFile(t, profile, before)
					installDir := filepath.Join(dir, "install")
					cfg := winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "no"}
					cfg.ExtraEnv = tc.env
					out, code := psHarness(t, shell, cfg)
					if code != 0 {
						t.Fatalf("harness exited %d:\n%s", code, out)
					}
					if !strings.Contains(out, "trama install:") {
						t.Fatalf("expected install failure:\n%s", out)
					}
					for _, part := range tc.wantParts {
						if !strings.Contains(out, part) {
							t.Errorf("output missing %q:\n%s", part, out)
						}
					}
					if strings.Contains(out, "Downloading ") {
						t.Errorf("impossible pin attempted a download:\n%s", out)
					}
					assertNoInstall(t, installDir)
					if got := readFile(t, profile); !bytes.Equal(got, before) {
						t.Errorf("impossible pin changed profile")
					}
				})
			}
		})
	}
}

func TestWindowsVersionURLAndDownloadFailure(t *testing.T) {
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			scriptPath := filepath.Join(testRepoRoot, "install.ps1")
			for _, tc := range []struct {
				env  map[string]string
				want string
			}{
				{map[string]string{"TRAMA_VERSION": "1.7.0"}, "https://github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/releases/download/v1.7.0"},
				{map[string]string{"TRAMA_VERSION": "v1.7.0"}, "https://github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/releases/download/v1.7.0"},
				{map[string]string{"TRAMA_VERSION": "  V1.7.0  "}, "https://github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/releases/download/v1.7.0"},
				{map[string]string{"TRAMA_VERSION": "latest"}, "https://github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/releases/latest/download"},
				{map[string]string{}, "https://github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/releases/latest/download"},
				{map[string]string{"TRAMA_FAMILY": "cherenkov"}, "https://github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/releases/download/v2.0.0"},
			} {
				command := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$env:TRAMA_TEST_LOAD_ONLY = '1'
. %s
$selection = Resolve-TramaSelection
$base = Get-TramaDownloadBaseUrl -Selection $selection
Write-Output ('BASE=' + $base)
`, psQuote(scriptPath))
				env := map[string]string{"CI": "true"}
				for key, value := range tc.env {
					env[key] = value
				}
				out, code := runPSCommand(t, shell, command, env)
				if code != 0 {
					t.Fatalf("base url harness exited %d:\n%s", code, out)
				}
				if !hasOutputLine(out, "BASE="+tc.want) {
					t.Errorf("base url = %q, want %q:\n%s", out, tc.want, out)
				}
			}

			t.Run("download failure names version and changes nothing", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				before := []byte("Write-Host keep\r\n")
				writeFile(t, profile, before)
				emptyBase := filepath.Join(dir, "empty-dist")
				if err := os.MkdirAll(emptyBase, 0o755); err != nil {
					t.Fatal(err)
				}
				installDir := filepath.Join(dir, "install")
				cfg := winHarnessConfig{
					Profile:      profile,
					InstallDir:   installDir,
					Completion:   "no",
					Version:      "9.9.9",
					DownloadBase: emptyBase,
				}
				out, code := psHarness(t, shell, cfg)
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				if !strings.Contains(out, "trama install:") || !strings.Contains(out, "9.9.9") || !strings.Contains(out, "nothing was installed") {
					t.Errorf("download failure message should name version and say nothing was installed:\n%s", out)
				}
				assertNoInstall(t, installDir)
				if got := readFile(t, profile); !bytes.Equal(got, before) {
					t.Errorf("download failure changed profile")
				}
			})

			t.Run("download failure includes failed URL and exception message", func(t *testing.T) {
				dir := t.TempDir()
				profile := filepath.Join(dir, "profile.ps1")
				before := []byte("Write-Host keep\r\n")
				writeFile(t, profile, before)
				installDir := filepath.Join(dir, "install")
				base := "https://downloads.invalid/trama"
				cfg := winHarnessConfig{
					Profile:      profile,
					InstallDir:   installDir,
					Completion:   "no",
					Version:      "9.9.9",
					DownloadBase: base,
				}
				cfg.ExtraHarness = "function Get-Download { throw 'simulated network failure' }\n"
				out, code := psHarness(t, shell, cfg)
				if code != 0 {
					t.Fatalf("harness exited %d:\n%s", code, out)
				}
				failedURL := base + "/" + testBinName
				for _, want := range []string{
					"could not download Trama 9.9.9",
					"nothing was installed or changed.",
					failedURL,
					"simulated network failure",
				} {
					if !strings.Contains(out, want) {
						t.Errorf("download failure output missing %q:\n%s", want, out)
					}
				}
				assertNoInstall(t, installDir)
				if got := readFile(t, profile); !bytes.Equal(got, before) {
					t.Errorf("download failure changed profile")
				}
			})
		})
	}
}

func TestWindowsRelativeCustomInstallDirIsAbsolute(t *testing.T) {
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			scriptPath := filepath.Join(testRepoRoot, "install.ps1")
			dir := t.TempDir()
			var err error
			// Expand 8.3 short paths (e.g. RUNNER~1) because PowerShell resolves the long form.
			if dir, err = filepath.EvalSymlinks(dir); err != nil {
				t.Fatalf("resolve temporary dir: %v", err)
			}
			relative := "relative-install"
			command := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath %s
$env:TRAMA_INSTALL_DIR = %s
$env:TRAMA_TEST_LOAD_ONLY = '1'
. %s
Write-Output ('INSTALLDIR=' + $InstallDir)
Write-Output ('TARGET=' + $Target)
Write-Output ('ROOTED=' + [System.IO.Path]::IsPathRooted($InstallDir))
Write-Output ('EXPECTED=' + (Join-Path (Get-Location).Path %s))
Write-Output ('DEFAULT_UNCHANGED=' + ($DefaultDir -eq (Join-Path $env:LOCALAPPDATA 'Programs\trama')))
`, psQuote(dir), psQuote(relative), psQuote(scriptPath), psQuote(relative))
			out, code := runPSCommand(t, shell, command, map[string]string{"CI": "true"})
			if code != 0 {
				t.Fatalf("relative install dir harness exited %d:\n%s", code, out)
			}
			expected := filepath.Join(dir, relative)
			if !hasOutputLine(out, "INSTALLDIR="+expected) {
				t.Errorf("relative TRAMA_INSTALL_DIR not resolved to %q:\n%s", expected, out)
			}
			if !hasOutputLine(out, "TARGET="+filepath.Join(expected, "trama.exe")) {
				t.Errorf("target should use resolved absolute folder:\n%s", out)
			}
			if !hasOutputLine(out, "ROOTED=True") {
				t.Errorf("resolved install folder should be rooted:\n%s", out)
			}
			if !hasOutputLine(out, "DEFAULT_UNCHANGED=True") {
				t.Errorf("default install folder changed:\n%s", out)
			}

			defaultCommand := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$env:TRAMA_TEST_LOAD_ONLY = '1'
. %s
Write-Output ('CUSTOM_EMPTY=' + [string]::IsNullOrEmpty($CustomDir))
Write-Output ('DEFAULT_INSTALL=' + ($InstallDir -eq $DefaultDir))
Write-Output ('DEFAULT_ROOTED=' + [System.IO.Path]::IsPathRooted($InstallDir))
`, psQuote(scriptPath))
			defaultOut, defaultCode := runPSCommand(t, shell, defaultCommand, map[string]string{"CI": "true"})
			if defaultCode != 0 {
				t.Fatalf("default install dir harness exited %d:\n%s", defaultCode, defaultOut)
			}
			for _, want := range []string{"CUSTOM_EMPTY=True", "DEFAULT_INSTALL=True", "DEFAULT_ROOTED=True"} {
				if !hasOutputLine(defaultOut, want) {
					t.Errorf("default install behaviour changed, missing %q:\n%s", want, defaultOut)
				}
			}
		})
	}
}

func TestWindowsCustomInstallDirShowsUserPathCommand(t *testing.T) {
	shells := psShells(t, true)
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			dir := t.TempDir()
			profile := filepath.Join(dir, "profile.ps1")
			writeFile(t, profile, []byte("Write-Host keep\r\n"))
			installDir := filepath.Join(dir, "my install dir")
			cfg := winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "no"}
			pathBefore := userPathSnapshot()
			out, code := psHarness(t, shell, cfg)
			if code != 0 {
				t.Fatalf("harness exited %d:\n%s", code, out)
			}
			if !fileExists(filepath.Join(installDir, "trama.exe")) {
				t.Fatalf("binary not installed:\n%s", out)
			}
			if pathAfter := userPathSnapshot(); pathAfter != pathBefore {
				t.Errorf("installer changed the real user PATH:\nbefore %q\nafter  %q", pathBefore, pathAfter)
			}
			if !strings.Contains(out, "DoNotExpandEnvironmentNames") ||
				!strings.Contains(out, "ExpandString") ||
				!strings.Contains(out, "-notcontains") ||
				!strings.Contains(out, "SetValue") {
				t.Errorf("user PATH command missing required safe pieces:\n%s", out)
			}
			if !strings.Contains(out, installDir) {
				t.Errorf("user PATH command does not include install dir:\n%s", out)
			}
			commandLine := ""
			for _, line := range outputLines(out) {
				if strings.Contains(line, "DoNotExpandEnvironmentNames") {
					commandLine = line
					break
				}
			}
			if commandLine == "" {
				t.Fatalf("user PATH command is not printed on its own line:\n%s", out)
			}
			if !strings.Contains(commandLine, "[Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)") ||
				!strings.Contains(commandLine, "[Microsoft.Win32.RegistryValueKind]::ExpandString") {
				t.Errorf("user PATH command should show registry key and kind:\n%s", commandLine)
			}
		})
	}

	t.Run("already in user PATH shows no command", func(t *testing.T) {
		shell := shells[0]
		dir := t.TempDir()
		profile := filepath.Join(dir, "profile.ps1")
		writeFile(t, profile, []byte("Write-Host keep\r\n"))
		installDir := filepath.Join(dir, "install")
		cfg := winHarnessConfig{Profile: profile, InstallDir: installDir, Completion: "no"}
		cfg.ExtraHarness = fmt.Sprintf("function Get-UserPath { return %s }\n", psQuote(installDir+`;C:\Other`))
		pathBefore := userPathSnapshot()
		out, code := psHarness(t, shell, cfg)
		if code != 0 {
			t.Fatalf("harness exited %d:\n%s", code, out)
		}
		if !fileExists(filepath.Join(installDir, "trama.exe")) {
			t.Fatalf("binary not installed:\n%s", out)
		}
		if strings.Contains(out, "DoNotExpandEnvironmentNames") {
			t.Errorf("user PATH command shown although directory is already in user PATH:\n%s", out)
		}
		if pathAfter := userPathSnapshot(); pathAfter != pathBefore {
			t.Errorf("installer changed the real user PATH")
		}
	})

	t.Run("command quoting escapes single quotes", func(t *testing.T) {
		shell := shells[0]
		scriptPath := filepath.Join(testRepoRoot, "install.ps1")
		command := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$env:TRAMA_TEST_LOAD_ONLY = '1'
. %s
Write-Output (Get-UserPathAddCommand -Directory "C:\O'Brien\trama")
`, psQuote(scriptPath))
		out, code := runPSCommand(t, shell, command, map[string]string{"CI": "true"})
		if code != 0 {
			t.Fatalf("command harness exited %d:\n%s", code, out)
		}
		if !strings.Contains(out, "C:\\O''Brien\\trama") {
			t.Errorf("single quotes not escaped in user PATH command:\n%s", out)
		}
		if !strings.Contains(out, "DoNotExpandEnvironmentNames") || !strings.Contains(out, "ExpandString") {
			t.Errorf("user PATH command missing safe registry options:\n%s", out)
		}
	})
}
