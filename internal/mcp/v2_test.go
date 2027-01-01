package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReferencesAcrossFields(t *testing.T) {
	local := Definition{
		Format:  SupportedFormat,
		Type:    TypeLocal,
		Command: "npx",
		Args:    []string{"--root", "${TRAMA_LOOM}", "--out", "${ROOT}/${A}", "--again", "${A}"},
		Env:     map[string]string{"K": "${ENV}"},
	}
	if got := strings.Join(local.References(), ","); got != "A,ENV,ROOT" {
		t.Errorf("local references = %q", got)
	}
	remote := Definition{
		Format:  SupportedFormat,
		Type:    TypeRemote,
		URL:     "${BASE}/mcp?x=${Q}",
		Headers: map[string]string{"Authorization": "Bearer ${TOKEN}"},
	}
	if got := strings.Join(remote.References(), ","); got != "BASE,Q,TOKEN" {
		t.Errorf("remote references = %q", got)
	}
}

func TestFormatReferencesArgsURLHeaders(t *testing.T) {
	valid := []string{
		`{"format":"cherenkov-1","type":"local","command":"npx","args":["-y","--x=${A}","${B}/${A}","${TRAMA_LOOM}/bin"]}`,
		`{"format":"cherenkov-1","type":"remote","url":"${BASE}"}`,
		`{"format":"cherenkov-1","type":"remote","url":"${BASE}/mcp"}`,
		`{"format":"cherenkov-1","type":"remote","url":"${BASE}?x=1"}`,
		`{"format":"cherenkov-1","type":"remote","url":"${BASE}:8080/mcp"}`,
		`{"format":"cherenkov-1","type":"remote","url":"${SCHEME}://host/mcp"}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://host/mcp/${ID}?a=${B}","headers":{"Authorization":"Bearer ${TOKEN}"}}`,
	}
	for _, body := range valid {
		if _, err := Parse([]byte(body)); err != nil {
			t.Errorf("valid rejected: %v (%s)", err, body)
		}
	}
	invalid := []string{
		`{"format":"cherenkov-1","type":"remote","url":"https://x","headers":{"X":"Literal"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","headers":{"X":"Bearer literal"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","headers":{"X":"Token ${X}"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","headers":{"X":"Bearer ${X} extra"}}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","args":["${X:-def}"]}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","args":["${lower}"]}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","args":["${X} ${"]}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","args":["${env:X}"]}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://${TRAMA_LOOM}/x"}`,
		`{"format":"cherenkov-1","type":"remote","url":"${BASE}extra"}`,
		`{"format":"cherenkov-1","type":"remote","url":"${BASE:-x}/mcp"}`,
		`{"format":"cherenkov-1","type":"remote","url":"${BASE}://user:pass@host/x"}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","env":{"A":"Bearer ${X}"}}`,
	}
	for _, body := range invalid {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("invalid accepted: %s", body)
		}
	}
}

func TestFormatOAuthAndTimeout(t *testing.T) {
	valid := []string{
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"clientId":"id"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"clientId":"id","scope":"read write","callbackPort":8080,"authServerMetadataUrl":"https://auth.example.com/meta"}}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","opencode":{"timeout":{"startup":1,"catalog":2,"execution":3}}}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","opencode":{"timeout":5000}}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","opencode":{"oauth":{"clientId":"${ID}","clientSecret":"${SECRET}","callbackPort":8080,"redirectUri":"${URI}","authServerMetadataUrl":"${META}","scope":"s"}}}`,
	}
	for _, body := range valid {
		if _, err := Parse([]byte(body)); err != nil {
			t.Errorf("valid rejected: %v (%s)", err, body)
		}
	}
	invalid := []string{
		`{"format":"cherenkov-1","type":"local","command":"npx","oauth":{"clientId":"id"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":null}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":false}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"clientSecret":"${X}"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"unknown":"x"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"clientId":"${ID}"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"scope":"${SCOPE}"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"callbackPort":0}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"callbackPort":70000}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"callbackPort":"8080"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"authServerMetadataUrl":"http://auth.example.com"}}`,
		`{"format":"cherenkov-1","type":"remote","url":"https://x","oauth":{"authServerMetadataUrl":"https://${HOST}/meta"}}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","claude":{"timeout":{"startup":1}}}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","opencode":{"timeout":{}}}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","opencode":{"timeout":{"other":1}}}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","opencode":{"timeout":{"startup":0}}}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","opencode":{"timeout":{"startup":-1}}}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","opencode":{"timeout":{"startup":1.5}}}`,
		`{"format":"cherenkov-1","type":"local","command":"npx","opencode":{"timeout":"10"}}`,
	}
	for _, body := range invalid {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("invalid accepted: %s", body)
		}
	}
}

