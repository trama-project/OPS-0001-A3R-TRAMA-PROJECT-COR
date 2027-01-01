package cli

import (
	"io"
	"runtime"
	"strconv"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/mcp"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ops"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ui"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

func readCLILine(r io.Reader) (string, error) {
	if r == nil {
		return "", io.EOF
	}
	var b strings.Builder
	buf := make([]byte, 1)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if buf[0] == '\n' {
				return strings.TrimSuffix(b.String(), "\r"), nil
			}
			b.WriteByte(buf[0])
		}
		if err != nil {
			if err == io.EOF {
				if b.Len() == 0 {
					return "", io.EOF
				}
				return strings.TrimSuffix(b.String(), "\r"), nil
			}
			return "", err
		}
	}
}

func mcpChooseBlock(lang string, p *ui.Printer) func([]mcp.BlockChoice) (int, error) {
	return func(choices []mcp.BlockChoice) (int, error) {
		p.Prompt(i18n.T(lang, "cli.mcp.add.blocks", nil))
		for i, choice := range choices {
			p.Prompt(i18n.T(lang, "cli.mcp.add.block_line", map[string]string{
				"number": strconv.Itoa(i + 1),
				"line":   strconv.Itoa(choice.Line),
				"names":  strings.Join(choice.Names, ", "),
			}))
		}
		for {
			p.Prompt(i18n.T(lang, "cli.mcp.add.choose", nil))
			line, err := readCLILine(stdinReader)
			if err != nil {
				return 0, failure.New(failure.CodeMCPInput, "error.mcp.input.choice", nil)
			}
			value := strings.TrimSpace(line)
			number, err := strconv.Atoi(value)
			if err == nil && number >= 1 && number <= len(choices) {
				return number - 1, nil
			}
		}
	}
}

func mcpChooseOption(lang string, p *ui.Printer) func([]mcp.ServerJSONChoice) (int, error) {
	return func(choices []mcp.ServerJSONChoice) (int, error) {
		p.Prompt(i18n.T(lang, "cli.mcp.add.options", nil))
		for i, choice := range choices {
			target := choice.Host
			if choice.Kind == "package" {
				target = choice.Package + "@" + choice.Version
			}
			p.Prompt(i18n.T(lang, "cli.mcp.add.option_line", map[string]string{
				"number": strconv.Itoa(i + 1),
				"type":   choice.Type,
				"target": target,
			}))
		}
		for {
			p.Prompt(i18n.T(lang, "cli.mcp.add.option_choose", nil))
			line, err := readCLILine(stdinReader)
			if err != nil {
				return 0, failure.New(failure.CodeMCPOption, "error.mcp.serverjson.choice", nil)
			}
			number, err := strconv.Atoi(strings.TrimSpace(line))
			if err == nil && number >= 1 && number <= len(choices) {
				return number - 1, nil
			}
		}
	}
}

func mcpAskOptional(lang string, p *ui.Printer) func(mcp.OptionalQuestion) (bool, error) {
	return func(question mcp.OptionalQuestion) (bool, error) {
		secret := i18n.T(lang, "cli.no", nil)
		if question.Secret {
			secret = i18n.T(lang, "cli.yes", nil)
		}
		p.Prompt(i18n.T(lang, "cli.mcp.add.optional_detail", map[string]string{
			"name": question.Name, "used": strings.Join(question.Used, ", "), "secret": secret,
		}))
		if len(question.Choices) > 0 {
			p.Prompt(i18n.T(lang, "cli.mcp.add.var_choices", map[string]string{
				"name": question.Name, "choices": strings.Join(question.Choices, ", "),
			}))
		}
		p.Prompt(i18n.T(lang, "cli.mcp.add.optional_ask", map[string]string{"name": question.Name}))
		line, err := readCLILine(stdinReader)
		if err != nil && strings.TrimSpace(line) == "" {
			return false, nil
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes", "s", "si", "sí":
			return true, nil
		}
		return false, nil
	}
}

