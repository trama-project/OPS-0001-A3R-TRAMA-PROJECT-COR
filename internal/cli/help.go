package cli

import (
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/grammar"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ui"
)

// writeHelp prints the global, subject, action or help-topic output.
func writeHelp(p *ui.Printer, lang string, inv grammar.Invocation) {
	if inv.Subject == "" {
		p.Info(i18n.T(lang, "cli.help", nil))
		p.Info(i18n.T(lang, "help.subjects", nil))
		subjects := make([]string, 0, len(grammar.Commands))
		for subject := range grammar.Commands {
			subjects = append(subjects, subject)
		}
		sort.Strings(subjects)
		for _, subject := range subjects {
			p.Info("  " + subject + "  " + i18n.T(lang, "help.subject."+subject, nil))
		}
		return
	}

	if inv.Subject == "help" {
		if len(inv.Actions) == 0 {
			writeHelpTopics(p, lang)
			return
		}
		writeHelpTopic(p, lang, inv.Actions[0].Name)
		return
	}

	actions := grammar.Commands[inv.Subject]
	if len(inv.Actions) == 0 {
		p.Info(i18n.T(lang, "help.subject."+inv.Subject, nil))
		p.Info(i18n.T(lang, "help.subject.usage", map[string]string{"subject": inv.Subject}))
		names := make([]string, 0, len(actions))
		for name := range actions {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			p.Info("  :" + name + "  " + i18n.T(lang, "help.action."+inv.Subject+"."+name, nil))
		}
		if example := i18n.T(lang, "help.subject.example."+inv.Subject, nil); example != "" && example != "help.subject.example."+inv.Subject {
			p.Info(i18n.T(lang, "help.example", map[string]string{"example": example}))
		}
		return
	}

	action := inv.Actions[0]
	spec := actions[action.Name]
	base := inv.Subject + "." + action.Name
	p.Info(i18n.T(lang, "help.long."+base, nil))
	p.Info(i18n.T(lang, "help.usage", map[string]string{
		"usage": usageLine(lang, inv.Subject, action.Name, spec),
	}))
	if spec.Arg != grammar.ArgNone {
		p.Info(i18n.T(lang, "help.argument", nil))
		p.Info("  " + argLabel(lang, spec) + "  " + i18n.T(lang, "help.arg."+base, nil))
	}
	if len(spec.Modifiers) > 0 {
		p.Info(i18n.T(lang, "help.modifiers", nil))
		mods := make([]string, 0, len(spec.Modifiers))
		for name := range spec.Modifiers {
			mods = append(mods, name)
		}
		sort.Strings(mods)
		for _, name := range mods {
			mod := spec.Modifiers[name]
			line := modifierSyntax(lang, name, mod)
			if desc := i18n.T(lang, "help.mod."+base+"."+name, nil); desc != "" {
				line += "  " + desc
			}
			if mod.HasDefault {
				line += "  " + i18n.T(lang, "help.modifier.default", map[string]string{"value": mod.Default})
			}
			p.Info("  " + line)
		}
	}
	if examples := exampleLines(i18n.T(lang, "help.examples."+base, nil)); len(examples) > 0 {
		p.Info(i18n.T(lang, "help.examples", nil))
		for _, example := range examples {
			p.Info("  " + example)
		}
	}
	if related := i18n.T(lang, "help.related."+base, nil); related != "" {
		p.Info(i18n.T(lang, "help.related", nil) + " " + related)
	}
}

func writeHelpTopics(p *ui.Printer, lang string) {
	p.Info(i18n.T(lang, "help.topics", nil))
	for _, topic := range grammar.HelpTopics {
		p.Info("  :" + topic + "  " + i18n.T(lang, "help.topic."+topic, nil))
	}
}

func writeHelpTopic(p *ui.Printer, lang, topic string) {
	key := "help.topic." + topic
	if got := i18n.T(lang, key, nil); got == key {
		return
	}
	p.Info(i18n.T(lang, key, nil))
	for _, line := range strings.Split(i18n.T(lang, key+".body", nil), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		p.Info(line)
	}
	path := "docs/" + lang + "/" + i18n.T(lang, key+".docs", nil)
	p.Info(i18n.T(lang, "help.topic.more", map[string]string{"path": path}))
}

func exampleLines(value string) []string {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func usageLine(lang, subject, action string, spec grammar.ActionSpec) string {
	var b strings.Builder
	b.WriteString("trama " + subject + " :" + action)
	switch spec.Arg {
	case grammar.ArgRequired:
		b.WriteString(i18n.T(lang, "help.usage.required_arg", nil))
	case grammar.ArgOptional:
		b.WriteString(i18n.T(lang, "help.usage.optional_arg", nil))
	}
	b.WriteString(i18n.T(lang, "help.usage.options", nil))
	return b.String()
}

func argLabel(lang string, spec grammar.ActionSpec) string {
	if spec.Arg == grammar.ArgOptional {
		return i18n.T(lang, "help.label.optional_arg", nil)
	}
	return i18n.T(lang, "help.label.arg", nil)
}

func modifierSyntax(lang, name string, spec grammar.ModifierSpec) string {
	value := i18n.T(lang, "help.modifier.value", nil)
	switch {
	case spec.Bool:
		value = i18n.T(lang, "help.modifier.bool", nil)
	case len(spec.Values) > 0:
		value = i18n.T(lang, "help.modifier.values", map[string]string{"values": strings.Join(spec.Values, "|")})
	}
	return "--" + name + " " + value
}
