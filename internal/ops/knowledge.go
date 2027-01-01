package ops

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/knowledge"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/linkfs"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/loompath"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// KnowledgeIndexPath is the project-mode index of the knowledge layers. It is
// local (never in the loom or a repo) and recorded like any materialization.
const KnowledgeIndexPath = ".trama/knowledge-index.md"

// readKnowledge reads and validates one knowledge descriptor of a loom.
func readKnowledge(loom, name string) (format.Knowledge, error) {
	var value format.Knowledge
	path := loompath.File(loom, name, "knowledge.json")
	if err := store.ReadFormatted(path, format.SupportedKnowledgeFormat, &value); err != nil {
		return format.Knowledge{}, err
	}
	if err := value.Validate(); err != nil {
		return format.Knowledge{}, err
	}
	return value, nil
}

// knowledgeNames lists the knowledge that a manifest references, main first and
// the rest in manifest order without duplicates.
func knowledgeNames(manifest format.Manifest) []string {
	names := []string{loompath.Main}
	seen := map[string]bool{loompath.Main: true}
	for _, repo := range manifest.Repos {
		name := repo.KnowledgeName()
		if seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}

// validateKnowledgeFiles reads every knowledge descriptor a manifest references.
func validateKnowledgeFiles(loom string, manifest format.Manifest) error {
	for _, name := range knowledgeNames(manifest) {
		if _, err := readKnowledge(loom, name); err != nil {
			return err
		}
	}
	return nil
}

// resolveKnowledge returns the layers that reach a repository. An empty repo is
// project mode: only the base knowledge applies.
func resolveKnowledge(root, repo string, policy urlnorm.Policy) (knowledge.Set, error) {
	manifest, loom, err := loadManifest(root, policy)
	if err != nil {
		return knowledge.Set{}, err
	}
	layer := loompath.Main
	if repo != "" {
		found := false
		for _, item := range manifest.Repos {
			if item.Name == repo {
				layer = item.KnowledgeName()
				found = true
				break
			}
		}
		if !found {
			return knowledge.Set{}, repoNotFound(repo)
		}
	}

	names := []string{loompath.Main}
	if layer != loompath.Main {
		names = append(names, layer)
	}
	set := knowledge.Set{Layers: make([]knowledge.Layer, 0, len(names))}
	for _, name := range names {
		value, err := readKnowledge(loom, name)
		if err != nil {
			return knowledge.Set{}, err
		}
		set.Layers = append(set.Layers, knowledge.Layer{
			Name:   name,
			Skills: append([]string(nil), value.Skills...),
			Expose: value.Expose,
		})
	}
	return set, nil
}

// knowledgeFindings reports name clashes between main and an added layer and
// an over-broad skill selection in main.
func knowledgeFindings(root string, manifest format.Manifest) []DoctorFinding {
	loom := filepath.Join(root, "loom")
	var findings []DoctorFinding
	names, err := knowledgeListDir(loom)
	if err != nil {
		return nil
	}
	for _, layer := range names {
		if layer == loompath.Main {
			continue
		}
		if warning := knowledgeSkillsAllWarning(loom, layer); warning != nil {
			findings = append(findings, DoctorFinding{Code: warning.Code})
			break
		}
	}
	areas := []struct {
		kind string
		dir  string
		ext  string
	}{
		{"command", "commands", ".md"},
		{"agent", "agents", ".md"},
		{"mcp", "mcp", ".json"},
	}
	for _, layer := range names {
		if layer == loompath.Main {
			continue
		}
		for _, area := range areas {
			base := knowledgeAreaNames(loom, loompath.Main, area.dir, area.ext)
			for name := range knowledgeAreaNames(loom, layer, area.dir, area.ext) {
				if !base[name] {
					continue
				}
				findings = append(findings, DoctorFinding{Code: DoctorKnowledgeShadowed,
					Params: map[string]string{"kind": area.kind, "name": name, "layer": layer}})
			}
		}
	}
	return findings
}

// knowledgeAreaNames lists the file names (without extension) of one area of a
// knowledge folder.
func knowledgeAreaNames(loom, layer, dir, ext string) map[string]bool {
	out := map[string]bool{}
	entries, err := os.ReadDir(loompath.File(loom, layer, dir))
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.EqualFold(name, "README.md") {
			continue
		}
		if ext != "" && !strings.EqualFold(filepath.Ext(name), ext) {
			continue
		}
		out[strings.TrimSuffix(name, filepath.Ext(name))] = true
	}
	return out
}

