// Package grammar parses the trama command line into an invocation.
//
// The command table is data (Commands), not a switch: adding an action from the
// specification is a table change. Parse is pure: it neither reads the
// environment, nor writes output, nor exits.
package grammar

import (
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
)

// Globals are the global flags, accepted only before the subject.
type Globals struct {
	Help      bool
	Version   bool
	Colorfull bool
	Offcolor  bool
	JSON      bool
	Lang      string
}

// Invocation is a parsed command line.
type Invocation struct {
	Global  Globals
	Subject string
	Actions []Action
}

// Action is one parsed :action with its explicit modifiers and optional argument.
type Action struct {
	Name      string
	Modifiers map[string]string
	Arg       *string

	spec *ActionSpec
}

// ArgMode says whether an action takes an argument.
type ArgMode int

const (
	ArgNone ArgMode = iota
	ArgOptional
	ArgRequired
)

// ValueKind says what kind of value an argument or a free modifier takes. It
// drives dynamic completion; enumerated values (choice, boolean) need no kind.
type ValueKind string

const (
	ValueFree      ValueKind = "free"
	ValueDir       ValueKind = "dir"
	ValuePath      ValueKind = "path"
	ValueURL       ValueKind = "url"
	ValueRepo      ValueKind = "repo"
	ValueSkill     ValueKind = "skill"
	ValueKnowledge ValueKind = "knowledge"
	ValueAgent     ValueKind = "agent"
	ValueMCP       ValueKind = "mcp"
	ValueBuiltin   ValueKind = "builtin"
	ValueLang      ValueKind = "lang"
	ValueTopic     ValueKind = "topic"
)

// Kinds lists every valid ValueKind.
var Kinds = []ValueKind{
	ValueFree, ValueDir, ValuePath, ValueURL, ValueRepo, ValueSkill,
	ValueKnowledge, ValueAgent, ValueMCP, ValueBuiltin, ValueLang, ValueTopic,
}

// ModifierSpec describes one --modifier of an action.
type ModifierSpec struct {
	Values     []string
	Default    string
	HasDefault bool
	Bool       bool
	Kind       ValueKind
}

// ActionSpec describes one action in the command table.
type ActionSpec struct {
	Arg       ArgMode
	ArgKind   ValueKind
	Modifiers map[string]ModifierSpec
}

// HelpTopics are the subjects of the help subject, in display order.
var HelpTopics = []string{"layers", "mcp", "completion", "modes"}

