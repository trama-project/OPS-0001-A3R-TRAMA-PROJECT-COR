//go:build linux

package installer

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func linuxEnv(home string, overrides map[string]string) []string {
	remove := []string{
		"TRAMA_INSTALL_DIR", "TRAMA_DOWNLOAD_BASE", "TRAMA_COMPLETION", "TRAMA_VERSION",
		"TRAMA_FAMILY", "TRAMA_FORMATS",
		"TRAMA_TEST_PROFILE", "TRAMA_TEST_PROFILE_PS51", "TRAMA_TEST_PROFILE_PWSH",
		"CI", "SHELL", "ZDOTDIR", "XDG_CONFIG_HOME", "HOME", "PATH", "TMPDIR", "USER",
	}
	base := map[string]string{
		"HOME": home,
		"PATH": "/usr/local/bin:/usr/bin:/bin",
	}
	for _, key := range []string{"HOME", "PATH", "TMPDIR", "USER"} {
		if value, ok := overrides[key]; ok {
			base[key] = value
		}
	}
	env := cleanEnv(remove, base)
	for key, value := range overrides {
		if key == "PATH" || key == "TMPDIR" || key == "USER" || key == "HOME" {
			continue
		}
		env = append(env, key+"="+value)
	}
	return env
}

func findShell(t *testing.T, name string) string {
	t.Helper()
	exe, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s not installed", name)
	}
	return exe
}

func runInstaller(t *testing.T, runner string, env []string, args ...string) (string, int) {
	t.Helper()
	exe := findShell(t, runner)
	cmdArgs := append([]string{testInstall}, args...)
	cmd := exec.Command(exe, cmdArgs...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("run installer: %v", err)
		}
	}
	return string(out), code
}

func runInstallerDetached(t *testing.T, runner string, env []string) (string, int) {
	t.Helper()
	exe := findShell(t, runner)
	cmd := exec.Command(exe, testInstall)
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("run installer detached: %v", err)
		}
	}
	return string(out), code
}

