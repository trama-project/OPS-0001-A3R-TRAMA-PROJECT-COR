package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

func pln0037WriteConfig(t *testing.T, remotesDir, extra string) string {
	t.Helper()
	remotesURL := fileURLOf(remotesDir)
	if !strings.HasSuffix(remotesURL, "/") {
		remotesURL += "/"
	}
	text := "[user]\n\tname = Trama P37\n\temail = p37@example.com\n" +
		"[url \"" + remotesURL + "\"]\n" +
		"\tinsteadOf = https://example.invalid/\n" +
		"\tinsteadOf = git@example.invalid:\n" +
		"\tinsteadOf = https://example.invalid:8443/\n" + extra
	path := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func pln0037Setup(t *testing.T, remotesDir string) (gitx.Runner, func(string) string) {
	t.Helper()
	home := t.TempDir()
	cfg := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_GLOBAL", pln0037WriteConfig(t, remotesDir, ""))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_SSH_COMMAND", filepath.Join(t.TempDir(), "no-ssh"))
	oldTerminal := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { stdinIsTerminal = oldTerminal })

	r, err := gitx.New(os.Environ)
	if err != nil {
		if failure.Is(err, failure.CodeGitMissing) {
			t.Skip("git is not available")
		}
		t.Fatalf("gitx.New: %v", err)
	}
	env := envFrom(map[string]string{
		"APPDATA":         cfg,
		"XDG_CONFIG_HOME": cfg,
		"HOME":            home,
	})
	return r, env
}

