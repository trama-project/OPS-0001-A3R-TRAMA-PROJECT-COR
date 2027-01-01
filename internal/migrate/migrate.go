// Package migrate applies the format migrations of each file type.
//
// A Migration goes from one format to its immediate successor: the next
// version of the same family or version 1 of the successor family. The
// registry is data (a table per kind), empty in v1.
package migrate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formaterr"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ledger"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/loompath"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// File kinds understood by the registry.
const (
	KindManifest  = "loom"
	KindKnowledge = "knowledge"
	KindMCP       = "mcp"
	KindLedger    = "ledger"
	KindPointer   = "pointer"
	KindState     = "state"
	KindConfig    = "config"
)

// Migration upgrades a document from From to its immediate successor To.
type Migration struct {
	From  formatid.ID
	To    formatid.ID
	Apply func([]byte) ([]byte, error)
}

// Status is the result of Check or Pending.
type Status int

const (
	UpToDate Status = iota
	NeedsMigration
	Newer
	Unknown
)

// Registry holds the supported format and the migrations of each kind.
type Registry struct {
	supported  map[string]formatid.ID
	migrations map[string]map[formatid.ID]Migration
}

// NewRegistry returns a registry with the current formats and the production
// migrations.
func NewRegistry() *Registry {
	r := &Registry{
		supported: map[string]formatid.ID{
			KindManifest:  format.SupportedManifestFormat,
			KindKnowledge: format.SupportedKnowledgeFormat,
			KindMCP:       formatid.ID{Family: "cherenkov", Version: 1},
			KindLedger:    ledger.SupportedFormat,
			KindPointer:   format.SupportedPointerFormat,
			KindState:     format.SupportedStateFormat,
			KindConfig:    formatid.ID{Family: "cherenkov", Version: 1}, // config.SupportedFormat; kept here to avoid a cycle
		},
		migrations: map[string]map[formatid.ID]Migration{},
	}
	r.registerProduction()
	return r
}

// registerProduction adds the migrations that ship with the binary: the
// manifest 1→2 step only raises the format, because every 1.x repo already
// names its knowledge.
func (r *Registry) registerProduction() {
	_ = r.Add(KindManifest, Migration{From: formatid.Legacy(1), To: formatid.Legacy(2), Apply: func(data []byte) ([]byte, error) {
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			return nil, formaterr.Invalid(KindManifest)
		}
		doc["format"] = 2
		if repos, ok := doc["repos"].([]any); ok {
			for _, item := range repos {
				repo, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if value, _ := repo["knowledge"].(string); value == "" {
					repo["knowledge"] = "main"
				}
			}
		}
		return json.MarshalIndent(doc, "", "  ")
	}})
	_ = r.Add(KindMCP, Migration{From: formatid.Legacy(1), To: formatid.Legacy(2), Apply: migrateMCP1to2})

	cherenkov1 := formatid.ID{Family: "cherenkov", Version: 1}
	steps := []struct {
		kind string
		from formatid.ID
	}{
		{KindManifest, formatid.Legacy(2)},
		{KindMCP, formatid.Legacy(2)},
		{KindKnowledge, formatid.Legacy(1)},
		{KindPointer, formatid.Legacy(1)},
		{KindState, formatid.Legacy(1)},
		{KindLedger, formatid.Legacy(1)},
		{KindConfig, formatid.Legacy(1)},
	}
	for _, step := range steps {
		kind := step.kind
		_ = r.Add(kind, Migration{From: step.from, To: cherenkov1, Apply: func(data []byte) ([]byte, error) {
			out, err := replaceTopLevelFormat(data, `"cherenkov-1"`)
			if err != nil {
				return nil, formaterr.Invalid(kind)
			}
			return out, nil
		}})
	}
}

// replaceTopLevelFormat changes only the value of the top-level "format" key
// (the one encoding/json uses: the last match, case-insensitively). Every
// other byte of the document is preserved.
func replaceTopLevelFormat(data []byte, value string) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	token, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return nil, fmt.Errorf("not a JSON object")
	}
	start, end := -1, -1
	for dec.More() {
		keyToken, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyToken.(string)
		if !ok {
			return nil, fmt.Errorf("invalid object key")
		}
		afterKey := dec.InputOffset()
		i := afterKey
		for i < int64(len(data)) && isJSONSpace(data[i]) {
			i++
		}
		if i >= int64(len(data)) || data[i] != ':' {
			return nil, fmt.Errorf("missing colon")
		}
		i++
		for i < int64(len(data)) && isJSONSpace(data[i]) {
			i++
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		if strings.EqualFold(key, "format") {
			start = int(i)
			end = int(dec.InputOffset())
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if start < 0 || end < start {
		return nil, fmt.Errorf("missing format")
	}
	out := make([]byte, 0, len(data)+(len(value)-(end-start)))
	out = append(out, data[:start]...)
	out = append(out, value...)
	out = append(out, data[end:]...)
	return out, nil
}

func isJSONSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// migrateMCP1to2 removes the repos filter of format 1. A concrete list cannot
// be translated without guessing a layer, so it stops with E_MIGRATION_MCP_REPOS
// and asks the user to move the file first.
func migrateMCP1to2(data []byte) ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, formaterr.Invalid(KindMCP)
	}
	repos, ok := doc["repos"]
	if ok {
		if list, isList := repos.([]any); !isList || len(list) != 1 || list[0] != "*" {
			return nil, failure.New(failure.CodeMigrationMCPRepos, "error.migration.mcp_repos",
				map[string]string{"name": "", "repos": describeRepos(list)})
		}
	}
	delete(doc, "repos")
	doc["format"] = 2
	return json.MarshalIndent(doc, "", "  ")
}

