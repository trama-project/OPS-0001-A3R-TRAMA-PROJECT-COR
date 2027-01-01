package ops_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
)

func TestPln0034AddFalsePositivesAndPlaceholderWarning(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root := newProject(t, r, loomURL)
	const marker = "sk-your-key"
	input := `{
  "mcpServers": {
    "srv": {
      "command": "npx",
      "args": ["--no-auth", "srv", "--use-auth", "-v", "--api-key", "` + marker + `", "--dir", "<path>", "Bearer ${T}", "{\"auth\":true}"]
    }
  }
}`
	result, err := ops.AddMCP(addOpts(root, input, func(string) bool { return true }))
	if err != nil {
		t.Fatalf("AddMCP: %v", err)
	}
	found := false
	for _, w := range result.Warnings {
		if w.Code == ops.WMCPPlaceholder {
			if w.Params["name"] != "srv" || w.Params["var"] != "SRV_API_KEY" {
				t.Errorf("placeholder warning params = %+v", w.Params)
			}
			found = true
		}
		for _, value := range w.Params {
			if strings.Contains(value, marker) {
				t.Errorf("warning leaked marker: %+v", w)
			}
		}
	}
	if !found {
		t.Errorf("warnings = %+v, want W_MCP_PLACEHOLDER", result.Warnings)
	}
	data, err := os.ReadFile(filepath.Join(root, "loom", "knowledge", "main", "mcp", "srv.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), marker) {
		t.Errorf("written file leaked marker: %s", data)
	}
	if !strings.Contains(string(data), `"${SRV_API_KEY}"`) {
		t.Errorf("written file lacks substituted variable: %s", data)
	}
	hasPath := false
	for _, arg := range result.Servers[0].Def.Args {
		if arg == "<path>" {
			hasPath = true
		}
	}
	if !hasPath {
		t.Errorf("non-sensitive placeholder changed: %v", result.Servers[0].Def.Args)
	}
}

func TestPln0034PushDetectsLiteralSecretsEverywhere(t *testing.T) {
	skipShort(t)
	cases := map[string]string{
		"command token":      `{"format":"cherenkov-1","type":"local","command":"run sk-invented-123456","args":[]}`,
		"command connection": `{"format":"cherenkov-1","type":"local","command":"srv Password=invented-pass;","args":[]}`,
		"command json":       `{"format":"cherenkov-1","type":"local","command":"srv {\"api_key\":\"invented-pass\"}","args":[]}`,
		"command flag":       `{"format":"cherenkov-1","type":"local","command":"srv --api-key invented-pass","args":[]}`,
		"args token":         `{"format":"cherenkov-1","type":"local","command":"npx","args":["--x","sk-invented-123456"]}`,
		"args connection":    `{"format":"cherenkov-1","type":"local","command":"npx","args":["Server=x;Password=invented-pass;"]}`,
		"args json":          `{"format":"cherenkov-1","type":"local","command":"npx","args":["{\"api_key\":\"invented-pass\"}"]}`,
		"args embedded flag": `{"format":"cherenkov-1","type":"local","command":"sh","args":["-c","srv --api-key invented-pass"]}`,
		"args single dash":   `{"format":"cherenkov-1","type":"local","command":"npx","args":["--api-key","-inventedPass"]}`,
		"url path token":     `{"format":"cherenkov-1","type":"remote","url":"https://example.com/sk-invented-123456"}`,
		"url query token":    `{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp?ref=sk-invented-123456"}`,
		"oauth string":       `{"format":"cherenkov-1","type":"remote","url":"https://example.com","oauth":{"clientId":"sk-invented-123456"}}`,
		"override oauth":     `{"format":"cherenkov-1","type":"remote","url":"https://example.com","opencode":{"oauth":{"clientId":"sk-invented-123456"}}}`,
		"env key":            `{"format":"cherenkov-1","type":"local","command":"npx","env":{"sk-invented-123456":"${X}"}}`,
		"headers key":        `{"format":"cherenkov-1","type":"remote","url":"https://example.com","headers":{"sk-invented-123456":"${X}"}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRunnerWithHome(t, true)
			bare := newEmptyBare(t, r)
			root := newLoomProject(t, r, bare)
			writeMCP(t, root, "bad", body)
			_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
			if !failure.Is(err, failure.CodeLoomSecretSuspect) {
				t.Fatalf("PushLoom error = %v, want E_LOOM_SECRET_SUSPECT", err)
			}
			var ferr *failure.Error
			if errors.As(err, &ferr) {
				for _, value := range ferr.Params {
					if strings.Contains(value, "invented") {
						t.Errorf("error leaked value: %+v", ferr.Params)
					}
				}
				if strings.Contains(ferr.Params["files"], "bad.json") == false {
					t.Errorf("error does not name the file: %+v", ferr.Params)
				}
			}
			loom := filepath.Join(root, "loom")
			if out := run(t, r, loom, "status", "--porcelain", "--untracked-files=all"); !strings.Contains(out, "bad.json") {
				t.Errorf("secret file staged or committed: %q", out)
			}
		})
	}
}

func TestPln0034LinkOmitsSecretAndListMasksIt(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root, loom := newAgentProject(t, r)
	const secret = "sk-invented-link-7782"
	writeMCP(t, root, "srv", `{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp"}`)

	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", Repos: "api", ReposSet: true, URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "opencode", Repos: "api", ReposSet: true, URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	claudeFile := filepath.Join(root, "repos", "api", ".mcp.json")
	openFile := filepath.Join(root, "repos", "api", "opencode.json")
	for _, path := range []string{claudeFile, openFile} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "srv") {
			t.Errorf("%s lacks healthy server: %s", path, data)
		}
	}

	secretBody := `{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp?token=` + secret + `"}`
	writeMCP(t, root, "srv", secretBody)
	linked, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	wantWarn := false
	for _, w := range linked.Warnings {
		if w.Code == ops.WMCPSecret {
			if w.Params["name"] != "srv" || w.Params["path"] != "loom/knowledge/main/mcp/srv.json" {
				t.Errorf("warning params = %+v", w.Params)
			}
			wantWarn = true
		}
	}
	if !wantWarn {
		t.Errorf("warnings = %+v, want W_MCP_SECRET", linked.Warnings)
	}
	for _, path := range []string{claudeFile, openFile} {
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			t.Fatal(err)
		}
		if strings.Contains(string(data), secret) || strings.Contains(string(data), "srv") {
			t.Errorf("materialized file kept secret server: %s", data)
		}
	}
	canonical, err := os.ReadFile(filepath.Join(loom, "knowledge", "main", "mcp", "srv.json"))
	if err != nil || string(canonical) != secretBody {
		t.Errorf("loom file changed: %q %v", canonical, err)
	}

	statuses, warnings, err := ops.ListMCP(root, allowFile)
	if err != nil {
		t.Fatal(err)
	}
	foundStatus := false
	for _, status := range statuses {
		if status.Name == "srv" && status.Layer == "main" {
			foundStatus = true
			if strings.Contains(status.Target, secret) {
				t.Errorf("mcp :list target leaked secret: %q", status.Target)
			}
			if len(status.Agents) != 0 {
				t.Errorf("mcp :list agents for omitted server = %v", status.Agents)
			}
		}
	}
	if !foundStatus {
		t.Errorf("statuses = %+v", statuses)
	}
	foundWarn := false
	for _, w := range warnings {
		if w.Code == ops.WMCPSecret {
			foundWarn = true
			for _, value := range w.Params {
				if strings.Contains(value, secret) {
					t.Errorf("warning leaked secret: %+v", w.Params)
				}
			}
		}
	}
	if !foundWarn {
		t.Errorf("warnings = %+v, want W_MCP_SECRET", warnings)
	}

	report, err := ops.Doctor(r, ops.DoctorOptions{Root: root, URLPolicy: allowFile,
		LookPath: func(string) (string, error) { return "", errors.New("missing") }})
	if err != nil {
		t.Fatal(err)
	}
	foundFinding := false
	for _, finding := range report.Findings {
		for _, value := range finding.Params {
			if strings.Contains(value, secret) {
				t.Errorf("doctor finding leaked secret: %+v", finding)
			}
		}
		if finding.Code == ops.WMCPSecret {
			foundFinding = true
			if finding.Params["name"] != "srv" || finding.Params["path"] != "loom/knowledge/main/mcp/srv.json" {
				t.Errorf("finding = %+v", finding)
			}
		}
	}
	if !foundFinding {
		t.Errorf("findings = %+v, want W_MCP_SECRET", report.Findings)
	}
}