func TestTranslateOAuthTimeoutAndReferences(t *testing.T) {
	defs := []Definition{
		{
			Name:    "local",
			Format:  SupportedFormat,
			Type:    TypeLocal,
			Command: "npx",
			Args:    []string{"--token", "${ARG}"},
			Env:     map[string]string{"E": "${E_VALUE}"},
			Claude:  map[string]json.RawMessage{"timeout": json.RawMessage(`30`)},
			OpenCode: map[string]json.RawMessage{
				"timeout": json.RawMessage(`1500`),
			},
		},
		{
			Name:   "remote",
			Format: SupportedFormat,
			Type:   TypeRemote,
			URL:    "${BASE}/mcp",
			Headers: map[string]string{
				"Authorization": "Bearer ${TOKEN}",
			},
			OAuth: json.RawMessage(`{"clientId":"public-id","scope":"read write","callbackPort":8080,"authServerMetadataUrl":"https://auth.example.com/meta"}`),
			OpenCode: map[string]json.RawMessage{
				"timeout": json.RawMessage(`{"startup":1000,"catalog":2000,"execution":3000}`),
			},
		},
		{
			Name:   "override",
			Format: SupportedFormat,
			Type:   TypeRemote,
			URL:    "https://example.com/mcp",
			OAuth:  json.RawMessage(`{"clientId":"public-id","scope":"read"}`),
			OpenCode: map[string]json.RawMessage{
				"oauth":   json.RawMessage(`{"clientId":"${CID}","clientSecret":"${CSEC}","callbackPort":9000,"redirectUri":"${RURI}","authServerMetadataUrl":"${ASM}","scope":"s"}`),
				"timeout": json.RawMessage(`0`),
			},
		},
	}

	claude, err := RenderClaude(defs, Options{GOOS: "linux"})
	if err != nil {
		t.Fatalf("RenderClaude: %v", err)
	}
	cs := string(claude)
	for _, want := range []string{
		`"${ARG}"`, `"${E_VALUE}"`, `"${BASE}/mcp"`, `"Bearer ${TOKEN}"`,
		`"clientId": "public-id"`, `"scopes": "read write"`, `"callbackPort": 8080`,
		`"authServerMetadataUrl": "https://auth.example.com/meta"`,
	} {
		if !strings.Contains(cs, want) {
			t.Errorf("Claude output missing %s:\n%s", want, cs)
		}
	}

	v2, err := RenderOpenCode(defs, Options{OpenCodeMajor: 2})
	if err != nil {
		t.Fatalf("RenderOpenCode V2: %v", err)
	}
	v2s := string(v2)
	for _, want := range []string{
		`"{env:ARG}"`, `"{env:E_VALUE}"`, `"{env:BASE}/mcp"`, `"Bearer {env:TOKEN}"`,
		`"startup":1500`, `"catalog":1500`, `"execution":1500`,
		`"client_id":"public-id"`, `"scope":"read write"`, `"callback_port":8080`,
		`"auth_server_metadata_url":"https://auth.example.com/meta"`,
		`"startup":1000`, `"catalog":2000`, `"execution":3000`,
		`"client_secret":"{env:CSEC}"`, `"redirect_uri":"{env:RURI}"`,
		`"auth_server_metadata_url":"{env:ASM}"`,
	} {
		if !strings.Contains(v2s, want) {
			t.Errorf("OpenCode V2 missing %s:\n%s", want, v2s)
		}
	}
	if strings.Contains(v2s, `"clientId":"public-id"`) {
		t.Errorf("openCode override did not replace common oauth:\n%s", v2s)
	}
	// override timeout 0 is omitted in V2.
	var root struct {
		Servers map[string]map[string]any `json:"servers"`
	}
	if err := json.Unmarshal(v2, &root); err != nil {
		t.Fatalf("v2 json: %v", err)
	}
	if _, ok := root.Servers["override"]["timeout"]; ok {
		t.Errorf("timeout 0 was not omitted in V2: %v", root.Servers["override"])
	}

	v1, err := RenderOpenCode(defs, Options{OpenCodeMajor: 1})
	if err != nil {
		t.Fatalf("RenderOpenCode V1: %v", err)
	}
	v1s := string(v1)
	for _, want := range []string{
		`"{env:ARG}"`, `"{env:E_VALUE}"`, `"{env:BASE}/mcp"`, `"Bearer {env:TOKEN}"`,
		`"timeout":1500`, `"clientId":"public-id"`, `"scope":"read write"`, `"callbackPort":8080`,
		`"timeout":2000`, `"clientId":"{env:CID}"`, `"clientSecret":"{env:CSEC}"`,
		`"callbackPort":9000`, `"redirectUri":"{env:RURI}"`, `"timeout":0`,
	} {
		if !strings.Contains(v1s, want) {
			t.Errorf("OpenCode V1 missing %s:\n%s", want, v1s)
		}
	}
	if strings.Contains(v1s, "authServerMetadataUrl") || strings.Contains(v1s, "auth_server_metadata_url") {
		t.Errorf("V1 kept authServerMetadataUrl:\n%s", v1s)
	}
}

