package migrate_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/migrate"
)

func TestCherenkovFamilyRegistered(t *testing.T) {
	if !formatid.KnownFamily("cherenkov") {
		t.Fatal("cherenkov family is not registered")
	}
	pred, ok := formatid.Predecessor("cherenkov")
	if !ok || pred != "" {
		t.Errorf("Predecessor(cherenkov) = %q, %v; want empty, true", pred, ok)
	}
	cherenkov1 := formatid.ID{Family: "cherenkov", Version: 1}
	for _, kind := range []string{
		migrate.KindManifest, migrate.KindKnowledge, migrate.KindMCP, migrate.KindLedger,
		migrate.KindPointer, migrate.KindState, migrate.KindConfig,
	} {
		if got := migrate.Default().Supported(kind); got != cherenkov1 {
			t.Errorf("Supported(%s) = %s, want cherenkov-1", kind, got.String())
		}
		status, err := migrate.Check(kind, cherenkov1)
		if err != nil || status != migrate.UpToDate {
			t.Errorf("Check(%s, cherenkov-1) = %v, %v; want UpToDate", kind, status, err)
		}
		_, err = migrate.Check(kind, formatid.ID{Family: "cherenkov", Version: 2})
		requireFailure(t, err, failure.CodeFormatNewer, "error.format.newer")
		_, err = migrate.Check(kind, formatid.ID{Family: "casimir", Version: 1})
		requireFailure(t, err, failure.CodeFormatNewer, "error.format.family_unknown")
	}
}