func pln0037JSON(t *testing.T, value any) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file.json")
	if err := store.WriteJSON(path, value); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func pln0037WriteRepo(t *testing.T, r gitx.Runner, dest string, files map[string][]byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	seed := filepath.Join(t.TempDir(), "seed")
	runGit(t, r, "", "init", "-b", "main", seed)
	for name, data := range files {
		path := filepath.Join(seed, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, r, seed, "add", "-A")
	runGit(t, r, seed, "-c", "user.name=Trama Test", "-c", "user.email=test@example.com", "commit", "-m", "initial")
	runGit(t, r, "", "init", "--bare", "-b", "main", dest)
	runGit(t, r, seed, "remote", "add", "origin", "--", dest)
	runGit(t, r, seed, "push", "-u", "origin", "main")
}

func pln0037Pointer(t *testing.T, loomURL string) []byte {
	t.Helper()
	return pln0037JSON(t, format.Pointer{Format: format.SupportedPointerFormat, Loom: loomURL})
}

func pln0037RepoFiles(t *testing.T, loomURL string) map[string][]byte {
	t.Helper()
	return map[string][]byte{
		"README.md":           []byte("base\n"),
		".trama-loomref.json": pln0037Pointer(t, loomURL),
	}
}

func pln0037LoomFiles(t *testing.T, manifest format.Manifest) map[string][]byte {
	t.Helper()
	manifest.Format = format.SupportedManifestFormat
	if manifest.Name == "" {
		manifest.Name = "demo"
	}
	if manifest.Skills == nil {
		manifest.Skills = map[string]format.Skill{}
	}
	knowledge := format.Knowledge{
		Format: format.SupportedKnowledgeFormat,
		Skills: []string{"*"},
		Agents: []string{"claude"},
		Expose: format.Expose{Documents: []string{}, Tools: []string{}},
	}
	return map[string][]byte{
		"loom.json":                     pln0037JSON(t, manifest),
		"knowledge/main/knowledge.json": pln0037JSON(t, knowledge),
		"knowledge/main/AGENTS.md":      []byte("# shared\n"),
	}
}

func pln0037BareFile(t *testing.T, r gitx.Runner, bare, path string) []byte {
	t.Helper()
	res, err := r.Run(context.Background(), bare, gitx.Opts{}, "show", "main:"+path)
	if err != nil {
		t.Fatalf("git show main:%s in %s: %v", path, bare, err)
	}
	return []byte(res.Stdout)
}

func pln0037AssertSharedUnchanged(t *testing.T, r gitx.Runner, projectRoot, loomBare string, repos map[string]string) {
	t.Helper()
	manifest, err := os.ReadFile(filepath.Join(projectRoot, "loom", "loom.json"))
	if err != nil {
		t.Fatal(err)
	}
	if want := pln0037BareFile(t, r, loomBare, "loom.json"); !bytes.Equal(manifest, want) {
		t.Errorf("loom.json changed:\n got %q\nwant %q", manifest, want)
	}
	if got, want := runGit(t, r, filepath.Join(projectRoot, "loom"), "rev-parse", "HEAD"), runGit(t, r, loomBare, "rev-parse", "main"); got != want {
		t.Errorf("loom HEAD = %s, want %s (new commit created)", got, want)
	}
	for name, bare := range repos {
		dir := filepath.Join(projectRoot, "repos", name)
		pointer, err := os.ReadFile(filepath.Join(dir, ".trama-loomref.json"))
		if err != nil {
			t.Fatalf("%s pointer: %v", name, err)
		}
		if want := pln0037BareFile(t, r, bare, ".trama-loomref.json"); !bytes.Equal(pointer, want) {
			t.Errorf("%s pointer changed:\n got %q\nwant %q", name, pointer, want)
		}
		if got, want := runGit(t, r, dir, "rev-parse", "HEAD"), runGit(t, r, bare, "rev-parse", "main"); got != want {
			t.Errorf("%s HEAD = %s, want %s (new commit created)", name, got, want)
		}
	}
}

func pln0037RawOrigin(t *testing.T, r gitx.Runner, dir string) string {
	t.Helper()
	return runGit(t, r, dir, "config", "--get", "remote.origin.url")
}

func pln0037WarningLine(lang, url, transport string) string {
	return warnLine(i18n.T(lang, "warn.transport.unchanged", map[string]string{"url": url, "transport": transport}))
}

func pln0037Fixtures(t *testing.T, r gitx.Runner, remotes string) {
	t.Helper()
	apiBare := filepath.Join(remotes, "api.git")
	botBare := filepath.Join(remotes, "bot.git")
	pln0037WriteRepo(t, r, apiBare, pln0037RepoFiles(t, "https://example.invalid/loom.git"))
	pln0037WriteRepo(t, r, botBare, pln0037RepoFiles(t, "https://example.invalid/loom.git"))

	pln0037WriteRepo(t, r, filepath.Join(remotes, "loom.git"), pln0037LoomFiles(t, format.Manifest{
		Repos: []format.Repo{
			{Name: "api", URL: "https://example.invalid/api.git", Branch: "main", Knowledge: "main"},
			{Name: "bot", URL: "https://example.invalid/bot.git", Branch: "main", Knowledge: "main"},
		},
	}))
	pln0037WriteRepo(t, r, filepath.Join(remotes, "loom-git.git"), pln0037LoomFiles(t, format.Manifest{
		Repos: []format.Repo{
			{Name: "api", URL: "git@example.invalid:api.git", Branch: "main", Knowledge: "main"},
			{Name: "bot", URL: "git@example.invalid:bot.git", Branch: "main", Knowledge: "main"},
		},
	}))

	bad1Bare := filepath.Join(remotes, "bad1.git")
	bad2Bare := filepath.Join(remotes, "bad2.git")
	pln0037WriteRepo(t, r, bad1Bare, pln0037RepoFiles(t, "https://example.invalid/loom-dedupe.git"))
	pln0037WriteRepo(t, r, bad2Bare, pln0037RepoFiles(t, "https://example.invalid/loom.git"))
	pln0037WriteRepo(t, r, filepath.Join(remotes, "loom-bad.git"), pln0037LoomFiles(t, format.Manifest{
		Repos: []format.Repo{
			{Name: "bad1", URL: "https://example.invalid:8443/bad1.git", Branch: "main", Knowledge: "main"},
			{Name: "bad2", URL: "https://example.invalid:8443/bad2.git", Branch: "main", Knowledge: "main"},
		},
	}))
	pln0037WriteRepo(t, r, filepath.Join(remotes, "loom-dedupe.git"), pln0037LoomFiles(t, format.Manifest{
		Repos: []format.Repo{
			{Name: "bad1", URL: "https://example.invalid:8443/bad1.git", Branch: "main", Knowledge: "main"},
		},
	}))
}

func pln0037AssertClonedUnchanged(t *testing.T, r gitx.Runner, root string, repos map[string]string) {
	t.Helper()
	for name, bare := range repos {
		dir := filepath.Join(root, "repos", name)
		pointer, err := os.ReadFile(filepath.Join(dir, ".trama-loomref.json"))
		if err != nil {
			t.Fatalf("%s pointer: %v", name, err)
		}
		if want := pln0037BareFile(t, r, bare, ".trama-loomref.json"); !bytes.Equal(pointer, want) {
			t.Errorf("%s pointer changed:\n got %q\nwant %q", name, pointer, want)
		}
		if got, want := runGit(t, r, dir, "rev-parse", "HEAD"), runGit(t, r, bare, "rev-parse", "main"); got != want {
			t.Errorf("%s HEAD = %s, want %s (new commit created)", name, got, want)
		}
	}
}

func TestPln0037JoinTransportEndToEnd(t *testing.T) {
	remotes := t.TempDir()
	r, env := pln0037Setup(t, remotes)
	pln0037Fixtures(t, r, remotes)
	run := func(args ...string) (string, string, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Run(args, env, &stdout, &stderr)
		return stdout.String(), stderr.String(), code
	}

	t.Run("ssh converts https clones", func(t *testing.T) {
		dir := t.TempDir()
		stdout, stderr, code := run("project", ":join", "--transport", "ssh", "--dir", dir, "https://example.invalid/loom.git")
		if code != 0 || stderr != "" {
			t.Fatalf("join ssh = %q/%q/%d", stdout, stderr, code)
		}
		root := filepath.Join(dir, "demo")
		if got := pln0037RawOrigin(t, r, filepath.Join(root, "loom")); got != "git@example.invalid:loom.git" {
			t.Errorf("loom origin = %q", got)
		}
		for _, name := range []string{"api", "bot"} {
			if got := pln0037RawOrigin(t, r, filepath.Join(root, "repos", name)); got != "git@example.invalid:"+name+".git" {
				t.Errorf("%s origin = %q", name, got)
			}
		}
		pln0037AssertSharedUnchanged(t, r, root, filepath.Join(remotes, "loom.git"), map[string]string{
			"api": filepath.Join(remotes, "api.git"),
			"bot": filepath.Join(remotes, "bot.git"),
		})
	})

	t.Run("https converts git clones", func(t *testing.T) {
		dir := t.TempDir()
		stdout, stderr, code := run("project", ":join", "--transport", "https", "--dir", dir, "git@example.invalid:loom-git.git")
		if code != 0 || stderr != "" {
			t.Fatalf("join https = %q/%q/%d", stdout, stderr, code)
		}
		root := filepath.Join(dir, "demo")
		if got := pln0037RawOrigin(t, r, filepath.Join(root, "loom")); got != "https://example.invalid/loom-git.git" {
			t.Errorf("loom origin = %q", got)
		}
		for _, name := range []string{"api", "bot"} {
			if got := pln0037RawOrigin(t, r, filepath.Join(root, "repos", name)); got != "https://example.invalid/"+name+".git" {
				t.Errorf("%s origin = %q", name, got)
			}
		}
		pln0037AssertSharedUnchanged(t, r, root, filepath.Join(remotes, "loom-git.git"), map[string]string{
			"api": filepath.Join(remotes, "api.git"),
			"bot": filepath.Join(remotes, "bot.git"),
		})
	})

	t.Run("without option clones as written", func(t *testing.T) {
		dir := t.TempDir()
		stdout, stderr, code := run("project", ":join", "--dir", dir, "https://example.invalid/loom.git")
		if code != 0 || stderr != "" {
			t.Fatalf("join no option = %q/%q/%d", stdout, stderr, code)
		}
		root := filepath.Join(dir, "demo")
		if got := pln0037RawOrigin(t, r, filepath.Join(root, "loom")); got != "https://example.invalid/loom.git" {
			t.Errorf("loom origin = %q", got)
		}
		if got := pln0037RawOrigin(t, r, filepath.Join(root, "repos", "api")); got != "https://example.invalid/api.git" {
			t.Errorf("api origin = %q", got)
		}
		pln0037AssertSharedUnchanged(t, r, root, filepath.Join(remotes, "loom.git"), map[string]string{
			"api": filepath.Join(remotes, "api.git"),
			"bot": filepath.Join(remotes, "bot.git"),
		})
	})

	t.Run("from repo converts code repo pointer and manifest", func(t *testing.T) {
		dir := t.TempDir()
		stdout, stderr, code := run("project", ":join", "--from", "repo", "--transport", "ssh", "--dir", dir, "https://example.invalid/api.git")
		if code != 0 || stderr != "" {
			t.Fatalf("join from repo = %q/%q/%d", stdout, stderr, code)
		}
		root := filepath.Join(dir, "demo")
		if got := pln0037RawOrigin(t, r, filepath.Join(root, "loom")); got != "git@example.invalid:loom.git" {
			t.Errorf("loom origin = %q", got)
		}
		for _, name := range []string{"api", "bot"} {
			if got := pln0037RawOrigin(t, r, filepath.Join(root, "repos", name)); got != "git@example.invalid:"+name+".git" {
				t.Errorf("%s origin = %q", name, got)
			}
		}
		pln0037AssertSharedUnchanged(t, r, root, filepath.Join(remotes, "loom.git"), map[string]string{
			"api": filepath.Join(remotes, "api.git"),
			"bot": filepath.Join(remotes, "bot.git"),
		})
	})

	t.Run("nonconvertible urls warn once per url in text", func(t *testing.T) {
		dir := t.TempDir()
		stdout, stderr, code := run("project", ":join", "--transport", "ssh", "--dir", dir, "https://example.invalid/loom-bad.git")
		if code != 0 {
			t.Fatalf("join bad = %q/%q/%d", stdout, stderr, code)
		}
		root := filepath.Join(dir, "demo")
		wantStderr := pln0037WarningLine("en", "https://example.invalid:8443/bad1.git", "ssh") +
			pln0037WarningLine("en", "https://example.invalid:8443/bad2.git", "ssh")
		if stderr != wantStderr {
			t.Errorf("stderr = %q, want %q", stderr, wantStderr)
		}
		for _, name := range []string{"bad1", "bad2"} {
			want := "https://example.invalid:8443/" + name + ".git"
			if got := pln0037RawOrigin(t, r, filepath.Join(root, "repos", name)); got != want {
				t.Errorf("%s origin = %q, want %q", name, got, want)
			}
		}
		if got := pln0037RawOrigin(t, r, filepath.Join(root, "loom")); got != "git@example.invalid:loom-bad.git" {
			t.Errorf("loom origin = %q", got)
		}
	})

	t.Run("nonconvertible url deduplicated and json warning", func(t *testing.T) {
		dir := t.TempDir()
		stdout, stderr, code := run("project", ":join", "--from", "repo", "--transport", "ssh", "--dir", dir, "https://example.invalid:8443/bad1.git")
		if code != 0 {
			t.Fatalf("join dedupe = %q/%q/%d", stdout, stderr, code)
		}
		if want := pln0037WarningLine("en", "https://example.invalid:8443/bad1.git", "ssh"); stderr != want {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}

		jsonDir := t.TempDir()
		stdout, stderr, code = run("--json", "project", ":join", "--from", "repo", "--transport", "ssh", "--dir", jsonDir, "https://example.invalid:8443/bad1.git")
		if code != 0 || stderr != "" {
			t.Fatalf("json join dedupe = %q/%q/%d", stdout, stderr, code)
		}
		var envelope struct {
			OK       bool            `json:"ok"`
			Warnings []jsonWarning   `json:"warnings"`
			Data     projectJoinData `json:"data"`
		}
		if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
			t.Fatalf("json: %v\n%s", err, stdout)
		}
		if !envelope.OK || len(envelope.Warnings) != 1 {
			t.Fatalf("json warnings = %+v", envelope.Warnings)
		}
		wantParams := map[string]string{"url": "https://example.invalid:8443/bad1.git", "transport": "ssh"}
		warning := envelope.Warnings[0]
		if warning.Code != "W_TRANSPORT_UNCHANGED" || warning.Params["url"] != wantParams["url"] ||
			warning.Params["transport"] != wantParams["transport"] ||
			warning.Message != i18n.T("en", "warn.transport.unchanged", wantParams) {
			t.Errorf("json warning = %+v", warning)
		}
		if len(envelope.Data.Repos) != 1 || envelope.Data.Repos[0].Name != "bad1" || !envelope.Data.Repos[0].Cloned {
			t.Errorf("json repos = %+v", envelope.Data.Repos)
		}
	})
}

