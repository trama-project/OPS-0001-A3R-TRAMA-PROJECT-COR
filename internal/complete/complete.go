// Package complete implements the dynamic tab completion of the trama CLI.
//
// Complete is pure: it receives the command-line words and an injectable state
// loader, and returns suggestions plus a directive for the shell. It never
// writes, uses the network, runs git or MCP servers, or reads environment
// variable values.
package complete

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/builtin"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/driver"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/loompath"
)

// Directives tell the shell how to finish the current word. They are always
// written as the last output line of `trama __complete`.
const (
	DirectiveNone  = ":none"
	DirectiveFiles = ":files"
	DirectiveDirs  = ":dirs"
)

// StateTimeout bounds how long Complete waits for the state loader. When it
// expires, only static grammar suggestions are returned.
var StateTimeout = 2 * time.Second

// Suggestion is one completion candidate with its short description.
type Suggestion struct {
	Value       string
	Description string
}

// Result is the completion answer: candidate values and the shell directive.
type Result struct {
	Suggestions []Suggestion
	Directive   string
}

// State holds the project values completion may suggest.
type State struct {
	Repos     []string
	Skills    []string
	Knowledge []string
	MCP       []string
	Ledger    []string
}

// Loader reads the local project state. It must be read-only and tolerant.
type Loader func() State

// Complete returns the suggestions for the current word of words. The last
// element of words is the word being completed (it may be empty).
func Complete(lang string, args []string, load Loader) Result {
	words := append([]string(nil), args...)
	current := ""
	if len(words) > 0 {
		current = words[len(words)-1]
		words = words[:len(words)-1]
	}
	for _, word := range words {
		if grammar.IsHelpToken(word) {
			return Result{Directive: DirectiveNone}
		}
	}

	stateLoaded := false
	var state State
	getState := func() State {
		if stateLoaded {
			return state
		}
		stateLoaded = true
		if load == nil {
			return state
		}
		ch := make(chan State, 1)
		go func() {
			defer func() {
				if recover() != nil {
					ch <- State{}
				}
			}()
			ch <- load()
		}()
		select {
		case state = <-ch:
		case <-time.After(StateTimeout):
		}
		return state
	}

	const (
		beforeSubject = iota
		afterSubject
		inAction
	)
	phase := beforeSubject
	subject := ""
	action := ""
	var spec grammar.ActionSpec
	argSeen := false
	usedMods := map[string]bool{}
	modValues := map[string]string{}
	pendingMod := ""
	pendingBool := ""
	pendingLang := false

	for _, token := range words {
		switch phase {
		case beforeSubject:
			if pendingLang {
				pendingLang = false
				continue
			}
			if token == "--lang" {
				pendingLang = true
				continue
			}
			if strings.HasPrefix(token, "--lang=") {
				continue
			}
			if strings.HasPrefix(token, "-") || strings.HasPrefix(token, "/") {
				continue
			}
			subject = token
			phase = afterSubject
		case afterSubject:
			if strings.HasPrefix(token, ":") {
				if actions, ok := grammar.Commands[subject]; ok {
					if found, ok := actions[strings.TrimPrefix(token, ":")]; ok {
						action = strings.TrimPrefix(token, ":")
						spec = found
						phase = inAction
					}
				}
			}
		case inAction:
			if pendingMod != "" {
				modValues[pendingMod] = token
				pendingMod = ""
				continue
			}
			if pendingBool != "" {
				mod := pendingBool
				pendingBool = ""
				if token == "true" || token == "false" {
					modValues[mod] = token
					continue
				}
			}
			if strings.HasPrefix(token, "--") {
				name, value, hasEq := splitToken(token)
				mod, ok := spec.Modifiers[name]
				if !ok {
					continue
				}
				usedMods[name] = true
				if hasEq {
					modValues[name] = value
					continue
				}
				if mod.Bool {
					pendingBool = name
				} else {
					pendingMod = name
				}
				continue
			}
			if strings.HasPrefix(token, "-") {
				continue
			}
			if spec.Arg != grammar.ArgNone {
				argSeen = true
			}
		}
	}

	switch phase {
	case beforeSubject:
		if pendingLang || strings.HasPrefix(current, "-") {
			if pendingLang && !strings.HasPrefix(current, "-") {
				return completeKind(lang, grammar.ValueLang, current, nil)
			}
			return completeGlobalFlags(lang, current)
		}
		if strings.HasPrefix(current, "/") {
			return Result{Directive: DirectiveNone}
		}
		return completeSubjects(lang, current)

	case afterSubject:
		if current == "-" || current == "--" || (strings.HasPrefix(current, "-") && strings.HasPrefix("--help", current)) {
			out := filterSuggestions([]Suggestion{{"--help", i18n.T(lang, "complete.flag.help", nil)}}, current)
			return Result{Suggestions: out, Directive: DirectiveNone}
		}
		if strings.HasPrefix(current, "/") {
			return Result{Suggestions: []Suggestion{{"--help", i18n.T(lang, "complete.flag.help", nil)}}, Directive: DirectiveNone}
		}
		if strings.HasPrefix(current, "-") {
			return Result{Directive: DirectiveNone}
		}
		return completeActions(lang, subject, current)

	case inAction:
		if pendingMod != "" {
			return completeModifierValue(lang, subject, action, spec, pendingMod, current, getState)
		}
		if argSeen {
			return Result{Directive: DirectiveNone}
		}
		var result Result
		switch {
		case strings.HasPrefix(current, "--"):
			if name, valuePart, hasEq := splitToken(current); hasEq {
				result = completeModifierEquals(lang, subject, action, spec, name, valuePart, getState)
			} else {
				result = Result{Suggestions: completeModifiers(lang, subject, action, spec, usedMods, current), Directive: DirectiveNone}
			}
		case strings.HasPrefix(current, "-") || strings.HasPrefix(current, "/"):
			result = Result{Suggestions: completeModifiers(lang, subject, action, spec, usedMods, current), Directive: DirectiveNone}
		case spec.Arg == grammar.ArgNone:
			if current == "" && len(spec.Modifiers) > 0 {
				result = Result{Suggestions: completeModifiers(lang, subject, action, spec, usedMods, current), Directive: DirectiveNone}
			} else {
				result = Result{Directive: DirectiveNone}
			}
		default:
			result = completeArgument(lang, subject, action, spec, modValues, current, getState)
		}
		if pendingBool != "" {
			boolSuggestions := filterWithDescriptions(lang, []string{"true", "false"}, current, "complete.value.").Suggestions
			if len(boolSuggestions) > 0 {
				result.Suggestions = append(boolSuggestions, result.Suggestions...)
			}
		}
		return result
	}
	return Result{Directive: DirectiveNone}
}