func TestPln0034LinkSecretSkipsTrustAndProjectMode(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	const secret = "sk-invented-local-9931"
	writeMCP(t, root, "loc", `{"format":"cherenkov-1","type":"local","command":"npx","args":["--token","`+secret+`"]}`)
	asked := 0
	confirm := func(mcp.TrustRequest) (bool, error) {
		asked++
		return true, nil
	}
	result, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", Repos: "api", ReposSet: true,
		MCP: ops.MCPOptions{GOOS: "linux", Confirm: confirm, LookPath: func(string) (string, error) { return "/bin/true", nil }}, URLPolicy: allowFile})
	if err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	if asked != 0 {
		t.Errorf("trust asked %d times for secret server", asked)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", ".mcp.json")); !os.IsNotExist(err) {
		t.Errorf("secret server materialized: %v", err)
	}
	found := false
	for _, w := range result.Warnings {
		if w.Code == ops.WMCPSecret {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v, want W_MCP_SECRET", result.Warnings)
	}

	// Project mode with OpenCode: healthy first, then secret added by hand.
	root2, _ := newAgentProject(t, r)
	writeMCP(t, root2, "srv", `{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp"}`)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root2, Name: "opencode", Mode: "project", URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	openFile := filepath.Join(root2, "opencode.json")
	data, err := os.ReadFile(openFile)
	if err != nil || !strings.Contains(string(data), "srv") {
		t.Fatalf("healthy project opencode.json = %q %v", data, err)
	}
	writeMCP(t, root2, "srv", `{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp?token=sk-invented-proj-4410"}`)
	linked, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root2, URLPolicy: allowFile})
	if err != nil {
		t.Fatal(err)
	}
	found = false
	for _, w := range linked.Warnings {
		if w.Code == ops.WMCPSecret {
			found = true
		}
	}
	if !found {
		t.Errorf("project mode warnings = %+v, want W_MCP_SECRET", linked.Warnings)
	}
	data, err = os.ReadFile(openFile)
	if err != nil || strings.Contains(string(data), "srv") || strings.Contains(string(data), "sk-invented-proj") {
		t.Errorf("project opencode.json kept secret server: %q %v", data, err)
	}
}