func runMCPAdd(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	_, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	file, hasFile := action.Modifiers["file"]
	if !hasFile {
		file = ""
	}
	layer := action.Mod("knowledge")
	name := action.Modifiers["name"]
	dryRun := action.Mod("dry-run") == "true"
	interactive := stdinIsTerminal()

	if interactive && file == "" {
		if runtime.GOOS == "windows" {
			p.Prompt(i18n.T(lang, "cli.mcp.add.hint_windows", nil))
		} else {
			p.Prompt(i18n.T(lang, "cli.mcp.add.hint_unix", nil))
		}
	}
	var choose func([]mcp.BlockChoice) (int, error)
	var chooseOption func([]mcp.ServerJSONChoice) (int, error)
	var askOptional func(mcp.OptionalQuestion) (bool, error)
	if interactive {
		choose = mcpChooseBlock(lang, p)
		chooseOption = mcpChooseOption(lang, p)
		askOptional = mcpAskOptional(lang, p)
	}
	result, err := ops.AddMCP(ops.MCPAddOptions{
		Root:               root,
		Layer:              layer,
		Name:               name,
		File:               file,
		Stdin:              stdinReader,
		Interactive:        interactive,
		ChooseBlock:        choose,
		ChooseServerOption: chooseOption,
		AskOptional:        askOptional,
		DryRun:             dryRun,
		MCP:                mcpOptions(lang, p, interactive),
		URLPolicy:          policy,
	})
	if err != nil {
		return fail(p, lang, err)
	}
	if result.DryRun {
		p.Info(i18n.T(lang, "cli.mcp.add.dry_run", nil))
	}
	p.Info(i18n.T(lang, "cli.mcp.add.form", map[string]string{"form": result.Form}))
	if result.SchemaAssumed {
		p.Info(i18n.T(lang, "cli.mcp.add.schema_assumed", map[string]string{"version": result.SchemaVersion}))
	}
	for _, server := range result.Servers {
		key := "cli.mcp.add.server"
		if result.DryRun {
			key = "cli.mcp.add.server_dry"
		}
		p.Info(i18n.T(lang, key, map[string]string{
			"name": server.Name, "type": server.Type, "layer": server.Layer, "path": server.Path,
		}))
		if server.NameDerived {
			p.Info(i18n.T(lang, "cli.mcp.add.name_derived", map[string]string{"name": server.Name}))
		}
		if server.ChosenOption != "" {
			p.Info(i18n.T(lang, "cli.mcp.add.option_chosen", map[string]string{"option": server.ChosenOption}))
		}
		if len(server.OmittedOptions) > 0 {
			p.Info(i18n.T(lang, "cli.mcp.add.options_omitted", map[string]string{
				"options": strings.Join(server.OmittedOptions, ", "),
			}))
		}
		for _, repeated := range server.RepeatedArgs {
			p.Info(i18n.T(lang, "cli.mcp.add.repeated_arg", map[string]string{"arg": repeated}))
		}
		if server.CmdStripped {
			p.Info(i18n.T(lang, "cli.mcp.add.cmd_stripped", map[string]string{
				"name": server.Name, "command": server.Def.Command,
			}))
		}
		if len(server.OtherLayers) > 0 {
			p.Info(i18n.T(lang, "cli.mcp.add.other_layers", map[string]string{
				"name": server.Name, "layers": strings.Join(server.OtherLayers, ", "), "winner": server.Winner,
			}))
		}
		if server.Disabled {
			p.Info(i18n.T(lang, "cli.mcp.add.disabled", map[string]string{"name": server.Name}))
		}
		if result.DryRun {
			p.Info(strings.TrimRight(string(server.Definition), "\n"))
		}
	}

	if len(result.Variables) == 0 {
		p.Info(i18n.T(lang, "cli.mcp.add.no_vars", nil))
	} else {
		missing := 0
		for _, variable := range result.Variables {
			statusKey := "cli.mcp.add.var_missing"
			if variable.Defined {
				statusKey = "cli.mcp.add.var_defined"
			}
			line := i18n.T(lang, statusKey, map[string]string{
				"name": variable.Name, "used": strings.Join(variable.Used, ", "),
			})
			if variable.Suggested != "" {
				line += " " + i18n.T(lang, "cli.mcp.add.var_suggested", map[string]string{
					"name": variable.Name, "value": variable.Suggested,
				})
			}
			p.Info(line)
			if len(variable.Choices) > 0 {
				p.Info(i18n.T(lang, "cli.mcp.add.var_choices", map[string]string{
					"name": variable.Name, "choices": strings.Join(variable.Choices, ", "),
				}))
			}
			if variable.FullHeader {
				p.Info(i18n.T(lang, "cli.mcp.add.header_full", map[string]string{"var": variable.Name}))
			}
			if !variable.Defined && variable.SetCommand != "" {
				missing++
				p.Info(i18n.T(lang, "cli.mcp.add.set_command", map[string]string{
					"name": variable.Name, "command": variable.SetCommand,
				}))
			}
		}
		if missing > 0 {
			switch result.Shell {
			case "zsh":
				p.Info(i18n.T(lang, "cli.mcp.add.zsh_plaintext", nil))
			case "fish":
				p.Info(i18n.T(lang, "cli.mcp.add.fish_plaintext", nil))
			case "powershell":
			default:
				p.Info(i18n.T(lang, "cli.mcp.add.bash_plaintext", nil))
			}
			p.Info(i18n.T(lang, "cli.mcp.add.restart_agent", nil))
		}
	}
	for _, server := range result.Servers {
		for _, omitted := range server.OmittedOptionals {
			p.Info(i18n.T(lang, "cli.mcp.add.optional_omitted", map[string]string{
				"name": omitted.Name, "used": strings.Join(omitted.Used, ", "),
			}))
			if len(omitted.Choices) > 0 {
				p.Info(i18n.T(lang, "cli.mcp.add.var_choices", map[string]string{
					"name": omitted.Name, "choices": strings.Join(omitted.Choices, ", "),
				}))
			}
		}
	}
	nextCommand := result.NextCommand
	if !result.HasAgents {
		nextCommand = i18n.T(lang, "cli.mcp.add.next_agent", nil)
	}
	p.Info(i18n.T(lang, "cli.mcp.add.next", map[string]string{"command": nextCommand}))
	writeMaterializeWarnings(p, lang, result.Warnings)
	return 0
}

