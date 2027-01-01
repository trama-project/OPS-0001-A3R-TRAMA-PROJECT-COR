# Import and migration

`knowledge :import` copies existing agent knowledge into the loom.

- From a repository in the project (read-only):

  ```powershell
  trama knowledge :import --from repo --clean no --dry-run api
  trama knowledge :import --from repo --clean no api
  ```

  Agent files go to `knowledge/main/context/imported/api/`; valid skills go to
  the pool. `.env`, keys, links and files over 100 MB are skipped with warnings.
  `.mcp.json`, `opencode.json` and `opencode.jsonc` at the root are read for MCP
  servers; an unreadable `opencode.json` is omitted with `W_MCP_INVALID` (its
  path in `name`) and never copied. `--clean yes` removes only tracked,
  unmodified copies that match the import, with one scoped commit and the push
  lock. `ask` needs a terminal; otherwise it keeps the files and warns.

- From a folder:

  ```bash
  trama knowledge :import --from path /old/AGT/knowledge-core
  trama knowledge :import --from path --as documents /old/DOC
  trama knowledge :import --from path --as tools /old/TLS
  ```

  A folder with `AGENTS.md` plus `context/`, `commands/`, `agents/`, `skills/`
  or `adapters/` is treated as a v0.0.0 knowledge and mapped to
  `knowledge/main/`. Anything that cannot map is copied under
  `context/imported/<folder>/`.

  In a v0.0.0 source the import also reads
  `adapters/opencode/opencode.json`, `adapters/opencode/opencode.jsonc` and
  `adapters/claude/.mcp.json` for MCP servers, after the root files. The
  adapter's `permission` is written to
  `knowledge/<layer>/adapters/opencode/opencode.json` with its rule order
  preserved and warns `W_IMPORT_PERMISSIONS`; `$schema` is dropped. Other keys
  (without `mcp` or `permission`) are copied under `context/imported/` with
  `W_IMPORT_LEGACY_ADAPTER`. Existing files are never overwritten: identical
  ones are skipped and different ones are conflicts that stay under
  `context/imported/`.

`--dry-run` prints the plan and writes nothing. `--clean` only applies to a repo
source.

### MCP conversion rules

- A header `Bearer <value>` (case-insensitive prefix, always written as
  `Bearer `) keeps the prefix: `Bearer ${X}`, `Bearer ${env:X}`
  and `Bearer {env:X}` become `Bearer ${X}`; `Bearer <literal>` becomes
  `Bearer ${<SERVER>_<KEY>}`. In `env` and `headers`, `${env:X}` and `{env:X}`
  are converted only when they are the whole value or the rest after `Bearer `;
  any other mix is literal and becomes one new `${<SERVER>_<KEY>}` reference.
- In `args` and `url`, `${env:X}` and `{env:X}` become `${X}` in their position.
- In `args`, a bare `Name: value` argument counts as a header only when `Name`
  matches `^[A-Za-z][A-Za-z0-9-]*$`. `--header X`, `--header=X`, `-H X` and
  `-H=X` are always treated as headers explicitly; any other argument is left
  untouched.
- `${X:-default}` is saved as `${X}`; the default is neither saved nor shown,
  and `W_IMPORT_MCP_DEFAULT` names the server and variable.
- Literal secrets in `args` and in URL query/fragment parameters follow the
  `loom :push` rules: they are replaced by `${<SERVER>_<KEY>}` keeping the rest,
  added to the created variables and the imported definition always passes the
  push secret check. No warning reason or message contains a value.
- Servers using SSE or WebSocket (including a `ws`/`wss` URL) are omitted with
  `W_IMPORT_MCP_SKIPPED` naming the server and feature. A server with `cwd`,
  `envFile`, `inputs`, `headersHelper` or `${input:…}` is omitted the same way,
  naming the field; for `cwd` the message suggests putting the full path in
  `args` or using a variable.
- `timeout` becomes `claude.timeout` or `opencode.timeout`; `enabled`/`disabled`
  become an OpenCode override. `oauth` becomes the common block when the server
  is `remote`, it only has common keys (`scopes` becomes `scope`, snake_case
  becomes camelCase) and their values are valid literals; `clientId` is
  optional. In an OpenCode source a clean literal `authServerMetadataUrl` stays
  literal in the `opencode.oauth` override for non-common keys or references,
  with literal `clientId`, `clientSecret` and `redirectUri` turned into
  references (`false` and `{}` included). A Claude `.mcp.json` source never
  writes `opencode.oauth`: non-common fields are omitted with
  `W_IMPORT_MCP_FIELD`, and a block that cannot be a valid common one (local
  server, invalid value) or is empty is dropped with `oauth` named in that
  warning (an empty object needs no warning).
