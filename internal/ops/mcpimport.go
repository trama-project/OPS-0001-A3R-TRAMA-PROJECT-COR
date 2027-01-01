package ops

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ledger"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/loompath"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
)

type mcpImportSource struct {
	rel     string
	parse   func([]byte) ([]mcp.Imported, []mcp.Invalid, error)
	jsonc   bool
	cleanup bool
}

// planMCPFiles converts the MCP servers of the source into canonical files.
// Values are converted to references before anything is planned, so no literal
// from env, headers or URL credentials is ever copied. Legacy v0.0.0 sources
// also read their adapters after the root files.
func planMCPFiles(plan *ImportPlan, source, loom, into, importedRoot, sourceName string, includeAdapters bool, maxSize int64) {
	if _, err := os.Stat(filepath.Join(source, ".mcp.json")); err == nil {
		plan.Cleanup = append(plan.Cleanup, ".mcp.json")
	}
	origins := []mcpImportSource{
		{rel: ".mcp.json", parse: mcp.FromClaude, cleanup: true},
		{rel: "opencode.json", parse: mcp.FromOpenCode},
		{rel: "opencode.jsonc", parse: mcp.FromOpenCode, jsonc: true},
	}
	if includeAdapters {
		origins = append(origins,
			mcpImportSource{rel: "adapters/opencode/opencode.json", parse: mcp.FromOpenCode},
			mcpImportSource{rel: "adapters/opencode/opencode.jsonc", parse: mcp.FromOpenCode, jsonc: true},
			mcpImportSource{rel: "adapters/claude/.mcp.json", parse: mcp.FromClaude},
		)
	}
	for _, item := range origins {
		abs := filepath.Join(source, filepath.FromSlash(item.rel))
		file, ok, warning := safeImportFile(abs, item.rel, maxSize)
		if warning != nil {
			plan.Warnings = append(plan.Warnings, *warning)
		}
		if !ok {
			continue
		}
		data := file.data
		if item.jsonc {
			normalized, err := mcp.NormalizeJSONC(data)
			if err != nil || !json.Valid(normalized) {
				plan.Warnings = append(plan.Warnings, materialize.Warning{Code: WImportJSONCInvalid,
					Params: map[string]string{"path": item.rel}})
				continue
			}
			data = normalized
		} else if strings.EqualFold(filepath.Base(item.rel), "opencode.json") && !json.Valid(data) {
			plan.Warnings = append(plan.Warnings, materialize.Warning{Code: WMCPInvalid,
				Params: map[string]string{"name": item.rel, "path": item.rel, "reason": "invalid JSON"}})
			continue
		}
		imported, invalid, err := item.parse(data)
		if err != nil {
			if item.jsonc {
				plan.Warnings = append(plan.Warnings, materialize.Warning{Code: WImportJSONCInvalid,
					Params: map[string]string{"path": item.rel}})
				continue
			}
			plan.Warnings = append(plan.Warnings, materialize.Warning{Code: WMCPInvalid,
				Params: map[string]string{"name": item.rel, "path": item.rel, "reason": err.Error()}})
			continue
		}
		for _, bad := range invalid {
			if bad.Code != "" {
				params := map[string]string{"name": bad.Name}
				for key, value := range bad.Params {
					params[key] = value
				}
				plan.Warnings = append(plan.Warnings, materialize.Warning{Code: bad.Code, Params: params})
				continue
			}
			plan.Warnings = append(plan.Warnings, materialize.Warning{Code: WMCPInvalid,
				Params: map[string]string{"name": bad.Name, "path": item.rel, "reason": bad.Reason}})
		}
		for _, server := range imported {
			planImportedMCP(plan, server, item.rel, loom, into, importedRoot)
		}
	}
	sort.Strings(plan.MCPs)
	sort.Strings(plan.MCPVars)
}

type plannedMCP struct {
	targets map[string]string
}