// Commands is the command table: subject -> action -> specification.
//
// Modifiers are the only source of defaults; the actions are exactly the ones
// in SPEC §6. --dir defaults to "." and the caller resolves it against the
// process working directory.
var Commands = map[string]map[string]ActionSpec{
	"project": {
		"new":      {Arg: ArgRequired, ArgKind: ValueURL, Modifiers: map[string]ModifierSpec{"loom-remote": free(ValueURL)}},
		"join":     {Arg: ArgRequired, ArgKind: ValueURL, Modifiers: map[string]ModifierSpec{"from": choice("loom", "loom", "repo"), "dir": def(".", ValueDir), "transport": enum("ssh", "https")}},
		"link":     {Arg: ArgNone, Modifiers: map[string]ModifierSpec{"missing": choice("ask", "ask", "fetch", "abort")}},
		"unlink":   {Arg: ArgNone},
		"status":   {Arg: ArgNone},
		"doctor":   {Arg: ArgNone},
		"migrate":  {Arg: ArgNone, Modifiers: map[string]ModifierSpec{"dry-run": boolean()}},
		"builtins": {Arg: ArgNone, Modifiers: map[string]ModifierSpec{"disable": free(ValueBuiltin), "enable": free(ValueBuiltin)}},
	},
	"loom": {
		"pull":     {Arg: ArgNone},
		"push":     {Arg: ArgNone, Modifiers: map[string]ModifierSpec{"message": free()}},
		"relocate": {Arg: ArgRequired, ArgKind: ValueURL, Modifiers: map[string]ModifierSpec{"dry-run": boolean(), "from": free(ValueURL)}},
	},
	"repo": {
		"add":      {Arg: ArgRequired, ArgKind: ValueURL, Modifiers: map[string]ModifierSpec{"name": free()}},
		"fetch":    {Arg: ArgNone, Modifiers: map[string]ModifierSpec{"transport": enum("ssh", "https")}},
		"remove":   {Arg: ArgRequired, ArgKind: ValueRepo},
		"list":     {Arg: ArgNone},
		"check":    {Arg: ArgNone},
		"relocate": {Arg: ArgRequired, ArgKind: ValueURL, Modifiers: map[string]ModifierSpec{"name": free(ValueRepo)}},
	},
	"agent": {
		"add":    {Arg: ArgRequired, ArgKind: ValueAgent, Modifiers: map[string]ModifierSpec{"mode": choice("repo", "repo", "project"), "repos": def("all", ValueRepo), "missing": choice("ask", "ask", "fetch", "abort")}},
		"remove": {Arg: ArgRequired, ArgKind: ValueAgent},
		"list":   {Arg: ArgNone},
	},
	"skill": {
		"add":       {Arg: ArgRequired, ArgKind: ValueFree, Modifiers: map[string]ModifierSpec{"from": choice("git", "git", "path"), "path": free(ValueDir), "ref": free(), "knowledge": def("main", ValueKnowledge)}},
		"update":    {Arg: ArgRequired, ArgKind: ValueSkill, Modifiers: map[string]ModifierSpec{"ref": free()}},
		"list":      {Arg: ArgNone},
		"remove":    {Arg: ArgRequired, ArgKind: ValueSkill},
		"enable":    {Arg: ArgRequired, ArgKind: ValueSkill, Modifiers: map[string]ModifierSpec{"knowledge": def("main", ValueKnowledge)}},
		"disable":   {Arg: ArgRequired, ArgKind: ValueSkill, Modifiers: map[string]ModifierSpec{"knowledge": def("main", ValueKnowledge)}},
		"segregate": {Arg: ArgNone, Modifiers: map[string]ModifierSpec{"dry-run": boolean()}},
	},
	"knowledge": {
		"import": {Arg: ArgRequired, ArgKind: ValuePath, Modifiers: map[string]ModifierSpec{
			"from":    choice("repo", "repo", "path"),
			"as":      choice("knowledge", "knowledge", "documents", "tools"),
			"clean":   choice("ask", "ask", "yes", "no"),
			"into":    def("main", ValueKnowledge),
			"dry-run": boolean(),
		}},
		"imports": {Arg: ArgNone, Modifiers: map[string]ModifierSpec{"all": boolean()}},
		"settle":  {Arg: ArgOptional, ArgKind: ValueFree, Modifiers: map[string]ModifierSpec{"all": boolean()}},
		"new":     {Arg: ArgRequired, ArgKind: ValueKnowledge},
		"assign":  {Arg: ArgRequired, ArgKind: ValueRepo, Modifiers: map[string]ModifierSpec{"to": free(ValueKnowledge)}},
		"list":    {Arg: ArgNone},
		"remove":  {Arg: ArgRequired, ArgKind: ValueKnowledge},
	},
	"mcp": {
		"add": {Arg: ArgNone, Modifiers: map[string]ModifierSpec{
			"file":      free(ValuePath),
			"name":      free(),
			"knowledge": def("main", ValueKnowledge),
			"dry-run":   boolean(),
		}},
		"show": {Arg: ArgOptional, ArgKind: ValueMCP, Modifiers: map[string]ModifierSpec{
			"main":      boolean(),
			"knowledge": free(ValueKnowledge),
			"hide":      booleanDefault("true"),
			"reveal":    boolean(),
		}},
		"remove":  {Arg: ArgRequired, ArgKind: ValueMCP, Modifiers: map[string]ModifierSpec{"knowledge": free(ValueKnowledge)}},
		"list":    {Arg: ArgNone},
		"disable": {Arg: ArgRequired, ArgKind: ValueMCP},
		"enable":  {Arg: ArgRequired, ArgKind: ValueMCP},
	},
	"config": {
		"lang":       {Arg: ArgOptional, ArgKind: ValueLang},
		"completion": {Arg: ArgRequired, ArgKind: ValueFree},
	},
}

// free returns a modifier without a default and without enumerated values.
func free(kind ...ValueKind) ModifierSpec {
	value := ModifierSpec{Kind: ValueFree}
	if len(kind) > 0 {
		value.Kind = kind[0]
	}
	return value
}

// SubjectOrder, ActionOrder and ModifierOrder preserve the stable display order
// of the command table (maps in Go have no order); completion and help use them.
var SubjectOrder = []string{
	"project", "loom", "repo", "agent", "skill", "knowledge", "mcp", "config", "help",
}

