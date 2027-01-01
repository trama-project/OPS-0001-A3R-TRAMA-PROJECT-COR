package ops

import (
	"path/filepath"
	"sort"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/gitx"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/loompath"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/materialize"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

// Skill warning codes of SPEC §5.2 and §6.5.
const (
	WKnowledgeSkillsAll      = "W_KNOWLEDGE_SKILLS_ALL"
	WKnowledgeLayerSkillsAll = "W_KNOWLEDGE_LAYER_SKILLS_ALL"
)

// knowledgeSkillsAllWarning is the shared check used by doctor and by the
// commands that assign skills to a layer. It warns once when main still selects
// every skill with "*" and the destination is another layer.
func knowledgeSkillsAllWarning(loom, destination string) *materialize.Warning {
	if destination == "" || destination == loompath.Main {
		return nil
	}
	main, err := readKnowledge(loom, loompath.Main)
	if err != nil || !selectsAll(main.Skills) {
		return nil
	}
	return &materialize.Warning{Code: WKnowledgeSkillsAll}
}

// RepoRemovedSkills lists the skills a repository stops receiving after a
// segregation.
type RepoRemovedSkills struct {
	Repo   string
	Skills []string
}

// SegregateSkillsResult reports a skill segregation.
type SegregateSkillsResult struct {
	Knowledge     string
	Skills        []string
	Changed       bool
	Status        string // segregated, explicit or no-layers
	RemovedByRepo []RepoRemovedSkills
	Agents        int
	Entries       int
	Warnings      []materialize.Warning
}

type layerSkillState struct {
	skills   []string
	wildcard bool
}

// SegregateSkills replaces main's "*" selection with the pool skills that no
// layer selects explicitly, then re-materializes like skill :enable.
func SegregateSkills(r gitx.Runner, root string, dryRun bool, policy urlnorm.Policy) (SegregateSkillsResult, error) {
	dir, err := absoluteRoot(root)
	if err != nil {
		return SegregateSkillsResult{}, err
	}
	manifest, loom, err := loadManifest(dir, policy)
	if err != nil {
		return SegregateSkillsResult{}, err
	}
	if err := ensureLayerSupport(manifest); err != nil {
		return SegregateSkillsResult{}, err
	}
	names, err := knowledgeListDir(loom)
	if err != nil {
		return SegregateSkillsResult{}, err
	}
	main, err := readKnowledge(loom, loompath.Main)
	if err != nil {
		return SegregateSkillsResult{}, err
	}
	result := SegregateSkillsResult{
		Knowledge:     loompath.Main,
		Skills:        append([]string{}, main.Skills...),
		RemovedByRepo: []RepoRemovedSkills{},
		Status:        "no-layers",
	}
	if len(names) <= 1 {
		return result, nil
	}
	if !selectsAll(main.Skills) {
		result.Status = "explicit"
		return result, nil
	}

	layerValues := map[string]layerSkillState{}
	explicit := map[string]bool{}
	for _, name := range names {
		if name == loompath.Main {
			continue
		}
		value, err := readKnowledge(loom, name)
		if err != nil {
			return SegregateSkillsResult{}, err
		}
		wildcard := selectsAll(value.Skills)
		layerValues[name] = layerSkillState{skills: append([]string{}, value.Skills...), wildcard: wildcard}
		if wildcard {
			result.Warnings = append(result.Warnings, materialize.Warning{Code: WKnowledgeLayerSkillsAll,
				Params: map[string]string{"knowledge": name}})
			continue
		}
		for _, id := range value.Skills {
			explicit[id] = true
		}
	}

	pool := make([]string, 0, len(manifest.Skills))
	for id := range manifest.Skills {
		pool = append(pool, id)
	}
	sort.Strings(pool)
	newMain := make([]string, 0, len(pool))
	for _, id := range pool {
		if !explicit[id] {
			newMain = append(newMain, id)
		}
	}
	result.Skills = newMain
	result.Changed = true
	result.Status = "segregated"

	repos := append([]format.Repo(nil), manifest.Repos...)
	sort.Slice(repos, func(i, j int) bool { return repos[i].Name < repos[j].Name })
	for _, repo := range repos {
		layer := repo.KnowledgeName()
		after := map[string]bool{}
		for _, id := range newMain {
			after[id] = true
		}
		if layer != loompath.Main {
			if info, ok := layerValues[layer]; ok {
				if info.wildcard {
					continue
				}
				for _, id := range info.skills {
					after[id] = true
				}
			}
		}
		var removed []string
		for _, id := range pool {
			if !after[id] {
				removed = append(removed, id)
			}
		}
		if len(removed) > 0 {
			result.RemovedByRepo = append(result.RemovedByRepo, RepoRemovedSkills{Repo: repo.Name, Skills: removed})
		}
	}

	if dryRun {
		return result, nil
	}

	if err := store.EnsureWritable(
		loompath.File(loom, loompath.Main, "knowledge.json"),
		stateFilePath(dir),
	); err != nil {
		return result, err
	}
	main.Skills = newMain
	main.Format = format.SupportedKnowledgeFormat
	if err := main.Validate(); err != nil {
		return result, err
	}
	if err := store.WriteJSON(filepath.Join(loom, "knowledge", "main", "knowledge.json"), main); err != nil {
		return result, err
	}
	linked, err := LinkProject(r, ProjectLinkOptions{
		Root: dir, Missing: MissingAbort, URLPolicy: policy,
		SkipMissing: true, TolerateMissingRepos: true,
	})
	if err != nil {
		result.Warnings = append(result.Warnings, linked.Warnings...)
		return result, err
	}
	result.Agents = linked.Agents
	result.Entries = linked.Entries
	result.Warnings = dedupeWarnings(append(result.Warnings, linked.Warnings...))
	return result, nil
}
