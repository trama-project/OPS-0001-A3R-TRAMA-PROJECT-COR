# Contributing

## Build and test

```bash
go build ./...
go vet ./...
go test ./...
gofmt -l .   # must be empty
```

Only the Go standard library is allowed; adding a dependency requires prior
agreement. Tests never use the network: git remotes are bare repositories in
`t.TempDir()` and `file://` is enabled only by an injected URL policy, never by
the binary.

## Rules

- No commit, tag or push is made by the agent; the maintainer does it.
- Everything written inside a code repository goes through `internal/guard`.
  Never overwrite a tracked or unmanaged file; never delete a clone or a local
  edit.
- Messages come from `internal/i18n`, never hardcoded user text.
- Never execute imported files, skill scripts or anything from `tools/`.
- Keep the grammar and the canonical file formats stable; new behavior goes
  through tests and documentation. A format change uses a family plus a version
  and ships with its forward migration (ADR0006); Trama reads the formats it
  knows and writes only the current one.

## Versioning

The version follows the scope of the change, not its diff size (ADR0003):

- **vN.x.x — structural changes:** many large changes that affect several main
  topics of Trama (orchestrators, its own console, advanced git tooling,
  harness-like behavior).
- **vx.N.x — focused structural changes:** one flow or feature area, a new agent
  adapter, a new kind of skill, a single integration with the existing
  architecture.
- **vx.x.N — fixes:** bugs, tests, small file changes, a command that extends an
  existing one, small pending items not included in other batches.

File formats (`format: N`) are independent of the tool version; every format
change ships with its migration.

Each release adds its row to the release table in both `install.sh` and
`install.ps1`, identically between `# >>> trama release table >>>` and
`# <<< trama release table <<<`: one line per release, in ascending order, with
`version family loom knowledge mcp pointer state ledger config` (`-` when the
release does not write that file). Tests check that both tables match, that the
last row matches the supported format of every file type and the first section
of `CHANGELOG.md`.

Before tagging, classify the change with those three questions, bump the
corresponding digit, replace the `unreleased` date in `CHANGELOG.md`, and only
then create the tag.

## Releasing

1. Replace the `unreleased` date of the version being released in
   `CHANGELOG.md` (`## [x.y.z] - YYYY-MM-DD`) before creating the tag (the
   release workflow extracts that section), and add the release row to the
   table in `install.sh` and `install.ps1`.
2. Commit and push `main`, then create and push the annotated tag `vX.Y.Z`.
3. The workflow builds the four binaries, writes `SHA256SUMS` and creates a
   **draft** release. Review it and publish it manually.

## Pull requests

Describe the change, the tests run and any user-visible behavior. Update
`CHANGELOG.md`, the affected docs and the SPEC when the contract changes.