func setupRoot(t *testing.T, profileContent []byte, shellRel string) (root, home, installDir, profile string) {
	t.Helper()
	root = t.TempDir()
	home = filepath.Join(root, "home")
	installDir = filepath.Join(root, "install")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	profile = filepath.Join(home, shellRel)
	if profileContent != nil {
		writeFile(t, profile, profileContent)
		if err := os.Chmod(profile, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func profilePathFor(shellName string) string {
	switch shellName {
	case "bash":
		return ".bashrc"
	case "zsh":
		return ".zshrc"
	case "fish":
		return filepath.Join(".config", "fish", "conf.d", "trama.fish")
	}
	return ".profile"
}

func baseOverrides(home, installDir, shellName string, completion string) map[string]string {
	env := map[string]string{
		"HOME":                home,
		"SHELL":               "/bin/" + shellName,
		"TRAMA_INSTALL_DIR":   installDir,
		"TRAMA_DOWNLOAD_BASE": testDistDir,
	}
	if completion != "" {
		env["TRAMA_COMPLETION"] = completion
	}
	return env
}

func snapshotRoot(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if entry.IsDir() {
			snap[rel] = "DIR"
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			snap[rel] = "LINK:" + target
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		snap[rel] = hex.EncodeToString(sum[:]) + ":" + fmt.Sprintf("%o", info.Mode().Perm())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func sameSnapshot(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

func assertBlockedLinux(t *testing.T, out string, root string, before map[string]string) {
	t.Helper()
	if !strings.Contains(out, "trama install:") {
		t.Fatalf("expected installer failure, output:\n%s", out)
	}
	for _, part := range []string{"Tab completion cannot be enabled:", "Nothing was installed or changed", "To continue"} {
		if !strings.Contains(out, part) {
			t.Errorf("blocked message missing %q:\n%s", part, out)
		}
	}
	if !strings.Contains(out, "TRAMA_COMPLETION=no") {
		t.Errorf("blocked message missing TRAMA_COMPLETION=no:\n%s", out)
	}
	assertBlockMessageLayout(t, out)
	after := snapshotRoot(t, root)
	if !sameSnapshot(before, after) {
		t.Errorf("installation changed files on a blocked run:\nbefore %v\nafter  %v", before, after)
	}
}

func writeFakeTool(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestLinuxCompletionCommonFlows(t *testing.T) {
	shells := []string{"bash", "zsh", "fish"}
	runner := "sh"
	if _, err := exec.LookPath("dash"); err == nil {
		runner = "dash"
	}
	for _, shellName := range shells {
		shellName := shellName
		t.Run(shellName, func(t *testing.T) {
			if _, err := exec.LookPath(shellName); err != nil {
				t.Skipf("%s not installed", shellName)
			}
			t.Run("accept reinstall no uninstall byte preservation", func(t *testing.T) {
				var original []byte
				if shellName != "fish" {
					original = append([]byte{0xEF, 0xBB, 0xBF}, []byte("export KEEP=1\n# caf\xc3\xa9\n")...)
				}
				_, home, installDir, profile := setupRoot(t, original, profilePathFor(shellName))
				env := linuxEnv(home, baseOverrides(home, installDir, shellName, "yes"))
				out, code := runInstaller(t, runner, env)
				if code != 0 {
					t.Fatalf("install failed: %d\n%s", code, out)
				}
				bin := filepath.Join(installDir, "trama")
				if !fileExists(bin) {
					t.Fatalf("binary not installed:\n%s", out)
				}
				got := readFile(t, profile)
				if len(original) > 0 && !bytes.HasPrefix(got, original) {
					t.Errorf("foreign content or BOM changed on enable:\nwant prefix %x\ngot %x", original, got)
				}
				if countBlockMarkers(got, "# >>> trama completion >>>") != 1 || countBlockMarkers(got, "# <<< trama completion <<<") != 1 {
					t.Fatalf("block markers wrong:\n%s", got)
				}
				text := string(got)
				if !strings.Contains(text, "config :completion "+shellName) {
					t.Errorf("block does not request %s script:\n%s", shellName, text)
				}
				if !strings.Contains(text, bin) {
					t.Errorf("block does not use absolute binary path %q:\n%s", bin, text)
				}
				if strings.Contains(text, "_trama_complete()") || strings.Contains(text, "Register-ArgumentCompleter") || strings.Contains(text, "complete -c trama") {
					t.Errorf("block copied the script instead of requesting it at startup:\n%s", text)
				}
				if shellName == "zsh" && !strings.Contains(text, "compinit -i") {
					t.Errorf("zsh block missing guarded compinit:\n%s", text)
				}
				// Reinstall replaces, never duplicates.
				out, code = runInstaller(t, runner, env)
				if code != 0 {
					t.Fatalf("reinstall failed: %d\n%s", code, out)
				}
				again := readFile(t, profile)
				if countBlockMarkers(again, "# >>> trama completion >>>") != 1 || countBlockMarkers(again, "# <<< trama completion <<<") != 1 {
					t.Fatalf("reinstall duplicated block:\n%s", again)
				}
				if len(original) > 0 && !bytes.HasPrefix(again, original) {
					t.Errorf("reinstall changed foreign content")
				}
				// Explicit no removes the block and keeps the binary.
				noEnv := linuxEnv(home, baseOverrides(home, installDir, shellName, "no"))
				out, code = runInstaller(t, runner, noEnv)
				if code != 0 {
					t.Fatalf("no failed: %d\n%s", code, out)
				}
				if shellName == "fish" {
					if fileExists(profile) {
						t.Errorf("no did not remove Trama's own fish file:\n%s", readFile(t, profile))
					}
				} else if final := readFile(t, profile); !bytes.Equal(final, original) {
					t.Errorf("no did not restore profile bytes:\nwant %x\ngot  %x", original, final)
				}
				if !fileExists(bin) {
					t.Errorf("binary missing after no")
				}
				// Uninstall removes the block and binary, keeps profile and folder.
				out, code = runInstaller(t, runner, env)
				if code != 0 {
					t.Fatalf("enable before uninstall failed: %d\n%s", code, out)
				}
				out, code = runInstaller(t, runner, env, "--uninstall")
				if code != 0 {
					t.Fatalf("uninstall failed: %d\n%s", code, out)
				}
				if fileExists(bin) {
					t.Errorf("uninstall left binary")
				}
				if shellName == "fish" {
					if fileExists(profile) {
						t.Errorf("uninstall left Trama's own fish file")
					}
					if !fileExists(filepath.Dir(profile)) {
						t.Errorf("uninstall deleted profile folder")
					}
				} else {
					if final := readFile(t, profile); !bytes.Equal(final, original) {
						t.Errorf("uninstall did not restore profile bytes:\nwant %x\ngot  %x", original, final)
					}
					if !fileExists(profile) || !fileExists(home) {
						t.Errorf("uninstall removed profile or folder")
					}
				}
			})

			t.Run("ask noninteractive with CI touches nothing", func(t *testing.T) {
				original := []byte("export KEEP=1\n")
				_, home, installDir, profile := setupRoot(t, original, profilePathFor(shellName))
				env := linuxEnv(home, baseOverrides(home, installDir, shellName, ""))
				env = append(env, "CI=true")
				out, code := runInstaller(t, runner, env)
				if code != 0 {
					t.Fatalf("ask with CI failed: %d\n%s", code, out)
				}
				if !fileExists(filepath.Join(installDir, "trama")) {
					t.Errorf("binary not installed")
				}
				if got := readFile(t, profile); !bytes.Equal(got, original) {
					t.Errorf("ask with CI changed profile")
				}
				if !strings.Contains(out, "TRAMA_COMPLETION=yes") || !strings.Contains(out, "config :completion "+shellName) {
					t.Errorf("missing enable instructions:\n%s", out)
				}
				if strings.Contains(out, "Enable tab completion") {
					t.Errorf("ask with CI prompted:\n%s", out)
				}
			})

			t.Run("ask noninteractive without terminal touches nothing", func(t *testing.T) {
				original := []byte("export KEEP=1\n")
				_, home, installDir, profile := setupRoot(t, original, profilePathFor(shellName))
				env := linuxEnv(home, baseOverrides(home, installDir, shellName, ""))
				out, code := runInstallerDetached(t, runner, env)
				if code != 0 {
					t.Fatalf("ask detached failed: %d\n%s", code, out)
				}
				if !fileExists(filepath.Join(installDir, "trama")) {
					t.Errorf("binary not installed")
				}
				if got := readFile(t, profile); !bytes.Equal(got, original) {
					t.Errorf("ask detached changed profile")
				}
				if strings.Contains(out, "Enable tab completion") {
					t.Errorf("ask detached prompted:\n%s", out)
				}
			})

			t.Run("invalid TRAMA_COMPLETION errors without changes", func(t *testing.T) {
				original := []byte("export KEEP=1\n")
				root, home, installDir, profile := setupRoot(t, original, profilePathFor(shellName))
				before := snapshotRoot(t, root)
				env := linuxEnv(home, baseOverrides(home, installDir, shellName, "maybe"))
				out, code := runInstaller(t, runner, env)
				if code == 0 {
					t.Fatalf("invalid value succeeded:\n%s", out)
				}
				if !strings.Contains(out, "invalid TRAMA_COMPLETION value") {
					t.Errorf("missing invalid value error:\n%s", out)
				}
				if got := readFile(t, profile); !bytes.Equal(got, original) {
					t.Errorf("invalid value changed profile")
				}
				if fileExists(filepath.Join(installDir, "trama")) {
					t.Errorf("invalid value installed binary")
				}
				if !sameSnapshot(before, snapshotRoot(t, root)) {
					t.Errorf("invalid value changed files")
				}
			})

			t.Run("manual line prevents block", func(t *testing.T) {
				manual := []byte("eval \"$(trama config :completion " + shellName + ")\"\n")
				if shellName == "fish" {
					_, home, installDir, profile := setupRoot(t, nil, profilePathFor("fish"))
					manualFile := filepath.Join(home, ".config", "fish", "config.fish")
					writeFile(t, manualFile, manual)
					env := linuxEnv(home, baseOverrides(home, installDir, shellName, "yes"))
					out, code := runInstaller(t, runner, env)
					if code != 0 {
						t.Fatalf("install failed: %d\n%s", code, out)
					}
					if !strings.Contains(out, "already has an active line for tab completion") {
						t.Errorf("missing manual line warning:\n%s", out)
					}
					if got := readFile(t, manualFile); !bytes.Equal(got, manual) {
						t.Errorf("manual config.fish changed:\n%q", got)
					}
					if fileExists(profile) {
						t.Errorf("fish trama.fish should not be created when manual line exists")
					}
					if !fileExists(filepath.Join(installDir, "trama")) {
						t.Errorf("binary should install")
					}
					return
				}
				_, home, installDir, profile := setupRoot(t, manual, profilePathFor(shellName))
				env := linuxEnv(home, baseOverrides(home, installDir, shellName, "yes"))
				out, code := runInstaller(t, runner, env)
				if code != 0 {
					t.Fatalf("install failed: %d\n%s", code, out)
				}
				if !strings.Contains(out, "already has an active line for tab completion") {
					t.Errorf("missing manual line warning:\n%s", out)
				}
				if got := readFile(t, profile); !bytes.Equal(got, manual) {
					t.Errorf("manual line profile changed:\n%q", got)
				}
				if !fileExists(filepath.Join(installDir, "trama")) {
					t.Errorf("binary should install")
				}
			})

			if shellName == "fish" {
				t.Run("existing fish file without marker untouched", func(t *testing.T) {
					original := []byte("set -g KEEP 1\n")
					_, home, installDir, profile := setupRoot(t, original, profilePathFor("fish"))
					env := linuxEnv(home, baseOverrides(home, installDir, shellName, "yes"))
					out, code := runInstaller(t, runner, env)
					if code != 0 {
						t.Fatalf("install failed: %d\n%s", code, out)
					}
					if !strings.Contains(out, "without a Trama completion marker") {
						t.Errorf("missing fish existing warning:\n%s", out)
					}
					if got := readFile(t, profile); !bytes.Equal(got, original) {
						t.Errorf("fish existing file changed:\n%q", got)
					}
					if !fileExists(filepath.Join(installDir, "trama")) {
						t.Errorf("binary should install")
					}
				})
			}

			if shellName != "fish" {
				t.Run("pasted script warns and adds block", func(t *testing.T) {
					original := []byte("_trama_complete() { :; }\n")
					_, home, installDir, profile := setupRoot(t, original, profilePathFor(shellName))
					env := linuxEnv(home, baseOverrides(home, installDir, shellName, "yes"))
					out, code := runInstaller(t, runner, env)
					if code != 0 {
						t.Fatalf("install failed: %d\n%s", code, out)
					}
					if !strings.Contains(out, "pasted completion script") {
						t.Errorf("missing pasted warning:\n%s", out)
					}
					got := readFile(t, profile)
					if !bytes.HasPrefix(got, original) {
						t.Errorf("pasted line modified")
					}
					if countBlockMarkers(got, "# >>> trama completion >>>") != 1 {
						t.Errorf("block not added:\n%s", got)
					}
				})
			}

			t.Run("incomplete marker untouched", func(t *testing.T) {
				original := []byte("# >>> trama completion >>>\necho keep\n")
				_, home, installDir, profile := setupRoot(t, original, profilePathFor(shellName))
				env := linuxEnv(home, baseOverrides(home, installDir, shellName, "yes"))
				out, code := runInstaller(t, runner, env)
				if code != 0 {
					t.Fatalf("install failed: %d\n%s", code, out)
				}
				if !strings.Contains(out, "incomplete Trama completion block") {
					t.Errorf("missing incomplete warning:\n%s", out)
				}
				if got := readFile(t, profile); !bytes.Equal(got, original) {
					t.Errorf("incomplete profile changed:\n%q", got)
				}
				if !fileExists(filepath.Join(installDir, "trama")) {
					t.Errorf("binary should install")
				}
			})
		})
	}
}

func TestLinuxUnsupportedShellAndLoginWarning(t *testing.T) {
	runner := "sh"
	if _, err := exec.LookPath("dash"); err == nil {
		runner = "dash"
	}
	t.Run("unsupported shell continues without completion", func(t *testing.T) {
		root, home, installDir, _ := setupRoot(t, nil, ".profile")
		env := linuxEnv(home, baseOverrides(home, installDir, "ksh", "yes"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		if !strings.Contains(out, "not supported for shell") {
			t.Errorf("missing unsupported shell warning:\n%s", out)
		}
		if !fileExists(filepath.Join(installDir, "trama")) {
			t.Errorf("binary not installed")
		}
		if fileExists(filepath.Join(home, ".profile")) {
			t.Errorf("unsupported shell profile created")
		}
		_ = root
	})
	t.Run("bash login warning when profile does not mention bashrc", func(t *testing.T) {
		_, home, installDir, _ := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
		env := linuxEnv(home, baseOverrides(home, installDir, "bash", "yes"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		if !strings.Contains(out, "bash login shells") {
			t.Errorf("missing login warning:\n%s", out)
		}
		writeFile(t, filepath.Join(home, ".profile"), []byte("if [ -f ~/.bashrc ]; then . ~/.bashrc; fi\n"))
		out, code = runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("second install failed: %d\n%s", code, out)
		}
		if strings.Contains(out, "bash login shells") {
			t.Errorf("unexpected login warning when .profile mentions .bashrc:\n%s", out)
		}
	})
}

func TestLinuxZDOTDIRAndSymlink(t *testing.T) {
	runner := "sh"
	if _, err := exec.LookPath("dash"); err == nil {
		runner = "dash"
	}
	t.Run("zsh uses ZDOTDIR", func(t *testing.T) {
		root, home, installDir, _ := setupRoot(t, nil, ".zshrc")
		zdot := filepath.Join(root, "zdot")
		if err := os.MkdirAll(zdot, 0o755); err != nil {
			t.Fatal(err)
		}
		homeProfile := filepath.Join(home, ".zshrc")
		writeFile(t, homeProfile, []byte("# home\n"))
		zdotProfile := filepath.Join(zdot, ".zshrc")
		writeFile(t, zdotProfile, []byte("# zdot\n"))
		over := baseOverrides(home, installDir, "zsh", "yes")
		over["ZDOTDIR"] = zdot
		env := linuxEnv(home, over)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		if got := readFile(t, homeProfile); string(got) != "# home\n" {
			t.Errorf("HOME .zshrc changed despite ZDOTDIR:\n%s", got)
		}
		if got := readFile(t, zdotProfile); !strings.Contains(string(got), "# >>> trama completion >>>") {
			t.Errorf("ZDOTDIR .zshrc did not get block:\n%s", got)
		}
	})
	t.Run("bash writes through symlink preserving link and mode", func(t *testing.T) {
		root, home, installDir, _ := setupRoot(t, nil, ".bashrc")
		targetDir := filepath.Join(root, "dotfiles")
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(targetDir, "bashrc")
		writeFile(t, target, []byte("export KEEP=1\n"))
		if err := os.Chmod(target, 0o600); err != nil {
			t.Fatal(err)
		}
		profile := filepath.Join(home, ".bashrc")
		if err := os.Symlink(target, profile); err != nil {
			t.Fatal(err)
		}
		env := linuxEnv(home, baseOverrides(home, installDir, "bash", "yes"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		info, err := os.Lstat(profile)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("symlink was replaced by a regular file")
		}
		got := readFile(t, target)
		if !strings.Contains(string(got), "# >>> trama completion >>>") {
			t.Errorf("target did not receive block:\n%s", got)
		}
		infoTarget, err := os.Stat(target)
		if err != nil {
			t.Fatal(err)
		}
		if infoTarget.Mode().Perm() != 0o600 {
			t.Errorf("target permissions changed: %o", infoTarget.Mode().Perm())
		}
	})
}

func TestLinuxBlockedRowsLeaveNoChanges(t *testing.T) {
	runner := "sh"
	if _, err := exec.LookPath("dash"); err == nil {
		runner = "dash"
	}
	realStat := "/usr/bin/stat"
	if p, err := exec.LookPath("stat"); err == nil {
		realStat = p
	}
	runBlocked := func(t *testing.T, name string, configure func(t *testing.T, root, home, installDir string, over map[string]string, fakeBin string), check func(t *testing.T, out string)) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			profileContent := []byte("export KEEP=1\n")
			root, home, installDir, _ := setupRoot(t, profileContent, ".bashrc")
			fakeBin := filepath.Join(t.TempDir(), "bin")
			if err := os.MkdirAll(fakeBin, 0o755); err != nil {
				t.Fatal(err)
			}
			over := baseOverrides(home, installDir, "bash", "yes")
			over["PATH"] = fakeBin + ":/usr/local/bin:/usr/bin:/bin"
			configure(t, root, home, installDir, over, fakeBin)
			before := snapshotRoot(t, root)
			env := linuxEnv(home, over)
			out, code := runInstaller(t, runner, env)
			if code == 0 {
				t.Fatalf("expected failure, output:\n%s", out)
			}
			assertBlockedLinux(t, out, root, before)
			if check != nil {
				check(t, out)
			}
		})
	}

	runBlocked(t, "sudo", func(t *testing.T, root, home, installDir string, over map[string]string, fakeBin string) {
		writeFakeTool(t, fakeBin, "id", "#!/bin/sh\ncase \"$1\" in -u) echo 0;; -un) echo root;; -gn) echo root;; *) echo root;; esac\n")
		over["SUDO_USER"] = "alice"
	}, func(t *testing.T, out string) {
		if !strings.Contains(out, "sudo") || !strings.Contains(out, "alice") {
			t.Errorf("missing sudo explanation:\n%s", out)
		}
		if !hasOutputLine(out, "No command changes this automatically.") {
			t.Errorf("missing separate no-command line:\n%s", out)
		}
	})

	runBlocked(t, "owned by another user", func(t *testing.T, root, home, installDir string, over map[string]string, fakeBin string) {
		profile := filepath.Join(home, ".bashrc")
		writeFakeTool(t, fakeBin, "stat", fmt.Sprintf(`#!/bin/sh
if [ "$1" = "-c" ] && [ "$3" = "--" ] && [ "$4" = %q ]; then
  case "$2" in
    %%u) echo 1234; exit 0;;
    %%U) echo otheruser; exit 0;;
  esac
fi
exec %s "$@"
`, profile, realStat))
	}, func(t *testing.T, out string) {
		if !strings.Contains(out, "otheruser") || !hasOutputLinePrefix(out, "sudo chown ") {
			t.Errorf("missing owner and chown command on its own line:\n%s", out)
		}
	})

	runBlocked(t, "profile not writable", func(t *testing.T, root, home, installDir string, over map[string]string, fakeBin string) {
		if os.Geteuid() == 0 {
			t.Skip("root can write read-only files")
		}
		profile := filepath.Join(home, ".bashrc")
		if err := os.Chmod(profile, 0o444); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(profile, 0o644) })
	}, func(t *testing.T, out string) {
		if !hasOutputLinePrefix(out, "chmod u+w ") {
			t.Errorf("missing chmod command on its own line:\n%s", out)
		}
	})

	runBlocked(t, "profile folder not writable", func(t *testing.T, root, home, installDir string, over map[string]string, fakeBin string) {
		if os.Geteuid() == 0 {
			t.Skip("root can write read-only folders")
		}
		roHome := filepath.Join(root, "rohome")
		if err := os.MkdirAll(roHome, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(roHome, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(roHome, 0o755) })
		over["HOME"] = roHome
	}, func(t *testing.T, out string) {
		if !hasOutputLinePrefix(out, "chmod u+w ") {
			t.Errorf("missing chmod command on its own line:\n%s", out)
		}
	})

	runBlocked(t, "immutable profile", func(t *testing.T, root, home, installDir string, over map[string]string, fakeBin string) {
		profile := filepath.Join(home, ".bashrc")
		writeFakeTool(t, fakeBin, "lsattr", fmt.Sprintf("#!/bin/sh\necho '----i---------e---- %s'\n", profile))
	}, func(t *testing.T, out string) {
		if !strings.Contains(out, "immutable") || !hasOutputLinePrefix(out, "sudo chattr -i ") {
			t.Errorf("missing immutable explanation/command on its own line:\n%s", out)
		}
	})

	runBlocked(t, "managed Nix store symlink", func(t *testing.T, root, home, installDir string, over map[string]string, fakeBin string) {
		profile := filepath.Join(home, ".bashrc")
		if err := os.Remove(profile); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(root, "dotfiles-bashrc")
		writeFile(t, target, []byte("export KEEP=1\n"))
		if err := os.Symlink(target, profile); err != nil {
			t.Fatal(err)
		}
		writeFakeTool(t, fakeBin, "readlink", "#!/bin/sh\necho /nix/store/abc-managed-profile\n")
	}, func(t *testing.T, out string) {
		if !strings.Contains(out, "Nix or Home Manager") || !strings.Contains(out, "configuration manager") {
			t.Errorf("missing managed profile explanation:\n%s", out)
		}
		if !hasOutputLine(out, `eval "$(trama config :completion bash)"`) {
			t.Errorf("missing config-manager line on its own line:\n%s", out)
		}
	})

	runBlocked(t, "read-only filesystem", func(t *testing.T, root, home, installDir string, over map[string]string, fakeBin string) {
		writeFakeTool(t, fakeBin, "findmnt", "#!/bin/sh\necho ro\n")
	}, func(t *testing.T, out string) {
		if !strings.Contains(out, "mounted read-only") {
			t.Errorf("missing read-only filesystem explanation:\n%s", out)
		}
		if !hasOutputLine(out, `eval "$(trama config :completion bash)"`) {
			t.Errorf("missing manual line on its own line:\n%s", out)
		}
	})

	runBlocked(t, "noexec install dir", func(t *testing.T, root, home, installDir string, over map[string]string, fakeBin string) {
		writeFakeTool(t, fakeBin, "chmod", "#!/bin/sh\nexit 0\n")
	}, func(t *testing.T, out string) {
		if !strings.Contains(out, "noexec") || !strings.Contains(out, "TRAMA_INSTALL_DIR") {
			t.Errorf("missing noexec explanation:\n%s", out)
		}
		if strings.Contains(out, "sh install.sh") {
			t.Errorf("noexec suggestion requires a local install.sh:\n%s", out)
		}
		if !hasOutputLinePrefix(out, "curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | TRAMA_INSTALL_DIR=") {
			t.Errorf("noexec suggestion is not a curl|sh command on its own line:\n%s", out)
		}
		if !strings.Contains(out, "PATH") || !strings.Contains(out, "allows execution") {
			t.Errorf("noexec suggestion does not mention execution and PATH:\n%s", out)
		}
	})

	t.Run("real root continues when SUDO_USER is unset", func(t *testing.T) {
		root, home, installDir, profile := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
		fakeBin := filepath.Join(t.TempDir(), "bin")
		if err := os.MkdirAll(fakeBin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeTool(t, fakeBin, "id", "#!/bin/sh\ncase \"$1\" in -u) echo 0;; -un) echo root;; -gn) echo root;; *) echo root;; esac\n")
		writeFakeTool(t, fakeBin, "stat", fmt.Sprintf(`#!/bin/sh
if [ "$1" = "-c" ] && [ "$3" = "--" ]; then
  case "$2" in
    %%u) echo 0; exit 0;;
    %%U) echo root; exit 0;;
  esac
fi
exec %s "$@"
`, realStat))
		over := baseOverrides(home, installDir, "bash", "yes")
		over["PATH"] = fakeBin + ":/usr/local/bin:/usr/bin:/bin"
		env := linuxEnv(home, over)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("real root simulation failed: %d\n%s", code, out)
		}
		if !fileExists(filepath.Join(installDir, "trama")) {
			t.Errorf("binary not installed")
		}
		if got := readFile(t, profile); !strings.Contains(string(got), "# >>> trama completion >>>") {
			t.Errorf("profile block missing:\n%s", got)
		}
		_ = root
	})
}

func TestLinuxVersionGating(t *testing.T) {
	runner := "sh"
	if _, err := exec.LookPath("dash"); err == nil {
		runner = "dash"
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not installed")
	}
	t.Run("1.4.9 does not offer completion", func(t *testing.T) {
		original := []byte("export KEEP=1\n")
		_, home, installDir, profile := setupRoot(t, original, ".bashrc")
		over := baseOverrides(home, installDir, "bash", "ask")
		over["TRAMA_VERSION"] = "1.4.9"
		env := linuxEnv(home, over)
		env = append(env, "CI=true")
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		if strings.Contains(out, "Enable tab completion") || strings.Contains(out, "TRAMA_COMPLETION=yes") {
			t.Errorf("old version offered completion:\n%s", out)
		}
		if got := readFile(t, profile); !bytes.Equal(got, original) {
			t.Errorf("old version changed profile")
		}
	})
	t.Run("1.5.1 warns known bugs", func(t *testing.T) {
		_, home, installDir, profile := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
		over := baseOverrides(home, installDir, "bash", "yes")
		over["TRAMA_VERSION"] = "1.5.1"
		env := linuxEnv(home, over)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		if !strings.Contains(out, "known Tab completion bugs") {
			t.Errorf("missing known bugs warning:\n%s", out)
		}
		if got := readFile(t, profile); !strings.Contains(string(got), "# >>> trama completion >>>") {
			t.Errorf("block not added")
		}
	})
}

func pythonPtyAvailable(t *testing.T) string {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not installed for pty test")
	}
	return py
}

func TestLinuxInteractivePromptThroughPTY(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux only")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not installed")
	}
	t.Run("curl pipe sh asks on /dev/tty accepts y", func(t *testing.T) {
		original := []byte("export KEEP=1\n")
		_, home, installDir, profile := setupRoot(t, original, ".bashrc")
		fakeBin := filepath.Join(t.TempDir(), "bin")
		if err := os.MkdirAll(fakeBin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeTool(t, fakeBin, "curl", "#!/bin/sh\ncat \"$TRAMA_TEST_INSTALL_SH\"\n")
		over := baseOverrides(home, installDir, "bash", "")
		over["PATH"] = fakeBin + ":/usr/local/bin:/usr/bin:/bin"
		over["TRAMA_TEST_INSTALL_SH"] = testInstall
		env := linuxEnv(home, over)
		out, code := runPtyEnv(t, "curl -fsSL https://example.invalid/install.sh | sh", "y", env)
		if code != 0 {
			t.Fatalf("pty install failed: %d\n%s", code, out)
		}
		if !strings.Contains(out, "Enable tab completion for bash? It adds a marked block to "+profile+". [y/N]") {
			t.Errorf("prompt missing:\n%s", out)
		}
		got := readFile(t, profile)
		if !strings.HasPrefix(string(got), string(original)) || !strings.Contains(string(got), "# >>> trama completion >>>") {
			t.Errorf("block not added after y:\n%s", got)
		}
		if !fileExists(filepath.Join(installDir, "trama")) {
			t.Errorf("binary not installed")
		}
	})
	t.Run("Enter keeps current state (no block -> no, block -> yes)", func(t *testing.T) {
		original := []byte("export KEEP=1\n")
		_, home, installDir, profile := setupRoot(t, original, ".bashrc")
		fakeBin := filepath.Join(t.TempDir(), "bin")
		if err := os.MkdirAll(fakeBin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeTool(t, fakeBin, "curl", "#!/bin/sh\ncat \"$TRAMA_TEST_INSTALL_SH\"\n")
		over := baseOverrides(home, installDir, "bash", "")
		over["PATH"] = fakeBin + ":/usr/local/bin:/usr/bin:/bin"
		over["TRAMA_TEST_INSTALL_SH"] = testInstall
		env := linuxEnv(home, over)
		out, code := runPtyEnv(t, "curl -fsSL https://example.invalid/install.sh | sh", "", env)
		if code != 0 {
			t.Fatalf("pty install failed: %d\n%s", code, out)
		}
		if !strings.Contains(out, "[y/N]") {
			t.Errorf("expected [y/N] default no:\n%s", out)
		}
		if got := readFile(t, profile); !bytes.Equal(got, original) {
			t.Errorf("Enter default no changed profile:\n%q", got)
		}
		// Now create a block first and press Enter again: default yes.
		if out, code := runInstaller(t, "sh", linuxEnv(home, baseOverrides(home, installDir, "bash", "yes"))); code != 0 {
			t.Fatalf("enable failed: %d\n%s", code, out)
		}
		out, code = runPtyEnv(t, "curl -fsSL https://example.invalid/install.sh | sh", "", env)
		if code != 0 {
			t.Fatalf("pty reinstall failed: %d\n%s", code, out)
		}
		if !strings.Contains(out, "[Y/n]") {
			t.Errorf("expected [Y/n] default yes:\n%s", out)
		}
		got := readFile(t, profile)
		if countBlockMarkers(got, "# >>> trama completion >>>") != 1 {
			t.Errorf("Enter default yes duplicated/changed block:\n%s", got)
		}
	})
	t.Run("n removes existing block", func(t *testing.T) {
		original := []byte("export KEEP=1\n")
		_, home, installDir, profile := setupRoot(t, original, ".bashrc")
		fakeBin := filepath.Join(t.TempDir(), "bin")
		if err := os.MkdirAll(fakeBin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeTool(t, fakeBin, "curl", "#!/bin/sh\ncat \"$TRAMA_TEST_INSTALL_SH\"\n")
		over := baseOverrides(home, installDir, "bash", "")
		over["PATH"] = fakeBin + ":/usr/local/bin:/usr/bin:/bin"
		over["TRAMA_TEST_INSTALL_SH"] = testInstall
		env := linuxEnv(home, over)
		if out, code := runInstaller(t, "sh", linuxEnv(home, baseOverrides(home, installDir, "bash", "yes"))); code != 0 {
			t.Fatalf("enable failed: %d\n%s", code, out)
		}
		out, code := runPtyEnv(t, "curl -fsSL https://example.invalid/install.sh | sh", "n", env)
		if code != 0 {
			t.Fatalf("pty no failed: %d\n%s", code, out)
		}
		if got := readFile(t, profile); !bytes.Equal(got, original) {
			t.Errorf("n did not remove block:\n%q", got)
		}
	})
}

func runPtyEnv(t *testing.T, cmdLine, answer string, env []string) (string, int) {
	t.Helper()
	py := pythonPtyAvailable(t)
	script := `
import os, pty, sys, select, time
cmd = sys.argv[1]
answer = sys.argv[2].encode()
pid, fd = pty.fork()
if pid == 0:
    os.execv('/bin/sh', ['sh', '-c', cmd])
out = b''
sent = False
deadline = time.time() + 30
status = None
while time.time() < deadline:
    r, _, _ = select.select([fd], [], [], 0.1)
    if r:
        try:
            chunk = os.read(fd, 4096)
        except OSError:
            break
        if not chunk:
            break
        out += chunk
        if not sent and (b'[y/N]' in out or b'[Y/n]' in out):
            os.write(fd, answer + b'\n')
            sent = True
    else:
        wpid, st = os.waitpid(pid, os.WNOHANG)
        if wpid == pid:
            status = st
            break
if status is None:
    try:
        os.kill(pid, 9)
    except OSError:
        pass
    try:
        wpid, status = os.waitpid(pid, 0)
    except OSError:
        status = 1
try:
    while True:
        chunk = os.read(fd, 4096)
        if not chunk:
            break
        out += chunk
except OSError:
    pass
sys.stdout.buffer.write(out)
if os.WIFEXITED(status):
    sys.exit(os.WEXITSTATUS(status))
sys.exit(1)
`
	run := exec.Command(py, "-c", script, cmdLine, answer)
	run.Env = env
	out, err := run.CombinedOutput()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("python pty: %v\n%s", err, out)
		}
	}
	return string(out), code
}

func TestLinuxR1ExistingFileIgnoresUnwritableFolderAndChecksFileFS(t *testing.T) {
	runner := "sh"
	if _, err := exec.LookPath("dash"); err == nil {
		runner = "dash"
	}
	t.Run("existing symlinked profile with unwritable dotfiles folder succeeds", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can write to read-only folders")
		}
		root, home, installDir, _ := setupRoot(t, nil, ".bashrc")
		dotfiles := filepath.Join(root, "dotfiles")
		if err := os.MkdirAll(dotfiles, 0o755); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(dotfiles, "bashrc")
		writeFile(t, target, []byte("export KEEP=1\n"))
		if err := os.Chmod(target, 0o600); err != nil {
			t.Fatal(err)
		}
		profile := filepath.Join(home, ".bashrc")
		if err := os.Symlink(target, profile); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dotfiles, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dotfiles, 0o755) })
		env := linuxEnv(home, baseOverrides(home, installDir, "bash", "yes"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install blocked by unwritable parent folder of existing file: %d\n%s", code, out)
		}
		if info, err := os.Lstat(profile); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("symlink not preserved: %v", err)
		}
		got := readFile(t, target)
		if !strings.Contains(string(got), "# >>> trama completion >>>") {
			t.Errorf("existing file did not receive block:\n%s", got)
		}
		info, err := os.Stat(target)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("permissions changed: %o", info.Mode().Perm())
		}
	})

	t.Run("read-only filesystem detected on existing profile file itself", func(t *testing.T) {
		original := []byte("export KEEP=1\n")
		root, home, installDir, profile := setupRoot(t, original, ".bashrc")
		fakeBin := filepath.Join(t.TempDir(), "bin")
		if err := os.MkdirAll(fakeBin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeTool(t, fakeBin, "findmnt", fmt.Sprintf(`#!/bin/sh
last=''
for arg in "$@"; do last="$arg"; done
if [ "$last" = %q ]; then echo ro; else echo rw; fi
`, profile))
		over := baseOverrides(home, installDir, "bash", "yes")
		over["PATH"] = fakeBin + ":/usr/local/bin:/usr/bin:/bin"
		before := snapshotRoot(t, root)
		env := linuxEnv(home, over)
		out, code := runInstaller(t, runner, env)
		if code == 0 {
			t.Fatalf("expected read-only-file block, output:\n%s", out)
		}
		assertBlockedLinux(t, out, root, before)
		if !strings.Contains(out, "mounted read-only") {
			t.Errorf("missing read-only filesystem explanation:\n%s", out)
		}
		if !hasOutputLine(out, `eval "$(trama config :completion bash)"`) {
			t.Errorf("missing separate manual line:\n%s", out)
		}
	})
}