- Any other unknown field is dropped and `W_IMPORT_MCP_FIELD` names the server
  and only the field names; the server is still imported.

`project :migrate` checks the manifest, state, pointers, `knowledge.json` of
every knowledge layer (optional outside `main`), the import ledger
(`knowledge/main/context/imported/ledger.json`, optional) and the global
configuration (`kind: config`). A broken JSON file in them stops with
`E_FORMAT_INVALID` and its path. A damaged canonical MCP file is not a pending
migration: `:link`, `:doctor`, `loom :pull`, `mcp :list` and `project :migrate`
continue with `W_MCP_INVALID` and its relative path, and its old materialization
is removed. Only `loom :push` refuses to commit a changed MCP file it cannot
review (invalid JSON, a duplicate key in any object, a non-object root, an
unknown top-level field, a wrong type in a known field, an override key not
allowed, or an `oauth` with an unknown field or wrong type) with
`E_FORMAT_INVALID` naming its relative path, because
it cannot check it for secrets; a newer MCP format still stops with
`E_FORMAT_NEWER`, a readable unknown-family MCP warns
`W_FORMAT_FAMILY_UNKNOWN` and is used, and an unreadable one stops with
`E_FORMAT_NEWER` without counting as damaged. `project :migrate` (also
`--dry-run`) warns
`W_MCP_ARGS_REF` (`name`, `path`) for each pending MCP whose `args` contains a
`${` that does not open a `${NAME}` reference; it never shows the argument and
does not block migration, but the migrated definition may be invalid until its
arguments are fixed.

### Migrating to Cherenkov

For the complete team procedure, the backup details and the way to stay on
1.7.0 with `TRAMA_VERSION`, see [Upgrading to 2.0](upgrading-to-2.0.md).

Trama 2.0 reads the historic numeric formats (`-1`, `-2`) and writes only
`cherenkov-1` in all seven file types: `loom.json`, `knowledge.json` (every
layer), canonical MCP files, pointers, `state.json`, the import ledger and the
global configuration. Migrations go forward only: `loom.json` and MCP go
`-1 → -2 → cherenkov-1`; knowledge, pointer, state, ledger and config go
`-1 → cherenkov-1`. The step to Cherenkov changes only the top-level `format`
value: key order, indentation, unescaped `&` and `<`, numbers and the final
newline stay byte for byte. If `format` appears more than once (also with
another letter case, which `encoding/json` also reads), the last matching key is
the one changed. The original newline is also preserved after the `-1 → -2`
steps. MCP `-1` with a concrete `repos` list still stops with
`E_MIGRATION_MCP_REPOS`.

One `trama project :migrate` upgrades a project written by 1.0.0, 1.2.0 or 1.7.0
to `cherenkov-1`; rerunning it on an already migrated project reports up to date
without changing any byte, creating a backup or making a commit. A backup taken
before the migration (with `-1`/`-2` files, with or without `ledger.json`) still
restores byte for byte, and its `manifest.json` keeps its integer format.

While files are pending, `project :doctor` and `project :status` warn and exit 0,
and every other project command stops with `E_MIGRATE_PENDING` in text and
`--json`, without changing any file. The exceptions are `loom :pull`,
`project :join`, `project :migrate`, `loom :push` (which only warns), `help`,
`--version`, `config` and completion. `loom :pull` and `project :join` also work
on an old loom; the `state.json` they write is local and already in
`cherenkov-1`, and they do not rewrite `loom/` or pointers.

When a teammate already pulled a migrated pointer (`cherenkov-1`) while the local
`loom.json` is still pending, the blocked commands use
`error.migrate.pending_pull` (`E_MIGRATE_PENDING`, parameter `repo`): run
`trama loom :pull` and, if the loom is already up to date, ask the teammate to
publish it with `trama loom :push` or run `project :migrate`. Before backing up
or writing, `project :migrate` fetches each repository whose local pointer is
pending (through the guard and respecting `Interactive`) and reads `@{u}` with
`git show`. If the remote pointer is already `cherenkov-1` or newer, it exits
without changes with `error.migrate.pointer_remote` (`E_MIGRATE_PENDING`,
parameter `repo`), asking for `git pull` in that repository and to repeat. No
upstream, no remote pointer or a failed fetch continues as before; `--dry-run`
does not use the network. A published loom that is ahead still produces the
usual behind error (`E_LOOM_BEHIND`).

