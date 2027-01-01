# Team workflow

- Publish loom changes with `trama loom :push`; receive them with
  `trama loom :pull`.
- `loom :push` refuses secrets and changed files over 100 MB, commits only the
  loom and never forces. If the remote is ahead it asks for `:pull`.
- `loom :pull` refuses a dirty loom, validates the remote formats, fast-forwards
  only and re-materializes the agents. New repos are reported but not cloned;
  removed repos undo only their recorded materializations and keep the clone.
- `repo :check` reads each repo's remote pointer and reports
  `ok`, `missing`, `foreign`, `invalid`, `unreachable` or `no-clone`.
- `project :migrate` checks every pending pointer before writing, backs up
  `.trama/backup/` (including the import ledger), applies pending format
  migrations and commits all pointers before pushing them. If the first commit
  fails it restores everything; if a later commit fails it keeps earlier
  commits and migrated files and restores the uncommitted pointers, with
  `trama loom :push` and `trama project :migrate` as the remedy. A failed push
  warns with the repository name and continues. Publish with `loom :push`.
- `project :doctor` reports pending migrations, pointer mismatches and
  unexpected agent files.
- **Migrating the team to Cherenkov:** every member updates Trama to 2.0 first,
  because Trama 1.7.0 does not understand `"format": "cherenkov-1"` and answers
  "invalid format" (`E_FORMAT_INVALID`). One member runs `trama project :migrate`
  (it migrates `loom.json`, every `knowledge.json`, MCP files, pointers,
  `state.json`, the ledger and the global config to `cherenkov-1`), then
  publishes the loom with `trama loom :push`. `project :migrate` commits and
  pushes the migrated pointers; a failed push warns `W_PUSH_FAILED` and can be
  retried after `loom :push`. The other members pull the loom with
  `trama loom :pull` and each repository with `git pull`. If someone pulled a
  migrated pointer while their loom was still pending, blocked commands answer
  `error.migrate.pending_pull`: run `loom :pull`; if the loom is already current,
  ask the migrator to publish it with `loom :push` or run `project :migrate`. If
  `project :migrate` finds a pointer already migrated on the remote, it stops
  before backing up with `error.migrate.pointer_remote`: run `git pull` in that
  repository and repeat. While a project has old formats, `:doctor` and
  `:status` only warn; every other project command stops with
  `E_MIGRATE_PENDING` except `loom :pull`, `loom :push`, `project :join`,
  `project :migrate`, `help`, `--version`, `config` and completion.

```bash
trama loom :pull
trama repo :check
trama project :doctor
```