func planImportedMCP(plan *ImportPlan, item mcp.Imported, sourceFile, loom, into, importedRoot string) {
	data, err := mcp.Marshal(item.Def)
	if err != nil {
		plan.Warnings = append(plan.Warnings, materialize.Warning{Code: WMCPInvalid,
			Params: map[string]string{"name": item.Name, "path": sourceFile, "reason": err.Error()}})
		return
	}
	for _, warning := range item.Warnings {
		params := map[string]string{"name": item.Name}
		for key, value := range warning.Params {
			params[key] = value
		}
		plan.Warnings = append(plan.Warnings, materialize.Warning{Code: warning.Code, Params: params})
	}
	hash := hashBytes(data)
	if plan.plannedMCP == nil {
		plan.plannedMCP = map[string]*plannedMCP{}
	}
	planned := plan.plannedMCP[item.Name]
	target := loompath.File(loom, into, "mcp", item.Name+".json")
	action := ImportSkipIdentical

	if planned == nil {
		planned = &plannedMCP{targets: map[string]string{}}
		plan.plannedMCP[item.Name] = planned
		switch {
		case fileMatchesHash(target, hash):
			action = ImportSkipIdentical
		case fileExists(target):
			target = nextMCPConflictTarget(plan, importedRoot, item.Name)
			action = ImportConflict
		default:
			if into != loompath.Main {
				mainTarget := loompath.File(loom, loompath.Main, "mcp", item.Name+".json")
				if fileMatchesHash(mainTarget, hash) {
					action = ImportSkipIdentical
				} else {
					action = ImportCopy
				}
			} else {
				action = ImportCopy
			}
		}
		planned.targets[hash] = target
	} else if previous, ok := planned.targets[hash]; ok {
		target = previous
		action = ImportSkipIdentical
	} else {
		target = nextMCPConflictTarget(plan, importedRoot, item.Name)
		action = ImportConflict
		planned.targets[hash] = target
	}

	plan.Entries = append(plan.Entries, ImportEntry{
		Source: sourceFile + "#" + item.Name,
		Target: projectRel(target),
		Action: action,
	})
	if action != ImportSkipIdentical {
		plan.mcpFiles = append(plan.mcpFiles, importMCPFile{target: target, def: item.Def, action: action})
	}
	plan.MCPs = addUnique(plan.MCPs, item.Name)
	for _, variable := range item.Vars {
		plan.MCPVars = addUnique(plan.MCPVars, variable)
	}
}

func nextMCPConflictTarget(plan *ImportPlan, importedRoot, name string) string {
	if plan.mcpConflicts == nil {
		plan.mcpConflicts = map[string]int{}
	}
	for {
		plan.mcpConflicts[name]++
		n := plan.mcpConflicts[name]
		suffix := ""
		if n > 1 {
			suffix = "-" + strconv.Itoa(n)
		}
		candidate := filepath.Join(importedRoot, "mcp", name+suffix+".json")
		if !fileExists(candidate) {
			return candidate
		}
	}
}

func fileExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func fileMatchesHash(path, hash string) bool {
	existing, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	existingDef, err := mcp.Parse(existing)
	if err != nil {
		return false
	}
	canonical, err := mcp.Marshal(existingDef)
	if err != nil {
		return false
	}
	return hashBytes(canonical) == hash
}

func addUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

// writeMCPFiles writes the canonical files of an applied import.
func writeMCPFiles(plan ImportPlan, result *ImportResult, records *importLedger) error {
	for _, file := range plan.mcpFiles {
		data, err := mcp.Marshal(file.def)
		if err != nil {
			return err
		}
		if err := writeImport(file.target, data); err != nil {
			return err
		}
		if records != nil {
			records.add(file.target, ledger.KindMCP, hashBytes(data))
		}
		if file.action == ImportCopy {
			result.Copied++
		}
	}
	result.MCP = append([]string(nil), plan.MCPs...)
	result.MCPVars = append([]string(nil), plan.MCPVars...)
	return nil
}
