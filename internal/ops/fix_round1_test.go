package ops_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func TestMCPPushRejectsMetadataURLSecrets(t *testing.T) {
	t.Parallel()
	const secret = "invented-meta-secret-8813"
	cases := map[string]string{
		"common userinfo": `{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"authServerMetadataUrl":"https://u:` + secret + `@h/x"}}`,
		"common query":    `{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"authServerMetadataUrl":"https://h/x?token=` + secret + `"}}`,
		"override camel":  `{"format":"cherenkov-1","type":"remote","url":"https://x","opencode":{"oauth":{"authServerMetadataUrl":"https://u:` + secret + `@h/x"}}}`,
		"override query":  `{"format":"cherenkov-1","type":"remote","url":"https://x","opencode":{"oauth":{"authServerMetadataUrl":"https://h/x?token=` + secret + `"}}}`,
		"override snake":  `{"format":"cherenkov-1","type":"remote","url":"https://x","opencode":{"oauth":{"auth_server_metadata_url":"https://h/x#access_token=` + secret + `"}}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRunnerWithHome(t, true)
			bare := newEmptyBare(t, r)
			root := newLoomProject(t, r, bare)
			writeMCP(t, root, "db", body)
			_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
			if !failure.Is(err, failure.CodeLoomSecretSuspect) {
				t.Fatalf("PushLoom error = %v, want E_LOOM_SECRET_SUSPECT", err)
			}
			var ferr *failure.Error
			if !errors.As(err, &ferr) {
				t.Fatal(err)
			}
			for _, value := range ferr.Params {
				if strings.Contains(value, secret) {
					t.Errorf("error leaked value: %+v", ferr.Params)
				}
			}
			status := run(t, r, filepath.Join(root, "loom"), "status", "--porcelain", "--untracked-files=all")
			if !strings.Contains(status, "knowledge/main/mcp/db.json") {
				t.Errorf("file was staged or committed: %q", status)
			}
		})
	}
}

func TestMCPPushAcceptsCleanMetadataURLOverride(t *testing.T) {
	t.Parallel()
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	writeMCP(t, root, "remote", `{
  "format": "cherenkov-1",
  "type": "remote",
  "url": "https://example.com/mcp",
  "opencode": {"oauth": {"authServerMetadataUrl": "https://h/.well-known/x"}}
}`)
	result, err := pushLoom(t, r, root, ops.LoomPushOptions{})
	if err != nil {
		t.Fatalf("PushLoom: %v", err)
	}
	if !result.Committed {
		t.Error("nothing was committed")
	}
}

func TestMCPPushHeaderHeuristicAndExplicitFlags(t *testing.T) {
	t.Parallel()
	const secret = "invented-header-secret-6642"

	t.Run("non-headers are safe", func(t *testing.T) {
		r := newRunnerWithHome(t, true)
		bare := newEmptyBare(t, r)
		root := newLoomProject(t, r, bare)
		writeMCP(t, root, "ok", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["--sort=key:asc", "{\"apiKey\":\"${X}\"}"]
}`)
		if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
			t.Fatalf("PushLoom: %v", err)
		}
	})

	cases := map[string]string{
		"--header separate": `["--header","Authorization: ` + secret + `"]`,
		"--header equals":   `["--header=Authorization: ` + secret + `"]`,
		"-H separate":       `["-H","Authorization: ` + secret + `"]`,
		"-H equals":         `["-H=Authorization: ` + secret + `"]`,
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRunnerWithHome(t, true)
			bare := newEmptyBare(t, r)
			root := newLoomProject(t, r, bare)
			writeMCP(t, root, "db", `{"format":"cherenkov-1","type":"local","command":"npx","args":`+args+`}`)
			_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
			if !failure.Is(err, failure.CodeLoomSecretSuspect) {
				t.Fatalf("PushLoom error = %v, want E_LOOM_SECRET_SUSPECT", err)
			}
			var ferr *failure.Error
			if !errors.As(err, &ferr) {
				t.Fatal(err)
			}
			for _, value := range ferr.Params {
				if strings.Contains(value, secret) {
					t.Errorf("error leaked value: %+v", ferr.Params)
				}
			}
		})
	}
}

func TestMCPPushRejectsDuplicateKeys(t *testing.T) {
	t.Parallel()
	const secret = "invented-dup-secret-2291"
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	writeMCP(t, root, "db", `{"format":"cherenkov-1","type":"local","command":"x","args":["--token","`+secret+`"],"args":[]}`)
	_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
	if !failure.Is(err, failure.CodeFormatInvalid) {
		t.Fatalf("PushLoom error = %v, want E_FORMAT_INVALID", err)
	}
	var ferr *failure.Error
	if !errors.As(err, &ferr) {
		t.Fatal(err)
	}
	if !strings.Contains(ferr.Params["file"], "knowledge/main/mcp/db.json") {
		t.Errorf("file param = %q", ferr.Params["file"])
	}
	for _, value := range ferr.Params {
		if strings.Contains(value, secret) {
			t.Errorf("error leaked value: %+v", ferr.Params)
		}
	}
	status := run(t, r, filepath.Join(root, "loom"), "status", "--porcelain", "--untracked-files=all")
	if !strings.Contains(status, "knowledge/main/mcp/db.json") {
		t.Errorf("file was staged or committed: %q", status)
	}
}