func TestLinuxR1NixOSDoesNotBlockNormalEditableProfiles(t *testing.T) {
	text := string(readFile(t, testInstall))
	if strings.Contains(text, "/etc/NIXOS") || strings.Contains(text, "/run/current-system") {
		t.Errorf("install.sh still blocks based on the system being NixOS")
	}
	if !strings.Contains(text, "/nix/store") {
		t.Errorf("install.sh no longer detects /nix/store managed symlink")
	}
}

func TestLinuxR1NoexecSuggestionForDefaultDir(t *testing.T) {
	runner := "sh"
	if _, err := exec.LookPath("dash"); err == nil {
		runner = "dash"
	}
	root, home, _, _ := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
	defaultDir := filepath.Join(home, ".local", "bin")
	fakeBin := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFakeTool(t, fakeBin, "chmod", "#!/bin/sh\nexit 0\n")
	over := baseOverrides(home, defaultDir, "bash", "yes")
	over["PATH"] = fakeBin + ":/usr/local/bin:/usr/bin:/bin"
	before := snapshotRoot(t, root)
	env := linuxEnv(home, over)
	out, code := runInstaller(t, runner, env)
	if code == 0 {
		t.Fatalf("expected noexec failure, output:\n%s", out)
	}
	assertBlockedLinux(t, out, root, before)
	prefix := "curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | TRAMA_INSTALL_DIR=\""
	commandLine := ""
	for _, line := range outputLines(out) {
		if strings.HasPrefix(line, prefix) {
			commandLine = line
			break
		}
	}
	if commandLine == "" {
		t.Fatalf("no curl | sh command on its own line:\n%s", out)
	}
	suggested := strings.TrimPrefix(commandLine, prefix)
	if !strings.HasSuffix(suggested, "\" sh") {
		t.Fatalf("unexpected command line: %q", commandLine)
	}
	suggested = strings.TrimSuffix(suggested, "\" sh")
	if suggested == defaultDir || suggested == filepath.Join(home, ".local", "bin") {
		t.Errorf("suggested directory %q is the blocked default %q", suggested, defaultDir)
	}
	if !filepath.IsAbs(suggested) {
		t.Errorf("suggested directory is not an absolute path: %q", suggested)
	}
	if !strings.Contains(out, "PATH") || !strings.Contains(out, "allows execution") {
		t.Errorf("suggestion does not mention execution and PATH:\n%s", out)
	}
	if strings.Contains(out, "sh install.sh") {
		t.Errorf("command requires a local install.sh:\n%s", out)
	}
}