// describeRepos renders a repo list for the error parameters.
func describeRepos(value any) string {
	list, ok := value.([]any)
	if !ok {
		return fmt.Sprint(value)
	}
	parts := make([]string, 0, len(list))
	for _, item := range list {
		parts = append(parts, fmt.Sprint(item))
	}
	return strings.Join(parts, ", ")
}

// SetSupported overrides the supported format of kind (tests inject new kinds).
func (r *Registry) SetSupported(kind string, supported formatid.ID) {
	r.supported[kind] = supported
}

// Supported returns the supported format of kind, or zero when unknown.
func (r *Registry) Supported(kind string) formatid.ID {
	return r.supported[kind]
}

// Add registers one migration for kind. The destination must be the immediate
// successor of the source: the next version of the same family, or version 1
// of the family whose predecessor is the source family.
func (r *Registry) Add(kind string, migration Migration) error {
	if migration.From.IsZero() || migration.To.IsZero() || migration.Apply == nil {
		return fmt.Errorf("migrate: invalid migration from %s to %s", migration.From.String(), migration.To.String())
	}
	if err := checkImmediate(migration.From, migration.To); err != nil {
		return fmt.Errorf("migrate: %s: %v", kind, err)
	}
	if r.migrations[kind] == nil {
		r.migrations[kind] = map[formatid.ID]Migration{}
	}
	if _, exists := r.migrations[kind][migration.From]; exists {
		return fmt.Errorf("migrate: duplicate migration for %s from %s", kind, migration.From.String())
	}
	r.migrations[kind][migration.From] = migration
	return nil
}

// checkImmediate accepts only a step to the next version of the same family or
// to version 1 of a family whose immediate predecessor is the source family.
func checkImmediate(from, to formatid.ID) error {
	if !formatid.KnownFamily(from.Family) {
		return fmt.Errorf("unknown family %q", from.Family)
	}
	if !formatid.KnownFamily(to.Family) {
		return fmt.Errorf("unknown family %q", to.Family)
	}
	if from.Family == to.Family {
		if to.Version != from.Version+1 {
			return fmt.Errorf("not an immediate successor: %s -> %s", from.String(), to.String())
		}
		return nil
	}
	if to.Version != 1 {
		return fmt.Errorf("not an immediate successor: %s -> %s", from.String(), to.String())
	}
	pred, ok := formatid.Predecessor(to.Family)
	if !ok || pred != from.Family {
		return fmt.Errorf("family %s does not follow %s", to.Family, from.Family)
	}
	return nil
}

// Check reports whether found needs migrations, is current or is newer.
func (r *Registry) Check(kind string, found formatid.ID) (Status, error) {
	supported, ok := r.supported[kind]
	if !ok {
		return 0, formaterr.Invalid(kind)
	}
	if found.IsZero() {
		return 0, formaterr.Invalid(kind)
	}
	if !formatid.KnownFamily(found.Family) || formatid.Compare(found, supported) > 0 {
		return 0, formaterr.Newer(kind, found, supported)
	}
	if formatid.Compare(found, supported) < 0 {
		return NeedsMigration, nil
	}
	return UpToDate, nil
}

