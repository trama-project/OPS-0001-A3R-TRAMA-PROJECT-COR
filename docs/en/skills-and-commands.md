# Skills and canonical commands

## Skills

A skill is a folder with `SKILL.md` (frontmatter `name` and `description`).

```bash
trama skill :add https://github.com/<org>/<skills> --path spring --ref v1.2.0
trama skill :list
trama skill :remove spring
```

`--from path <folder>` accepts a local folder and warns that other members
cannot reproduce it. Links are never copied; scripts are listed with
`W_SKILL_SCRIPTS` and never executed.

## Canonical commands and subagents

Write `loom/knowledge/main/commands/<name>.md` or
`loom/knowledge/main/agents/<name>.md`:

```markdown
---
name: review
description: Review a change
claude:
  allowed-tools: Read
opencode:
  agent: build
---
Prompt body.
```

Each driver translates it: Claude Code gets `name`, `description` and the
`claude:` keys; OpenCode gets `description` and the `opencode:` keys, plus
`mode: subagent` for subagents. A file with the same name under
`loom/knowledge/main/adapters/<agent>/commands/` or `agents/` replaces the
translation verbatim. In `adapters/<agent>/`, `README.md` (in any letter case)
is documentation and is never loaded; the other `.md` files are instructions.
Invalid frontmatter is skipped with `W_CANONICAL_INVALID` and does not break
materialization.

## Loom path marker

A command, subagent or builtin that contains `{{loom-absolute-path}}` receives,
when materialized, the absolute path of the local `loom/` checkout with `/`
separators. Forward slashes work on Windows and Linux and match the paths git
shows, so the versioned file stays portable: never commit a machine path, write
the marker instead. It works in `knowledge/<layer>/commands/` and `agents/` of
every layer, in the `adapters/<agent>/commands|agents/` overrides and in the
builtins. A file without the marker is materialized exactly as before. Repo
mode and project mode receive the same absolute path.

## Builtin commands

Trama embeds `cmd-trama-normalize` and `cmd-create-new-adr`. A loom file with the
same name wins (`project :doctor` reports `builtin.overridden`) and
`project :builtins` disables one for this member only.

`cmd-create-new-adr` works for any loom. Decisions belong to the whole project,
so it writes under `knowledge/main/context/decisions/`, never in a layer:

1. It reads the loom's ADR standard: `templates/ADR.md` and the naming,
   numbering, amendment and index rules in `context/decisions/README.md` or
   `context/conventions.md`.
2. If no standard is defined, it asks with the agent's question tool (Claude
   Code `AskUserQuestion`, OpenCode `question`; never a plain chat question)
   offering Nygard classic, MADR, Y-statement or another format, plus numbering
   and where the index lives. With the answers it writes the standard to the
   loom and continues. The agent never invents a standard without asking.
3. If the decision lacks context or options, it asks with the same tool.
4. It drafts the ADR (next free `ADR####`, or an amendment `[V<n>]` when it
   corrects an existing one), shows it, asks approval with the question tool and
   only then writes the file and updates the index.

## Generated copies and `project :link`

Commands, subagents and builtins are generated copies recorded in
`state.materialized`. `project :link` (and `agent :add`, `knowledge
:assign/:new/:remove`, `knowledge :import`, `project :migrate` and `loom :pull`)
delete and rebuild those copies even when the hash matches or the user edited
them by hand, so a substituted loom path is never stale. A git-tracked target is
still never overwritten. Copied skills and references keep the local-edit rule.
`project :doctor` reports a generated copy whose hash differs from the
regenerated content as `materialization.stale` and suggests running `project
:link`.
