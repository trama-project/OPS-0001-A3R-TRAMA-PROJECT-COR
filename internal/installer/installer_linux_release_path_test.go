//go:build linux

package installer

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func linuxRunner(t *testing.T) string {
	t.Helper()
	runner := "sh"
	if _, err := exec.LookPath("dash"); err == nil {
		runner = "dash"
	}
	return runner
}

func writeFakeCurl(t *testing.T, bin string) string {
	t.Helper()
	script := `#!/bin/sh
out=''
url=''
while [ $# -gt 0 ]; do
  case "$1" in
    -o) shift; out="$1" ;;
    -*) ;;
    *) url="$1" ;;
  esac
  shift
done
printf '%s\n' "$url" >> "$TRAMA_TEST_CURL_LOG"
if [ "${TRAMA_TEST_CURL_FAIL:-0}" = "1" ]; then
  printf 'curl: (22) simulated failure\n' >&2
  exit 22
fi
name="${url##*/}"
cp "$TRAMA_TEST_DIST/$name" "$out"
`
	writeFakeTool(t, bin, "curl", script)
	return bin
}

func curlEnv(t *testing.T, root, home, installDir, shellName string, overrides map[string]string) []string {
	t.Helper()
	fakeBin := filepath.Join(t.TempDir(), "bin")
	writeFakeCurl(t, fakeBin)
	log := filepath.Join(filepath.Dir(fakeBin), "curl.log")
	env := map[string]string{
		"HOME":                home,
		"SHELL":               "/bin/" + shellName,
		"TRAMA_INSTALL_DIR":   installDir,
		"TRAMA_COMPLETION":    "no",
		"TRAMA_TEST_DIST":     testDistDir,
		"TRAMA_TEST_CURL_LOG": log,
		"PATH":                fakeBin + ":/usr/local/bin:/usr/bin:/bin",
	}
	for key, value := range overrides {
		if value == "\x00" {
			delete(env, key)
			continue
		}
		env[key] = value
	}
	return linuxEnv(home, env)
}