var ActionOrder = map[string][]string{
	"project":   {"new", "join", "link", "unlink", "status", "doctor", "migrate", "builtins"},
	"loom":      {"pull", "push", "relocate"},
	"repo":      {"add", "fetch", "remove", "list", "check", "relocate"},
	"agent":     {"add", "remove", "list"},
	"skill":     {"add", "update", "list", "remove", "enable", "disable", "segregate"},
	"knowledge": {"import", "imports", "settle", "new", "assign", "list", "remove"},
	"mcp":       {"add", "show", "remove", "list", "disable", "enable"},
	"config":    {"lang", "completion"},
	"help":      {"layers", "mcp", "completion", "modes"},
}

var ModifierOrder = map[string][]string{
	"project.new":       {"loom-remote"},
	"project.join":      {"from", "dir", "transport"},
	"project.link":      {"missing"},
	"project.migrate":   {"dry-run"},
	"project.builtins":  {"disable", "enable"},
	"loom.push":         {"message"},
	"loom.relocate":     {"dry-run", "from"},
	"repo.add":          {"name"},
	"repo.fetch":        {"transport"},
	"repo.relocate":     {"name"},
	"agent.add":         {"mode", "repos", "missing"},
	"skill.add":         {"from", "path", "ref", "knowledge"},
	"skill.update":      {"ref"},
	"skill.enable":      {"knowledge"},
	"skill.disable":     {"knowledge"},
	"skill.segregate":   {"dry-run"},
	"knowledge.import":  {"from", "as", "clean", "into", "dry-run"},
	"knowledge.imports": {"all"},
	"knowledge.settle":  {"all"},
	"knowledge.assign":  {"to"},
	"mcp.add":           {"file", "name", "knowledge", "dry-run"},
	"mcp.show":          {"main", "knowledge", "hide", "reveal"},
	"mcp.remove":        {"knowledge"},
}

func init() {
	actions := make(map[string]ActionSpec, len(HelpTopics))
	for _, topic := range HelpTopics {
		actions[topic] = ActionSpec{Arg: ArgNone}
	}
	Commands["help"] = actions
}

// IsHelpToken reports whether token is an accepted spelling of the help flag.
func IsHelpToken(token string) bool { return helpTokens[token] }

// def returns a free modifier with a default value.
func def(value string, kind ...ValueKind) ModifierSpec {
	mod := free(kind...)
	mod.Default = value
	mod.HasDefault = true
	return mod
}

// choice returns an enumerated modifier with a default value.
func choice(value string, values ...string) ModifierSpec {
	return ModifierSpec{Default: value, HasDefault: true, Values: values}
}

// enum returns an enumerated modifier without a default value.
func enum(values ...string) ModifierSpec {
	return ModifierSpec{Values: values}
}

// boolean returns a --flag modifier that defaults to false and may be written
// bare, as --flag=true|false or as --flag true|false.
func boolean() ModifierSpec {
	return booleanDefault("false")
}

// booleanDefault returns a --flag modifier that defaults to value and may be
// written bare, as --flag=true|false or as --flag true|false.
func booleanDefault(value string) ModifierSpec {
	return ModifierSpec{Default: value, HasDefault: true, Bool: true}
}

// Mod returns the explicit value of name, or its default from the table.
func (a Action) Mod(name string) string {
	if value, ok := a.Modifiers[name]; ok {
		return value
	}
	if a.spec != nil {
		if mod, ok := a.spec.Modifiers[name]; ok && mod.HasDefault {
			return mod.Default
		}
	}
	return ""
}

