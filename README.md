<p><img src="docs/assets/trama-logo-3x3.svg" alt="Trama" width="120"></p>

# Trama

Trama shares the knowledge of your AI agents (instructions, skills, commands,
subagents, documents and tools) across every repository of a project, without
polluting those repositories. The knowledge lives in its own git repository, the
**loom**; each code repository only receives a small pointer.

Requires git 2.30 or newer. Windows 10/11 and Linux.

## Install

PowerShell (Windows):

```powershell
irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1 | iex
```

bash (Linux):

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh
```

Uninstall (PowerShell, keep the session open):

```powershell
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1))) -Uninstall
```

Uninstall (bash):

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh -s -- --uninstall
```

The installers ask before enabling tab completion: `Enable tab completion for
<shell>? It adds a marked block to <file>. [y/N]`. Answer yes to add a marked
block to the profile, or no to skip it (an explicit no also removes Trama's
block if present). Non-interactive installs change no profile and only print how
to enable it; use `TRAMA_COMPLETION=yes|no|ask` to choose explicitly. Uninstall
removes only the block. The binary itself never edits profiles. See
[Tab completion and help](docs/en/completion.md) (also
[en español](README.es.md#instalación)).

The installers can pin the release: `TRAMA_VERSION` (with or without a leading
`v`), `TRAMA_FAMILY` (`cherenkov` or `legacy`) and `TRAMA_FORMATS`
(comma-separated `type=version` pins for `loom`, `knowledge`, `mcp`, `pointer`,
`state`, `ledger` and `config`). The newest release in the installer's release
table that satisfies every pin is chosen; if none does, nothing is installed or
changed. On Linux, the default `~/.local/bin` folder is added to the shell
profile with a marked `# >>> trama path >>>` block when it is missing from
`PATH` (uninstall keeps it); with `TRAMA_INSTALL_DIR` the profile is not edited
and the command is printed instead. See
[Getting started](docs/en/getting-started.md#2-install-trama).

## Five-minute start

```bash
trama project :new --loom-remote https://github.com/<org>/<loom> demo
cd demo
trama repo :add https://github.com/<org>/<repo>
trama agent :add --mode project claude
trama loom :push
```

A teammate joins with:

```bash
trama project :join https://github.com/<org>/<loom> --dir .
trama agent :add --mode project claude
```

## Documentation

- [Getting started](docs/en/getting-started.md)
- [Concepts](docs/en/concepts.md)
- [Commands](docs/en/commands.md)
- [Tab completion and help](docs/en/completion.md)
- [MCP servers](docs/en/mcp.md)
- [JSON output](docs/en/json.md)
- [Errors and warnings](docs/en/errors.md)
- [Importing an old v0.0.0 instance](docs/en/import-and-migration.md)
- [Upgrading to 2.0](docs/en/upgrading-to-2.0.md)
- [Adopting an existing project](docs/en/adopting-existing-projects.md)
- [Security](docs/en/security.md)

Spanish: [README.es.md](README.es.md) and [docs/es/](docs/es/).