// knowledgeIndexEntry builds the project-mode index of every knowledge layer.
// It reports the entry to materialize and its content.
func knowledgeIndexEntry(root string, manifest format.Manifest, agent string) (materialize.Entry, []byte, error) {
	content, err := buildKnowledgeIndex(root, manifest)
	if err != nil {
		return materialize.Entry{}, nil, err
	}
	return materialize.Entry{
		Target:   KnowledgeIndexPath,
		Kind:     materialize.FileKind,
		Strategy: linkfs.Reference,
		Prefer:   []linkfs.Strategy{linkfs.Reference},
		Agent:    agent,
		Hash:     linkfs.HashBytes(content),
		Content:  content,
	}, content, nil
}

// buildKnowledgeIndex renders the table of layers: name, assigned repositories,
// path and the size of each area.
func buildKnowledgeIndex(root string, manifest format.Manifest) ([]byte, error) {
	loom := filepath.Join(root, "loom")
	names, err := knowledgeListDir(filepath.Join(root, "loom"))
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString("# Knowledge layers\n\n")
	b.WriteString("Generated by Trama; do not edit.\n\n")
	b.WriteString("| knowledge | repositories | path | commands | subagents | MCP | skills |\n")
	b.WriteString("|---|---|---|---:|---:|---:|---:|\n")
	for _, name := range names {
		var repos []string
		for _, repo := range manifest.Repos {
			if repo.KnowledgeName() == name {
				repos = append(repos, repo.Name)
			}
		}
		sort.Strings(repos)
		value, err := readKnowledge(loom, name)
		if err != nil {
			return nil, err
		}
		skills, err := driver.SelectedSkillList(value.Skills, loom)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "| %s | %s | `loom/knowledge/%s/` | %d | %d | %d | %d |\n",
			name, strings.Join(repos, ", "), name,
			len(knowledgeAreaNames(loom, name, "commands", ".md")),
			len(knowledgeAreaNames(loom, name, "agents", ".md")),
			len(knowledgeAreaNames(loom, name, "mcp", ".json")),
			len(skills))
	}
	return []byte(b.String()), nil
}

// ensureLayerSupport refuses to write a layer into a manifest that still uses
// format 1: a 1.x binary would read it as E_FORMAT_INVALID instead of newer.
func ensureLayerSupport(manifest format.Manifest) error {
	if manifest.Format.Family == "" && manifest.Format.Version < 2 {
		return failure.New(failure.CodeMigratePending, "error.knowledge.migrate", nil)
	}
	return nil
}

// NewKnowledge creates a knowledge layer with its descriptor and folders.
func NewKnowledge(root, name string) (KnowledgeInfo, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return KnowledgeInfo{}, err
	}
	if name == loompath.Main {
		return KnowledgeInfo{}, knowledgeReserved(name)
	}
	if !format.SafeName(name) {
		return KnowledgeInfo{}, invalidValue("knowledge", name)
	}
	loom := filepath.Join(dir, "loom")
	var manifest format.Manifest
	if err := store.ReadFormatted(manifestFilePath(loom), format.SupportedManifestFormat, &manifest); err != nil {
		return KnowledgeInfo{}, err
	}
	if err := ensureLayerSupport(manifest); err != nil {
		return KnowledgeInfo{}, err
	}
	target := loompath.Dir(loom, name)
	if _, err := os.Stat(target); err == nil {
		return KnowledgeInfo{}, knowledgeExists(name)
	}

	value := format.Knowledge{
		Format: format.SupportedKnowledgeFormat,
		Skills: []string{},
		Agents: []string{},
		Expose: format.Expose{Documents: []string{}, Tools: []string{}},
	}
	for _, rel := range []string{
		"context", "context/imported", "commands", "agents", "mcp", "templates",
		"adapters/claude", "adapters/opencode",
	} {
		folder := filepath.Join(target, filepath.FromSlash(rel))
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return KnowledgeInfo{}, err
		}
		if err := os.WriteFile(filepath.Join(folder, ".gitkeep"), nil, 0o644); err != nil {
			return KnowledgeInfo{}, err
		}
	}
	if err := store.WriteJSON(filepath.Join(target, "knowledge.json"), value); err != nil {
		return KnowledgeInfo{}, err
	}
	return KnowledgeInfo{Name: name, Path: loompath.Rel(name)}, nil
}

