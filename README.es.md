<p><img src="docs/assets/trama-logo-3x3.svg" alt="Trama" width="120"></p>

# Trama

Trama comparte el conocimiento de tus agentes de IA (instrucciones, skills,
comandos, subagentes, documentos y herramientas) entre todos los repositorios de
un proyecto, sin ensuciar esos repositorios. El conocimiento vive en su propio
repositorio git, el **loom**; cada repo de código solo recibe un pointer.

Requiere git 2.30 o superior. Windows 10/11 y Linux.

## Instalación

PowerShell (Windows):

```powershell
irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1 | iex
```

bash (Linux):

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh
```

Desinstalar (PowerShell, sin cerrar la sesión):

```powershell
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1))) -Uninstall
```

Desinstalar (bash):

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh -s -- --uninstall
```

Los instaladores preguntan antes de activar el autocompletado: `Enable tab
completion for <shell>? It adds a marked block to <file>. [y/N]`. Responde sí
para añadir un bloque marcado al perfil, o no para omitirlo (un no explícito
también quita el bloque de Trama si existía). La instalación no interactiva no
toca ningún perfil y solo explica cómo activarlo; usa
`TRAMA_COMPLETION=yes|no|ask` para elegirlo explícitamente. Desinstalar quita
solo el bloque. El binario nunca edita perfiles. Detalle en
[Autocompletado y ayuda](docs/es/completion.md).

Los instaladores permiten fijar la release: `TRAMA_VERSION` (con o sin `v`
inicial), `TRAMA_FAMILY` (`cherenkov` o `legacy`) y `TRAMA_FORMATS` (lista de
`tipo=versión` para `loom`, `knowledge`, `mcp`, `pointer`, `state`, `ledger` y
`config`). Se elige la release más nueva de la tabla del instalador que cumple
todos los pines; si ninguna cumple, nada se instala ni cambia. En Linux, la
carpeta por defecto `~/.local/bin` se añade al perfil de shell con un bloque
marcado `# >>> trama path >>>` cuando no está en `PATH` (desinstalar lo
conserva); con `TRAMA_INSTALL_DIR` no se edita el perfil y se muestra el comando.
Ver [Primeros pasos](docs/es/getting-started.md#2-instala-trama).

## Inicio en cinco minutos

```bash
trama project :new --loom-remote https://github.com/<org>/<loom> demo
cd demo
trama repo :add https://github.com/<org>/<repo>
trama agent :add --mode project claude
trama loom :push
```

Un compañero se une con:

```bash
trama project :join https://github.com/<org>/<loom> --dir .
trama agent :add --mode project claude
```

## Documentación

- [Primeros pasos](docs/es/getting-started.md)
- [Conceptos](docs/es/concepts.md)
- [Comandos](docs/es/commands.md)
- [Autocompletado y ayuda](docs/es/completion.md)
- [Servidores MCP](docs/es/mcp.md)
- [Salida JSON](docs/es/json.md)
- [Errores y avisos](docs/es/errors.md)
- [Importar una instancia v0.0.0](docs/es/import-and-migration.md)
- [Actualizar a 2.0](docs/es/upgrading-to-2.0.md)
- [Adoptar un proyecto existente](docs/es/adopting-existing-projects.md)
- [Seguridad](docs/es/security.md)

English: [README.md](README.md) and [docs/en/](docs/en/).
