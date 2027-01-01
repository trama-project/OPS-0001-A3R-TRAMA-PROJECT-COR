package mcp

import (
	"strings"
	"testing"
)

func importClaudeOK(t *testing.T, body string) Imported {
	t.Helper()
	imported, invalid, err := FromClaude([]byte(body))
	if err != nil {
		t.Fatalf("FromClaude: %v", err)
	}
	if len(invalid) != 0 || len(imported) != 1 {
		t.Fatalf("imported=%+v invalid=%+v", imported, invalid)
	}
	return imported[0]
}

func importOpenCodeOK(t *testing.T, body string) Imported {
	t.Helper()
	imported, invalid, err := FromOpenCode([]byte(body))
	if err != nil {
		t.Fatalf("FromOpenCode: %v", err)
	}
	if len(invalid) != 0 || len(imported) != 1 {
		t.Fatalf("imported=%+v invalid=%+v", imported, invalid)
	}
	return imported[0]
}

func warningFields(item Imported) string {
	for _, warning := range item.Warnings {
		if warning.Code == ImportWarnField {
			return warning.Params["fields"]
		}
	}
	return ""
}

func TestImportClaudeOAuthCommonFields(t *testing.T) {
	cases := []struct {
		name  string
		oauth string
		want  string
	}{
		{"callbackPort", `{"callbackPort":8080}`, `"callbackPort":8080`},
		{"scopes", `{"scopes":"a b"}`, `"scope":"a b"`},
		{"metadata url", `{"authServerMetadataUrl":"https://h/.well-known/x"}`, `"authServerMetadataUrl":"https://h/.well-known/x"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			item := importClaudeOK(t, `{"mcpServers":{"r":{"type":"http","url":"https://example.com/mcp","oauth":`+tc.oauth+`}}}`)
			if item.Def.OAuth == nil || !strings.Contains(string(item.Def.OAuth), tc.want) {
				t.Errorf("common oauth = %s, want %s", item.Def.OAuth, tc.want)
			}
			if item.Def.OpenCode["oauth"] != nil {
				t.Errorf("Claude import wrote opencode.oauth: %s", item.Def.OpenCode["oauth"])
			}
		})
	}
}

func TestImportClaudeOAuthDroppedWhenNotCommon(t *testing.T) {
	cases := map[string]string{
		"local":          `{"mcpServers":{"r":{"command":"npx","oauth":{"callbackPort":8080}}}}`,
		"invalid port":   `{"mcpServers":{"r":{"type":"http","url":"https://example.com/mcp","oauth":{"callbackPort":0}}}}`,
		"invalid scheme": `{"mcpServers":{"r":{"type":"http","url":"https://example.com/mcp","oauth":{"authServerMetadataUrl":"http://h/meta"}}}}`,
		"secret url":     `{"mcpServers":{"r":{"type":"http","url":"https://example.com/mcp","oauth":{"authServerMetadataUrl":"https://u:SECRET@h/x?token=SECRET"}}}}`,
		"false":          `{"mcpServers":{"r":{"type":"http","url":"https://example.com/mcp","oauth":false}}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			item := importClaudeOK(t, body)
			if item.Def.OAuth != nil || item.Def.OpenCode["oauth"] != nil {
				t.Errorf("oauth kept: common=%s opencode=%s", item.Def.OAuth, item.Def.OpenCode["oauth"])
			}
			fields := warningFields(item)
			if !strings.Contains(fields, "oauth") {
				t.Errorf("warning fields = %q, want oauth", fields)
			}
			for _, warning := range item.Warnings {
				for _, value := range warning.Params {
					if strings.Contains(value, "SECRET") {
						t.Errorf("warning leaked secret: %+v", warning)
					}
				}
			}
		})
	}

	t.Run("empty object", func(t *testing.T) {
		item := importClaudeOK(t, `{"mcpServers":{"r":{"type":"http","url":"https://example.com/mcp","oauth":{}}}}`)
		if item.Def.OAuth != nil || item.Def.OpenCode["oauth"] != nil {
			t.Errorf("empty oauth kept: common=%s opencode=%s", item.Def.OAuth, item.Def.OpenCode["oauth"])
		}
		if strings.Contains(warningFields(item), "oauth") {
			t.Errorf("empty oauth warned: %q", warningFields(item))
		}
	})
}