func pln0037NewProject(t *testing.T, env func(string) string, repos []format.Repo) string {
	t.Helper()
	work := t.TempDir()
	t.Chdir(work)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"project", ":new", "demo"}, env, &stdout, &stderr); code != 0 {
		t.Fatalf("project :new = %q/%q/%d", stdout.String(), stderr.String(), code)
	}
	root := filepath.Join(work, "demo")
	manifest := format.Manifest{
		Format: format.SupportedManifestFormat,
		Name:   "demo",
		Repos:  repos,
		Skills: map[string]format.Skill{},
	}
	if err := store.WriteJSON(filepath.Join(root, "loom", "loom.json"), manifest); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	return root
}

func TestPln0037FetchTransportEndToEnd(t *testing.T) {
	remotes := t.TempDir()
	r, env := pln0037Setup(t, remotes)
	pln0037Fixtures(t, r, remotes)
	run := func(args ...string) (string, string, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Run(args, env, &stdout, &stderr)
		return stdout.String(), stderr.String(), code
	}

	t.Run("ssh converts https clones", func(t *testing.T) {
		root := pln0037NewProject(t, env, []format.Repo{
			{Name: "api", URL: "https://example.invalid/api.git", Branch: "main", Knowledge: "main"},
			{Name: "bot", URL: "https://example.invalid/bot.git", Branch: "main", Knowledge: "main"},
		})
		manifestBefore, err := os.ReadFile(filepath.Join(root, "loom", "loom.json"))
		if err != nil {
			t.Fatal(err)
		}
		stdout, stderr, code := run("repo", ":fetch", "--transport", "ssh")
		if code != 0 || stderr != "" || !strings.Contains(stdout, i18n.T("en", "cli.repo.fetch.done", map[string]string{"name": "api", "path": filepath.Join(root, "repos", "api")})) {
			t.Fatalf("fetch ssh = %q/%q/%d", stdout, stderr, code)
		}
		manifestAfter, err := os.ReadFile(filepath.Join(root, "loom", "loom.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(manifestBefore, manifestAfter) {
			t.Error("repo :fetch changed loom.json")
		}
		for _, name := range []string{"api", "bot"} {
			if got := pln0037RawOrigin(t, r, filepath.Join(root, "repos", name)); got != "git@example.invalid:"+name+".git" {
				t.Errorf("%s origin = %q", name, got)
			}
		}
		pln0037AssertClonedUnchanged(t, r, root, map[string]string{
			"api": filepath.Join(remotes, "api.git"),
			"bot": filepath.Join(remotes, "bot.git"),
		})
	})

	t.Run("https converts git clones", func(t *testing.T) {
		root := pln0037NewProject(t, env, []format.Repo{
			{Name: "api", URL: "git@example.invalid:api.git", Branch: "main", Knowledge: "main"},
			{Name: "bot", URL: "git@example.invalid:bot.git", Branch: "main", Knowledge: "main"},
		})
		manifestBefore, err := os.ReadFile(filepath.Join(root, "loom", "loom.json"))
		if err != nil {
			t.Fatal(err)
		}
		stdout, stderr, code := run("repo", ":fetch", "--transport", "https")
		if code != 0 || stderr != "" {
			t.Fatalf("fetch https = %q/%q/%d", stdout, stderr, code)
		}
		manifestAfter, err := os.ReadFile(filepath.Join(root, "loom", "loom.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(manifestBefore, manifestAfter) {
			t.Error("repo :fetch changed loom.json")
		}
		for _, name := range []string{"api", "bot"} {
			if got := pln0037RawOrigin(t, r, filepath.Join(root, "repos", name)); got != "https://example.invalid/"+name+".git" {
				t.Errorf("%s origin = %q", name, got)
			}
		}
		pln0037AssertClonedUnchanged(t, r, root, map[string]string{
			"api": filepath.Join(remotes, "api.git"),
			"bot": filepath.Join(remotes, "bot.git"),
		})
	})

	t.Run("without option clones as written", func(t *testing.T) {
		root := pln0037NewProject(t, env, []format.Repo{
			{Name: "api", URL: "https://example.invalid/api.git", Branch: "main", Knowledge: "main"},
		})
		stdout, stderr, code := run("repo", ":fetch")
		if code != 0 || stderr != "" {
			t.Fatalf("fetch no option = %q/%q/%d", stdout, stderr, code)
		}
		if got := pln0037RawOrigin(t, r, filepath.Join(root, "repos", "api")); got != "https://example.invalid/api.git" {
			t.Errorf("api origin = %q", got)
		}
	})

	t.Run("nonconvertible urls warn once per url in text and json", func(t *testing.T) {
		repos := []format.Repo{
			{Name: "bad1", URL: "https://example.invalid:8443/bad1.git", Branch: "main", Knowledge: "main"},
			{Name: "bad2", URL: "https://example.invalid:8443/bad2.git", Branch: "main", Knowledge: "main"},
		}
		root := pln0037NewProject(t, env, repos)
		stdout, stderr, code := run("repo", ":fetch", "--transport", "ssh")
		if code != 0 {
			t.Fatalf("fetch bad = %q/%q/%d", stdout, stderr, code)
		}
		wantStderr := pln0037WarningLine("en", "https://example.invalid:8443/bad1.git", "ssh") +
			pln0037WarningLine("en", "https://example.invalid:8443/bad2.git", "ssh")
		if stderr != wantStderr {
			t.Errorf("stderr = %q, want %q", stderr, wantStderr)
		}
		for _, name := range []string{"bad1", "bad2"} {
			want := "https://example.invalid:8443/" + name + ".git"
			if got := pln0037RawOrigin(t, r, filepath.Join(root, "repos", name)); got != want {
				t.Errorf("%s origin = %q, want %q", name, got, want)
			}
		}

		jsonRoot := pln0037NewProject(t, env, repos)
		stdout, stderr, code = run("--json", "repo", ":fetch", "--transport", "ssh")
		if code != 0 || stderr != "" {
			t.Fatalf("json fetch bad = %q/%q/%d", stdout, stderr, code)
		}
		var envelope struct {
			OK       bool            `json:"ok"`
			Warnings []jsonWarning   `json:"warnings"`
			Data     []repoFetchData `json:"data"`
		}
		if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
			t.Fatalf("json: %v\n%s", err, stdout)
		}
		if !envelope.OK || len(envelope.Warnings) != 2 || len(envelope.Data) != 2 {
			t.Fatalf("json fetch = %+v", envelope)
		}
		for i, name := range []string{"bad1", "bad2"} {
			wantURL := "https://example.invalid:8443/" + name + ".git"
			warning := envelope.Warnings[i]
			if warning.Code != "W_TRANSPORT_UNCHANGED" || warning.Params["url"] != wantURL || warning.Params["transport"] != "ssh" {
				t.Errorf("warning %d = %+v", i, warning)
			}
		}
		if envelope.Data[0].Name != "bad1" || envelope.Data[1].Name != "bad2" ||
			!envelope.Data[0].Cloned || !envelope.Data[1].Cloned {
			t.Errorf("json data = %+v", envelope.Data)
		}
		_ = jsonRoot
	})

	t.Run("existing clone is untouched and produces no warning", func(t *testing.T) {
		root := pln0037NewProject(t, env, []format.Repo{
			{Name: "bad1", URL: "https://example.invalid:8443/bad1.git", Branch: "main", Knowledge: "main"},
			{Name: "api", URL: "https://example.invalid/api.git", Branch: "main", Knowledge: "main"},
		})
		clone := filepath.Join(root, "repos", "bad1")
		runGit(t, r, root, "clone", "--", "https://example.invalid:8443/bad1.git", clone)
		writeRepoFile(t, clone, "user.txt", "keep\n")
		headBefore := runGit(t, r, clone, "rev-parse", "HEAD")
		originBefore := pln0037RawOrigin(t, r, clone)

		stdout, stderr, code := run("repo", ":fetch", "--transport", "ssh")
		if code != 0 || stderr != "" {
			t.Fatalf("fetch existing = %q/%q/%d", stdout, stderr, code)
		}
		for _, want := range []string{
			line(i18n.T("en", "cli.repo.fetch.done", map[string]string{"name": "api", "path": filepath.Join(root, "repos", "api")})),
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("fetch output missing %q: %q", want, stdout)
			}
		}
		if headBefore != runGit(t, r, clone, "rev-parse", "HEAD") {
			t.Error("existing clone HEAD changed")
		}
		if originBefore != pln0037RawOrigin(t, r, clone) {
			t.Error("existing clone origin changed")
		}
		if data, err := os.ReadFile(filepath.Join(clone, "user.txt")); err != nil || string(data) != "keep\n" {
			t.Errorf("existing clone file changed: %q, %v", data, err)
		}

		// A second run with only the existing clone reports no warnings in JSON.
		root2 := pln0037NewProject(t, env, []format.Repo{
			{Name: "bad1", URL: "https://example.invalid:8443/bad1.git", Branch: "main", Knowledge: "main"},
		})
		clone2 := filepath.Join(root2, "repos", "bad1")
		runGit(t, r, root2, "clone", "--", "https://example.invalid:8443/bad1.git", clone2)
		stdout, stderr, code = run("--json", "repo", ":fetch", "--transport", "ssh")
		if code != 0 || stderr != "" {
			t.Fatalf("json fetch existing = %q/%q/%d", stdout, stderr, code)
		}
		var envelope struct {
			OK       bool            `json:"ok"`
			Warnings []jsonWarning   `json:"warnings"`
			Data     []repoFetchData `json:"data"`
		}
		if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
			t.Fatal(err)
		}
		if !envelope.OK || len(envelope.Warnings) != 0 || len(envelope.Data) != 0 {
			t.Errorf("json existing = %+v", envelope)
		}
	})
}