// KnowledgeInfo is one row of knowledge :list and the result of :new.
type KnowledgeInfo struct {
	Name     string
	Path     string
	Repos    []string
	Skills   []string
	Commands int
	Agents   int
	MCP      int
}

// ListKnowledge describes every layer of the loom.
func ListKnowledge(root string, policy urlnorm.Policy) ([]KnowledgeInfo, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return nil, err
	}
	manifest, err := readLoom(filepath.Join(dir, "loom"), policy)
	if err != nil {
		return nil, err
	}
	loom := filepath.Join(dir, "loom")
	names, err := knowledgeListDir(loom)
	if err != nil {
		return nil, err
	}
	out := make([]KnowledgeInfo, 0, len(names))
	for _, name := range names {
		value, err := readKnowledge(loom, name)
		if err != nil {
			return nil, err
		}
		info := KnowledgeInfo{
			Name:     name,
			Path:     loompath.Rel(name),
			Skills:   append([]string(nil), value.Skills...),
			Commands: len(knowledgeAreaNames(loom, name, "commands", ".md")),
			Agents:   len(knowledgeAreaNames(loom, name, "agents", ".md")),
			MCP:      len(knowledgeAreaNames(loom, name, "mcp", ".json")),
		}
		for _, repo := range manifest.Repos {
			if repo.KnowledgeName() == name {
				info.Repos = append(info.Repos, repo.Name)
			}
		}
		sort.Strings(info.Repos)
		out = append(out, info)
	}
	return out, nil
}

// AssignKnowledgeResult reports a changed repository layer.
type AssignKnowledgeResult struct {
	Repo      string
	Knowledge string
	Agents    int
	Entries   int
	Warnings  []materialize.Warning
}

// AssignKnowledge changes repos[].knowledge and re-materializes the agents.
func AssignKnowledge(r gitx.Runner, root, repo, name string, policy urlnorm.Policy) (AssignKnowledgeResult, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return AssignKnowledgeResult{}, err
	}
	manifest, loom, err := loadManifest(dir, policy)
	if err != nil {
		return AssignKnowledgeResult{}, err
	}
	if err := ensureLayerSupport(manifest); err != nil {
		return AssignKnowledgeResult{}, err
	}
	if err := checkKnowledgeExists(loom, name); err != nil {
		return AssignKnowledgeResult{}, knowledgeUnknown(name, repo)
	}
	if _, err := readKnowledge(loom, name); err != nil {
		return AssignKnowledgeResult{}, err
	}
	found := false
	for i := range manifest.Repos {
		if manifest.Repos[i].Name != repo {
			continue
		}
		found = true
		manifest.Repos[i].Knowledge = name
	}
	if !found {
		return AssignKnowledgeResult{}, repoNotFound(repo)
	}
	if err := manifest.ValidateWith(policy); err != nil {
		return AssignKnowledgeResult{}, err
	}
	if err := store.EnsureWritable(manifestFilePath(loom), stateFilePath(dir)); err != nil {
		return AssignKnowledgeResult{}, err
	}
	manifest.Format = format.SupportedManifestFormat
	if err := store.WriteJSON(filepath.Join(loom, "loom.json"), manifest); err != nil {
		return AssignKnowledgeResult{}, err
	}
	linked, err := LinkProject(r, ProjectLinkOptions{
		Root: dir, Missing: MissingAbort, URLPolicy: policy,
		SkipMissing: true, TolerateMissingRepos: true,
	})
	result := AssignKnowledgeResult{Repo: repo, Knowledge: name}
	if err != nil {
		result.Warnings = linked.Warnings
		return result, err
	}
	result.Agents = linked.Agents
	result.Entries = linked.Entries
	result.Warnings = append(result.Warnings, linked.Warnings...)
	if warning := knowledgeSkillsAllWarning(loom, name); warning != nil {
		result.Warnings = append(result.Warnings, *warning)
	}
	result.Warnings = dedupeWarnings(result.Warnings)
	return result, nil
}

// RemoveKnowledgeResult reports a deleted layer.
type RemoveKnowledgeResult struct {
	Name    string
	Files   []string
	Removed int
}