// Parse parses args into an Invocation.
//
// On a usage error it returns the partial invocation together with a
// *failure.Error, so the caller can still honor --help or --version.
//
// A modifier value or a --lang value given as a separate token cannot start
// with "--" or ":"; for those values use the --mod=value / --lang=value form.
func Parse(args []string) (Invocation, error) {
	var inv Invocation

	i := 0
	for i < len(args) {
		arg := args[i]
		if isHelpToken(arg) {
			if i != len(args)-1 {
				return inv, helpTrailingError(args[:i], args[i+1:], "", "")
			}
			inv.Global.Help = true
			return inv, nil
		}
		if !strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "/") {
			break
		}
		switch {
		case arg == "--version":
			inv.Global.Version = true
			i++
		case arg == "--colorfull":
			inv.Global.Colorfull = true
			i++
		case arg == "--offcolor":
			inv.Global.Offcolor = true
			i++
		case arg == "--json":
			inv.Global.JSON = true
			i++
		case arg == "--lang":
			if i+1 >= len(args) || !separateValue(args[i+1]) || isSubject(args[i+1]) {
				return inv, missingValue("--lang")
			}
			inv.Global.Lang = args[i+1]
			i += 2
		case strings.HasPrefix(arg, "--lang="):
			value := strings.TrimPrefix(arg, "--lang=")
			if value == "" {
				return inv, missingValue("--lang")
			}
			inv.Global.Lang = value
			i++
		default:
			if looksLikeHelp(arg) {
				return inv, unknownHelpFlag(arg)
			}
			return inv, unknownFlag(arg)
		}
	}

	if inv.Global.Colorfull && inv.Global.Offcolor {
		return inv, flagConflict()
	}

	if i >= len(args) {
		return inv, nil
	}

	inv.Subject = args[i]
	actions, ok := Commands[inv.Subject]
	if !ok {
		return inv, unknownSubject(inv.Subject)
	}
	i++

	if i < len(args) {
		token := args[i]
		if isHelpToken(token) {
			if i != len(args)-1 {
				return inv, helpTrailingError(args[:i], args[i+1:], inv.Subject, "")
			}
			inv.Global.Help = true
			return inv, nil
		}
		if looksLikeHelp(token) {
			return inv, unknownHelpFlag(token)
		}
	}
	if inv.Subject == "help" && i >= len(args) {
		return inv, nil
	}

	if i >= len(args) || !strings.HasPrefix(args[i], ":") {
		return inv, missingAction(inv.Subject)
	}

	for i < len(args) {
		token := args[i]
		if !strings.HasPrefix(token, ":") {
			return inv, missingAction(inv.Subject)
		}

		name := token[1:]
		spec, ok := actions[name]
		if !ok {
			return inv, unknownAction(token, actions)
		}

		action := Action{
			Name:      name,
			Modifiers: map[string]string{},
			spec:      &spec,
		}
		i++

		for i < len(args) {
			token = args[i]

			if strings.HasPrefix(token, ":") {
				break
			}

			if isHelpToken(token) {
				if i != len(args)-1 {
					return inv, helpTrailingError(args[:i], args[i+1:], inv.Subject, name)
				}
				inv.Global.Help = true
				inv.Actions = append(inv.Actions, action)
				return inv, nil
			}
			if looksLikeHelp(token) {
				return inv, unknownHelpFlag(token)
			}

			if token == "--" {
				if action.Arg != nil || spec.Arg == ArgNone {
					return inv, tooManyArgs()
				}
				if i+1 >= len(args) || args[i+1] == "" {
					return inv, missingArg(inv.Subject, name)
				}
				value := args[i+1]
				action.Arg = &value
				i += 2
				continue
			}

			if strings.HasPrefix(token, "--") {
				if action.Arg != nil {
					flag, _, _ := splitFlag(token)
					return inv, argPosition("--" + flag)
				}

				flag, value, hasValue := splitFlag(token)
				mod, known := spec.Modifiers[flag]
				if !known {
					return inv, unknownFlag("--" + flag)
				}
				if _, duplicate := action.Modifiers[flag]; duplicate {
					return inv, duplicateFlag("--" + flag)
				}
				if mod.Bool {
					if !hasValue {
						if i+1 < len(args) && (args[i+1] == "true" || args[i+1] == "false") {
							value = args[i+1]
							i++
						} else {
							value = "true"
						}
					}
					if !allowed([]string{"true", "false"}, value) {
						return inv, invalidValue("--"+flag, value)
					}
					action.Modifiers[flag] = value
					i++
					continue
				}
				if !hasValue {
					if i+1 >= len(args) || !separateValue(args[i+1]) {
						return inv, missingValue("--" + flag)
					}
					value = args[i+1]
					i++
				}
				if value == "" {
					return inv, missingValue("--" + flag)
				}
				if len(mod.Values) > 0 && !allowed(mod.Values, value) {
					return inv, invalidValue("--"+flag, value)
				}
				action.Modifiers[flag] = value
				i++
				continue
			}

			if strings.HasPrefix(token, "-") {
				return inv, unknownFlag(token)
			}

			if action.Arg != nil || spec.Arg == ArgNone {
				return inv, tooManyArgs()
			}
			if token == "" {
				return inv, missingArg(inv.Subject, name)
			}
			value := token
			action.Arg = &value
			i++
		}

		inv.Actions = append(inv.Actions, action)
	}

	if len(inv.Actions) > 1 {
		return inv, multipleActions()
	}
	if len(inv.Actions) == 1 && inv.Actions[0].spec.Arg == ArgRequired && inv.Actions[0].Arg == nil {
		return inv, missingArg(inv.Subject, inv.Actions[0].Name)
	}
	if len(inv.Actions) == 1 && inv.Subject == "mcp" && inv.Actions[0].Name == "show" {
		if err := mcpShowConflict(inv.Actions[0]); err != nil {
			return inv, err
		}
	}

	return inv, nil
}