func TestTranslationNeverContainsVariableValue(t *testing.T) {
	secret := "invented-value-9f3a"
	t.Setenv("TRAMA_TEST_TRANSLATE_SECRET", secret)
	def := Definition{
		Name:    "srv",
		Format:  SupportedFormat,
		Type:    TypeLocal,
		Command: "npx",
		Args:    []string{"${TRAMA_TEST_TRANSLATE_SECRET}"},
		Env:     map[string]string{"K": "${TRAMA_TEST_TRANSLATE_SECRET}"},
	}
	claude, err := RenderClaude([]Definition{def}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	open, err := RenderOpenCode([]Definition{def}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(claude), secret) || strings.Contains(string(open), secret) {
		t.Errorf("translation leaked an environment value")
	}
}

func TestReviewAndLiteralSecrets(t *testing.T) {
	if err := Review([]byte(`{"format":"cherenkov-1","type":"local","command":"npx","repos":["*"]}`)); err != nil {
		t.Errorf("legacy repos rejected: %v", err)
	}
	bad := []string{
		`[]`,
		`null`,
		`{"format":2,"type":"local","command":"npx","unknown":1}`,
		`{"format":2,"type":"local","command":"npx","env":{"A":1}}`,
		`{"format":2,"type":"local","command":"npx","env":{"A":null}}`,
		`{"format":2,"type":"local","command":"npx","args":"x"}`,
		`{"format":2,"type":"local","command":"npx","args":[null]}`,
		`{"format":2,"type":"local","command":"npx","claude":{"command":"other"}}`,
		`{"format":2,"type":"local","command":"npx","opencode":{"extra":true}}`,
		`{"format":2,"type":"remote","url":"https://x","oauth":{"clientSecret":"${S}"}}`,
		`{"format":2,"type":"remote","url":"https://x","oauth":{"clientId":"id","callbackPort":"1"}}`,
		`{"format":2,"type":"remote","url":"https://x","oauth":{"clientId":"id","authServerMetadataUrl":1}}`,
	}
	for _, body := range bad {
		if err := Review([]byte(body)); err == nil {
			t.Errorf("Review accepted %s", body)
		}
	}

	secrets := []string{
		`{"format":2,"type":"local","command":"npx","env":{"A":"secret"}}`,
		`{"format":2,"type":"remote","url":"https://x","headers":{"Authorization":"Bearer literal"}}`,
		`{"format":2,"type":"remote","url":"https://user:pass@x/mcp"}`,
		`{"format":2,"type":"remote","url":"https://x/mcp?token=abc"}`,
		`{"format":2,"type":"remote","url":"https://x/mcp?page=2#access_token=abc"}`,
		`{"format":2,"type":"local","command":"npx","args":["--token=abc"]}`,
		`{"format":2,"type":"local","command":"npx","args":["--api-key","abc"]}`,
		`{"format":2,"type":"local","command":"npx","args":["MY_PASSWORD=hunter2"]}`,
		`{"format":2,"type":"local","command":"npx","args":["--header","Authorization: Bearer abc"]}`,
		`{"format":2,"type":"local","command":"npx","args":["--header=Authorization: Basic abc"]}`,
		`{"format":2,"type":"local","command":"npx","args":["-H","X-Api-Key: abc"]}`,
		`{"format":2,"type":"local","command":"npx","args":["Bearer abc"]}`,
		`{"format":2,"type":"local","command":"npx","args":["https://user:pass@host/mcp"]}`,
		`{"format":2,"type":"local","command":"npx","args":["--url=https://host/mcp?token=abc"]}`,
		`{"format":2,"type":"local","command":"npx","args":["${BASE}?token=abc"]}`,
		`{"format":2,"type":"local","command":"npx","opencode":{"oauth":{"clientSecret":"literal"}}}`,
	}
	for _, body := range secrets {
		if !HasLiteralSecret([]byte(body)) {
			t.Errorf("secret not detected: %s", body)
		}
	}
	safe := []string{
		`{"format":2,"type":"local","command":"npx","env":{"A":"${A}","B":""}}`,
		`{"format":2,"type":"local","command":"npx","env":{"A":"true"}}`,
		`{"format":2,"type":"remote","url":"https://x","headers":{"Authorization":"Bearer ${X}"}}`,
		`{"format":2,"type":"remote","url":"https://${U}:${P}@x/mcp?page=2&token=${T}"}`,
		`{"format":2,"type":"remote","url":"https://x/mcp?token=&other=none"}`,
		`{"format":2,"type":"local","command":"npx","args":["--token-file","x","--auth","none","--port","3","https://x?page=2","${BASE}?page=2"]}`,
		`{"format":2,"type":"local","command":"npx","args":["--token","${X}","Bearer ${Y}","https://user:${P}@host?token=${T}"]}`,
		`{"format":2,"type":"local","command":"npx","opencode":{"oauth":{"clientSecret":"${SECRET}","scope":"read"}}}`,
		`{"format":2,"type":"local","command":"npx","opencode":{"oauth":false}}`,
	}
	for _, body := range safe {
		if HasLiteralSecret([]byte(body)) {
			t.Errorf("false positive secret: %s", body)
		}
	}
}

func TestImportD8BearerDefaultsSecretsAndWarnings(t *testing.T) {
	data := []byte(`{
	  "mcpServers": {
	    "srv": {
	      "command": "npx",
	      "args": [
	        "-y",
	        "--url=${env:BASE}/x/{env:OTHER}",
	        "--root=${HOME:-/secret/default}",
	        "--token=literal-token",
	        "${BASE}?token=ref-query-secret",
	        "MY_PASSWORD=hunter2",
	        "--header", "Authorization: Bearer literal-bearer",
	        "--header=X-Api-Key: another-secret",
	        "https://user:pass@host/mcp?token=query-secret&page=2"
	      ],
	      "env": {
	        "A": "${env:ENV_A}",
	        "B": "{env:ENV_B}",
	        "C": "prefix {env:MIXED}",
	        "D": "${OWN:-hidden-default}"
	      },
	      "headers": {
	        "Authorization": "Bearer ${TOKEN}",
	        "X-One": "Bearer ${env:TOKEN2}",
	        "X-Two": "Bearer {env:TOKEN3}",
	        "X-Three": "Bearer literal",
	        "X-Four": "plain"
	      },
	      "timeout": 30,
	      "enabled": true,
	      "weird": "value-must-not-leak"
	    },
	    "rem": {
	      "type": "http",
	      "url": "https://example.com/mcp",
	      "headers": {
	        "Authorization": "Bearer ${TOKEN}",
	        "X-One": "Bearer ${env:TOKEN2}",
	        "X-Two": "Bearer {env:TOKEN3}",
	        "X-Three": "Bearer literal",
	        "X-Four": "plain"
	      }
	    }
	  }
	}`)
	imported, invalid, err := FromClaude(data)
	if err != nil {
		t.Fatalf("FromClaude: %v", err)
	}
	if len(invalid) != 0 || len(imported) != 2 {
		t.Fatalf("imported=%+v invalid=%+v", imported, invalid)
	}
	var item Imported
	var rem *Imported
	for i := range imported {
		if imported[i].Name == "srv" {
			item = imported[i]
		} else if imported[i].Name == "rem" {
			rem = &imported[i]
		}
	}
	if rem == nil {
		t.Fatalf("missing remote: %+v", imported)
	}
	def := item.Def
	if def.Env["A"] != "${ENV_A}" || def.Env["B"] != "${ENV_B}" {
		t.Errorf("env refs = %v", def.Env)
	}
	if strings.Contains(def.Env["C"], "MIXED") || !IsRef(def.Env["C"]) {
		t.Errorf("mixed env was not replaced whole: %q", def.Env["C"])
	}
	if def.Env["D"] != "${OWN}" {
		t.Errorf("default in env not discarded: %q", def.Env["D"])
	}
	if rem.Def.Headers["Authorization"] != "Bearer ${TOKEN}" ||
		rem.Def.Headers["X-One"] != "Bearer ${TOKEN2}" ||
		rem.Def.Headers["X-Two"] != "Bearer ${TOKEN3}" {
		t.Errorf("bearer refs = %v", rem.Def.Headers)
	}
	if rem.Def.Headers["X-Three"] != "Bearer ${REM_X_THREE}" || rem.Def.Headers["X-Four"] != "${REM_X_FOUR}" {
		t.Errorf("literal headers = %v", rem.Def.Headers)
	}
	for _, v := range []string{"REM_X_THREE", "REM_X_FOUR"} {
		found := false
		for _, got := range rem.Vars {
			if got == v {
				found = true
			}
		}
		if !found {
			t.Errorf("missing header var %s in %v", v, rem.Vars)
		}
	}
	joinedArgs := strings.Join(def.Args, "\n")
	for _, secret := range []string{"literal-token", "hunter2", "literal-bearer", "another-secret", "query-secret", "ref-query-secret", "/secret/default"} {
		if strings.Contains(joinedArgs, secret) {
			t.Errorf("argument kept literal %q: %s", secret, joinedArgs)
		}
	}
	if !strings.Contains(joinedArgs, "${BASE}?token=${SRV_TOKEN") {
		t.Errorf("ref-start URL query was not converted: %s", joinedArgs)
	}
	for _, want := range []string{"${BASE}/x/${OTHER}", "--root=${HOME}", "--token=${SRV_TOKEN}", "MY_PASSWORD=${SRV_MY_PASSWORD}", "Bearer ${SRV_AUTHORIZATION}", "https://user:${SRV_PASSWORD}@host/mcp?token=${SRV_TOKEN"} {
		if !strings.Contains(joinedArgs, want) {
			t.Errorf("args missing %q:\n%s", want, joinedArgs)
		}
	}
	for _, v := range []string{"SRV_TOKEN", "SRV_MY_PASSWORD", "SRV_PASSWORD", "SRV_C", "SRV_AUTHORIZATION", "SRV_X_API_KEY"} {
		found := false
		for _, got := range item.Vars {
			if got == v {
				found = true
			}
		}
		if !found {
			t.Errorf("missing created var %s in %v", v, item.Vars)
		}
	}
	if def.Claude["timeout"] == nil || string(def.OpenCode["enabled"]) != "true" {
		t.Errorf("overrides = claude %v opencode %v", def.Claude, def.OpenCode)
	}
	var warnDefault, warnField bool
	for _, w := range item.Warnings {
		if w.Code == ImportWarnField && strings.Contains(w.Params["fields"], "weird") {
			warnField = true
		}
		if w.Code == ImportWarnDefault && (w.Params["var"] == "HOME" || w.Params["var"] == "OWN") {
			warnDefault = true
			if strings.Contains(w.Params["var"], "secret") {
				t.Errorf("warning leaked default value: %+v", w)
			}
		}
	}
	if !warnField || !warnDefault {
		t.Errorf("warnings = %+v", item.Warnings)
	}
	data2, err := Marshal(def)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"literal-token", "hunter2", "literal-bearer", "another-secret", "query-secret", "/secret/default", "hidden-default", "value-must-not-leak"} {
		if strings.Contains(string(data2), secret) {
			t.Errorf("canonical file kept literal %q: %s", secret, data2)
		}
	}
	if err := Review(data2); err != nil {
		t.Errorf("imported canonical fails Review: %v", err)
	}
	if HasLiteralSecret(data2) {
		t.Errorf("imported canonical still flagged as secret: %s", data2)
	}
}

