# Getting started

Trama requires git 2.30 or newer on Windows 10/11 or Linux.

## 1. Create the loom repository

Create an **empty** repository on GitHub (no README, no license) and copy its
URL. The loom holds the shared knowledge; each code repository only gets a
pointer.

## 2. Install Trama

PowerShell:

```powershell
irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1 | iex
```

bash:

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh
```

The installer asks whether to enable tab completion and, if you accept, adds a
marked block to your shell profile (PowerShell 5.1/7 on Windows; bash, zsh or
fish on Linux). Answering no, or setting `TRAMA_COMPLETION=no`, installs without
touching the profile; without a terminal or in CI (default `ask`) it changes
nothing and prints how to enable it. See
[completion.md](completion.md) for details and the checks that can stop the
installer without changing anything.

On Linux the default folder `~/.local/bin` is also added to the shell profile
with a marked `# >>> trama path >>>` block when it is not already in `PATH`,
independently of `TRAMA_COMPLETION` and without asking; the installer prints
the `source` command to load it. With `TRAMA_INSTALL_DIR` the profile is not
edited and the installer prints the command to add that folder instead.
Uninstall keeps the PATH block because `~/.local/bin` may be shared with other
programs. On Windows the default folder still goes into the user PATH; with
`TRAMA_INSTALL_DIR` the installer prints, without running it, a PowerShell 5.1
command that adds the folder safely.

To pin the installed release, set environment variables before running the
installer:

- `TRAMA_VERSION`: `N.N.N` or `vN.N.N` (also `V`), with an optional
  `-[0-9A-Za-z.]+` suffix; empty or `latest` installs the latest. Any other
  value stops the installer before downloading.
- `TRAMA_FAMILY`: `cherenkov` or `legacy` (the unnamed numeric formats `-1` and
  `-2`), case-insensitive.
- `TRAMA_FORMATS`: comma-separated `type=version` pins for `loom`, `knowledge`,
  `mcp`, `pointer`, `state`, `ledger` and `config`. A version is `N`, `-N`
  (legacy) or `<family>-N`; empty entries (such as a trailing comma) are
  ignored. An unknown type, an invalid shape, two different values for a type,
  or a family different from `TRAMA_FAMILY` or from another entry is an error.

Unset variables impose no restriction. With `TRAMA_FAMILY` or `TRAMA_FORMATS`
the installer picks the newest release in its built-in release table that
satisfies every pin, prints the chosen version and the formats it writes, and
uses that release's download URL; a bare `N` accepts either family (`loom=2`
resolves to 1.7.0, `loom=1` to 2.1.0). With `TRAMA_VERSION` as well, that
version must be in the table and satisfy the pins; the error shows what that
version writes. If no release matches, the installer stops and says that
nothing was installed or changed. All checks finish before asking, downloading
or writing anything. The resolved version decides whether tab completion is
offered (1.5.0 or newer). `TRAMA_DOWNLOAD_BASE` still overrides the URL. If the
download fails, the message names the version and says that nothing was
installed.

## 3. Create the project

Run this outside any git repository.

PowerShell:

```powershell
trama project :new --loom-remote "<loom-url>" demo
Set-Location demo
```

bash:

```bash
trama project :new --loom-remote "<loom-url>" demo
cd demo
```

## 4. Add the code repositories

```powershell
trama repo :add "<repo-url>"
```

```bash
trama repo :add "<repo-url>"
```

## 5. Add shared knowledge

Edit `loom/knowledge/main/`: `AGENTS.md`, `context/`, `commands/`, `agents/`,
`adapters/`, `mcp/` and `templates/`; the skill pool is `loom/skills/`. Canonical
commands and subagents are translated for each agent.

## 6. Activate the agents

The default mode is `repo`; the agent lives in each repository:

```powershell
trama agent :add "claude"
```

```bash
trama agent :add "claude"
```

For a single project-level agent that sees everything:

```powershell
trama agent :add --mode project "claude"
```

## 7. Publish and join

```powershell
trama loom :push
```

A teammate joins with:

```powershell
trama project :join --dir "." "<loom-url>"
trama agent :add "claude"
```

bash:

```bash
trama project :join --dir "." "<loom-url>"
trama agent :add "claude"
```

`--dir` is the parent folder: Trama creates `<dir>/<name from loom.json>` and
prints that destination before cloning the repositories.

## 8. Verify

```powershell
trama project :status
trama repo :check
trama project :doctor
```

## Notes

- **Claude Worktree (H-51):** a Worktree session only sees tracked files, so
  Trama materializations under `.claude/` may not appear. Use a normal session.
- **Migrating a v0.0.0 instance:** see
  [import-and-migration.md](import-and-migration.md) and the guide
  `loom/documents/guides/MIGRATING-FROM-V0.md` in the loom.
- **Adopting an existing project:** see
  [adopting-existing-projects.md](adopting-existing-projects.md) for the
  pre-flight checklist, old pointers, imports and agent modes.
- Imported commands and subagents start under
  `loom/knowledge/main/context/imported/`; move the ones you keep into
  `commands/` and `agents/`.