func TestLinuxR1ZDOTDIRFromZshenvOrZsh(t *testing.T) {
	runner := "sh"
	if _, err := exec.LookPath("dash"); err == nil {
		runner = "dash"
	}
	t.Run("uses ZDOTDIR printed by zsh", func(t *testing.T) {
		root, home, installDir, _ := setupRoot(t, nil, ".zshrc")
		homeProfile := filepath.Join(home, ".zshrc")
		writeFile(t, homeProfile, []byte("# home\n"))
		zdot := filepath.Join(home, ".config", "zsh")
		targetProfile := filepath.Join(zdot, ".zshrc")
		writeFile(t, targetProfile, []byte("# zdot\n"))
		fakeBin := filepath.Join(t.TempDir(), "bin")
		if err := os.MkdirAll(fakeBin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeTool(t, fakeBin, "zsh", "#!/bin/sh\nprintf '__TRAMA_ZDOTDIR__%s__END__\\n' \"$FAKE_ZDOTDIR\"\n")
		over := baseOverrides(home, installDir, "zsh", "yes")
		over["PATH"] = fakeBin + ":/usr/local/bin:/usr/bin:/bin"
		over["FAKE_ZDOTDIR"] = zdot
		env := linuxEnv(home, over)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		if got := readFile(t, targetProfile); !strings.Contains(string(got), "# >>> trama completion >>>") {
			t.Errorf("ZDOTDIR profile did not receive block:\n%s", got)
		}
		if got := readFile(t, homeProfile); string(got) != "# home\n" {
			t.Errorf("HOME .zshrc changed:\n%s", got)
		}
		_ = root
	})

	t.Run("real zsh reads non-exported ZDOTDIR from .zshenv", func(t *testing.T) {
		if _, err := exec.LookPath("zsh"); err != nil {
			t.Skip("zsh not installed")
		}
		_, home, installDir, _ := setupRoot(t, nil, ".zshrc")
		homeProfile := filepath.Join(home, ".zshrc")
		writeFile(t, homeProfile, []byte("# home\n"))
		writeFile(t, filepath.Join(home, ".zshenv"), []byte("ZDOTDIR=$HOME/.config/zsh\n"))
		zdot := filepath.Join(home, ".config", "zsh")
		targetProfile := filepath.Join(zdot, ".zshrc")
		writeFile(t, targetProfile, []byte("# zdot\n"))
		env := linuxEnv(home, baseOverrides(home, installDir, "zsh", "yes"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		if got := readFile(t, targetProfile); !strings.Contains(string(got), "# >>> trama completion >>>") {
			t.Errorf("ZDOTDIR from .zshenv did not get block:\n%s", got)
		}
		if got := readFile(t, homeProfile); string(got) != "# home\n" {
			t.Errorf("HOME .zshrc changed despite .zshenv ZDOTDIR:\n%s", got)
		}
	})
}

func TestLinuxR1WriteFailureSafety(t *testing.T) {
	runner := "sh"
	if _, err := exec.LookPath("dash"); err == nil {
		runner = "dash"
	}
	realCp, err := exec.LookPath("cp")
	if err != nil {
		t.Fatal(err)
	}
	realCat, err := exec.LookPath("cat")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("backup failure prevents writing the profile", func(t *testing.T) {
		original := []byte("export KEEP=1\n")
		_, home, installDir, profile := setupRoot(t, original, ".bashrc")
		fakeBin := filepath.Join(t.TempDir(), "bin")
		if err := os.MkdirAll(fakeBin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeTool(t, fakeBin, "cp", fmt.Sprintf(`#!/bin/sh
for arg in "$@"; do
  case "$arg" in *trama-profile-*) echo "simulated backup failure" >&2; exit 1;; esac
done
exec %s "$@"
`, realCp))
		over := baseOverrides(home, installDir, "bash", "yes")
		over["PATH"] = fakeBin + ":/usr/local/bin:/usr/bin:/bin"
		env := linuxEnv(home, over)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		if !fileExists(filepath.Join(installDir, "trama")) {
			t.Errorf("binary not installed")
		}
		if got := readFile(t, profile); !bytes.Equal(got, original) {
			t.Errorf("profile was modified despite backup failure:\n%q", got)
		}
		if !strings.Contains(out, "could not back up") || !strings.Contains(out, "profile was not changed") {
			t.Errorf("missing honest backup failure warning:\n%s", out)
		}
	})

	t.Run("write and restore failure keeps backup and does not claim restoration", func(t *testing.T) {
		original := []byte("export KEEP=1\n")
		root, home, installDir, profile := setupRoot(t, original, ".bashrc")
		tmpDir := filepath.Join(root, "tmp")
		if err := os.MkdirAll(tmpDir, 0o755); err != nil {
			t.Fatal(err)
		}
		fakeBin := filepath.Join(t.TempDir(), "bin")
		if err := os.MkdirAll(fakeBin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeTool(t, fakeBin, "cat", fmt.Sprintf(`#!/bin/sh
case "$1" in
  *trama-profile-new-*) echo "simulated write failure" >&2; exit 1;;
  *trama-profile-block-*) exec %s "$@";;
  *trama-profile-*) echo "simulated restore failure" >&2; exit 1;;
  *) exec %s "$@";;
esac
`, realCat, realCat))
		over := baseOverrides(home, installDir, "bash", "yes")
		over["PATH"] = fakeBin + ":/usr/local/bin:/usr/bin:/bin"
		over["TMPDIR"] = tmpDir
		env := linuxEnv(home, over)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		if strings.Contains(out, "the profile was restored") {
			t.Errorf("message falsely claims restoration:\n%s", out)
		}
		if !strings.Contains(out, "NOT restored") {
			t.Errorf("missing explicit not-restored warning:\n%s", out)
		}
		entries, err := os.ReadDir(tmpDir)
		if err != nil {
			t.Fatal(err)
		}
		backupPath := ""
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, "trama-profile-") && !strings.Contains(name, "-new-") && !strings.Contains(name, "-block-") {
				backupPath = filepath.Join(tmpDir, name)
				break
			}
		}
		if backupPath == "" {
			t.Fatalf("backup file was not kept in %s; output:\n%s", tmpDir, out)
		}
		if got := readFile(t, backupPath); !bytes.Equal(got, original) {
			t.Errorf("kept backup = %q, want %q", got, original)
		}
		if !strings.Contains(out, backupPath) {
			t.Errorf("output does not show backup path %s:\n%s", backupPath, out)
		}
		_ = profile
	})
}

func TestLinuxEndToEndNewShellCompletion(t *testing.T) {
	runner := "sh"
	if _, err := exec.LookPath("dash"); err == nil {
		runner = "dash"
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not installed")
	}
	t.Run("bash new shell loads generated profile", func(t *testing.T) {
		_, home, installDir, _ := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
		out, code := runInstaller(t, runner, linuxEnv(home, baseOverrides(home, installDir, "bash", "yes")))
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		script := `
set +e
COMP_LINE='trama loom '
COMP_POINT=${#COMP_LINE}
COMP_WORDS=(trama loom '')
COMP_CWORD=2
COMPREPLY=()
_trama_complete
printf '%s\n' "${COMPREPLY[@]}"
`
		cmd := exec.Command("bash", "--noprofile", "--rcfile", filepath.Join(home, ".bashrc"), "-i", "-c", script)
		cmd.Env = linuxEnv(home, map[string]string{"HOME": home, "PATH": installDir + ":/usr/local/bin:/usr/bin:/bin", "TERM": "dumb", "TRAMA_LANG": "en"})
		outBytes, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("new bash shell failed: %v\n%s", err, outBytes)
		}
		text := string(outBytes)
		for _, want := range []string{":pull", ":push", ":relocate"} {
			if !strings.Contains(text, want) {
				t.Errorf("new bash shell completion missing %s:\n%s", want, text)
			}
		}
	})
	t.Run("zsh without compinit loads compinit and completion", func(t *testing.T) {
		if _, err := exec.LookPath("zsh"); err != nil {
			t.Skip("zsh not installed")
		}
		_, home, installDir, profile := setupRoot(t, []byte("export KEEP=1\n"), ".zshrc")
		out, code := runInstaller(t, runner, linuxEnv(home, baseOverrides(home, installDir, "zsh", "yes")))
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		script := `
print -r -- "COMPDEF=$(whence -w compdef 2>/dev/null)"
whence -w _trama_complete
`
		cmd := exec.Command("zsh", "-i", "-c", script)
		cmd.Env = linuxEnv(home, map[string]string{"HOME": home, "PATH": installDir + ":/usr/local/bin:/usr/bin:/bin", "TERM": "dumb", "TRAMA_LANG": "en"})
		outBytes, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("new zsh shell failed: %v\n%s", err, outBytes)
		}
		text := string(outBytes)
		if !strings.Contains(text, "COMPDEF=") || !strings.Contains(text, "function") {
			t.Errorf("zsh compinit/compdef not loaded:\n%s", text)
		}
		if !strings.Contains(text, "_trama_complete") {
			t.Errorf("zsh completion function missing:\n%s", text)
		}
		_ = profile
	})
	t.Run("zsh with compdef does not call compinit again", func(t *testing.T) {
		if _, err := exec.LookPath("zsh"); err != nil {
			t.Skip("zsh not installed")
		}
		original := []byte("compinit() { print -r -- COMPINIT-CALLED; }\ncompdef() { :; }\n")
		_, home, installDir, profile := setupRoot(t, original, ".zshrc")
		out, code := runInstaller(t, runner, linuxEnv(home, baseOverrides(home, installDir, "zsh", "yes")))
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		cmd := exec.Command("zsh", "-i", "-c", "print -r -- LOADED")
		cmd.Env = linuxEnv(home, map[string]string{"HOME": home, "PATH": installDir + ":/usr/local/bin:/usr/bin:/bin", "TERM": "dumb", "TRAMA_LANG": "en"})
		outBytes, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("zsh failed: %v\n%s", err, outBytes)
		}
		if strings.Contains(string(outBytes), "COMPINIT-CALLED") {
			t.Errorf("zsh block called compinit despite compdef existing:\n%s", outBytes)
		}
		_ = profile
	})
	t.Run("fish new shell completion", func(t *testing.T) {
		if _, err := exec.LookPath("fish"); err != nil {
			t.Skip("fish not installed")
		}
		_, home, installDir, _ := setupRoot(t, nil, filepath.Join(".config", "fish", "conf.d", "trama.fish"))
		out, code := runInstaller(t, runner, linuxEnv(home, baseOverrides(home, installDir, "fish", "yes")))
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		cmd := exec.Command("fish", "-i", "-c", "complete -C 'trama loom '")
		cmd.Env = linuxEnv(home, map[string]string{"HOME": home, "PATH": installDir + ":/usr/local/bin:/usr/bin:/bin", "TERM": "dumb", "TRAMA_LANG": "en"})
		outBytes, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("fish failed: %v\n%s", err, outBytes)
		}
		text := string(outBytes)
		for _, want := range []string{":pull", ":push", ":relocate"} {
			if !strings.Contains(text, want) {
				t.Errorf("fish completion missing %s:\n%s", want, text)
			}
		}
	})
}