func TestImportOpenCodeOAuthLiteralMetadataURL(t *testing.T) {
	item := importOpenCodeOK(t, `{"mcp":{"servers":{"r":{"type":"remote","url":"https://example.com/mcp","oauth":{"clientId":"my-id","clientSecret":"my-secret","authServerMetadataUrl":"https://h/.well-known/x"}}}}}`)
	if item.Def.OAuth != nil || item.Def.OpenCode["oauth"] == nil {
		t.Fatalf("override oauth = common %s opencode %s", item.Def.OAuth, item.Def.OpenCode["oauth"])
	}
	override := string(item.Def.OpenCode["oauth"])
	if !strings.Contains(override, `"authServerMetadataUrl":"https://h/.well-known/x"`) {
		t.Errorf("literal metadata URL lost: %s", override)
	}
	if strings.Contains(override, "my-secret") || strings.Contains(override, "my-id") {
		t.Errorf("override kept literals: %s", override)
	}

	common := importOpenCodeOK(t, `{"mcp":{"servers":{"r":{"type":"remote","url":"https://example.com/mcp","oauth":{"clientId":"id","auth_server_metadata_url":"https://h/.well-known/x"}}}}}`)
	if common.Def.OAuth == nil || common.Def.OpenCode["oauth"] != nil {
		t.Errorf("opencode common oauth = %s override %s", common.Def.OAuth, common.Def.OpenCode["oauth"])
	}
}

func TestFormatOAuthMetadataURLRule(t *testing.T) {
	valid := []string{
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"authServerMetadataUrl":"https://h/.well-known/x?page=2"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","opencode":{"oauth":{"authServerMetadataUrl":"https://h/.well-known/x"}}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","opencode":{"oauth":{"auth_server_metadata_url":"https://h/.well-known/x"}}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","opencode":{"oauth":{"authServerMetadataUrl":"https://h/x?token=${T}"}}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","opencode":{"oauth":{"authServerMetadataUrl":"${META}"}}}`,
	}
	for _, body := range valid {
		if _, err := Parse([]byte(body)); err != nil {
			t.Errorf("valid rejected: %v (%s)", err, body)
		}
	}
	invalid := []string{
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"authServerMetadataUrl":"https://u:SECRET@h/x"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"authServerMetadataUrl":"https://u@h/x"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"authServerMetadataUrl":"https://h/x?token=SECRET"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"authServerMetadataUrl":"https://h/x#access_token=SECRET"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","opencode":{"oauth":{"authServerMetadataUrl":"https://u:SECRET@h/x"}}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","opencode":{"oauth":{"authServerMetadataUrl":"https://h/x?token=SECRET"}}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","opencode":{"oauth":{"auth_server_metadata_url":"https://h/x#access_token=SECRET"}}}`,
	}
	for _, body := range invalid {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("invalid accepted: %s", body)
		}
	}
}

func TestImportLowercaseBearerPrefix(t *testing.T) {
	item := importClaudeOK(t, `{"mcpServers":{"r":{"type":"http","url":"https://x","headers":{"authorization":"bearer X","x-ref":"bearer ${env:TOKEN}"}}}}`)
	if got := item.Def.Headers["authorization"]; got != "Bearer ${R_AUTHORIZATION}" {
		t.Errorf("lowercase bearer header = %q", got)
	}
	if got := item.Def.Headers["x-ref"]; got != "Bearer ${TOKEN}" {
		t.Errorf("lowercase bearer env header = %q", got)
	}
}

func TestImportOnlyValidBareHeadersAndExplicitHeaderFlags(t *testing.T) {
	item := importClaudeOK(t, `{"mcpServers":{"s":{"command":"npx","args":[
		"--sort=key:asc",
		"{\"apiKey\":\"X\"}",
		"--header","Authorization: Bearer h1",
		"--header=X-Api-Key: h2",
		"-H","X-Auth-Token: h3",
		"-H=X-Secret: h4"
	]}}}`)
	want := []string{
		"--sort=key:asc",
		`{"apiKey":"X"}`,
		"--header",
		"Authorization: Bearer ${S_AUTHORIZATION}",
		"--header=X-Api-Key: ${S_X_API_KEY}",
		"-H",
		"X-Auth-Token: ${S_X_AUTH_TOKEN}",
		"-H=X-Secret: ${S_X_SECRET}",
	}
	if len(item.Def.Args) != len(want) {
		t.Fatalf("args = %#v, want %#v", item.Def.Args, want)
	}
	for i := range want {
		if item.Def.Args[i] != want[i] {
			t.Errorf("arg %d = %q, want %q", i, item.Def.Args[i], want[i])
		}
	}
}

func TestReviewRejectsDuplicateKeys(t *testing.T) {
	cases := []string{
		`{"format":"cherenkov-1","type":"local","command":"x","args":["--token","SECRET"],"args":[]}`,
		`{"format":"cherenkov-1","type":"local","command":"x","env":{"A":"${A}","A":"SECRET"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"clientId":"a","clientId":"SECRET"}}`,
		`{"format":"cherenkov-1","type":"local","command":"x","opencode":{"timeout":1,"timeout":2}}`,
	}
	for _, body := range cases {
		err := Review([]byte(body))
		if err == nil {
			t.Errorf("Review accepted duplicate keys: %s", body)
			continue
		}
		if strings.Contains(err.Error(), "SECRET") {
			t.Errorf("Review error leaked value: %v", err)
		}
	}
	if err := Review([]byte(`{"format":"cherenkov-1","type":"local","command":"x","args":["--token","${T}"]}`)); err != nil {
		t.Errorf("valid definition rejected: %v", err)
	}
}