// RemoveKnowledge deletes one unused layer after confirmation.
func RemoveKnowledge(root, name string, confirm func([]string) (bool, error), policy urlnorm.Policy) (RemoveKnowledgeResult, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return RemoveKnowledgeResult{}, err
	}
	if name == loompath.Main {
		return RemoveKnowledgeResult{}, knowledgeReserved(name)
	}
	manifest, loom, err := loadManifest(dir, policy)
	if err != nil {
		return RemoveKnowledgeResult{}, err
	}
	if err := checkKnowledgeExists(loom, name); err != nil {
		return RemoveKnowledgeResult{}, knowledgeUnknown(name, "")
	}
	var assigned []string
	for _, repo := range manifest.Repos {
		if repo.KnowledgeName() == name {
			assigned = append(assigned, repo.Name)
		}
	}
	if len(assigned) > 0 {
		return RemoveKnowledgeResult{}, knowledgeInUse(name, assigned)
	}

	files, err := knowledgeFiles(loom, name)
	if err != nil {
		return RemoveKnowledgeResult{}, err
	}
	// Only the Trama format files of the layer are checked: other files such
	// as documents/*.json may be ordinary JSON with a "format" key.
	paths := []string{loompath.File(loom, name, "knowledge.json")}
	mcpDir := loompath.File(loom, name, "mcp")
	if entries, err := os.ReadDir(mcpDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
				continue
			}
			paths = append(paths, filepath.Join(mcpDir, entry.Name()))
		}
	} else if !os.IsNotExist(err) {
		return RemoveKnowledgeResult{Name: name, Files: files}, err
	}
	if err := store.EnsureWritable(paths...); err != nil {
		return RemoveKnowledgeResult{Name: name, Files: files}, err
	}
	if confirm == nil {
		return RemoveKnowledgeResult{Name: name, Files: files}, failure.New(failure.CodeCLIInvalidValue,
			"error.knowledge.confirm", map[string]string{"flag": "knowledge :remove", "value": "no terminal"})
	}
	ok, err := confirm(files)
	if err != nil {
		return RemoveKnowledgeResult{Name: name, Files: files}, err
	}
	if !ok {
		return RemoveKnowledgeResult{Name: name, Files: files}, nil
	}
	removed, err := removeKnowledgeTree(loompath.Dir(loom, name))
	if err != nil {
		return RemoveKnowledgeResult{Name: name, Files: files}, err
	}
	return RemoveKnowledgeResult{Name: name, Files: files, Removed: removed}, nil
}