func readCurlLog(t *testing.T, env []string) []string {
	t.Helper()
	log := ""
	for _, entry := range env {
		if strings.HasPrefix(entry, "TRAMA_TEST_CURL_LOG=") {
			log = strings.TrimPrefix(entry, "TRAMA_TEST_CURL_LOG=")
		}
	}
	data, err := os.ReadFile(log)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func assertNoInstalledBinary(t *testing.T, installDir string) {
	t.Helper()
	if fileExists(filepath.Join(installDir, "trama")) {
		t.Errorf("binary was installed at %s", installDir)
	}
}

func TestLinuxVersionPinsValidationAndResolution(t *testing.T) {
	runner := linuxRunner(t)
	t.Run("invalid values change nothing", func(t *testing.T) {
		cases := []struct {
			name      string
			overrides map[string]string
			want      string
		}{
			{"double v", map[string]string{"TRAMA_VERSION": "vv1.7.0"}, "TRAMA_VERSION"},
			{"short version", map[string]string{"TRAMA_VERSION": "1.7"}, "TRAMA_VERSION"},
			{"bad suffix", map[string]string{"TRAMA_VERSION": "1.7.0-"}, "TRAMA_VERSION"},
			{"bad suffix char", map[string]string{"TRAMA_VERSION": "1.7.0-rc_1"}, "TRAMA_VERSION"},
			{"four parts", map[string]string{"TRAMA_VERSION": "1.7.0.1"}, "TRAMA_VERSION"},
			{"bad word", map[string]string{"TRAMA_VERSION": "latestx"}, "TRAMA_VERSION"},
			{"bad family", map[string]string{"TRAMA_FAMILY": "quantum"}, "TRAMA_FAMILY"},
			{"unknown type", map[string]string{"TRAMA_FORMATS": "unknown=1"}, "TRAMA_FORMATS"},
			{"bad version text", map[string]string{"TRAMA_FORMATS": "loom=abc"}, "TRAMA_FORMATS"},
			{"empty version", map[string]string{"TRAMA_FORMATS": "loom="}, "TRAMA_FORMATS"},
			{"zero version", map[string]string{"TRAMA_FORMATS": "loom=0"}, "TRAMA_FORMATS"},
			{"zero legacy version", map[string]string{"TRAMA_FORMATS": "loom=-0"}, "TRAMA_FORMATS"},
			{"empty named version", map[string]string{"TRAMA_FORMATS": "loom=cherenkov-"}, "TRAMA_FORMATS"},
			{"unknown named family", map[string]string{"TRAMA_FORMATS": "loom=foo-1"}, "TRAMA_FORMATS"},
			{"conflicting values", map[string]string{"TRAMA_FORMATS": "loom=1,loom=2"}, "TRAMA_FORMATS"},
			{"conflicting families", map[string]string{"TRAMA_FORMATS": "loom=cherenkov-1,mcp=legacy-1"}, "TRAMA_FORMATS"},
			{"family mismatch in pin", map[string]string{"TRAMA_FAMILY": "cherenkov", "TRAMA_FORMATS": "mcp=-1"}, "TRAMA_FORMATS"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				root, home, installDir, _ := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
				env := curlEnv(t, root, home, installDir, "bash", tc.overrides)
				before := snapshotRoot(t, root)
				out, code := runInstaller(t, runner, env)
				if code == 0 {
					t.Fatalf("expected failure, output:\n%s", out)
				}
				if !strings.Contains(out, "trama install:") || !strings.Contains(out, tc.want) {
					t.Errorf("error should name %s:\n%s", tc.want, out)
				}
				if len(readCurlLog(t, env)) != 0 {
					t.Errorf("invalid value attempted a download: %v", readCurlLog(t, env))
				}
				assertNoInstalledBinary(t, installDir)
				if !sameSnapshot(before, snapshotRoot(t, root)) {
					t.Errorf("invalid value changed files")
				}
			})
		}
	})

	t.Run("version with and without v uses one v", func(t *testing.T) {
		for _, raw := range []string{"1.7.0", "v1.7.0", "  V1.7.0  "} {
			t.Run(strings.TrimSpace(raw), func(t *testing.T) {
				root, home, installDir, _ := setupRoot(t, nil, ".bashrc")
				env := curlEnv(t, root, home, installDir, "bash", map[string]string{"TRAMA_VERSION": raw})
				out, code := runInstaller(t, runner, env)
				if code != 0 {
					t.Fatalf("install failed: %d\n%s", code, out)
				}
				urls := readCurlLog(t, env)
				if len(urls) != 2 {
					t.Fatalf("curl calls = %d, want 2: %v", len(urls), urls)
				}
				wantBase := "https://github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/releases/download/v1.7.0/"
				for _, url := range urls {
					if !strings.HasPrefix(url, wantBase) {
						t.Errorf("URL = %q, want prefix %q", url, wantBase)
					}
					if strings.Contains(url, "/vv") {
						t.Errorf("URL has double v: %q", url)
					}
				}
				if !fileExists(filepath.Join(installDir, "trama")) {
					t.Errorf("binary not installed")
				}
			})
		}
	})

	t.Run("latest uses latest download", func(t *testing.T) {
		for _, raw := range []string{"", "latest", "  Latest  "} {
			t.Run("value "+raw, func(t *testing.T) {
				root, home, installDir, _ := setupRoot(t, nil, ".bashrc")
				over := map[string]string{}
				if raw == "" {
					over["TRAMA_VERSION"] = "\x00"
				} else {
					over["TRAMA_VERSION"] = raw
				}
				env := curlEnv(t, root, home, installDir, "bash", over)
				out, code := runInstaller(t, runner, env)
				if code != 0 {
					t.Fatalf("install failed: %d\n%s", code, out)
				}
				urls := readCurlLog(t, env)
				wantBase := "https://github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/releases/latest/download/"
				for _, url := range urls {
					if !strings.HasPrefix(url, wantBase) {
						t.Errorf("URL = %q, want prefix %q", url, wantBase)
					}
				}
			})
		}
	})

	t.Run("version only accepts versions outside the table", func(t *testing.T) {
		root, home, installDir, _ := setupRoot(t, nil, ".bashrc")
		env := curlEnv(t, root, home, installDir, "bash", map[string]string{"TRAMA_VERSION": "1.9.9-rc.1"})
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		urls := readCurlLog(t, env)
		wantBase := "https://github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/releases/download/v1.9.9-rc.1/"
		if len(urls) == 0 || !strings.HasPrefix(urls[0], wantBase) {
			t.Errorf("urls = %v, want prefix %q", urls, wantBase)
		}
	})

	t.Run("download failure names pinned version and changes nothing", func(t *testing.T) {
		root, home, installDir, _ := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
		env := curlEnv(t, root, home, installDir, "bash", map[string]string{
			"TRAMA_VERSION":        "1.7.0",
			"TRAMA_TEST_CURL_FAIL": "1",
		})
		before := snapshotRoot(t, root)
		out, code := runInstaller(t, runner, env)
		if code == 0 {
			t.Fatalf("download failure succeeded:\n%s", out)
		}
		if !strings.Contains(out, "1.7.0") || !strings.Contains(out, "nothing was installed") {
			t.Errorf("download failure message should name version and say nothing was installed:\n%s", out)
		}
		if !strings.Contains(out, "could not download Trama 1.7.0") || !strings.Contains(out, "nothing was installed or changed.") {
			t.Errorf("download failure message should keep version and unchanged wording:\n%s", out)
		}
		failedURL := "https://github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/releases/download/v1.7.0/" + testBinName
		if !strings.Contains(out, failedURL) {
			t.Errorf("download failure message should name failed URL %q:\n%s", failedURL, out)
		}
		if !strings.Contains(out, "curl: (22) simulated failure") {
			t.Errorf("download failure should show curl stderr:\n%s", out)
		}
		assertNoInstalledBinary(t, installDir)
		if !sameSnapshot(before, snapshotRoot(t, root)) {
			t.Errorf("download failure changed files")
		}
	})

	t.Run("download failure shows curl stderr and URL for latest", func(t *testing.T) {
		root, home, installDir, _ := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
		base := "https://downloads.invalid/trama"
		env := curlEnv(t, root, home, installDir, "bash", map[string]string{
			"TRAMA_DOWNLOAD_BASE":  base,
			"TRAMA_TEST_CURL_FAIL": "1",
		})
		out, code := runInstaller(t, runner, env)
		if code == 0 {
			t.Fatalf("download failure succeeded:\n%s", out)
		}
		failedURL := base + "/" + testBinName
		for _, want := range []string{"could not download Trama latest", "nothing was installed or changed.", failedURL, "curl: (22) simulated failure"} {
			if !strings.Contains(out, want) {
				t.Errorf("download failure output missing %q:\n%s", want, out)
			}
		}
		assertNoInstalledBinary(t, installDir)
	})

	t.Run("download failure shows cp stderr and URL for local folder", func(t *testing.T) {
		_, home, installDir, _ := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
		localBase := t.TempDir()
		fakeBin := filepath.Join(t.TempDir(), "bin")
		writeFakeTool(t, fakeBin, "cp", "#!/bin/sh\necho 'cp: simulated failure' >&2\nexit 1\n")
		env := linuxEnv(home, map[string]string{
			"HOME":                home,
			"SHELL":               "/bin/bash",
			"TRAMA_INSTALL_DIR":   installDir,
			"TRAMA_COMPLETION":    "no",
			"TRAMA_DOWNLOAD_BASE": localBase,
			"PATH":                fakeBin + ":/usr/local/bin:/usr/bin:/bin",
		})
		out, code := runInstaller(t, runner, env)
		if code == 0 {
			t.Fatalf("download failure succeeded:\n%s", out)
		}
		failedURL := localBase + "/" + testBinName
		for _, want := range []string{"could not download Trama latest", "nothing was installed or changed.", failedURL, "cp: simulated failure"} {
			if !strings.Contains(out, want) {
				t.Errorf("download failure output missing %q:\n%s", want, out)
			}
		}
		assertNoInstalledBinary(t, installDir)
	})

	resolutionCases := []struct {
		name      string
		overrides map[string]string
		want      string
	}{
		{"family cherenkov", map[string]string{"TRAMA_FAMILY": "cherenkov"}, "2.0.0"},
		{"family legacy case insensitive", map[string]string{"TRAMA_FAMILY": "LeGaCy"}, "1.7.0"},
		{"loom 2 any family", map[string]string{"TRAMA_FORMATS": "loom=2"}, "1.7.0"},
		{"loom 1 any family", map[string]string{"TRAMA_FORMATS": "loom=1"}, "2.0.0"},
		{"mcp 2", map[string]string{"TRAMA_FORMATS": "mcp=2"}, "1.7.0"},
		{"legacy dash pin", map[string]string{"TRAMA_FORMATS": "loom=-2"}, "1.7.0"},
		{"legacy named pin", map[string]string{"TRAMA_FORMATS": "loom=legacy-2"}, "1.7.0"},
		{"cherenkov named pin", map[string]string{"TRAMA_FORMATS": "loom=cherenkov-1"}, "2.0.0"},
		{"family and format narrow", map[string]string{"TRAMA_FAMILY": "legacy", "TRAMA_FORMATS": "loom=1"}, "1.2.1"},
		{"trailing comma ignored", map[string]string{"TRAMA_FORMATS": "loom=2,"}, "1.7.0"},
		{"repeated same value allowed", map[string]string{"TRAMA_FORMATS": "loom=2,loom=2"}, "1.7.0"},
		{"spaces around entries", map[string]string{"TRAMA_FORMATS": " loom = 2 , mcp = 2 "}, "1.7.0"},
		{"version and family agree", map[string]string{"TRAMA_VERSION": "v1.7.0", "TRAMA_FAMILY": "legacy"}, "1.7.0"},
		{"version and format agree", map[string]string{"TRAMA_VERSION": "1.7.0", "TRAMA_FORMATS": "loom=2"}, "1.7.0"},
		{"version and cherenkov agree", map[string]string{"TRAMA_VERSION": "2.0.0", "TRAMA_FAMILY": "cherenkov"}, "2.0.0"},
	}
	for _, tc := range resolutionCases {
		t.Run("resolves "+tc.name, func(t *testing.T) {
			root, home, installDir, _ := setupRoot(t, nil, ".bashrc")
			env := curlEnv(t, root, home, installDir, "bash", tc.overrides)
			out, code := runInstaller(t, runner, env)
			if code != 0 {
				t.Fatalf("install failed: %d\n%s", code, out)
			}
			wantBase := "https://github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/releases/download/v" + tc.want + "/"
			urls := readCurlLog(t, env)
			if len(urls) == 0 || !strings.HasPrefix(urls[0], wantBase) {
				t.Errorf("urls = %v, want prefix %q", urls, wantBase)
			}
			if !strings.Contains(out, tc.want) || !strings.Contains(out, "family") {
				t.Errorf("output should announce selected version and formats:\n%s", out)
			}
			if !fileExists(filepath.Join(installDir, "trama")) {
				t.Errorf("binary not installed")
			}
		})
	}

	t.Run("all seven format types are accepted", func(t *testing.T) {
		for _, kind := range []string{"loom", "knowledge", "mcp", "pointer", "state", "ledger", "config"} {
			t.Run(kind, func(t *testing.T) {
				root, home, installDir, _ := setupRoot(t, nil, ".bashrc")
				env := curlEnv(t, root, home, installDir, "bash", map[string]string{"TRAMA_FORMATS": kind + "=1"})
				out, code := runInstaller(t, runner, env)
				if code != 0 {
					t.Fatalf("install failed: %d\n%s", code, out)
				}
				urls := readCurlLog(t, env)
				if len(urls) == 0 || !strings.Contains(urls[0], "/releases/download/v2.0.0/") {
					t.Errorf("%s=1 urls = %v, want v2.0.0", kind, urls)
				}
			})
		}
	})

	impossibleCases := []struct {
		name      string
		overrides map[string]string
		wantParts []string
	}{
		{"family and format conflict", map[string]string{"TRAMA_FAMILY": "cherenkov", "TRAMA_FORMATS": "loom=2"}, []string{"cherenkov", "loom=2", "nothing was installed"}},
		{"no release writes ledger 2", map[string]string{"TRAMA_FORMATS": "ledger=2"}, []string{"ledger=2", "nothing was installed"}},
		{"legacy pointer 2 impossible", map[string]string{"TRAMA_FAMILY": "legacy", "TRAMA_FORMATS": "pointer=2"}, []string{"legacy", "pointer=2", "nothing was installed"}},
		{"version conflicts with family", map[string]string{"TRAMA_VERSION": "1.7.0", "TRAMA_FAMILY": "cherenkov"}, []string{"1.7.0", "legacy", "loom 2", "nothing was installed"}},
		{"version conflicts with formats", map[string]string{"TRAMA_VERSION": "2.0.0", "TRAMA_FORMATS": "loom=2"}, []string{"2.0.0", "cherenkov", "loom 1", "nothing was installed"}},
		{"version not in table with pins", map[string]string{"TRAMA_VERSION": "1.9.9", "TRAMA_FAMILY": "cherenkov"}, []string{"1.9.9", "release table", "nothing was installed"}},
		{"version suffix not in table with pins", map[string]string{"TRAMA_VERSION": "2.0.0-rc.1", "TRAMA_FAMILY": "cherenkov"}, []string{"2.0.0-rc.1", "release table", "nothing was installed"}},
	}
	for _, tc := range impossibleCases {
		t.Run("impossible "+tc.name, func(t *testing.T) {
			root, home, installDir, _ := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
			env := curlEnv(t, root, home, installDir, "bash", tc.overrides)
			before := snapshotRoot(t, root)
			out, code := runInstaller(t, runner, env)
			if code == 0 {
				t.Fatalf("impossible pin succeeded:\n%s", out)
			}
			for _, part := range tc.wantParts {
				if !strings.Contains(out, part) {
					t.Errorf("output missing %q:\n%s", part, out)
				}
			}
			if len(readCurlLog(t, env)) != 0 {
				t.Errorf("impossible pin attempted a download")
			}
			assertNoInstalledBinary(t, installDir)
			if !sameSnapshot(before, snapshotRoot(t, root)) {
				t.Errorf("impossible pin changed files")
			}
		})
	}

	t.Run("resolved old version skips completion", func(t *testing.T) {
		_, home, installDir, profile := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
		env := curlEnv(t, "", home, installDir, "bash", map[string]string{
			"TRAMA_FAMILY":     "legacy",
			"TRAMA_FORMATS":    "loom=1",
			"TRAMA_COMPLETION": "yes",
		})
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		if strings.Contains(out, "Tab completion") || strings.Contains(out, "completion block") {
			t.Errorf("old resolved version offered completion:\n%s", out)
		}
		if got := readFile(t, profile); !bytes.Equal(got, []byte("export KEEP=1\n")) {
			t.Errorf("old resolved version changed profile:\n%s", got)
		}
	})

	t.Run("resolved new version offers completion", func(t *testing.T) {
		_, home, installDir, profile := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
		env := curlEnv(t, "", home, installDir, "bash", map[string]string{
			"TRAMA_FAMILY":     "cherenkov",
			"TRAMA_COMPLETION": "yes",
		})
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		if got := readFile(t, profile); !strings.Contains(string(got), "# >>> trama completion >>>") {
			t.Errorf("resolved new version did not enable completion:\n%s", got)
		}
	})
}