func TestPln0037PushInsteadOf(t *testing.T) {
	remotes := t.TempDir()
	r, env := pln0037Setup(t, remotes)
	pln0037Fixtures(t, r, remotes)

	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"project", ":join", "--transport", "https", "--dir", dir, "git@example.invalid:loom-git.git"}, env, &stdout, &stderr); code != 0 {
		t.Fatalf("join https = %q/%q/%d", stdout.String(), stderr.String(), code)
	}
	root := filepath.Join(dir, "demo")
	pushConfig := filepath.Join(t.TempDir(), "gitconfig-push")
	if err := os.WriteFile(pushConfig, []byte("[url \"git@example.invalid:\"]\n\tpushInsteadOf = https://example.invalid/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", pushConfig)

	for _, item := range []struct{ rel, remote string }{
		{"repos/api", "api.git"},
		{"loom", "loom-git.git"},
	} {
		workDir := filepath.Join(root, filepath.FromSlash(item.rel))
		if got := runGit(t, r, workDir, "remote", "get-url", "--push", "origin"); got != "git@example.invalid:"+item.remote {
			t.Errorf("%s push url = %q", item.rel, got)
		}
		if got := runGit(t, r, workDir, "remote", "get-url", "origin"); got != "https://example.invalid/"+item.remote {
			t.Errorf("%s fetch url = %q", item.rel, got)
		}
		if got := pln0037RawOrigin(t, r, workDir); got != "https://example.invalid/"+item.remote {
			t.Errorf("%s raw origin = %q", item.rel, got)
		}
	}
}