// knowledgeFiles lists the loom-relative files of one knowledge, sorted.
func knowledgeFiles(loom, name string) ([]string, error) {
	base := loompath.Dir(loom, name)
	var files []string
	err := filepath.WalkDir(base, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(loom, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// removeKnowledgeTree deletes a knowledge folder without following links: only
// the link itself is removed, never its target.
func removeKnowledgeTree(base string) (int, error) {
	var dirs []string
	removed := 0
	err := filepath.WalkDir(base, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			dirs = append(dirs, path)
			return nil
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		removed++
		return nil
	})
	if err != nil {
		return removed, err
	}
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, dir := range dirs {
		if err := os.Remove(dir); err != nil && !os.IsNotExist(err) {
			return removed, err
		}
	}
	return removed, nil
}

// SetSkillSelectionResult reports one selection edit.
type SetSkillSelectionResult struct {
	Knowledge string
	Skill     string
	Enabled   bool
	Changed   bool
	Agents    int
	Entries   int
	Warnings  []materialize.Warning
}

// SetSkillSelection enables or disables one skill in one knowledge selection.
func SetSkillSelection(r gitx.Runner, root, name, id string, enable bool, policy urlnorm.Policy) (SetSkillSelectionResult, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return SetSkillSelectionResult{}, err
	}
	manifest, loom, err := loadManifest(dir, policy)
	if err != nil {
		return SetSkillSelectionResult{}, err
	}
	if err := ensureLayerSupport(manifest); err != nil {
		return SetSkillSelectionResult{}, err
	}
	if err := checkKnowledgeExists(loom, name); err != nil {
		return SetSkillSelectionResult{}, knowledgeUnknown(name, "")
	}
	if _, ok := manifest.Skills[id]; !ok {
		return SetSkillSelectionResult{}, failure.New(failure.CodeSkillMissing, "error.skill.missing",
			map[string]string{"skill": id})
	}
	value, err := readKnowledge(loom, name)
	if err != nil {
		return SetSkillSelectionResult{}, err
	}
	if err := store.EnsureWritable(loompath.File(loom, name, "knowledge.json"), stateFilePath(dir)); err != nil {
		return SetSkillSelectionResult{}, err
	}

	result := SetSkillSelectionResult{Knowledge: name, Skill: id, Enabled: enable}
	switch {
	case enable:
		if !selectsAll(value.Skills) && !containsString(value.Skills, id) {
			value.Skills = append(value.Skills, id)
			sort.Strings(value.Skills)
			result.Changed = true
		}
	case selectsAll(value.Skills):
		expanded := make([]string, 0, len(manifest.Skills))
		for skill := range manifest.Skills {
			if skill != id {
				expanded = append(expanded, skill)
			}
		}
		sort.Strings(expanded)
		value.Skills = expanded
		result.Changed = true
	default:
		kept := value.Skills[:0]
		for _, skill := range value.Skills {
			if skill != id {
				kept = append(kept, skill)
			}
		}
		if len(kept) != len(value.Skills) {
			result.Changed = true
		}
		value.Skills = kept
	}
	if result.Changed {
		value.Format = format.SupportedKnowledgeFormat
		if err := value.Validate(); err != nil {
			return result, err
		}
		if err := store.WriteJSON(loompath.File(loom, name, "knowledge.json"), value); err != nil {
			return result, err
		}
	}

	linked, err := LinkProject(r, ProjectLinkOptions{
		Root: dir, Missing: MissingAbort, URLPolicy: policy,
		SkipMissing: true, TolerateMissingRepos: true,
	})
	if err != nil {
		result.Warnings = linked.Warnings
		return result, err
	}
	result.Agents = linked.Agents
	result.Entries = linked.Entries
	result.Warnings = append(result.Warnings, linked.Warnings...)
	if enable {
		if warning := knowledgeSkillsAllWarning(loom, name); warning != nil {
			result.Warnings = append(result.Warnings, *warning)
		}
	}
	result.Warnings = dedupeWarnings(result.Warnings)
	return result, nil
}

// checkKnowledgeExists reports whether a layer has a descriptor.
func checkKnowledgeExists(loom, name string) error {
	if name == loompath.Main {
		return nil
	}
	if !format.SafeName(name) {
		return knowledgeUnknown(name, "")
	}
	if _, err := os.Stat(loompath.File(loom, name, "knowledge.json")); err != nil {
		return knowledgeUnknown(name, "")
	}
	return nil
}

// knowledgeUnknown reports a missing knowledge layer, either referenced by a
// repository in the manifest or named directly by a command.
func knowledgeUnknown(name, repo string) *failure.Error {
	if repo == "" {
		return failure.New(failure.CodeKnowledgeUnknown, "error.knowledge.missing",
			map[string]string{"knowledge": name})
	}
	return failure.New(failure.CodeKnowledgeUnknown, "error.knowledge.unknown",
		map[string]string{"knowledge": name, "repo": repo})
}

// knowledgeExists reports an existing layer on knowledge :new.
func knowledgeExists(name string) *failure.Error {
	return failure.New(failure.CodeKnowledgeExists, "error.knowledge.exists",
		map[string]string{"knowledge": name})
}

// knowledgeInUse reports a removal blocked by assigned repositories.
func knowledgeInUse(name string, repos []string) *failure.Error {
	sort.Strings(repos)
	return failure.New(failure.CodeKnowledgeInUse, "error.knowledge.in_use",
		map[string]string{"knowledge": name, "repos": strings.Join(repos, ", ")})
}

// knowledgeReserved reports the reserved base name.
func knowledgeReserved(name string) *failure.Error {
	return failure.New(failure.CodeKnowledgeReserved, "error.knowledge.reserved",
		map[string]string{"knowledge": name})
}

// knowledgeListDir lists the knowledge folders of a loom, main first.
func knowledgeListDir(loom string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(loom, loompath.Root))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() || !format.SafeName(entry.Name()) {
			continue
		}
		if _, err := os.Stat(loompath.File(loom, entry.Name(), "knowledge.json")); err != nil {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Slice(names, func(i, j int) bool {
		if names[i] == loompath.Main || names[j] == loompath.Main {
			return names[i] == loompath.Main
		}
		return names[i] < names[j]
	})
	return names, nil
}
