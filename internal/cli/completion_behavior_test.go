package cli

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

type completionBehaviorCase struct {
	id       string
	line     string
	want     []string
	pathKind string
}

var completionBehaviorCases = []completionBehaviorCase{
	{id: "subjects", line: "trama ", want: []string{"project", "loom", "repo", "agent", "skill", "knowledge", "mcp", "config", "help"}},
	{id: "prefix", line: "trama lo", want: []string{"loom"}},
	{id: "empty-word", line: "trama loom ", want: []string{":pull", ":push", ":relocate"}},
	{id: "colon-action", line: "trama loom :pu", want: []string{":pull", ":push"}},
	{id: "colon-only", line: "trama loom :", want: []string{":pull", ":push", ":relocate"}},
	{id: "push-modifiers", line: "trama loom :push ", want: []string{"--message", "--help"}},
	{id: "modifier-prefix", line: "trama loom :push --m", want: []string{"--message"}},
	{id: "config-completion", line: "trama config :completion ", want: []string{"powershell", "bash", "zsh", "fish"}},
	{id: "lang", line: "trama --lang ", want: []string{"en", "es"}},
	{id: "path-dir", line: "trama skill :add --path ", pathKind: "dir"},
}

// TestCompletionScriptsBehavior loads each embedded completion script into its
// shell and checks the actual suggestions produced by TabExpansion2 or the
// shell's completion machinery, using a freshly built trama binary. It skips a
// shell that is not installed.
func TestCompletionScriptsBehavior(t *testing.T) {
	type target struct {
		name   string
		script string
		kind   string
	}
	targets := []target{
		{name: "powershell", script: "powershell", kind: "powershell"},
		{name: "pwsh", script: "powershell", kind: "powershell"},
		{name: "bash", script: "bash", kind: "bash"},
		{name: "zsh", script: "zsh", kind: "zsh"},
		{name: "fish", script: "fish", kind: "fish"},
	}
	anyFound := false
	for _, tg := range targets {
		if _, err := exec.LookPath(tg.name); err == nil {
			anyFound = true
			break
		}
	}
	if !anyFound {
		t.Skip("no supported shell found in PATH")
	}

	binDir := t.TempDir()
	binName := "trama"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(binDir, binName)
	build := exec.Command("go", "build", "-o", binPath, "./cmd/trama")
	build.Dir = repoRoot(t)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build trama: %v\n%s", err, output)
	}

	workDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workDir, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "alpha.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, tg := range targets {
		t.Run(tg.name, func(t *testing.T) {
			shell, err := exec.LookPath(tg.name)
			if err != nil {
				t.Skipf("%s not found in PATH", tg.name)
			}
			skipIfShellCannotRun(t, tg.name, shell, tg.kind)
			script, ok := completionScript(tg.script)
			if !ok {
				t.Fatalf("missing embedded script for %s", tg.script)
			}
			var got map[string][]string
			var directives map[string][]string
			switch tg.kind {
			case "powershell":
				got = runPowerShellBehavior(t, shell, script, binDir, workDir)
			case "bash":
				got = runBashBehavior(t, shell, script, binPath, workDir)
			case "zsh":
				got, directives = runZshBehavior(t, shell, script, binPath, workDir)
			case "fish":
				got = runFishBehavior(t, shell, script, binPath, workDir)
			}
			for _, c := range completionBehaviorCases {
				t.Run(c.id, func(t *testing.T) {
					values := got[c.id]
					if c.pathKind != "" {
						assertPathBehavior(t, tg.name, c.pathKind, values, directives[c.id])
						return
					}
					want := c.want
					if tg.name == "bash" {
						switch c.id {
						case "colon-action":
							// Bash replaces only the part after the ':' word break.
							want = []string{"pull", "push"}
						case "colon-only":
							want = []string{"pull", "push", "relocate"}
						}
					}
					assertCompletionValues(t, values, want)
				})
			}
		})
	}
}

// skipIfShellCannotRun skips a shell that is on PATH but cannot execute a
// trivial command (for example bash.exe from WSL without a distribution).
func skipIfShellCannotRun(t *testing.T, name, shell, kind string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	switch kind {
	case "powershell":
		cmd = exec.CommandContext(ctx, shell, "-NoProfile", "-NonInteractive", "-Command", "exit 0")
	case "bash", "zsh":
		cmd = exec.CommandContext(ctx, shell, "-c", "true")
	case "fish":
		cmd = exec.CommandContext(ctx, shell, "--no-config", "-c", "true")
	default:
		t.Fatalf("unknown shell kind %q", kind)
	}
	cmd.Env = replaceEnv(os.Environ(), "TRAMA_LANG", "en")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Skipf("%s is in PATH (%s) but cannot run a trivial command: %v (%s)", name, shell, err, strings.TrimSpace(string(output)))
	}
}

