package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Options controls one translation. GOOS and LookPath are injectable so tests
// never depend on the host or on executing anything.
type Options struct {
	GOOS          string
	LookPath      func(string) (string, error)
	OpenCodeMajor int
}

func (o Options) goos() string {
	if o.GOOS == "" {
		return runtime.GOOS
	}
	return o.GOOS
}

func (o Options) lookPath() func(string) (string, error) {
	if o.LookPath != nil {
		return o.LookPath
	}
	return exec.LookPath
}

// RenderClaude builds the .mcp.json document of a set of servers.
func RenderClaude(defs []Definition, opt Options) ([]byte, error) {
	servers := make(map[string]any, len(defs))
	for _, d := range defs {
		if err := validateOverrides("claude", d.Claude); err != nil {
			return nil, err
		}
		entry := map[string]any{}
		switch d.Type {
		case TypeLocal:
			command := d.Command
			args := append([]string(nil), d.Args...)
			if opt.goos() == "windows" && needsWrapper(command, opt.lookPath()) {
				args = append([]string{"/c", command}, args...)
				command = "cmd"
			}
			entry["command"] = command
			if len(args) > 0 {
				entry["args"] = args
			}
			if len(d.Env) > 0 {
				entry["env"] = cloneMap(d.Env)
			}
		case TypeRemote:
			entry["type"] = "http"
			entry["url"] = d.URL
			if len(d.Headers) > 0 {
				entry["headers"] = cloneMap(d.Headers)
			}
		}
		if len(bytes.TrimSpace(d.OAuth)) > 0 {
			common, err := parseCommonOAuth(d.OAuth)
			if err != nil {
				return nil, err
			}
			object := map[string]any{}
			if common.HasClientID {
				object["clientId"] = common.ClientID
			}
			if common.HasScope {
				object["scopes"] = common.Scope
			}
			if common.HasCallbackPort {
				object["callbackPort"] = common.CallbackPort
			}
			if common.HasAuthServerMetadata {
				object["authServerMetadataUrl"] = common.AuthServerMetadataURL
			}
			entry["oauth"] = object
		}
		if err := overlay(entry, d.Claude, "claude"); err != nil {
			return nil, err
		}
		servers[d.Name] = entry
	}
	data, err := json.MarshalIndent(map[string]any{"mcpServers": servers}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// RenderOpenCode builds the mcp section of opencode.json. V2 nests the servers
// in mcp.servers; V1 used mcp directly. An unknown version uses V2.
func RenderOpenCode(defs []Definition, opt Options) (json.RawMessage, error) {
	servers := make(map[string]any, len(defs))
	for _, d := range defs {
		if err := validateOverrides("opencode", d.OpenCode); err != nil {
			return nil, err
		}
		_, overrideOAuth := d.OpenCode["oauth"]
		entry := map[string]any{}
		switch d.Type {
		case TypeLocal:
			args := make([]string, len(d.Args))
			for i, arg := range d.Args {
				args[i] = replaceRefsOpenCode(arg)
			}
			command := append([]string{d.Command}, args...)
			entry["type"] = TypeLocal
			entry["command"] = command
			if len(d.Env) > 0 {
				env := make(map[string]string, len(d.Env))
				for key, value := range d.Env {
					env[key] = replaceRefsOpenCode(value)
				}
				entry["environment"] = env
			}
		case TypeRemote:
			entry["type"] = TypeRemote
			entry["url"] = replaceRefsOpenCode(d.URL)
			if len(d.Headers) > 0 {
				headers := make(map[string]string, len(d.Headers))
				for key, value := range d.Headers {
					headers[key] = replaceRefsOpenCode(value)
				}
				entry["headers"] = headers
			}
		}
		if err := overlay(entry, d.OpenCode, "opencode"); err != nil {
			return nil, err
		}
		if err := applyOpenCodeEnabled(entry, opt.OpenCodeMajor); err != nil {
			return nil, err
		}
		if overrideOAuth {
			entry["oauth"] = openCodeOAuth(entry["oauth"], opt.OpenCodeMajor)
		} else if len(bytes.TrimSpace(d.OAuth)) > 0 {
			common, err := parseCommonOAuth(d.OAuth)
			if err != nil {
				return nil, err
			}
			entry["oauth"] = commonOpenCodeOAuth(common, opt.OpenCodeMajor)
		}
		if value, ok := entry["timeout"]; ok {
			translated, omit := openCodeTimeout(value, opt.OpenCodeMajor)
			if omit {
				delete(entry, "timeout")
			} else {
				entry["timeout"] = translated
			}
		}
		servers[d.Name] = entry
	}

	var section any = servers
	if opt.OpenCodeMajor != 1 {
		section = map[string]any{"servers": servers}
	}
	return json.Marshal(section)
}

func commonOpenCodeOAuth(common commonOAuth, major int) map[string]any {
	out := map[string]any{}
	if common.HasClientID {
		if major == 1 {
			out["clientId"] = common.ClientID
		} else {
			out["client_id"] = common.ClientID
		}
	}
	if common.HasScope {
		out["scope"] = common.Scope
	}
	if common.HasCallbackPort {
		if major == 1 {
			out["callbackPort"] = common.CallbackPort
		} else {
			out["callback_port"] = common.CallbackPort
		}
	}
	if common.HasAuthServerMetadata && major != 1 {
		out["auth_server_metadata_url"] = common.AuthServerMetadataURL
	}
	return out
}

func openCodeTimeout(value any, major int) (any, bool) {
	switch typed := value.(type) {
	case float64:
		if major == 1 {
			return typed, false
		}
		if typed <= 0 {
			return nil, true
		}
		return map[string]any{"startup": typed, "catalog": typed, "execution": typed}, false
	case map[string]any:
		if major != 1 {
			return typed, false
		}
		for _, key := range []string{"catalog", "startup", "execution"} {
			if item, ok := typed[key]; ok {
				return item, false
			}
		}
		return typed, false
	default:
		return value, false
	}
}

func overlay(entry map[string]any, overrides map[string]json.RawMessage, agent string) error {
	for key, raw := range overrides {
		if !allowedOverride(agent, key) {
			return fmt.Errorf("override %q is not allowed for %s", key, agent)
		}
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			return err
		}
		entry[key] = value
	}
	return nil
}

func cloneMap(values map[string]string) map[string]string {
	clone := make(map[string]string, len(values))
	for key, value := range values {
		clone[key] = value
	}
	return clone
}

func toOpenCodeRef(value string) string {
	if name, ok := RefName(value); ok {
		return "{env:" + name + "}"
	}
	return value
}

// openCodeOAuth translates the references and keys of an oauth override object
// to OpenCode syntax. V2 uses snake_case; V1 keeps the camelCase keys and
// drops authServerMetadataUrl. scope is kept literal and false/{} stay
// unchanged.
func openCodeOAuth(value any, major int) any {
	object, ok := value.(map[string]any)
	if !ok {
		return value
	}
	converted := make(map[string]any, len(object))
	for key, item := range object {
		if major == 1 && key == "authServerMetadataUrl" {
			continue
		}
		outKey := key
		if major != 1 {
			switch key {
			case "clientId":
				outKey = "client_id"
			case "clientSecret":
				outKey = "client_secret"
			case "callbackPort":
				outKey = "callback_port"
			case "redirectUri":
				outKey = "redirect_uri"
			case "authServerMetadataUrl":
				outKey = "auth_server_metadata_url"
			}
		}
		if key != "scope" {
			if text, ok := item.(string); ok {
				item = toOpenCodeRef(text)
			}
		}
		converted[outKey] = item
	}
	return converted
}

// applyOpenCodeEnabled maps the canonical enabled/disabled pair to the layout:
// V2 uses disabled and V1 uses enabled.
func applyOpenCodeEnabled(entry map[string]any, major int) error {
	enabled, hasEnabled := entry["enabled"]
	disabled, hasDisabled := entry["disabled"]
	if hasEnabled && hasDisabled {
		return fmt.Errorf("opencode overrides cannot use enabled and disabled together")
	}
	switch {
	case major != 1 && hasEnabled:
		value, ok := enabled.(bool)
		if !ok {
			return fmt.Errorf("override %q must be a boolean", "enabled")
		}
		entry["disabled"] = !value
		delete(entry, "enabled")
	case major == 1 && hasDisabled:
		value, ok := disabled.(bool)
		if !ok {
			return fmt.Errorf("override %q must be a boolean", "disabled")
		}
		entry["enabled"] = !value
		delete(entry, "disabled")
	}
	return nil
}

// needsWrapper reports whether Claude needs cmd /c for this command on Windows.
// It resolves with PATHEXT without executing the command.
func needsWrapper(command string, lookPath func(string) (string, error)) bool {
	if command == "" {
		return false
	}
	base := strings.ToLower(filepath.Base(command))
	if base == "cmd" || base == "cmd.exe" {
		return false
	}
	resolved, err := lookPath(command)
	if err != nil {
		return false
	}
	switch strings.ToLower(filepath.Ext(resolved)) {
	case ".cmd", ".bat":
		return true
	}
	return false
}
