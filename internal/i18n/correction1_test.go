package i18n

import (
	"strings"
	"testing"
)

func TestCorrection1MultipleServerJSONMessage(t *testing.T) {
	params := map[string]string{"server": "srv", "options": "npm pkg@1.0.0; streamable-http h.example.com"}
	for _, lang := range []string{"en", "es"} {
		msg := T(lang, "error.mcp.serverjson.multiple", params)
		if strings.Contains(msg, "--name") {
			t.Errorf("%s message still mentions --name: %q", lang, msg)
		}
		if !strings.Contains(msg, "terminal") || !strings.Contains(msg, params["options"]) {
			t.Errorf("%s message = %q", lang, msg)
		}
	}
}
