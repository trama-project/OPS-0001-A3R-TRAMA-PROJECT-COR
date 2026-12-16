---
name: cmd-trama-normalize
description: Normalize everything imported into the loom to Trama's structure and remove the imported leftovers
source: builtin
version: 1.3.0
---
# Normalize imported knowledge

Answer in the user's language. This command is shipped with Trama and is updated
with each release; a file with the same name in the loom replaces it.

## What Trama is

Trama shares the knowledge of the team's AI agents from one **loom** git
repository. The **project** is a folder with `.trama/state.json`, the `loom/`
checkout and one clone per repository under `repos/`. A code repository receives
only a small pointer (`.trama-loomref.json`) and generated agent files; Trama
never touches its code. Knowledge lives under `loom/knowledge/main/` (the base
that always applies) and, optionally, under one layer per repository
(`loom/knowledge/<k>/`, assigned by `repos[].knowledge`); a layer adds
instructions, commands, subagents, MCP and its own skill selection. Skills live
in `loom/skills/`; drivers translate commands, subagents, skills and MCP servers
for each agent at materialization time.

From a repository the loom is `../../loom/`; from the project root it is
`loom/`. Never edit `repos/`. Never store secrets: only variable names and
`${NAME}` references. Never execute anything from the loom or `tools/`.

## Strict scope

1. Run `trama knowledge :imports --json` first.
2. Work only on the `pending` entries it returns and on files under the
   `context/imported/` folder of the knowledge named by each ledger path
   (usually `knowledge/main/`; an import made with `--into` lives in that
   layer).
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

- General instructions → a section in `knowledge/<k>/AGENTS.md`.
- Project context → `knowledge/<k>/context/project.md`, `architecture.md`,
  `conventions.md` and `environment.md`, adding or creating.
- Decisions → `knowledge/<k>/context/decisions/ADR####-<slug>.md`.
- Plans → `knowledge/<k>/context/plans/`.
- Commands and subagents → canonical Markdown in `knowledge/<k>/commands/` and
  `knowledge/<k>/agents/`, following the naming convention in
  `context/conventions.md` when it defines one.
- Skills → suggest `trama skill :add --knowledge "<k>" --from path <folder>`; do
  not copy them by hand.
- MCP servers → `knowledge/<k>/mcp/<name>.json` with `${NAME}` references only.
- Documentation → `loom/documents/`; tools → `loom/tools/`.

## Cleanup

After normalizing one item, delete its copy under
`knowledge/<k>/context/imported/` (and the `structural` files it replaced) and
run `trama knowledge :settle "<path>"` for each ledger path. If an item cannot be
normalized safely, keep it, report it and do not settle it.

## Verification

Run `trama project :link`, `trama project :status` and `trama project :doctor`.
Check that no relative link in the loom `.md` files is broken. Finish with a table
of origin, destination and action, plus what is pending and what needs a human
decision. Never run `trama loom :push`: the user does that.