func defaultDirEnv(home, shellName, completion string) map[string]string {
	env := map[string]string{
		"HOME":                home,
		"SHELL":               "/bin/" + shellName,
		"TRAMA_DOWNLOAD_BASE": testDistDir,
	}
	if completion != "" {
		env["TRAMA_COMPLETION"] = completion
	}
	return env
}

func TestLinuxDefaultPathBlock(t *testing.T) {
	runner := linuxRunner(t)
	t.Run("bash adds path block once and source works", func(t *testing.T) {
		_, home, _, profile := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
		env := linuxEnv(home, defaultDirEnv(home, "bash", "no"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		bin := filepath.Join(home, ".local", "bin", "trama")
		if !fileExists(bin) {
			t.Fatalf("binary not installed at %s", bin)
		}
		got := readFile(t, profile)
		if countBlockMarkers(got, "# >>> trama path >>>") != 1 || countBlockMarkers(got, "# <<< trama path <<<") != 1 {
			t.Fatalf("path block markers wrong:\n%s", got)
		}
		text := string(got)
		if !strings.Contains(text, "export PATH=\"$HOME/.local/bin:$PATH\"") {
			t.Errorf("missing path export line:\n%s", text)
		}
		if !strings.HasPrefix(text, "export KEEP=1\n") {
			t.Errorf("foreign content changed:\n%s", text)
		}
		if countBlockMarkers(got, "# >>> trama completion >>>") != 0 {
			t.Errorf("completion block added despite TRAMA_COMPLETION=no:\n%s", text)
		}
		wantSource := "source " + profile + " && which trama && trama --help"
		if !strings.Contains(out, wantSource) {
			t.Errorf("missing source command %q:\n%s", wantSource, out)
		}
		first := append([]byte(nil), got...)

		out, code = runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("second install failed: %d\n%s", code, out)
		}
		again := readFile(t, profile)
		if !bytes.Equal(first, again) {
			t.Errorf("second install changed path block:\nfirst:\n%s\nsecond:\n%s", first, again)
		}
		if countBlockMarkers(again, "# >>> trama path >>>") != 1 {
			t.Errorf("second install duplicated path block:\n%s", again)
		}

		cmd := exec.Command("bash", "--noprofile", "--norc", "-c", `source "$TRAMA_TEST_PROFILE" && which trama && trama --help`)
		cmd.Env = linuxEnv(home, map[string]string{
			"HOME":               home,
			"PATH":               "/usr/local/bin:/usr/bin:/bin",
			"TRAMA_TEST_PROFILE": profile,
			"TRAMA_LANG":         "en",
		})
		runOut, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("source/which test failed: %v\n%s", err, runOut)
		}
		if !strings.Contains(string(runOut), bin) {
			t.Errorf("which trama did not resolve %s:\n%s", bin, runOut)
		}
		if !strings.Contains(string(runOut), "Usage") && !strings.Contains(string(runOut), "trama") {
			t.Errorf("trama --help output missing:\n%s", runOut)
		}
	})

	t.Run("path block is independent of completion ask", func(t *testing.T) {
		_, home, _, profile := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
		env := linuxEnv(home, defaultDirEnv(home, "bash", "ask"))
		env = append(env, "CI=true")
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		got := readFile(t, profile)
		if countBlockMarkers(got, "# >>> trama path >>>") != 1 {
			t.Errorf("path block missing with ask/CI:\n%s", got)
		}
		if countBlockMarkers(got, "# >>> trama completion >>>") != 0 {
			t.Errorf("ask/CI should not add completion block:\n%s", got)
		}
	})

	t.Run("completion yes adds both blocks", func(t *testing.T) {
		_, home, _, profile := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
		env := linuxEnv(home, defaultDirEnv(home, "bash", "yes"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		got := readFile(t, profile)
		if countBlockMarkers(got, "# >>> trama completion >>>") != 1 || countBlockMarkers(got, "# >>> trama path >>>") != 1 {
			t.Errorf("both blocks should be present:\n%s", got)
		}
	})

	t.Run("manual active line prevents path block", func(t *testing.T) {
		manual := []byte("export KEEP=1\nexport PATH=\"$HOME/.local/bin:$PATH\"\n")
		_, home, _, profile := setupRoot(t, manual, ".bashrc")
		env := linuxEnv(home, defaultDirEnv(home, "bash", "no"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		if got := readFile(t, profile); !bytes.Equal(got, manual) {
			t.Errorf("manual PATH line profile changed:\n%s", got)
		}
		if !fileExists(filepath.Join(home, ".local", "bin", "trama")) {
			t.Errorf("binary not installed")
		}
	})

	t.Run("commented manual line does not prevent block", func(t *testing.T) {
		original := []byte("# export PATH=\"$HOME/.local/bin:$PATH\"\n")
		_, home, _, profile := setupRoot(t, original, ".bashrc")
		env := linuxEnv(home, defaultDirEnv(home, "bash", "no"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		got := readFile(t, profile)
		if countBlockMarkers(got, "# >>> trama path >>>") != 1 {
			t.Errorf("commented line should not prevent block:\n%s", got)
		}
	})

	t.Run("already in PATH does not edit profile", func(t *testing.T) {
		original := []byte("export KEEP=1\n")
		_, home, _, profile := setupRoot(t, original, ".bashrc")
		over := defaultDirEnv(home, "bash", "no")
		over["PATH"] = filepath.Join(home, ".local", "bin") + ":/usr/local/bin:/usr/bin:/bin"
		env := linuxEnv(home, over)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		if got := readFile(t, profile); !bytes.Equal(got, original) {
			t.Errorf("profile changed although already in PATH:\n%s", got)
		}
		if strings.Contains(out, "source "+profile) {
			t.Errorf("source command shown although already in PATH:\n%s", out)
		}
	})

	t.Run("zsh uses the same .zshrc as completion", func(t *testing.T) {
		_, home, _, _ := setupRoot(t, nil, ".zshrc")
		zdot := t.TempDir()
		over := defaultDirEnv(home, "zsh", "no")
		over["ZDOTDIR"] = zdot
		env := linuxEnv(home, over)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		zdotProfile := filepath.Join(zdot, ".zshrc")
		got := readFile(t, zdotProfile)
		if countBlockMarkers(got, "# >>> trama path >>>") != 1 {
			t.Errorf("ZDOTDIR .zshrc missing path block:\n%s", got)
		}
		if fileExists(filepath.Join(home, ".zshrc")) {
			t.Errorf("HOME .zshrc should not be created when ZDOTDIR is set")
		}
	})

	t.Run("bash writes path block through symlink preserving link", func(t *testing.T) {
		root, home, _, profile := setupRoot(t, nil, ".bashrc")
		dotfiles := filepath.Join(root, "dotfiles")
		if err := os.MkdirAll(dotfiles, 0o755); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(dotfiles, "bashrc")
		writeFile(t, target, []byte("export KEEP=1\n"))
		if err := os.Symlink(target, profile); err != nil {
			t.Fatal(err)
		}
		env := linuxEnv(home, defaultDirEnv(home, "bash", "no"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		info, err := os.Lstat(profile)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("path block replaced symlink with regular file")
		}
		got := readFile(t, target)
		if countBlockMarkers(got, "# >>> trama path >>>") != 1 {
			t.Errorf("symlink target missing path block:\n%s", got)
		}
	})

	t.Run("CRLF profile is preserved", func(t *testing.T) {
		original := []byte("export KEEP=1\r\n")
		_, home, _, profile := setupRoot(t, original, ".bashrc")
		env := linuxEnv(home, defaultDirEnv(home, "bash", "no"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		got := readFile(t, profile)
		if !bytes.HasPrefix(got, original) {
			t.Errorf("foreign CRLF content changed:\n%q", got)
		}
		if !bytes.Contains(got, []byte("\r\n# >>> trama path >>>\r\n")) {
			t.Errorf("path block did not use CRLF:\n%q", got)
		}
		if bytes.Contains(got, []byte("\n# >>> trama path >>>\n")) {
			t.Errorf("path block mixed line endings:\n%q", got)
		}
	})

	t.Run("fish uses trama-path.fish", func(t *testing.T) {
		_, home, _, _ := setupRoot(t, nil, ".bashrc")
		env := linuxEnv(home, defaultDirEnv(home, "fish", "no"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		pathFile := filepath.Join(home, ".config", "fish", "conf.d", "trama-path.fish")
		got := readFile(t, pathFile)
		if countBlockMarkers(got, "# >>> trama path >>>") != 1 || countBlockMarkers(got, "# <<< trama path <<<") != 1 {
			t.Fatalf("fish path markers wrong:\n%s", got)
		}
		if !strings.Contains(string(got), `set -gx PATH "$HOME/.local/bin" $PATH`) {
			t.Errorf("fish path block missing command:\n%s", got)
		}
	})

	t.Run("fish manual line in config.fish prevents path block", func(t *testing.T) {
		_, home, _, _ := setupRoot(t, nil, ".bashrc")
		configFile := filepath.Join(home, ".config", "fish", "config.fish")
		writeFile(t, configFile, []byte("fish_add_path ~/.local/bin\n"))
		env := linuxEnv(home, defaultDirEnv(home, "fish", "no"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		pathFile := filepath.Join(home, ".config", "fish", "conf.d", "trama-path.fish")
		if fileExists(pathFile) {
			t.Errorf("path file created despite manual fish line:\n%s", readFile(t, pathFile))
		}
	})

	t.Run("uninstall keeps path block and says so", func(t *testing.T) {
		_, home, _, profile := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
		env := linuxEnv(home, defaultDirEnv(home, "bash", "no"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		withBlock := readFile(t, profile)
		out, code = runInstaller(t, runner, env, "--uninstall")
		if code != 0 {
			t.Fatalf("uninstall failed: %d\n%s", code, out)
		}
		if fileExists(filepath.Join(home, ".local", "bin", "trama")) {
			t.Errorf("uninstall left binary")
		}
		if got := readFile(t, profile); !bytes.Equal(got, withBlock) {
			t.Errorf("uninstall removed or changed path block:\n%s", got)
		}
		if !strings.Contains(out, "Kept the trama PATH block") || !strings.Contains(out, profile) {
			t.Errorf("uninstall should say that the PATH block is kept:\n%s", out)
		}
	})

	t.Run("uninstall ignores pins", func(t *testing.T) {
		_, home, _, _ := setupRoot(t, []byte("export KEEP=1\n"), ".bashrc")
		env := linuxEnv(home, defaultDirEnv(home, "bash", "no"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		badOver := defaultDirEnv(home, "bash", "no")
		badOver["TRAMA_VERSION"] = "vvbad"
		badOver["TRAMA_FAMILY"] = "not-a-family"
		badOver["TRAMA_FORMATS"] = "not-a-type=1"
		out, code = runInstaller(t, runner, linuxEnv(home, badOver), "--uninstall")
		if code != 0 {
			t.Fatalf("uninstall failed with invalid pins: %d\n%s", code, out)
		}
		if fileExists(filepath.Join(home, ".local", "bin", "trama")) {
			t.Errorf("uninstall with invalid pins left binary")
		}
	})
}

func TestLinuxDefaultPathBlockWarningsDoNotBlock(t *testing.T) {
	runner := linuxRunner(t)
	realStat := "/usr/bin/stat"
	if p, err := exec.LookPath("stat"); err == nil {
		realStat = p
	}

	checkWarning := func(t *testing.T, out, root, home, installDir, profile string, before map[string]string, original []byte) {
		t.Helper()
		if !fileExists(filepath.Join(installDir, "trama")) && !fileExists(filepath.Join(home, ".local", "bin", "trama")) {
			t.Errorf("binary not installed despite PATH warning")
		}
		if got := readFile(t, profile); !bytes.Equal(got, original) {
			t.Errorf("profile changed although PATH block was not written:\n%s", got)
		}
		if !strings.Contains(out, "Warning:") || !strings.Contains(out, "export PATH=\"$HOME/.local/bin:$PATH\"") {
			t.Errorf("missing warning and manual PATH command:\n%s", out)
		}
	}

	t.Run("incomplete markers", func(t *testing.T) {
		original := []byte("# >>> trama path >>>\necho keep\n")
		root, home, _, profile := setupRoot(t, original, ".bashrc")
		env := linuxEnv(home, defaultDirEnv(home, "bash", "no"))
		before := snapshotRoot(t, root)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install blocked by incomplete path markers: %d\n%s", code, out)
		}
		if !strings.Contains(out, "incomplete Trama PATH block") {
			t.Errorf("missing incomplete warning:\n%s", out)
		}
		checkWarning(t, out, root, home, filepath.Join(home, ".local", "bin"), profile, before, original)
	})

	t.Run("profile not writable", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can write read-only files")
		}
		original := []byte("export KEEP=1\n")
		root, home, _, profile := setupRoot(t, original, ".bashrc")
		if err := os.Chmod(profile, 0o444); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(profile, 0o644) })
		env := linuxEnv(home, defaultDirEnv(home, "bash", "no"))
		before := snapshotRoot(t, root)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install blocked by unwritable profile: %d\n%s", code, out)
		}
		checkWarning(t, out, root, home, filepath.Join(home, ".local", "bin"), profile, before, original)
	})

	t.Run("other owner", func(t *testing.T) {
		original := []byte("export KEEP=1\n")
		root, home, _, profile := setupRoot(t, original, ".bashrc")
		fakeBin := filepath.Join(t.TempDir(), "bin")
		if err := os.MkdirAll(fakeBin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeTool(t, fakeBin, "stat", fmt.Sprintf(`#!/bin/sh
if [ "$1" = "-c" ] && [ "$3" = "--" ] && [ "$4" = %q ]; then
  case "$2" in
    %%u) echo 1234; exit 0;;
    %%U) echo otheruser; exit 0;;
  esac
fi
exec %s "$@"
`, profile, realStat))
		over := defaultDirEnv(home, "bash", "no")
		over["PATH"] = fakeBin + ":/usr/local/bin:/usr/bin:/bin"
		env := linuxEnv(home, over)
		before := snapshotRoot(t, root)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install blocked by other-owner profile: %d\n%s", code, out)
		}
		if !strings.Contains(out, "otheruser") {
			t.Errorf("missing other owner mention:\n%s", out)
		}
		checkWarning(t, out, root, home, filepath.Join(home, ".local", "bin"), profile, before, original)
	})

	t.Run("nix store link", func(t *testing.T) {
		original := []byte("export KEEP=1\n")
		root, home, _, profile := setupRoot(t, nil, ".bashrc")
		target := filepath.Join(root, "dotfiles-bashrc")
		writeFile(t, target, original)
		if err := os.Symlink(target, profile); err != nil {
			t.Fatal(err)
		}
		fakeBin := filepath.Join(t.TempDir(), "bin")
		if err := os.MkdirAll(fakeBin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeTool(t, fakeBin, "readlink", "#!/bin/sh\necho /nix/store/abc-managed-profile\n")
		over := defaultDirEnv(home, "bash", "no")
		over["PATH"] = fakeBin + ":/usr/local/bin:/usr/bin:/bin"
		env := linuxEnv(home, over)
		before := snapshotRoot(t, root)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install blocked by nix link: %d\n%s", code, out)
		}
		if !strings.Contains(out, "Nix") {
			t.Errorf("missing Nix explanation:\n%s", out)
		}
		checkWarning(t, out, root, home, filepath.Join(home, ".local", "bin"), profile, before, original)
	})

	t.Run("immutable profile", func(t *testing.T) {
		original := []byte("export KEEP=1\n")
		root, home, _, profile := setupRoot(t, original, ".bashrc")
		fakeBin := filepath.Join(t.TempDir(), "bin")
		if err := os.MkdirAll(fakeBin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeTool(t, fakeBin, "lsattr", fmt.Sprintf("#!/bin/sh\necho '----i---------e---- %s'\n", profile))
		over := defaultDirEnv(home, "bash", "no")
		over["PATH"] = fakeBin + ":/usr/local/bin:/usr/bin:/bin"
		env := linuxEnv(home, over)
		before := snapshotRoot(t, root)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install blocked by immutable profile: %d\n%s", code, out)
		}
		if !strings.Contains(out, "immutable") {
			t.Errorf("missing immutable explanation:\n%s", out)
		}
		checkWarning(t, out, root, home, filepath.Join(home, ".local", "bin"), profile, before, original)
	})

	t.Run("sudo warns instead of blocking", func(t *testing.T) {
		original := []byte("export KEEP=1\n")
		root, home, _, profile := setupRoot(t, original, ".bashrc")
		fakeBin := filepath.Join(t.TempDir(), "bin")
		if err := os.MkdirAll(fakeBin, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeTool(t, fakeBin, "id", "#!/bin/sh\ncase \"$1\" in -u) echo 0;; -un) echo root;; -gn) echo root;; *) echo root;; esac\n")
		over := defaultDirEnv(home, "bash", "no")
		over["PATH"] = fakeBin + ":/usr/local/bin:/usr/bin:/bin"
		over["SUDO_USER"] = "alice"
		env := linuxEnv(home, over)
		before := snapshotRoot(t, root)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install blocked by sudo: %d\n%s", code, out)
		}
		if !strings.Contains(out, "sudo") || !strings.Contains(out, "alice") {
			t.Errorf("missing sudo explanation:\n%s", out)
		}
		checkWarning(t, out, root, home, filepath.Join(home, ".local", "bin"), profile, before, original)
	})

	t.Run("unsupported shell warns", func(t *testing.T) {
		root, home, _, _ := setupRoot(t, nil, ".profile")
		env := linuxEnv(home, defaultDirEnv(home, "ksh", "no"))
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install blocked by unsupported shell: %d\n%s", code, out)
		}
		if !strings.Contains(out, "Warning:") || !strings.Contains(out, "not supported for shell") {
			t.Errorf("missing unsupported shell warning:\n%s", out)
		}
		if !strings.Contains(out, "export PATH=\"$HOME/.local/bin:$PATH\"") {
			t.Errorf("missing manual PATH command:\n%s", out)
		}
		if !fileExists(filepath.Join(home, ".local", "bin", "trama")) {
			t.Errorf("binary not installed")
		}
		if fileExists(filepath.Join(home, ".profile")) {
			t.Errorf("unsupported shell profile was created")
		}
		_ = root
	})
}

func originalProfile() []byte {
	return []byte("export KEEP=1\n")
}

func TestLinuxCustomInstallDirShowsPathCommand(t *testing.T) {
	runner := linuxRunner(t)
	cases := []struct {
		shellName string
		profile   string
		contains  []string
	}{
		{"bash", "~/.bashrc", []string{"echo 'export PATH=\"<DIR>:$PATH\"' >> ~/.bashrc && source ~/.bashrc && which trama && trama --help"}},
		{"zsh", "~/.zshrc", []string{"echo 'export PATH=\"<DIR>:$PATH\"' >> ~/.zshrc && source ~/.zshrc && which trama && trama --help"}},
		{"fish", "", []string{"fish_add_path"}},
	}
	for _, tc := range cases {
		t.Run(tc.shellName, func(t *testing.T) {
			root, home, _, profile := setupRoot(t, nil, profilePathFor(tc.shellName))
			installDir := filepath.Join(root, "my install dir")
			over := map[string]string{
				"HOME":                home,
				"SHELL":               "/bin/" + tc.shellName,
				"TRAMA_INSTALL_DIR":   installDir,
				"TRAMA_COMPLETION":    "no",
				"TRAMA_DOWNLOAD_BASE": testDistDir,
			}
			env := linuxEnv(home, over)
			out, code := runInstaller(t, runner, env)
			if code != 0 {
				t.Fatalf("install failed: %d\n%s", code, out)
			}
			if fileExists(profile) && tc.shellName != "fish" {
				t.Errorf("custom dir edited profile:\n%s", readFile(t, profile))
			}
			for _, want := range tc.contains {
				want = strings.ReplaceAll(want, "<DIR>", installDir)
				if !strings.Contains(out, want) {
					t.Errorf("output missing %q:\n%s", want, out)
				}
			}
		})
	}

	t.Run("zsh honors ZDOTDIR", func(t *testing.T) {
		root, home, _, _ := setupRoot(t, nil, ".zshrc")
		zdot := filepath.Join(root, "zdot dir")
		if err := os.MkdirAll(zdot, 0o755); err != nil {
			t.Fatal(err)
		}
		installDir := filepath.Join(root, "custom install")
		over := map[string]string{
			"HOME":                home,
			"SHELL":               "/bin/zsh",
			"ZDOTDIR":             zdot,
			"TRAMA_INSTALL_DIR":   installDir,
			"TRAMA_COMPLETION":    "no",
			"TRAMA_DOWNLOAD_BASE": testDistDir,
		}
		env := linuxEnv(home, over)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		expectedProfile := "'" + filepath.Join(zdot, ".zshrc") + "'"
		if !strings.Contains(out, ">> "+expectedProfile+" && source "+expectedProfile+" && which trama && trama --help") {
			t.Errorf("zsh command should use ZDOTDIR profile %s:\n%s", expectedProfile, out)
		}
		if strings.Contains(out, "~/.zshrc") {
			t.Errorf("zsh command should not print ~/.zshrc when ZDOTDIR differs:\n%s", out)
		}
	})

	t.Run("fish quotes folder with single quote", func(t *testing.T) {
		root, home, _, _ := setupRoot(t, nil, ".bashrc")
		installDir := filepath.Join(root, "my 'fish' dir")
		over := map[string]string{
			"HOME":                home,
			"SHELL":               "/bin/fish",
			"TRAMA_INSTALL_DIR":   installDir,
			"TRAMA_COMPLETION":    "no",
			"TRAMA_DOWNLOAD_BASE": testDistDir,
		}
		env := linuxEnv(home, over)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		expectedFish := "'" + strings.ReplaceAll(strings.ReplaceAll(installDir, `\`, `\\`), "'", `\'`) + "'"
		if !strings.Contains(out, "fish_add_path "+expectedFish) {
			t.Errorf("fish command should use fish quoting %s:\n%s", expectedFish, out)
		}
		if strings.Contains(out, `'\''`) {
			t.Errorf("fish command used POSIX quoting:\n%s", out)
		}
	})

	t.Run("custom dir already in PATH shows no command", func(t *testing.T) {
		root, home, _, _ := setupRoot(t, nil, ".bashrc")
		installDir := filepath.Join(root, "custom")
		over := map[string]string{
			"HOME":                home,
			"SHELL":               "/bin/bash",
			"TRAMA_INSTALL_DIR":   installDir,
			"TRAMA_COMPLETION":    "no",
			"TRAMA_DOWNLOAD_BASE": testDistDir,
			"PATH":                installDir + ":/usr/local/bin:/usr/bin:/bin",
		}
		env := linuxEnv(home, over)
		out, code := runInstaller(t, runner, env)
		if code != 0 {
			t.Fatalf("install failed: %d\n%s", code, out)
		}
		if strings.Contains(out, "echo 'export PATH=") {
			t.Errorf("custom dir already in PATH still printed command:\n%s", out)
		}
	})
}