func TestPln0034RepoLayerSecretShadowsMain(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	root, _ := newAgentProject(t, r)
	writeMCP(t, root, "db", `{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp"}`)
	if _, err := ops.NewKnowledge(root, "backend"); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.AssignKnowledge(r, root, "api", "backend", allowFile); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "loom"), "knowledge/backend/mcp/db.json",
		`{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp?token=sk-invented-layer-4420"}`)
	if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", Repos: "api", ReposSet: true, URLPolicy: allowFile}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "repos", "api", ".mcp.json")); !os.IsNotExist(err) {
		t.Errorf("repo secret layer fell back to main: %v", err)
	}
	statuses, warnings, err := ops.ListMCP(root, allowFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range statuses {
		if status.Layer == "backend" && status.Name == "db" && len(status.Agents) != 0 {
			t.Errorf("secret backend server listed agents: %+v", status)
		}
	}
	found := false
	for _, w := range warnings {
		if w.Code == ops.WMCPSecret && w.Params["path"] == "loom/knowledge/backend/mcp/db.json" {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %+v, want W_MCP_SECRET for backend", warnings)
	}
}

func TestPln0034MaskCoversDetectionCases(t *testing.T) {
	skipShort(t)
	cases := map[string]string{
		"command token":      `{"format":"cherenkov-1","type":"local","command":"run sk-invented-123456","args":[]}`,
		"command connection": `{"format":"cherenkov-1","type":"local","command":"srv Password=invented-pass;","args":[]}`,
		"command json":       `{"format":"cherenkov-1","type":"local","command":"srv {\"api_key\":\"invented-pass\"}","args":[]}`,
		"command flag":       `{"format":"cherenkov-1","type":"local","command":"srv --api-key invented-pass","args":[]}`,
		"args token":         `{"format":"cherenkov-1","type":"local","command":"npx","args":["--x","sk-invented-123456"]}`,
		"args connection":    `{"format":"cherenkov-1","type":"local","command":"npx","args":["Server=x;Password=invented-pass;"]}`,
		"args json":          `{"format":"cherenkov-1","type":"local","command":"npx","args":["{\"api_key\":\"invented-pass\"}"]}`,
		"args embedded flag": `{"format":"cherenkov-1","type":"local","command":"sh","args":["-c","srv --api-key invented-pass"]}`,
		"args single dash":   `{"format":"cherenkov-1","type":"local","command":"npx","args":["--api-key","-inventedPass"]}`,
		"url path token":     `{"format":"cherenkov-1","type":"remote","url":"https://example.com/sk-invented-123456"}`,
		"url query token":    `{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp?ref=sk-invented-123456"}`,
		"url query param":    `{"format":"cherenkov-1","type":"remote","url":"https://example.com/mcp?token=invented-pass"}`,
		"oauth string":       `{"format":"cherenkov-1","type":"remote","url":"https://example.com","oauth":{"clientId":"sk-invented-123456"}}`,
		"override oauth":     `{"format":"cherenkov-1","type":"remote","url":"https://example.com","opencode":{"oauth":{"clientId":"sk-invented-123456"}}}`,
		"env key":            `{"format":"cherenkov-1","type":"local","command":"npx","env":{"sk-invented-123456":"${X}"}}`,
		"headers key":        `{"format":"cherenkov-1","type":"remote","url":"https://example.com","headers":{"sk-invented-123456":"${X}"}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRunnerWithHome(t, true)
			root := newProject(t, r, loomURL)
			writeMCP(t, root, "bad", body)
			statuses, _, err := ops.ListMCP(root, allowFile)
			if err != nil {
				t.Fatal(err)
			}
			for _, status := range statuses {
				if strings.Contains(status.Target, "invented") || strings.Contains(status.Target, "sk-") {
					t.Errorf("mcp :list target leaked secret: %q", status.Target)
				}
			}
			shown, err := ops.ShowMCP(ops.MCPShowOptions{Root: root, Name: "bad", URLPolicy: allowFile})
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range shown.Entries {
				text := string(entry.DefinitionBytes) + string(entry.Claude) + string(entry.OpenCode) + entry.Reason
				if strings.Contains(text, "invented") || strings.Contains(text, "sk-") {
					t.Errorf("mcp :show leaked secret: %s", text)
				}
			}
		})
	}
}

func TestPln0034InsecureExtensionSecretInLinkListDoctorAndPush(t *testing.T) {
	skipShort(t)
	for _, ext := range []string{".JSON", ".Json"} {
		t.Run("link-list-doctor"+ext, func(t *testing.T) {
			r := newRunnerWithHome(t, true)
			root, loom := newAgentProject(t, r)
			name := "rem" + ext
			path := "knowledge/main/mcp/" + name
			write(t, loom, path, `{"format":"cherenkov-1","type":"remote","url":"https://h.example/mcp"}`)
			if _, err := ops.AddAgent(r, ops.AgentAddOptions{Root: root, Name: "claude", Repos: "api", ReposSet: true, URLPolicy: allowFile}); err != nil {
				t.Fatal(err)
			}
			claudeFile := filepath.Join(root, "repos", "api", ".mcp.json")
			data, err := os.ReadFile(claudeFile)
			if err != nil || !strings.Contains(string(data), "rem") {
				t.Fatalf("healthy server not materialized: %q %v", data, err)
			}

			const secret = "INVENTEDsecret444"
			secretBody := `{"format":"cherenkov-1","type":"remote","url":"https://h.example/mcp?token=` + secret + `"}`
			write(t, loom, path, secretBody)
			wantPath := "loom/" + path

			linked, err := ops.LinkProject(r, ops.ProjectLinkOptions{Root: root, URLPolicy: allowFile})
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, w := range linked.Warnings {
				for _, value := range w.Params {
					if strings.Contains(value, secret) {
						t.Errorf("link warning leaked secret: %+v", w.Params)
					}
				}
				if w.Code == ops.WMCPSecret && w.Params["path"] == wantPath {
					found = true
				}
			}
			if !found {
				t.Errorf("link warnings = %+v, want W_MCP_SECRET with path %s", linked.Warnings, wantPath)
			}
			data, err = os.ReadFile(claudeFile)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if strings.Contains(string(data), secret) || strings.Contains(string(data), "rem") {
				t.Errorf("agent file kept secret server: %s", data)
			}

			statuses, warnings, err := ops.ListMCP(root, allowFile)
			if err != nil {
				t.Fatal(err)
			}
			found = false
			for _, status := range statuses {
				if status.Name == "rem" && status.Layer == "main" {
					if strings.Contains(status.Target, secret) || strings.Contains(status.Target, "INVENTED") {
						t.Errorf("list target leaked secret: %q", status.Target)
					}
					if len(status.Agents) != 0 {
						t.Errorf("list agents for secret server = %v", status.Agents)
					}
				}
			}
			for _, w := range warnings {
				for _, value := range w.Params {
					if strings.Contains(value, secret) {
						t.Errorf("list warning leaked secret: %+v", w.Params)
					}
				}
				if w.Code == ops.WMCPSecret && w.Params["path"] == wantPath {
					found = true
				}
			}
			if !found {
				t.Errorf("list warnings = %+v, want W_MCP_SECRET with path %s", warnings, wantPath)
			}

			report, err := ops.Doctor(r, ops.DoctorOptions{Root: root, URLPolicy: allowFile,
				LookPath: func(string) (string, error) { return "", errors.New("missing") }})
			if err != nil {
				t.Fatal(err)
			}
			found = false
			for _, finding := range report.Findings {
				for _, value := range finding.Params {
					if strings.Contains(value, secret) {
						t.Errorf("doctor finding leaked secret: %+v", finding)
					}
				}
				if finding.Code == ops.WMCPSecret && finding.Params["path"] == wantPath {
					found = true
				}
			}
			if !found {
				t.Errorf("doctor findings = %+v, want W_MCP_SECRET with path %s", report.Findings, wantPath)
			}
		})
		t.Run("push"+ext, func(t *testing.T) {
			r := newRunnerWithHome(t, true)
			bare := newEmptyBare(t, r)
			root := newLoomProject(t, r, bare)
			const secret = "INVENTEDsecret444"
			path := "knowledge/main/mcp/rem" + ext
			write(t, filepath.Join(root, "loom"), path,
				`{"format":"cherenkov-1","type":"remote","url":"https://h.example/mcp?token=`+secret+`"}`)
			_, err := pushLoom(t, r, root, ops.LoomPushOptions{})
			if !failure.Is(err, failure.CodeLoomSecretSuspect) {
				t.Fatalf("PushLoom error = %v, want E_LOOM_SECRET_SUSPECT", err)
			}
			var ferr *failure.Error
			if errors.As(err, &ferr) {
				if !strings.Contains(ferr.Params["files"], "rem"+ext) {
					t.Errorf("error does not name the file: %+v", ferr.Params)
				}
				for _, value := range ferr.Params {
					if strings.Contains(value, secret) {
						t.Errorf("push error leaked secret: %+v", ferr.Params)
					}
				}
			}
		})
	}
}

func TestPln0034PushAcceptsFalsePositives(t *testing.T) {
	skipShort(t)
	r := newRunnerWithHome(t, true)
	bare := newEmptyBare(t, r)
	root := newLoomProject(t, r, bare)
	writeMCP(t, root, "ok", `{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["--no-auth", "srv", "--no-password", "db", "--auth", "none", "--token-file", "/x",
    "--auth-type", "oauth", "--key-path", "./k", "--api-key", "${API_KEY}", "--use-auth", "-v",
    "task-runner-server", "--dir", "<path>", "Bearer ${T}", "{\"auth\":true}",
    "API_KEY=\"${API_KEY}\" tool", "API_KEY='${API_KEY}' tool"]
}`)
	if _, err := pushLoom(t, r, root, ops.LoomPushOptions{}); err != nil {
		t.Fatalf("PushLoom rejected false positives: %v", err)
	}
}
