---
name: cmd-trama-normalize
description: Normalize everything imported into the loom to Trama's structure and remove the imported leftovers
source: builtin
version: 1.7.0
---
# Normalize imported knowledge

Answer in the user's language. This command is shipped with Trama and is updated
with each release; a file with the same name in the loom replaces it.

## What Trama is

Trama shares the knowledge of the team's AI agents from one **loom** git
repository. The **project** is a folder with `.trama/state.json`, the `loom/`
checkout and one clone per repository under `repos/`. A code repository receives
only a small pointer (`.trama-loomref.json`) and generated agent files; Trama
never touches its code. Knowledge lives under
`{{loom-absolute-path}}/knowledge/main/` (the base that always applies) and,
optionally, under one layer per repository
(`{{loom-absolute-path}}/knowledge/<k>/`, assigned by `repos[].knowledge`); a
layer adds instructions, commands, subagents, MCP and its own skill selection.
Skills live in `{{loom-absolute-path}}/skills/`; drivers translate commands,
subagents, skills and MCP servers for each agent at materialization time.

Always use the absolute path `{{loom-absolute-path}}` (already resolved above
and wherever it appears in this command) regardless of whether the agent runs
inside a repository or at the project root. Never edit `repos/`. Never store
secrets: only variable names and `${NAME}` references. Never execute anything
from the loom or `tools/`.

## Strict scope

1. Run `trama --json knowledge :imports` first.
2. Work only on the `pending` entries it returns and on files under the
   `context/imported/` folder of the knowledge named by each ledger path
   (usually `{{loom-absolute-path}}/knowledge/main/`; an import made with
   `--into` lives in that layer).
3. Everything else is read-only, except the writes allowed below.

## Write rules

- You may create new files and add clearly delimited sections to existing files
  (`AGENTS.md`, `context/*.md`).
- Never rewrite, move or delete a file that is not in the ledger or under
  `imported/`.
- Never touch `repos/`.
- Never write secret values.

## Destination by kind

Use the knowledge layer named by the ledger path of the item (usually `main`;
an import with `--into` lives in its layer).

- General instructions → a section in
  `{{loom-absolute-path}}/knowledge/<k>/AGENTS.md`.
- Project context → `{{loom-absolute-path}}/knowledge/<k>/context/project.md`,
  `architecture.md`, `conventions.md` and `environment.md`, adding or creating.
- Decisions → `{{loom-absolute-path}}/knowledge/main/context/decisions/ADR####-<slug>.md`
  (decisions belong to the whole project).
- Plans → `{{loom-absolute-path}}/knowledge/<k>/context/plans/`.
- Commands and subagents → canonical Markdown in
  `{{loom-absolute-path}}/knowledge/<k>/commands/` and
  `{{loom-absolute-path}}/knowledge/<k>/agents/`, following the naming
  convention in `{{loom-absolute-path}}/knowledge/main/context/conventions.md`
  when it defines one.
- Skills → suggest
  `trama skill :add --knowledge "<k>" --from path <folder>`; do not copy them by
  hand.
- MCP servers → `{{loom-absolute-path}}/knowledge/<k>/mcp/<name>.json` with
  `${NAME}` references only. In a v0.0.0 import the adapter MCP servers already
  arrive there; only conflicts remain under `context/imported/`, to merge.
- Permissions → `{{loom-absolute-path}}/knowledge/<k>/adapters/opencode/opencode.json`
  (only `permission`). In a v0.0.0 import they already arrive in the layer;
  only conflicts remain under `context/imported/`, to review and merge.
- Documentation → `{{loom-absolute-path}}/documents/`; tools →
  `{{loom-absolute-path}}/tools/`.

## Cleanup

After normalizing one item, delete its copy under
`{{loom-absolute-path}}/knowledge/<k>/context/imported/` (and the `structural`
files it replaced) and run `trama knowledge :settle "<path>"` for each ledger
path. If an item cannot be normalized safely, keep it, report it and do not
settle it.

## Verification

Run `trama project :link`, `trama project :status` and `trama project :doctor`.
Check that no relative link in the loom `.md` files is broken. Finish with a table
of origin, destination and action, plus what is pending and what needs a human
decision. Never run `trama loom :push`: the user does that.