func runMCPShow(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy, stdout io.Writer) int {
	if err := mcpShowRevealError(action, stdout, false); err != nil {
		return fail(p, lang, err)
	}
	_, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	name := ""
	if action.Arg != nil {
		name = *action.Arg
	}
	layer := mcpShowLayer(action)
	reveal := action.Mod("reveal") == "true"
	result, err := ops.ShowMCP(ops.MCPShowOptions{
		Root: root, Name: name, Layer: layer, Reveal: reveal,
		MCP: mcpOptions(lang, p, false), URLPolicy: policy,
	})
	if err != nil {
		return fail(p, lang, err)
	}
	if len(result.Entries) == 0 && result.Name == "" {
		if layer != "" {
			p.Info(i18n.T(lang, "cli.mcp.show.empty_layer", map[string]string{"layer": layer}))
		} else {
			p.Info(i18n.T(lang, "cli.mcp.list.empty", nil))
		}
		return 0
	}
	yes, no := i18n.T(lang, "cli.yes", nil), i18n.T(lang, "cli.no", nil)
	lastLayer := ""
	for _, entry := range result.Entries {
		if result.Name == "" && entry.Layer != lastLayer {
			p.Info(i18n.T(lang, "cli.mcp.show.layer", map[string]string{"layer": entry.Layer}))
			lastLayer = entry.Layer
		}
		p.Info(i18n.T(lang, "cli.mcp.show.entry", map[string]string{
			"name": entry.Name, "layer": entry.Layer, "path": entry.Path,
		}))
		if !entry.Valid {
			p.Info(i18n.T(lang, "cli.mcp.show.invalid", map[string]string{"reason": entry.Reason}))
			continue
		}
		systems := strings.Join(entry.Systems, ", ")
		if systems == "" {
			systems = i18n.T(lang, "cli.mcp.list.os.all", nil)
		}
		p.Info(i18n.T(lang, "cli.mcp.show.systems", map[string]string{"systems": systems}))
		repos := strings.Join(entry.Repos, ", ")
		if repos == "" {
			repos = i18n.T(lang, "cli.value.none", nil)
		}
		p.Info(i18n.T(lang, "cli.mcp.show.repos", map[string]string{"repos": repos}))
		trusted := i18n.T(lang, "cli.value.none", nil)
		if entry.Definition.Type == mcp.TypeLocal {
			trusted = no
			if entry.Trusted {
				trusted = yes
			}
		}
		p.Info(i18n.T(lang, "cli.mcp.show.trusted", map[string]string{"trusted": trusted}))
		disabled := no
		if entry.Disabled {
			disabled = yes
		}
		p.Info(i18n.T(lang, "cli.mcp.show.disabled", map[string]string{"disabled": disabled}))
		if len(entry.Variables) == 0 {
			p.Info(i18n.T(lang, "cli.mcp.show.no_vars", nil))
		} else {
			for _, variable := range entry.Variables {
				status := variable.State
				if reveal && variable.Defined && variable.Set {
					status = escapeTerminalValue(variable.Value)
				}
				p.Info(i18n.T(lang, "cli.mcp.show.var", map[string]string{
					"name": variable.Name, "status": status,
				}))
			}
		}
		p.Info(i18n.T(lang, "cli.mcp.show.definition", nil))
		p.Info(strings.TrimRight(string(entry.DisplayDefinition), "\n"))
		if result.Name != "" {
			claude := entry.DisplayClaude
			if len(claude) == 0 {
				claude = entry.Claude
			}
			openCode := entry.DisplayOpenCode
			if len(openCode) == 0 {
				openCode = entry.OpenCode
			}
			p.Info(i18n.T(lang, "cli.mcp.show.claude", nil))
			p.Info(strings.TrimRight(string(claude), "\n"))
			p.Info(i18n.T(lang, "cli.mcp.show.opencode", nil))
			p.Info(strings.TrimRight(string(openCode), "\n"))
		}
	}
	return 0
}

