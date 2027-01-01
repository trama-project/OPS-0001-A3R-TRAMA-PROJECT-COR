package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
)

func TestKnowledgeNewAndRemoveWarnOnUnknownState(t *testing.T) {
	skipShort(t)
	oldTerminal, oldReader := stdinIsTerminal, stdinReader
	t.Cleanup(func() {
		stdinIsTerminal, stdinReader = oldTerminal, oldReader
	})
	stdinIsTerminal = func() bool { return true }
	stdinReader = strings.NewReader("y\n")

	t.Run("new text", func(t *testing.T) {
		_, root, run := newCLIMCPProject(t, knowledgeTestEnv(t))
		path := filepath.Join(root, ".trama", "state.json")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, unknownFormatContent(t, raw), 0o644); err != nil {
			t.Fatal(err)
		}
		stdout, stderr, code := run("knowledge", ":new", "backend2")
		warning := warnLine(i18n.T("en", "warn.format.family_unknown", map[string]string{
			"files": ".trama/state.json", "family": "casimir", "supported": "cherenkov-1",
		}))
		if code != 0 || strings.Count(stderr, warning) != 1 {
			t.Errorf("knowledge :new = %q/%q/%d, want success with warning %q", stdout, stderr, code, warning)
		}
		if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "backend2", "knowledge.json")); err != nil {
			t.Errorf("new layer missing: %v", err)
		}
	})

	t.Run("remove text", func(t *testing.T) {
		_, root, run := newCLIMCPProject(t, knowledgeTestEnv(t))
		if stdout, stderr, code := run("knowledge", ":new", "backend"); code != 0 {
			t.Fatalf("fixture knowledge :new = %q/%q/%d", stdout, stderr, code)
		}
		path := filepath.Join(root, ".trama", "state.json")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, unknownFormatContent(t, raw), 0o644); err != nil {
			t.Fatal(err)
		}
		stdout, stderr, code := run("knowledge", ":remove", "backend")
		warning := warnLine(i18n.T("en", "warn.format.family_unknown", map[string]string{
			"files": ".trama/state.json", "family": "casimir", "supported": "cherenkov-1",
		}))
		if code != 0 || strings.Count(stderr, warning) != 1 {
			t.Errorf("knowledge :remove = %q/%q/%d, want success with warning %q", stdout, stderr, code, warning)
		}
		if _, err := os.Stat(filepath.Join(root, "loom", "knowledge", "backend")); !os.IsNotExist(err) {
			t.Errorf("the layer was not removed: %v", err)
		}
	})

	t.Run("remove json", func(t *testing.T) {
		_, root, run := newCLIMCPProject(t, knowledgeTestEnv(t))
		if stdout, stderr, code := run("knowledge", ":new", "backend"); code != 0 {
			t.Fatalf("fixture knowledge :new = %q/%q/%d", stdout, stderr, code)
		}
		path := filepath.Join(root, ".trama", "state.json")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, unknownFormatContent(t, raw), 0o644); err != nil {
			t.Fatal(err)
		}
		stdout, stderr, code := run("--json", "knowledge", ":remove", "backend")
		if stderr != "" {
			t.Fatalf("--json knowledge :remove stderr = %q", stderr)
		}
		var envelope struct {
			OK       bool `json:"ok"`
			Error    any  `json:"error"`
			Warnings []struct {
				Code   string            `json:"code"`
				Params map[string]string `json:"params"`
			} `json:"warnings"`
		}
		if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
			t.Fatalf("json: %v\n%s", err, stdout)
		}
		if code != 0 || !envelope.OK || envelope.Error != nil {
			t.Errorf("--json knowledge :remove = %q/%d, want success", stdout, code)
		}
		if len(envelope.Warnings) != 1 || envelope.Warnings[0].Code != WarningFormatFamilyUnknown ||
			envelope.Warnings[0].Params["files"] != ".trama/state.json" ||
			envelope.Warnings[0].Params["family"] != "casimir" ||
			envelope.Warnings[0].Params["supported"] != "cherenkov-1" {
			t.Errorf("warnings = %+v, want one state.json casimir warning", envelope.Warnings)
		}
	})
}