func splitToken(token string) (name, value string, hasValue bool) {
	trimmed := strings.TrimPrefix(token, "--")
	if idx := strings.IndexByte(trimmed, '='); idx >= 0 {
		return trimmed[:idx], trimmed[idx+1:], true
	}
	return trimmed, "", false
}

func completeGlobalFlags(lang, current string) Result {
	flags := []struct{ value, key string }{
		{"--help", "complete.flag.help"},
		{"--version", "complete.flag.version"},
		{"--lang", "complete.flag.lang"},
		{"--colorfull", "complete.flag.colorfull"},
		{"--offcolor", "complete.flag.offcolor"},
		{"--json", "complete.flag.json"},
	}
	var out []Suggestion
	for _, flag := range flags {
		if strings.HasPrefix(flag.value, current) {
			out = append(out, Suggestion{flag.value, i18n.T(lang, flag.key, nil)})
		}
	}
	return Result{Suggestions: out, Directive: DirectiveNone}
}

func completeSubjects(lang, current string) Result {
	var out []Suggestion
	for _, subject := range grammar.SubjectOrder {
		if _, ok := grammar.Commands[subject]; !ok {
			continue
		}
		if strings.HasPrefix(subject, current) {
			out = append(out, Suggestion{subject, i18n.T(lang, "help.subject."+subject, nil)})
		}
	}
	return Result{Suggestions: out, Directive: DirectiveNone}
}

func completeActions(lang, subject, current string) Result {
	actions, ok := grammar.Commands[subject]
	if !ok {
		return Result{Directive: DirectiveNone}
	}
	order := grammar.ActionOrder[subject]
	if len(order) == 0 {
		for name := range actions {
			order = append(order, name)
		}
		sort.Strings(order)
	}
	var out []Suggestion
	for _, name := range order {
		if _, ok := actions[name]; !ok {
			continue
		}
		value := ":" + name
		if strings.HasPrefix(value, current) {
			out = append(out, Suggestion{value, i18n.T(lang, "help.action."+subject+"."+name, nil)})
		}
	}
	return Result{Suggestions: out, Directive: DirectiveNone}
}