// mcpShowConflict rejects --main with --knowledge and --hide with --reveal.
// A boolean written as =false does not count as selected.
func mcpShowConflict(action Action) *failure.Error {
	if action.Modifiers["main"] == "true" {
		if _, hasKnowledge := action.Modifiers["knowledge"]; hasKnowledge {
			return flagPairConflict("--main", "--knowledge")
		}
	}
	if action.Modifiers["hide"] == "true" && action.Modifiers["reveal"] == "true" {
		return flagPairConflict("--hide", "--reveal")
	}
	return nil
}

// helpTokens are the accepted spellings of the help flag. They exist only for
// help and are never suggested; help and messages always show --help.
var helpTokens = map[string]bool{
	"--help": true, "-help": true, "--h": true, "--?": true,
	"-h": true, "-?": true, "/h": true, "/?": true,
}

func isHelpToken(token string) bool { return helpTokens[token] }

// looksLikeHelp reports a token that tries to be a help flag but is not one of
// the valid spellings: a small edit distance to help/h, "/" plus text close to
// help/h/?, -H or --ayuda. Paths such as /home/x or /ayuda are arguments.
func looksLikeHelp(token string) bool {
	if token == "" || isHelpToken(token) {
		return false
	}
	if strings.HasPrefix(token, "/") {
		rest := strings.TrimPrefix(token, "/")
		if rest == "" || strings.Contains(rest, "/") {
			return false
		}
		lower := strings.ToLower(rest)
		return levenshtein(lower, "help") <= 2 || levenshtein(lower, "h") <= 2 || levenshtein(lower, "?") <= 2
	}
	base := ""
	switch {
	case strings.HasPrefix(token, "--"):
		base = token[2:]
	case strings.HasPrefix(token, "-"):
		base = token[1:]
	default:
		return false
	}
	if base == "" {
		return false
	}
	lower := strings.ToLower(base)
	if lower == "h" || lower == "ayuda" {
		return true
	}
	return levenshtein(lower, "help") <= 2
}