func TestProjectJoinWarnsWithFinalPaths(t *testing.T) {
	skipShort(t)
	env := knowledgeTestEnv(t)
	r, err := gitx.New(os.Environ)
	if err != nil {
		t.Skip("git is not available")
	}

	makeLoom := func(t *testing.T, manifest, knowledge string, repos []string) string {
		t.Helper()
		base := t.TempDir()
		seed := filepath.Join(base, "seed")
		runGit(t, r, "", "init", "-b", "main", seed)
		p7Write(t, seed, "loom.json", manifest)
		p7Write(t, seed, "knowledge/main/knowledge.json", knowledge)
		runGit(t, r, seed, "add", "-A")
		runGit(t, r, seed, "commit", "-m", "seed")
		bare := filepath.Join(base, "loom.git")
		runGit(t, r, "", "init", "--bare", "-b", "main", bare)
		runGit(t, r, seed, "remote", "add", "origin", "--", bare)
		runGit(t, r, seed, "push", "-u", "origin", "main")
		return bare
	}
	const casimirKnowledge = `{"format":"casimir-1","skills":[],"agents":[],"expose":{"documents":[],"tools":[]}}`

	t.Run("readable loom", func(t *testing.T) {
		loom := makeLoom(t,
			`{"format":"casimir-1","name":"demo","repos":[],"skills":{}}`,
			casimirKnowledge, nil)
		dir := t.TempDir()
		stdout, stderr, code := p7RunAt(t, dir, env, "project", ":join", "--dir", dir, fileURLOf(loom))
		if code != 0 {
			t.Fatalf("project :join = %q/%q/%d, want success", stdout, stderr, code)
		}
		if strings.Count(stderr, "[warn]") != 1 {
			t.Errorf("stderr = %q, want one warning", stderr)
		}
		if !strings.Contains(stderr, "unknown family casimir") ||
			!strings.Contains(stderr, "loom/loom.json") ||
			!strings.Contains(stderr, "knowledge/main/knowledge.json") {
			t.Errorf("stderr = %q, want the joined loom and knowledge files", stderr)
		}
		if strings.Contains(stderr, ".trama-join") {
			t.Errorf("stderr names a temporary path: %q", stderr)
		}
		if _, err := os.Stat(filepath.Join(dir, "demo", "loom", "loom.json")); err != nil {
			t.Errorf("project was not created: %v", err)
		}
	})

	t.Run("unreadable loom", func(t *testing.T) {
		loom := makeLoom(t,
			`{"format":"casimir-1","name":"demo","repos":[],"skills":{},"extra":true}`,
			casimirKnowledge, nil)
		dir := t.TempDir()
		stdout, stderr, code := p7RunAt(t, dir, env, "--json", "project", ":join", "--dir", dir, fileURLOf(loom))
		if code != 1 || stderr != "" {
			t.Fatalf("--json project :join = %q/%q/%d, want E_FORMAT_NEWER", stdout, stderr, code)
		}
		var envelope struct {
			OK    bool `json:"ok"`
			Error *struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
			t.Fatalf("json: %v\n%s", err, stdout)
		}
		if envelope.OK || envelope.Error == nil || envelope.Error.Code != "E_FORMAT_NEWER" {
			t.Errorf("envelope = %+v, want E_FORMAT_NEWER", envelope)
		}
		if entries, err := os.ReadDir(dir); err != nil {
			t.Fatal(err)
		} else if len(entries) != 0 {
			t.Errorf("failed join left entries in %s: %v", dir, entries)
		}
	})

	t.Run("readable pointer from repo", func(t *testing.T) {
		apiBase := t.TempDir()
		apiBare := filepath.Join(apiBase, "api.git")
		runGit(t, r, "", "init", "--bare", "-b", "main", apiBare)
		apiURL := fileURLOf(apiBare)
		loom := makeLoom(t,
			`{"format":"casimir-1","name":"demo","repos":[{"name":"api","url":"`+apiURL+`","branch":"main","knowledge":"main"}],"skills":{}}`,
			casimirKnowledge, nil)

		seed := filepath.Join(apiBase, "seed")
		runGit(t, r, "", "init", "-b", "main", seed)
		p7Write(t, seed, "README.md", "api\n")
		p7Write(t, seed, ".trama-loomref.json",
			`{"format":"casimir-1","loom":"`+fileURLOf(loom)+`"}`)
		runGit(t, r, seed, "add", "-A")
		runGit(t, r, seed, "commit", "-m", "seed")
		runGit(t, r, seed, "remote", "add", "origin", "--", apiBare)
		runGit(t, r, seed, "push", "-u", "origin", "main")

		dir := t.TempDir()
		stdout, stderr, code := p7RunAt(t, dir, env, "project", ":join", "--from", "repo", "--dir", dir, apiURL)
		if code != 0 {
			t.Fatalf("project :join --from repo = %q/%q/%d, want success", stdout, stderr, code)
		}
		if strings.Count(stderr, "[warn]") != 1 {
			t.Errorf("stderr = %q, want one warning", stderr)
		}
		if !strings.Contains(stderr, "repos/api/.trama-loomref.json") {
			t.Errorf("stderr = %q, want the final pointer path", stderr)
		}
		if strings.Contains(stderr, ".trama-join") || strings.Contains(stderr, "trama-join-repo") {
			t.Errorf("stderr names a temporary path: %q", stderr)
		}
	})
}
