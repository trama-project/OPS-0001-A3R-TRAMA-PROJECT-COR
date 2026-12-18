# Knowledge layers

A loom can hold several knowledge folders. `knowledge/main/` is the **base** and
always applies. A repository may add **one layer**: `repos[].knowledge` in
`loom.json` names it (for example `"backend"`), and that layer is applied on top
of `main` for that repository only. A repository without an explicit layer uses
only `main`.

```
loom/
  knowledge/
    main/        base: instructions, context, commands, agents, mcp, templates, adapters
    backend/     layer: the same layout, assigned to some repositories
```

## What a layer carries

`AGENTS.md`, `context/`, `commands/`, `agents/`, `mcp/`, `templates/`,
`adapters/<agent>/` and its own `knowledge.json` (`skills`, `expose`).
The supported **agents** and the import **ledger** stay in `main`.

## What an agent receives

For a repository whose layer is `backend`, in this order:

- instructions: `main/AGENTS.md`, `main/adapters/<agent>/*.md`,
  `backend/AGENTS.md`, `backend/adapters/<agent>/*.md`, then the `expose` files
  of both. Inside `adapters/<agent>/`, `README.md` (in any letter case) is
  documentation and is not loaded;
- commands and subagents: the union; if the same name exists in both, the
  **layer wins**;
- MCP servers: the union of `knowledge/main/mcp/` and `knowledge/backend/mcp/`;
  a name in both resolves to the layer;
- skills and `expose`: the union of both selections;
- adapter permissions (`opencode.json`, `settings.json`): merged by key, the
  layer wins.

`project :doctor` reports a name that exists in `main` and in a layer as
`knowledge.shadowed` (a note, not an error).

## Skills

The pool (`loom/skills/`) is shared. A selection of `"*"` in `main` still means
the whole pool, so real segregation needs an explicit list in `main`. Doctor
warns `W_KNOWLEDGE_SKILLS_ALL` when other layers exist; the same warning is
emitted, once per command, when skills are assigned to another layer
(`knowledge :import --into`, `skill :add --knowledge`, `skill :enable
--knowledge`, `knowledge :assign`) while `main` has `"*"`. The warning ends with
the remedy `trama skill :segregate --dry-run`.

`skill :segregate` replaces `"*"` in `main` with the pool skills that no layer
selects explicitly, in alphabetical order (it may become `[]`), re-materializes,
and reports the new list of `main` plus the skills each repository stops
receiving. `--dry-run` shows the plan without writing. An explicit `main`, or a
loom without extra layers, is left unchanged. A layer with `"*"` contributes no
explicit names and is reported with `W_KNOWLEDGE_LAYER_SKILLS_ALL`; that layer
keeps receiving the whole pool. `skill :segregate` requires format 2.

## Project mode

An agent opened at the project root loads only `main`. When there is more than
one layer, Trama also generates `.trama/knowledge-index.md` (local, never in the
loom or a repository) with one row per layer: name, assigned repositories, path
and counts of commands, subagents, MCP servers and skills. The generated
`CLAUDE.md`/`opencode.json` reference it after `main`. With only `main` the
index is not generated, and the output is the same as 1.2.1. `knowledge :new`,
`:assign`, `:remove`, `skill :enable/:disable` and `knowledge :import` (when they
change a layer) re-materialize, so the index is always current. `:new` and
`:remove` also run that re-materialization.

## MCP servers

Since format 2 the canonical file has no `repos`: `knowledge/main/mcp/` reaches
every repository and `knowledge/<k>/mcp/` reaches only the repositories assigned
to `<k>`. Project mode receives only `main`. `trama project :migrate` drops a
format-1 filter that is missing or `["*"]`; a concrete list stops with
`E_MIGRATION_MCP_REPOS`, asking you to create a layer, move the file and retry.

## Commands

```bash
trama knowledge :new "backend"
trama knowledge :assign --to "backend" "api"
trama project :link
trama knowledge :list
trama knowledge :assign --to "main" "api"     # remove the assignment
trama knowledge :remove "backend"             # lists files and asks
trama skill :enable --knowledge "backend" "spring-review"
trama skill :segregate --dry-run
trama skill :segregate
trama knowledge :import --from path --into "backend" ./knowledge-v0
```

`loom.json` is now `format: 2`. An older Trama refuses it with
`E_FORMAT_NEWER`; `project :migrate` upgrades a 1.x loom (only the format number;
every repository already names `main`).

## What this is not

Segregation decides **what is loaded and materialized**, not what can be read.
It is not an access-control or security boundary: a repo-mode agent can still
open any file of the loom by relative path, and `tools/` is data.