// helpTrailingError builds E_CLI_HELP_TRAILING with the closest valid form:
// trailing subject or :action tokens are moved before --help.
func helpTrailingError(before, trailing []string, subject, action string) *failure.Error {
	tokens := append([]string(nil), before...)
	if subject == "" && len(trailing) > 0 && isSubject(trailing[0]) {
		subject = trailing[0]
		tokens = append(tokens, trailing[0])
		trailing = trailing[1:]
	}
	if subject != "" && action == "" && len(trailing) > 0 && strings.HasPrefix(trailing[0], ":") {
		name := trailing[0][1:]
		if _, ok := Commands[subject][name]; ok {
			tokens = append(tokens, trailing[0])
		}
	}
	suggestion := "trama"
	if len(tokens) > 0 {
		suggestion += " " + strings.Join(tokens, " ")
	}
	suggestion += " --help"
	return failure.New(failure.CodeCLIHelpTrailing, "error.cli.help_trailing",
		map[string]string{"suggestion": suggestion})
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = minInt(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

func minInt(values ...int) int {
	best := values[0]
	for _, value := range values[1:] {
		if value < best {
			best = value
		}
	}
	return best
}

// closest returns the single candidate within edit distance 2, if any.
func closest(input string, candidates []string) string {
	found := ""
	for _, candidate := range candidates {
		if levenshtein(strings.ToLower(input), strings.ToLower(candidate)) <= 2 {
			if found != "" {
				return ""
			}
			found = candidate
		}
	}
	return found
}

// splitFlag splits "--name=value" into its name and value. The boolean reports
// whether the "=" form was used.
func splitFlag(token string) (name, value string, hasValue bool) {
	trimmed := strings.TrimPrefix(token, "--")
	if idx := strings.IndexByte(trimmed, '='); idx >= 0 {
		return trimmed[:idx], trimmed[idx+1:], true
	}
	return trimmed, "", false
}

// separateValue reports whether token can be a value given as a separate token.
func separateValue(token string) bool {
	return token != "" && !strings.HasPrefix(token, "--") && !strings.HasPrefix(token, ":")
}

// isSubject reports whether token is a known subject in the command table.
func isSubject(token string) bool {
	_, ok := Commands[token]
	return ok
}

func allowed(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func safeParam(value string) string {
	if strings.ContainsAny(value, "{\n\r") || mcp.ValueHasLiteralSecret(value) {
		return "?"
	}
	return value
}

func unknownSubject(subject string) *failure.Error {
	names := make([]string, 0, len(Commands))
	for name := range Commands {
		names = append(names, name)
	}
	if suggestion := closest(subject, names); suggestion != "" {
		return failure.New(failure.CodeCLIUnknownSubject, "error.cli.unknown_subject_suggestion",
			map[string]string{"subject": safeParam(subject), "suggestion": suggestion})
	}
	return failure.New(failure.CodeCLIUnknownSubject, "error.cli.unknown_subject",
		map[string]string{"subject": safeParam(subject)})
}

func missingAction(subject string) *failure.Error {
	return failure.New(failure.CodeCLIMissingAction, "error.cli.missing_action",
		map[string]string{"subject": safeParam(subject)})
}

func unknownAction(token string, actions map[string]ActionSpec) *failure.Error {
	names := make([]string, 0, len(actions))
	for name := range actions {
		names = append(names, ":"+name)
	}
	if suggestion := closest(token, names); suggestion != "" {
		return failure.New(failure.CodeCLIUnknownAction, "error.cli.unknown_action_suggestion",
			map[string]string{"action": safeParam(token), "suggestion": suggestion})
	}
	return failure.New(failure.CodeCLIUnknownAction, "error.cli.unknown_action",
		map[string]string{"action": safeParam(token)})
}

func unknownFlag(flag string) *failure.Error {
	return failure.New(failure.CodeCLIUnknownFlag, "error.cli.unknown_flag",
		map[string]string{"flag": safeParam(flag)})
}

func unknownHelpFlag(flag string) *failure.Error {
	return failure.New(failure.CodeCLIUnknownFlag, "error.cli.unknown_flag_help",
		map[string]string{"flag": safeParam(flag), "suggestion": "--help"})
}

func missingValue(flag string) *failure.Error {
	return failure.New(failure.CodeCLIMissingValue, "error.cli.missing_value",
		map[string]string{"flag": safeParam(flag)})
}

func flagConflict() *failure.Error {
	return failure.New(failure.CodeCLIFlagConflict, "error.cli.flag_conflict", nil)
}

func flagPairConflict(first, second string) *failure.Error {
	return failure.New(failure.CodeCLIFlagConflict, "error.cli.flag_conflict_pair",
		map[string]string{"first": first, "second": second})
}

func duplicateFlag(flag string) *failure.Error {
	return failure.New(failure.CodeCLIDuplicateFlag, "error.cli.duplicate_flag",
		map[string]string{"flag": safeParam(flag)})
}

func invalidValue(flag, value string) *failure.Error {
	return failure.New(failure.CodeCLIInvalidValue, "error.cli.invalid_value",
		map[string]string{"flag": safeParam(flag), "value": safeParam(value)})
}

func argPosition(flag string) *failure.Error {
	return failure.New(failure.CodeCLIArgPosition, "error.cli.arg_position",
		map[string]string{"flag": safeParam(flag)})
}

func missingArg(subject, action string) *failure.Error {
	return failure.New(failure.CodeCLIMissingArg, "error.cli.missing_arg",
		map[string]string{"subject": safeParam(subject), "action": ":" + safeParam(action)})
}

func tooManyArgs() *failure.Error {
	return failure.New(failure.CodeCLITooManyArgs, "error.cli.too_many_args", nil)
}

func multipleActions() *failure.Error {
	return failure.New(failure.CodeCLIMultipleActions, "error.cli.multiple_actions", nil)
}
