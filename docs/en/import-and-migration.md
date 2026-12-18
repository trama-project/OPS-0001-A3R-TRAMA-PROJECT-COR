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
source. The full guide is in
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