func TestCherenkovStepPreservesEveryOtherByte(t *testing.T) {
	cases := []struct {
		name string
		kind string
		data string
	}{
		{
			name: "no final newline",
			kind: migrate.KindPointer,
			data: `{"format":1,"url":"https://example.com/loom?x=1&y=<2>","n":12345678901234567890}`,
		},
		{
			name: "final newline",
			kind: migrate.KindPointer,
			data: "{\"url\":\"https://example.com/loom?x=1&y=<2>\",\"format\":1,\"n\":12345678901234567890}\n",
		},
		{
			name: "manifest -2 key order",
			kind: migrate.KindManifest,
			data: "{\n    \"name\":\"demo\",\n    \"format\":2,\n    \"repos\":[{\"name\":\"api\",\"url\":\"https://example.com/a?x=1&y=<z>\",\"knowledge\":\"main\",\"branch\":\"main\"}],\n    \"skills\":{}\n}\n",
		},
		{
			name: "mcp -2",
			kind: migrate.KindMCP,
			data: `{"type":"remote","format":2,"url":"https://example.com/mcp?a=1&b=<2>","n":99999999999999999999}`,
		},
		{
			name: "knowledge -1",
			kind: migrate.KindKnowledge,
			data: "{\"agents\":[\"claude\"],\"skills\":[\"*\"],\"expose\":{\"tools\":[],\"documents\":[]},\"format\":1}\n",
		},
		{
			name: "state -1",
			kind: migrate.KindState,
			data: `{"createdWith":"1.7.0","format":1,"agents":{},"materialized":[],"excludeBlocks":[]}`,
		},
		{
			name: "ledger -1",
			kind: migrate.KindLedger,
			data: `{"entries":[],"format":1}`,
		},
		{
			name: "config -1",
			kind: migrate.KindConfig,
			data: `{"lang":"es","format":1}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, changed, err := migrate.Run(tc.kind, []byte(tc.data))
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if !changed {
				t.Fatal("changed = false, want true")
			}
			want := strings.Replace(tc.data, `"format":1`, `"format":"cherenkov-1"`, 1)
			want = strings.Replace(want, `"format": 2`, `"format": "cherenkov-1"`, 1)
			want = strings.Replace(want, `"format":2`, `"format":"cherenkov-1"`, 1)
			if string(out) != want {
				t.Errorf("output bytes differ:\n got: %s\nwant: %s", out, want)
			}
			again, changed, err := migrate.Run(tc.kind, out)
			if err != nil || changed || !bytes.Equal(again, out) {
				t.Errorf("second Run: changed=%v err=%v bytes equal=%v", changed, err, bytes.Equal(again, out))
			}
		})
	}
}

func TestCherenkovStepChangesTheKeyGoUsesWhenDuplicated(t *testing.T) {
	// Go reads the last matching top-level key, case-insensitively. Only that
	// value changes; the earlier duplicates stay byte for byte.
	inputs := []struct {
		name string
		data string
		want string
	}{
		{
			name: "repeated lowercase",
			data: `{"format":1,"n":5,"format":1,"url":"https://x?a=1&b=<2>"}`,
			want: `{"format":1,"n":5,"format":"cherenkov-1","url":"https://x?a=1&b=<2>"}`,
		},
		{
			name: "case variant last",
			data: `{"format":1,"Format":1,"n":5}`,
			want: `{"format":1,"Format":"cherenkov-1","n":5}`,
		},
		{
			name: "case variant first",
			data: `{"FORMAT":1,"format":1,"n":5}`,
			want: `{"FORMAT":1,"format":"cherenkov-1","n":5}`,
		},
	}
	for _, tc := range inputs {
		t.Run(tc.name, func(t *testing.T) {
			out, changed, err := migrate.Run(migrate.KindPointer, []byte(tc.data))
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if !changed || string(out) != tc.want {
				t.Errorf("Run = %s, %v; want %s", out, changed, tc.want)
			}
		})
	}
}

func TestCherenkovChainFromFormatOneKeepsFinalNewline(t *testing.T) {
	manifest := "{\"format\":1,\"name\":\"demo\",\"repos\":[{\"name\":\"api\",\"url\":\"https://github.com/x/api\",\"branch\":\"main\",\"knowledge\":\"\"}],\"skills\":{}}\n"
	out, changed, err := migrate.Run(migrate.KindManifest, []byte(manifest))
	if err != nil || !changed {
		t.Fatalf("Run manifest: changed=%v err=%v", changed, err)
	}
	if !bytes.HasSuffix(out, []byte("\n")) {
		t.Errorf("manifest output lost the final newline: %q", out)
	}
	if !bytes.Contains(out, []byte(`"format": "cherenkov-1"`)) || !bytes.Contains(out, []byte(`"knowledge": "main"`)) {
		t.Errorf("manifest output = %s", out)
	}

	mcp := "{\"format\":1,\"type\":\"remote\",\"url\":\"https://example.com/mcp\",\"repos\":[\"*\"]}\n"
	out, changed, err = migrate.Run(migrate.KindMCP, []byte(mcp))
	if err != nil || !changed {
		t.Fatalf("Run MCP: changed=%v err=%v", changed, err)
	}
	if !bytes.HasSuffix(out, []byte("\n")) {
		t.Errorf("MCP output lost the final newline: %q", out)
	}
	if !bytes.Contains(out, []byte(`"format": "cherenkov-1"`)) || bytes.Contains(out, []byte(`"repos"`)) {
		t.Errorf("MCP output = %s", out)
	}

	_, _, err = migrate.Run(migrate.KindMCP, []byte(`{"format":1,"type":"remote","url":"https://example.com/mcp","repos":["api"]}`))
	requireFailure(t, err, failure.CodeMigrationMCPRepos, "error.migration.mcp_repos")
}

func TestEnsureNoPendingPendingPull(t *testing.T) {
	root, _ := projectFixture(t)
	// All project files current except the manifest, which is pending.
	for path, content := range map[string]string{
		filepath.Join(root, ".trama", "state.json"):                        `{"format":"cherenkov-1","createdWith":"test","agents":{},"materialized":[],"excludeBlocks":[]}`,
		filepath.Join(root, "loom", "knowledge", "main", "knowledge.json"): `{"format":"cherenkov-1","skills":["*"],"agents":["claude"],"expose":{"documents":[],"tools":[]}}`,
		filepath.Join(root, "repos", "api", ".trama-loomref.json"):         `{"format":"cherenkov-1","loom":"https://github.com/x/loom"}`,
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "loom", "loom.json"),
		[]byte(`{"format":1,"name":"demo","repos":[{"name":"api","url":"https://github.com/x/api","branch":"main","knowledge":"main"}],"skills":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	err := migrate.EnsureNoPending(root)
	requireFailure(t, err, failure.CodeMigratePending, "error.migrate.pending_pull")
	var ferr *failure.Error
	if !errors.As(err, &ferr) || ferr.Params["repo"] != "api" {
		t.Errorf("error params = %+v, want repo api", ferr)
	}
}