The global configuration is migrated too: it enters the plan as `kind: config`,
is copied to `config.json.bak` first and written by the same path as
`config :lang`. It counts in `migrated`; if only it is pending, the command
migrates it and does not report up to date. It is not inside the project backup
because it lives outside the project. A missing, damaged or unknown-family
config is ignored (as is a newer config), and a write failure warns
`W_CONFIG_WRITE_FAILED` without undoing the project migration. `--dry-run` writes
nothing.

If a file uses the same family with a newer version (`cherenkov-2`), the command
stops with `E_FORMAT_NEWER` (`error.format.newer`) and changes nothing in every
command. A readable file of an unknown family (for example `casimir-1`) warns
`W_FORMAT_FAMILY_UNKNOWN` once per command and family and is read: read-only
commands and `project :link` when it does not write that file continue, while
any command that would write or delete it, `project :migrate` (also `--dry-run`)
and `loom :push` stop with `E_FORMAT_NEWER` (`error.format.family_unknown`)
before any effect. A file that cannot be decoded or validated also stops with
`E_FORMAT_NEWER`. `project :status` and `:doctor` warn and exit 0, and the
unknown-family global configuration keeps being ignored with its own warning.
Trama 1.7.0 does not understand Cherenkov and answers "invalid format"
(`E_FORMAT_INVALID`); update the whole team to 2.0 before pulling a migrated
loom.

Before writing, `project :migrate` checks every pending pointer (ownership,
links, repository state and git identity). The backup includes the import
ledger as `ledger.json`; old backups without it still restore. Pointer commits
happen before any push: if a later commit fails, earlier commits and migrated
files are kept, uncommitted pointers are restored and nothing is published
(`E_MIGRATE_FAILED`, with `confirmed`, `pending` and `backup`). Run
`trama loom :push` and then `trama project :migrate` again to finish. On that
rerun, a repository with an unpushed migration pointer commit (subject
`chore(trama): migrate loom pointer`) is pushed even if its pointer was
committed earlier; a skipped or failed push warns with the repository name,
and a repository without such a commit gets no push and no warning. Any failed
push keeps the commit and continues with the other repositories, warning
`W_PUSH_FAILED` with the repository name; the command still exits 0.

The full guide is in
`loom/documents/guides/MIGRATING-FROM-V0.md` in the loom. To adopt an existing
project with its own repositories, see
[adopting-existing-projects.md](adopting-existing-projects.md).

## Skills in layers

Importing skills into a layer while `main` still selects `"*"` warns
`W_KNOWLEDGE_SKILLS_ALL`; the command continues. Use
`trama skill :segregate --dry-run` to preview replacing the wildcard with the
pool skills that no layer selects explicitly, then `trama skill :segregate`.

## Normalizing imported knowledge

Every import records what it wrote in
`knowledge/main/context/imported/ledger.json`. The builtin
`/cmd-trama-normalize` command uses it to tell imported material from the rest.

1. Run the import:

   ```powershell
   trama knowledge :import --from repo --clean no api
   ```

2. Open your agent in the repository and run `/cmd-trama-normalize`.
3. Review the report and the pending paths:

   ```powershell
   trama knowledge :imports
   trama knowledge :imports --all
   ```

4. Publish the loom:

   ```powershell
   trama loom :push
   ```

`knowledge :imports` shows pending entries with path, kind, source, date and
whether the file is unchanged, changed or missing. `knowledge :settle "<path>"`
marks one path settled; `--all` marks every pending one. The command never
deletes files: it only updates the ledger. `project :builtins --disable
"cmd-trama-normalize"` hides the builtin on this machine.

## Moving repositories to another organization

1. Transfer the repositories and the loom in GitHub. GitHub keeps redirects for
   a while, but the URLs in `loom.json` and in the pointers must be updated.
2. Change the loom origin and rewrite every repo pointer:

   ```powershell
   trama loom :relocate "https://github.com/<org>/<loom>.git" --dry-run
   trama loom :relocate "https://github.com/<org>/<loom>.git"
   ```

   Repos without a clone are reported with `W_RELOCATE_MISSING_CLONE`; run
   `trama repo :fetch` and repeat. `--dry-run` writes nothing.
3. For each repository, update its URL in `loom.json` and its clone origin:

   ```powershell
   trama repo :relocate --name "api" "https://github.com/<org>/api.git"
   ```

4. Publish the loom manifest:

   ```powershell
   trama loom :push
   ```