// Run applies the migrations from the document's format up to the supported
// one. It reports whether the bytes changed.
func (r *Registry) Run(kind string, data []byte) ([]byte, bool, error) {
	supported, ok := r.supported[kind]
	if !ok {
		return nil, false, formaterr.Invalid(kind)
	}

	header, err := parseHeader(data)
	if err != nil || header.IsZero() {
		return nil, false, formaterr.Invalid(kind)
	}
	if !formatid.KnownFamily(header.Family) || formatid.Compare(header, supported) > 0 {
		return nil, false, formaterr.Newer(kind, header, supported)
	}

	out := data
	changed := false
	trailingNewline := bytes.HasSuffix(data, []byte("\n"))
	current := header
	for current != supported {
		migration, ok := r.migrations[kind][current]
		if !ok {
			return nil, false, missingMigration(kind, current)
		}
		if !formatid.KnownFamily(migration.To.Family) || formatid.Compare(migration.To, supported) > 0 {
			return nil, false, missingMigration(kind, current)
		}
		next, err := migration.Apply(out)
		if err != nil {
			return nil, false, err
		}
		nextFormat, err := parseHeader(next)
		if err != nil || nextFormat.IsZero() || nextFormat != migration.To {
			return nil, false, brokenMigration(kind, current)
		}

		out = next
		current = migration.To
		changed = true
	}
	if changed && trailingNewline && !bytes.HasSuffix(out, []byte("\n")) {
		out = append(out, '\n')
	}

	return out, changed, nil
}

// RunFile migrates path and writes it atomically only when the bytes changed.
func (r *Registry) RunFile(kind, path string) (bool, error) {
	data, err := store.ReadRaw(path)
	if err != nil {
		return false, err
	}

	out, changed, err := r.Run(kind, data)
	if err != nil {
		return false, err
	}
	if !changed {
		return false, nil
	}

	if err := store.WriteRaw(path, out); err != nil {
		return false, err
	}
	return true, nil
}

var defaultRegistry = NewRegistry()

// Default returns the registry used by the package-level functions.
func Default() *Registry {
	return defaultRegistry
}

// SetDefault replaces the default registry and returns a restore function.
// Tests inject a registry with fictitious migrations; production never calls it.
func SetDefault(registry *Registry) func() {
	old := defaultRegistry
	defaultRegistry = registry
	return func() { defaultRegistry = old }
}

// Check uses the v1 registry.
func Check(kind string, found formatid.ID) (Status, error) {
	return defaultRegistry.Check(kind, found)
}

// Run uses the v1 registry.
func Run(kind string, data []byte) ([]byte, bool, error) {
	return defaultRegistry.Run(kind, data)
}

// RunFile uses the v1 registry.
func RunFile(kind, path string) (bool, error) {
	return defaultRegistry.RunFile(kind, path)
}

// FileStatus is one file inspected by Pending.
type FileStatus struct {
	Kind      string
	Path      string
	Found     formatid.ID
	Supported formatid.ID
	Status    Status
}

// Pending inspects the state, manifest, knowledge, cloned-repo pointers and the
// optional global config. A missing pointer or config is skipped; a newer file
// is reported as Status Newer instead of an error.
func (r *Registry) Pending(root, configPath string) ([]FileStatus, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}

	var files []FileStatus
	state, _, _, err := r.pendingFile(KindState, filepath.Join(root, ".trama", "state.json"), true)
	if err != nil {
		return nil, err
	}
	files = append(files, state)

	manifest, manifestData, _, err := r.pendingFile(KindManifest, filepath.Join(root, "loom", "loom.json"), true)
	if err != nil {
		return nil, err
	}
	files = append(files, manifest)

	knowledge, _, _, err := r.pendingFile(KindKnowledge,
		loompath.File(filepath.Join(root, "loom"), loompath.Main, "knowledge.json"), true)
	if err != nil {
		return nil, err
	}
	files = append(files, knowledge)

	loomDir := filepath.Join(root, "loom")
	if layers, err := os.ReadDir(filepath.Join(loomDir, loompath.Root)); err == nil {
		for _, layer := range layers {
			if !layer.IsDir() {
				continue
			}
			if layer.Name() != loompath.Main {
				layerKnowledge := loompath.File(loomDir, layer.Name(), "knowledge.json")
				status, _, ok, err := r.pendingFile(KindKnowledge, layerKnowledge, false)
				if err != nil {
					return nil, err
				}
				if ok {
					files = append(files, status)
				}
			}
			dir := loompath.File(loomDir, layer.Name(), "mcp")
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, entry := range entries {
				if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
					continue
				}
				status, ok, err := r.pendingMCPFile(filepath.Join(dir, entry.Name()))
				if err != nil {
					return nil, err
				}
				if ok {
					files = append(files, status)
				}
			}
		}
	}

	ledgerPath := filepath.Join(loomDir, filepath.FromSlash(ledger.Path))
	ledgerStatus, _, ok, err := r.pendingFile(KindLedger, ledgerPath, false)
	if err != nil {
		return nil, err
	}
	if ok {
		files = append(files, ledgerStatus)
	}

	var header struct {
		Repos []struct {
			Name string `json:"name"`
		} `json:"repos"`
	}
	if len(manifestData) > 0 && json.Unmarshal(manifestData, &header) == nil {
		for _, repo := range header.Repos {
			dir := filepath.Join(root, "repos", repo.Name)
			if info, statErr := os.Stat(dir); statErr != nil || !info.IsDir() {
				continue
			}
			pointer, _, ok, err := r.pendingFile(KindPointer,
				filepath.Join(dir, ".trama-loomref.json"), false)
			if err != nil || !ok {
				continue
			}
			files = append(files, pointer)
		}
	}

	if configPath != "" {
		config, _, ok, err := r.pendingFile(KindConfig, configPath, false)
		if err == nil && ok {
			files = append(files, config)
		}
	}
	return files, nil
}