func assertCompletionValues(t *testing.T, got, want []string) {
	t.Helper()
	gotSorted := slices.Clone(got)
	wantSorted := slices.Clone(want)
	slices.Sort(gotSorted)
	slices.Sort(wantSorted)
	if !slices.Equal(gotSorted, wantSorted) {
		t.Fatalf("suggestions = %v, want %v", gotSorted, wantSorted)
	}
}

func assertPathBehavior(t *testing.T, shell, kind string, values, directives []string) {
	t.Helper()
	switch shell {
	case "bash":
		assertCompletionValues(t, values, []string{"subdir"})
	case "zsh":
		want := "-/"
		if kind == "file" {
			want = ""
		}
		if !slices.Contains(directives, want) {
			t.Fatalf("directives = %v, want %q", directives, want)
		}
	case "fish":
		found := false
		for _, value := range values {
			if strings.Contains(value, "subdir") {
				found = true
			}
			if strings.Contains(value, "alpha.txt") {
				t.Errorf("file suggested for a directory modifier: %q", value)
			}
		}
		if !found {
			t.Fatalf("suggestions = %v, want a directory containing subdir", values)
		}
	default:
		found := false
		for _, value := range values {
			if strings.Contains(value, "subdir") {
				found = true
			}
		}
		if !found {
			t.Fatalf("suggestions = %v, want native directory completion containing subdir", values)
		}
	}
}