func TestPln0037HelpAndGrammar(t *testing.T) {
	r, env := pln0037Setup(t, t.TempDir())
	_ = r
	run := func(args ...string) (string, string, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Run(args, env, &stdout, &stderr)
		return stdout.String(), stderr.String(), code
	}
	for _, lang := range []string{"en", "es"} {
		for _, action := range [][]string{{"project", ":join"}, {"repo", ":fetch"}} {
			helpArgs := append([]string{"--lang", lang}, action...)
			helpArgs = append(helpArgs, "--help")
			stdout, stderr, code := run(helpArgs...)
			if code != 0 || stderr != "" {
				t.Fatalf("%s %v --help = %q/%q/%d", lang, action, stdout, stderr, code)
			}
			for _, want := range []string{
				"--transport",
				i18n.T(lang, "help.mod."+strings.Join([]string{action[0], action[1][1:], "transport"}, "."), nil),
			} {
				if !strings.Contains(stdout, want) {
					t.Errorf("%s %v help missing %q:\n%s", lang, action, want, stdout)
				}
			}
		}
	}

	for _, args := range [][]string{
		{"project", ":join", "--transport", "http", "https://github.com/x/loom"},
		{"repo", ":fetch", "--transport", "http"},
	} {
		stdout, stderr, code := run(args...)
		wantErr := errLine(i18n.T("en", "error.cli.invalid_value", map[string]string{"flag": "--transport", "value": "http"}))
		if code != 2 || stdout != "" || stderr != wantErr {
			t.Errorf("Parse %v = %q/%q/%d, want /%q/2", args, stdout, stderr, code, wantErr)
		}
		jsonArgs := append([]string{"--json"}, args...)
		stdout, stderr, code = run(jsonArgs...)
		if code != 2 || stderr != "" || !strings.Contains(stdout, failure.CodeCLIInvalidValue) {
			t.Errorf("JSON %v = %q/%q/%d", args, stdout, stderr, code)
		}
	}
}

func TestPln0037CompletionThroughCLI(t *testing.T) {
	_, env := pln0037Setup(t, t.TempDir())
	run := func(args ...string) (string, string, int) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Run(args, env, &stdout, &stderr)
		return stdout.String(), stderr.String(), code
	}
	stdout, stderr, code := run("__complete", "project", ":join", "--transport", "")
	if code != 0 || stderr != "" {
		t.Fatalf("__complete = %q/%q/%d", stdout, stderr, code)
	}
	for _, want := range []string{"ssh\t", "https\t", ":none"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("completion missing %q:\n%s", want, stdout)
		}
	}
	stdout, stderr, code = run("__complete", "repo", ":fetch", "--transport=")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "ssh\t") || !strings.Contains(stdout, "https\t") {
		t.Errorf("fetch completion = %q/%q/%d", stdout, stderr, code)
	}
}