// PendingProject is Pending without the global configuration.
func (r *Registry) PendingProject(root string) ([]FileStatus, error) {
	return r.Pending(root, "")
}

func (r *Registry) pendingFile(kind, path string, required bool) (FileStatus, []byte, bool, error) {
	data, err := store.ReadRaw(path)
	if err != nil {
		if failure.Is(err, failure.CodeStoreNotFound) && !required {
			return FileStatus{}, nil, false, nil
		}
		return FileStatus{}, nil, false, err
	}

	header, err := parseHeader(data)
	if err != nil || header.IsZero() {
		return FileStatus{}, nil, false, formaterr.Invalid(path)
	}
	supported, ok := r.supported[kind]
	if !ok {
		return FileStatus{}, nil, false, formaterr.Invalid(kind)
	}
	status := statusFor(header, supported)
	if status == Unknown && kind != KindConfig {
		formaterr.Note(path, header, supported)
	}
	return FileStatus{
		Kind: kind, Path: path, Found: header, Supported: supported,
		Status: status,
	}, data, true, nil
}

// pendingMCPFile inspects one canonical MCP file. An unreadable file or one
// without a valid format is omitted: it is damaged content, not a pending
// migration. A newer format is still reported so the command stops.
func (r *Registry) pendingMCPFile(path string) (FileStatus, bool, error) {
	data, err := store.ReadRaw(path)
	if err != nil {
		return FileStatus{}, false, nil
	}
	header, err := parseHeader(data)
	if err != nil || header.IsZero() {
		return FileStatus{}, false, nil
	}
	supported, ok := r.supported[KindMCP]
	if !ok {
		return FileStatus{}, false, nil
	}
	status := statusFor(header, supported)
	if status == Unknown {
		if _, err := mcp.Parse(data); err != nil {
			return FileStatus{}, false, formaterr.Newer(path, header, supported)
		}
		formaterr.Note(path, header, supported)
	}
	return FileStatus{
		Kind: KindMCP, Path: path, Found: header, Supported: supported,
		Status: status,
	}, true, nil
}

// EnsureNoPending refuses a write command when a project file needs a
// migration, or when one is newer than this binary understands.
func EnsureNoPending(root string) error {
	files, err := Default().PendingProject(root)
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Status == Newer {
			return formaterr.Newer(file.Path, file.Found, file.Supported)
		}
	}
	var pending []string
	manifestPending := false
	for _, file := range files {
		if file.Kind == KindManifest && file.Status == NeedsMigration {
			manifestPending = true
		}
	}
	if manifestPending {
		for _, file := range files {
			if file.Kind == KindPointer && file.Status == UpToDate {
				return failure.New(failure.CodeMigratePending, "error.migrate.pending_pull",
					map[string]string{"repo": filepath.Base(filepath.Dir(file.Path))})
			}
		}
	}
	for _, file := range files {
		if file.Status == NeedsMigration {
			pending = append(pending, fmt.Sprintf("%s (%s->%s)", file.Path, file.Found.String(), file.Supported.String()))
		}
	}
	if len(pending) > 0 {
		return failure.New(failure.CodeMigratePending, "error.migrate.pending", map[string]string{
			"files": strings.Join(pending, ", "),
		})
	}
	return nil
}

// parseHeader reads only the format field without strict validation.
func parseHeader(data []byte) (formatid.ID, error) {
	var header struct {
		Format formatid.ID `json:"format"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return formatid.ID{}, err
	}
	return header.Format, nil
}

// statusFor compares found with supported; an unknown family is unknown.
func statusFor(found, supported formatid.ID) Status {
	if !formatid.KnownFamily(found.Family) {
		return Unknown
	}
	switch cmp := formatid.Compare(found, supported); {
	case cmp > 0:
		return Newer
	case cmp < 0:
		return NeedsMigration
	default:
		return UpToDate
	}
}

func missingMigration(kind string, from formatid.ID) *failure.Error {
	return failure.New(failure.CodeMigrateMissing, "error.migrate.missing", map[string]string{
		"kind": kind,
		"from": from.String(),
	})
}

func brokenMigration(kind string, from formatid.ID) *failure.Error {
	return failure.New(failure.CodeMigrateBroken, "error.migrate.broken", map[string]string{
		"kind": kind,
		"from": from.String(),
	})
}