func completeModifiers(lang, subject, action string, spec grammar.ActionSpec, used map[string]bool, current string) []Suggestion {
	order := grammar.ModifierOrder[subject+"."+action]
	if len(order) == 0 {
		for name := range spec.Modifiers {
			order = append(order, name)
		}
		sort.Strings(order)
	}
	var out []Suggestion
	for _, name := range order {
		if used[name] {
			continue
		}
		if _, ok := spec.Modifiers[name]; !ok {
			continue
		}
		value := "--" + name
		if !strings.HasPrefix(value, current) {
			continue
		}
		out = append(out, Suggestion{value, i18n.T(lang, "help.mod."+subject+"."+action+"."+name, nil)})
	}
	if !used["help"] && strings.HasPrefix("--help", current) {
		out = append(out, Suggestion{"--help", i18n.T(lang, "complete.flag.help", nil)})
	}
	return out
}

func completeModifierEquals(lang, subject, action string, spec grammar.ActionSpec, name, valuePart string, getState func() State) Result {
	mod, ok := spec.Modifiers[name]
	if !ok {
		return Result{Directive: DirectiveNone}
	}
	if mod.Bool {
		return filterWithDescriptions(lang, []string{"true", "false"}, valuePart, "complete.value.")
	}
	if len(mod.Values) > 0 {
		return filterWithDescriptions(lang, mod.Values, valuePart, "complete.value.")
	}
	return completeKind(lang, mod.Kind, valuePart, getState)
}

func completeModifierValue(lang, subject, action string, spec grammar.ActionSpec, modName, current string, getState func() State) Result {
	mod, ok := spec.Modifiers[modName]
	if !ok {
		return Result{Directive: DirectiveNone}
	}
	if mod.Bool {
		return filterWithDescriptions(lang, []string{"true", "false"}, current, "complete.value.")
	}
	if len(mod.Values) > 0 {
		return filterWithDescriptions(lang, mod.Values, current, "complete.value.")
	}
	return completeKind(lang, mod.Kind, current, getState)
}

func completeArgument(lang, subject, action string, spec grammar.ActionSpec, modValues map[string]string, current string, getState func() State) Result {
	if subject == "knowledge" && action == "settle" {
		state := getState()
		var out []Suggestion
		desc := i18n.T(lang, "complete.kind.path", nil)
		for _, entry := range state.Ledger {
			if strings.HasPrefix(entry, current) {
				out = append(out, Suggestion{entry, desc})
			}
		}
		return Result{Suggestions: out, Directive: DirectiveNone}
	}
	kind := spec.ArgKind
	if subject == "knowledge" && action == "import" {
		from := modValues["from"]
		if from == "" {
			from = "repo"
		}
		if from == "path" {
			kind = grammar.ValuePath
		} else {
			kind = grammar.ValueRepo
		}
	}
	if subject == "config" && action == "completion" {
		return filterWithDescriptions(lang, []string{"powershell", "bash", "zsh", "fish"}, current, "complete.value.")
	}
	return completeKind(lang, kind, current, getState)
}

func completeKind(lang string, kind grammar.ValueKind, current string, getState func() State) Result {
	switch kind {
	case grammar.ValueDir:
		return Result{Directive: DirectiveDirs}
	case grammar.ValuePath:
		return Result{Directive: DirectiveFiles}
	case grammar.ValueURL, grammar.ValueFree, "":
		return Result{Directive: DirectiveNone}
	case grammar.ValueLang:
		return filterWithDescriptions(lang, i18n.Languages(), current, "complete.value.")
	case grammar.ValueAgent:
		return filterWithOneDescription(lang, driver.Names(), current, "complete.kind.agent")
	case grammar.ValueBuiltin:
		commands, err := builtin.List()
		if err != nil {
			return Result{Directive: DirectiveNone}
		}
		names := make([]string, 0, len(commands))
		for _, command := range commands {
			names = append(names, command.Name)
		}
		sort.Strings(names)
		return filterWithOneDescription(lang, names, current, "complete.kind.builtin")
	case grammar.ValueTopic:
		return filterWithOneDescription(lang, grammar.HelpTopics, current, "complete.kind.topic")
	case grammar.ValueRepo:
		return filterWithOneDescription(lang, getState().Repos, current, "complete.kind.repo")
	case grammar.ValueSkill:
		return filterWithOneDescription(lang, getState().Skills, current, "complete.kind.skill")
	case grammar.ValueKnowledge:
		return filterWithOneDescription(lang, getState().Knowledge, current, "complete.kind.knowledge")
	case grammar.ValueMCP:
		return filterWithOneDescription(lang, getState().MCP, current, "complete.kind.mcp")
	default:
		return Result{Directive: DirectiveNone}
	}
}