func completionHarnessDir(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

func writeHarness(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func replaceEnv(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	replaced := false
	for _, entry := range env {
		if len(entry) >= len(prefix) && strings.EqualFold(entry[:len(prefix)], prefix) {
			if !replaced {
				out = append(out, key+"="+value)
				replaced = true
			}
			continue
		}
		out = append(out, entry)
	}
	if !replaced {
		out = append(out, key+"="+value)
	}
	return out
}

func envValue(env []string, key string) string {
	prefix := key + "="
	for _, entry := range env {
		if len(entry) >= len(prefix) && strings.EqualFold(entry[:len(prefix)], prefix) {
			return entry[len(prefix):]
		}
	}
	return ""
}

// shellPath translates a Windows path into the form understood by the shell
// binary (WSL uses /mnt/c, Git Bash/MSYS uses C:/...).
func shellPath(t *testing.T, shell, path string) string {
	t.Helper()
	if runtime.GOOS != "windows" {
		return path
	}
	output, _ := exec.Command(shell, "-c", "uname -s").Output()
	system := strings.ToLower(strings.TrimSpace(string(output)))
	if strings.Contains(system, "linux") {
		converted, err := exec.Command("wsl", "-e", "wslpath", "-u", path).Output()
		if err != nil {
			t.Fatalf("wslpath -u %q: %v", path, err)
		}
		return strings.TrimSpace(string(converted))
	}
	return filepath.ToSlash(path)
}

func runPowerShellBehavior(t *testing.T, shell, script, binDir, workDir string) map[string][]string {
	t.Helper()
	dir := completionHarnessDir(t)
	scriptPath := writeHarness(t, dir, "completion.ps1", script)
	var cases []string
	for _, c := range completionBehaviorCases {
		cases = append(cases, "'"+strings.ReplaceAll(c.line, "'", "''")+"'")
	}
	harness := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
. '%s'
$cases = @(%s)
for ($i = 0; $i -lt $cases.Count; $i++) {
    $line = $cases[$i]
    $result = TabExpansion2 -inputScript $line -cursorColumn $line.Length
    Write-Output ('BEGIN ' + $i)
    foreach ($match in @($result.CompletionMatches)) {
        Write-Output ([string]$match.CompletionText)
    }
    Write-Output ('END ' + $i)
}
`, strings.ReplaceAll(scriptPath, "'", "''"), strings.Join(cases, ", "))
	harnessPath := writeHarness(t, dir, "harness.ps1", harness)

	args := []string{"-NoProfile", "-NonInteractive"}
	if !strings.Contains(strings.ToLower(filepath.Base(shell)), "pwsh") {
		args = append(args, "-ExecutionPolicy", "Bypass")
	}
	args = append(args, "-File", harnessPath)
	cmd := exec.Command(shell, args...)
	cmd.Dir = workDir
	env := os.Environ()
	path := binDir + string(os.PathListSeparator) + envValue(env, "PATH")
	env = replaceEnv(env, "PATH", path)
	env = replaceEnv(env, "TRAMA_LANG", "en")
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s completion harness: %v\nstdout:\n%s\nstderr:\n%s", filepath.Base(shell), err, stdout.String(), stderr.String())
	}
	return parseIndexedSections(t, stdout.String())
}

func parseIndexedSections(t *testing.T, output string) map[string][]string {
	t.Helper()
	blocks := map[int][]string{}
	scanner := bufio.NewScanner(strings.NewReader(output))
	current := -1
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		switch {
		case strings.HasPrefix(line, "BEGIN "):
			var index int
			if _, err := fmt.Sscanf(line, "BEGIN %d", &index); err != nil {
				t.Fatalf("bad output line %q", line)
			}
			current = index
			blocks[index] = []string{}
		case strings.HasPrefix(line, "END "):
			current = -1
		default:
			if current >= 0 {
				blocks[current] = append(blocks[current], line)
			}
		}
	}
	result := map[string][]string{}
	for i, c := range completionBehaviorCases {
		result[c.id] = blocks[i]
	}
	return result
}

func runBashBehavior(t *testing.T, shell, script, binPath, workDir string) map[string][]string {
	t.Helper()
	dir := completionHarnessDir(t)
	// Harness uses plain BEGIN/END markers; parse them by case index below.
	var calls []string
	bashCalls := [][]string{
		{"trama ", "trama", ""},
		{"trama lo", "trama", "lo"},
		{"trama loom ", "trama", "loom", ""},
		{"trama loom :pu", "trama", "loom", ":", "pu"},
		{"trama loom :", "trama", "loom", ":"},
		{"trama loom :push ", "trama", "loom", ":", "push", ""},
		{"trama loom :push --m", "trama", "loom", ":", "push", "--m"},
		{"trama config :completion ", "trama", "config", ":", "completion", ""},
		{"trama --lang ", "trama", "--lang", ""},
		{"trama skill :add --path ", "trama", "skill", ":", "add", "--path", ""},
	}
	for _, args := range bashCalls {
		quoted := make([]string, len(args))
		for i, arg := range args {
			quoted[i] = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
		}
		calls = append(calls, "run_case "+strings.Join(quoted, " "))
	}
	harness := fmt.Sprintf(`TRAMA_TEST_SCRIPT="$1"
TRAMA_BIN="$2"
TRAMA_TEST_WORKDIR="$3"
cd "$TRAMA_TEST_WORKDIR" || exit 1
source "$TRAMA_TEST_SCRIPT"
trama() { "$TRAMA_BIN" "$@"; }
run_case() {
    local line="$1"; shift
    COMP_LINE="$line"
    COMP_POINT=${#line}
    COMP_WORDS=("$@")
    COMP_CWORD=$(( ${#COMP_WORDS[@]} - 1 ))
    COMPREPLY=()
    _trama_complete
    printf 'BEGIN\n'
    local value
    for value in "${COMPREPLY[@]}"; do
        printf '%%s\n' "$value"
    done
    printf 'END\n'
}
%s
`, strings.Join(calls, "\n"))
	harnessPath := writeHarness(t, dir, "harness.sh", harness)
	scriptPath := writeHarness(t, dir, "completion.bash", script)
	cmd := exec.Command(shell, "--noprofile", "--norc", shellPath(t, shell, harnessPath),
		shellPath(t, shell, scriptPath), shellPath(t, shell, binPath), shellPath(t, shell, workDir))
	cmd.Dir = workDir
	cmd.Env = replaceEnv(os.Environ(), "TRAMA_LANG", "en")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("bash completion harness: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	return parseBeginEnd(t, stdout.String())
}

func parseBeginEnd(t *testing.T, output string) map[string][]string {
	t.Helper()
	blocks := [][]string{}
	var current []string
	inBlock := false
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		switch line {
		case "BEGIN":
			inBlock = true
			current = []string{}
		case "END":
			inBlock = false
			blocks = append(blocks, current)
		default:
			if inBlock {
				current = append(current, line)
			}
		}
	}
	result := map[string][]string{}
	for i, c := range completionBehaviorCases {
		if i < len(blocks) {
			result[c.id] = blocks[i]
		} else {
			result[c.id] = nil
		}
	}
	return result
}

func runZshBehavior(t *testing.T, shell, script, binPath, workDir string) (map[string][]string, map[string][]string) {
	t.Helper()
	dir := completionHarnessDir(t)
	harness := `TRAMA_TEST_SCRIPT="$1"
TRAMA_BIN="$2"
TRAMA_TEST_WORKDIR="$3"
compdef() { :; }
_describe() {
    local array_name="$2"
    local -a items
    items=("${(@P)array_name}")
    local entry
    for entry in "${(@)items}"; do
        print -r -- "ENTRY $entry"
    done
}
_files() {
    print -r -- "DIRECTIVE:$*"
}
cd "$TRAMA_TEST_WORKDIR" || exit 1
trama() { "$TRAMA_BIN" "$@" }
source "$TRAMA_TEST_SCRIPT"
run_case() {
    local current=$1
    shift
    CURRENT=$current
    words=("$@")
    print -r -- "BEGIN"
    _trama_complete
    print -r -- "END"
}
run_case 2 trama ''
run_case 2 trama lo
run_case 3 trama loom ''
run_case 3 trama loom ':pu'
run_case 3 trama loom ':'
run_case 4 trama loom ':push' ''
run_case 4 trama loom ':push' '--m'
run_case 4 trama config ':completion' ''
run_case 3 trama '--lang' ''
run_case 5 trama skill ':add' '--path' ''
`
	harnessPath := writeHarness(t, dir, "harness.zsh", harness)
	scriptPath := writeHarness(t, dir, "completion.zsh", script)
	cmd := exec.Command(shell, "-f", shellPath(t, shell, harnessPath),
		shellPath(t, shell, scriptPath), shellPath(t, shell, binPath), shellPath(t, shell, workDir))
	cmd.Dir = workDir
	cmd.Env = replaceEnv(os.Environ(), "TRAMA_LANG", "en")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("zsh completion harness: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	values := map[string][]string{}
	directives := map[string][]string{}
	scanner := bufio.NewScanner(strings.NewReader(stdout.String()))
	index := -1
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		switch {
		case line == "BEGIN":
			index++
		case line == "END":
		case strings.HasPrefix(line, "ENTRY "):
			if index >= 0 && index < len(completionBehaviorCases) {
				entry := strings.TrimPrefix(line, "ENTRY ")
				value := describeEntryValue(entry)
				id := completionBehaviorCases[index].id
				values[id] = append(values[id], value)
			}
		case strings.HasPrefix(line, "DIRECTIVE:"):
			if index >= 0 && index < len(completionBehaviorCases) {
				id := completionBehaviorCases[index].id
				directives[id] = append(directives[id], strings.TrimPrefix(line, "DIRECTIVE:"))
			}
		}
	}
	return values, directives
}

// describeEntryValue extracts the value from a zsh _describe "value:description"
// entry, honouring backslash-escaped colons in the value.
func describeEntryValue(entry string) string {
	var value strings.Builder
	for i := 0; i < len(entry); i++ {
		if entry[i] == '\\' && i+1 < len(entry) && entry[i+1] == ':' {
			value.WriteByte(':')
			i++
			continue
		}
		if entry[i] == ':' {
			return value.String()
		}
		value.WriteByte(entry[i])
	}
	return value.String()
}

func runFishBehavior(t *testing.T, shell, script, binPath, workDir string) map[string][]string {
	t.Helper()
	dir := completionHarnessDir(t)
	var lines strings.Builder
	for _, c := range completionBehaviorCases {
		quoted := strings.ReplaceAll(strings.ReplaceAll(c.line, "\\", "\\\\"), "'", "\\'")
		fmt.Fprintf(&lines, "echo BEGIN\ncomplete -C '%s'\necho END\n", quoted)
	}
	harness := fmt.Sprintf(`set TRAMA_TEST_SCRIPT "$argv[1]"
set TRAMA_BIN "$argv[2]"
set TRAMA_TEST_WORKDIR "$argv[3]"
cd "$TRAMA_TEST_WORKDIR"
or exit 1
function trama
    "$TRAMA_BIN" $argv
end
source "$TRAMA_TEST_SCRIPT"
%s`, lines.String())
	harnessPath := writeHarness(t, dir, "harness.fish", harness)
	scriptPath := writeHarness(t, dir, "completion.fish", script)
	cmd := exec.Command(shell, "--no-config", shellPath(t, shell, harnessPath),
		shellPath(t, shell, scriptPath), shellPath(t, shell, binPath), shellPath(t, shell, workDir))
	cmd.Dir = workDir
	cmd.Env = replaceEnv(os.Environ(), "TRAMA_LANG", "en")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("fish completion harness: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	blocks := parseBeginEnd(t, stdout.String())
	result := map[string][]string{}
	for id, block := range blocks {
		for _, line := range block {
			value := strings.SplitN(line, "\t", 2)[0]
			result[id] = append(result[id], value)
		}
	}
	return result
}