func TestImportD8OAuthTimeoutAndSkipped(t *testing.T) {
	commonClaude := []byte(`{"mcpServers":{"r":{"type":"http","url":"https://example.com/mcp","oauth":{"clientId":"id","scopes":"read","callbackPort":8080,"authServerMetadataUrl":"https://auth.example.com/meta"}}}}`)
	imported, invalid, err := FromClaude(commonClaude)
	if err != nil || len(invalid) != 0 || len(imported) != 1 {
		t.Fatalf("common import = %+v %+v %v", imported, invalid, err)
	}
	if imported[0].Def.OAuth == nil || !strings.Contains(string(imported[0].Def.OAuth), `"scope":"read"`) {
		t.Errorf("common oauth = %s", imported[0].Def.OAuth)
	}
	if imported[0].Def.OpenCode["oauth"] != nil {
		t.Errorf("common oauth should not write an override: %v", imported[0].Def.OpenCode)
	}

	commonOpenCode := []byte(`{"mcp":{"servers":{"r":{"type":"remote","url":"https://example.com/mcp","oauth":{"client_id":"id","scope":"read","callback_port":8080,"auth_server_metadata_url":"https://auth.example.com/meta"}}}}}`)
	imported, _, err = FromOpenCode(commonOpenCode)
	if err != nil || len(imported) != 1 || imported[0].Def.OAuth == nil {
		t.Fatalf("opencode common = %+v %v", imported, err)
	}

	override := []byte(`{"mcp":{"servers":{"r":{"type":"remote","url":"https://example.com/mcp","oauth":{"clientId":"my-id","clientSecret":"my-secret","redirectUri":"http://localhost/cb","scope":"read"}}}}}`)
	imported, invalid, err = FromOpenCode(override)
	if err != nil || len(invalid) != 0 {
		t.Fatalf("override = %+v %+v %v", imported, invalid, err)
	}
	if imported[0].Def.OAuth != nil || imported[0].Def.OpenCode["oauth"] == nil {
		t.Errorf("override oauth = common %s opencode %s", imported[0].Def.OAuth, imported[0].Def.OpenCode["oauth"])
	}
	if strings.Contains(string(imported[0].Def.OpenCode["oauth"]), "my-secret") ||
		strings.Contains(string(imported[0].Def.OpenCode["oauth"]), "my-id") {
		t.Errorf("override kept literals: %s", imported[0].Def.OpenCode["oauth"])
	}

	for _, body := range []string{`false`, `{}`} {
		data := []byte(`{"mcp":{"servers":{"r":{"type":"remote","url":"https://example.com/mcp","oauth":` + body + `}}}}`)
		imported, invalid, err = FromOpenCode(data)
		if err != nil || len(invalid) != 0 || len(imported) != 1 {
			t.Fatalf("oauth %s = %+v %+v %v", body, imported, invalid, err)
		}
		if imported[0].Def.OpenCode["oauth"] == nil {
			t.Errorf("oauth %s did not become an override", body)
		}
	}

	claudeExtra := []byte(`{"mcpServers":{"r":{"type":"http","url":"https://example.com/mcp","oauth":{"clientId":"id","clientSecret":"secret"}}}}`)
	imported, invalid, err = FromClaude(claudeExtra)
	if err != nil || len(invalid) != 0 || len(imported) != 1 {
		t.Fatalf("claude extra = %+v %+v %v", imported, invalid, err)
	}
	foundField := false
	for _, w := range imported[0].Warnings {
		if w.Code == ImportWarnField && strings.Contains(w.Params["fields"], "clientSecret") {
			foundField = true
		}
	}
	if !foundField || strings.Contains(string(imported[0].Def.OAuth), "secret") {
		t.Errorf("claude non-common oauth = %s warnings %+v", imported[0].Def.OAuth, imported[0].Warnings)
	}

	skipped := map[string]string{
		"sse":           `{"mcpServers":{"x":{"type":"sse","url":"https://example.com/sse"}}}`,
		"ws":            `{"mcpServers":{"x":{"type":"ws","url":"wss://example.com/ws"}}}`,
		"ws scheme":     `{"mcpServers":{"x":{"type":"http","url":"ws://example.com/ws"}}}`,
		"cwd":           `{"mcpServers":{"x":{"command":"npx","cwd":"/tmp"}}}`,
		"envFile":       `{"mcpServers":{"x":{"command":"npx","envFile":".env"}}}`,
		"inputs":        `{"mcpServers":{"x":{"command":"npx","inputs":[]}}}`,
		"headersHelper": `{"mcpServers":{"x":{"type":"http","url":"https://x","headersHelper":"cmd"}}}`,
		"input":         `{"mcpServers":{"x":{"command":"npx","args":["${input:foo}"]}}}`,
	}
	for name, body := range skipped {
		_, invalid, err := FromClaude([]byte(body))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(invalid) != 1 || invalid[0].Code != ImportWarnSkipped {
			t.Errorf("%s skipped = %+v, want %s", name, invalid, ImportWarnSkipped)
		}
	}
}