func filterWithOneDescription(lang string, values []string, current, descKey string) Result {
	desc := i18n.T(lang, descKey, nil)
	var out []Suggestion
	for _, value := range values {
		if strings.HasPrefix(value, current) {
			out = append(out, Suggestion{value, desc})
		}
	}
	return Result{Suggestions: out, Directive: DirectiveNone}
}

func filterWithDescriptions(lang string, values []string, current, keyPrefix string) Result {
	var out []Suggestion
	for _, value := range values {
		if strings.HasPrefix(value, current) {
			out = append(out, Suggestion{value, i18n.T(lang, keyPrefix+value, nil)})
		}
	}
	return Result{Suggestions: out, Directive: DirectiveNone}
}

func filterSuggestions(values []Suggestion, current string) []Suggestion {
	var out []Suggestion
	for _, item := range values {
		if strings.HasPrefix(item.Value, current) {
			out = append(out, item)
		}
	}
	return out
}

// DiskLoader returns a Loader that reads the project rooted at root. Any missing
// or damaged file yields an empty value set: completion falls back to the
// static grammar without errors or messages.
func DiskLoader(root string) Loader {
	return func() State {
		var state State
		if root == "" {
			return state
		}
		statePath := filepath.Join(root, ".trama", "state.json")
		data, err := os.ReadFile(statePath)
		if err != nil || !json.Valid(data) {
			return state
		}
		var object map[string]json.RawMessage
		if err := json.Unmarshal(data, &object); err != nil || object == nil {
			return state
		}

		loom := filepath.Join(root, "loom")
		var manifest struct {
			Repos []struct {
				Name string `json:"name"`
			} `json:"repos"`
			Skills map[string]json.RawMessage `json:"skills"`
		}
		if raw, err := os.ReadFile(filepath.Join(loom, "loom.json")); err == nil {
			if json.Unmarshal(raw, &manifest) == nil {
				for _, repo := range manifest.Repos {
					if repo.Name != "" {
						state.Repos = append(state.Repos, repo.Name)
					}
				}
				for id := range manifest.Skills {
					state.Skills = append(state.Skills, id)
				}
				sort.Strings(state.Skills)
			}
		}

		if entries, err := os.ReadDir(filepath.Join(loom, loompath.Root)); err == nil {
			var names []string
			for _, entry := range entries {
				if !entry.IsDir() {
					continue
				}
				if _, err := os.Stat(loompath.File(loom, entry.Name(), "knowledge.json")); err == nil {
					names = append(names, entry.Name())
				}
			}
			sort.Strings(names)
			for _, name := range names {
				if name == loompath.Main {
					state.Knowledge = append(state.Knowledge, name)
				}
			}
			for _, name := range names {
				if name != loompath.Main {
					state.Knowledge = append(state.Knowledge, name)
				}
			}
			seen := map[string]bool{}
			for _, layer := range state.Knowledge {
				files, err := os.ReadDir(loompath.File(loom, layer, "mcp"))
				if err != nil {
					continue
				}
				for _, file := range files {
					if file.IsDir() || !strings.EqualFold(filepath.Ext(file.Name()), ".json") {
						continue
					}
					name := strings.TrimSuffix(file.Name(), filepath.Ext(file.Name()))
					if !seen[name] {
						seen[name] = true
						state.MCP = append(state.MCP, name)
					}
				}
			}
			sort.Strings(state.MCP)
		}

		ledgerPath := loompath.File(loom, loompath.Main, "context", "imported", "ledger.json")
		var ledger struct {
			Entries []struct {
				Path string `json:"path"`
			} `json:"entries"`
		}
		if raw, err := os.ReadFile(ledgerPath); err == nil {
			if json.Unmarshal(raw, &ledger) == nil {
				for _, entry := range ledger.Entries {
					if entry.Path != "" {
						state.Ledger = append(state.Ledger, entry.Path)
					}
				}
			}
		}
		return state
	}
}