func runMCPRemove(action grammar.Action, lang string, p *ui.Printer, policy urlnorm.Policy) int {
	_, root, err := openProject()
	if err != nil {
		return fail(p, lang, err)
	}
	name := ""
	if action.Arg != nil {
		name = *action.Arg
	}
	layer, hasLayer := action.Modifiers["knowledge"]
	var confirm func(string) (bool, error)
	if stdinIsTerminal() {
		confirm = func(path string) (bool, error) {
			p.Prompt(i18n.T(lang, "cli.mcp.remove.path", map[string]string{"path": path}))
			p.Prompt(i18n.T(lang, "cli.mcp.remove.ask", map[string]string{"name": name}))
			return readYes(stdinReader)
		}
	}
	result, err := ops.RemoveMCP(ops.MCPRemoveOptions{
		Root: root, Name: name, Layer: layer, HasLayer: hasLayer, Confirm: confirm, URLPolicy: policy,
	})
	if err != nil {
		return fail(p, lang, err)
	}
	if result.Cancelled {
		p.Info(i18n.T(lang, "cli.mcp.remove.cancelled", map[string]string{
			"name": result.Name, "layer": result.Layer, "path": result.Path,
		}))
		return 0
	}
	p.OK(i18n.T(lang, "cli.mcp.remove.done", map[string]string{
		"name": result.Name, "layer": result.Layer, "path": result.Path,
	}))
	p.Info(i18n.T(lang, "cli.mcp.remove.relink", nil))
	return 0
}
