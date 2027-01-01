# Comandos

Las banderas globales van antes del sujeto: `--help`, `--version`,
`--lang <en|es>`, `--colorfull`, `--offcolor`, `--json`.
`trama <sujeto> --help` y `trama <sujeto> :<acción> --help` muestran ayuda
detallada con ejemplos. `--help` admite además los alias `-help`, `--h`, `--?`,
`-h`, `-?`, `/h` y `/?`, y debe ser el último token (`E_CLI_HELP_TRAILING`). El
autocompletado está documentado en [completion.md](completion.md).

Los modificadores booleanos aceptan tres formas: `--flag`, `--flag=true|false`
y `--flag true|false`. El token siguiente a un booleano sin valor se toma como
su valor solo si es exactamente `true` o `false`. Para pasar un argumento llamado
literalmente `true` o `false` tras un booleano sin valor, usa `--`, por ejemplo
`knowledge :import --dry-run -- true` o `knowledge :import --dry-run=true true`.

Los ejemplos indican el shell: **PowerShell** o **bash**.

## project

- `project :new <nombre>` — crea un proyecto y su loom. `--loom-remote <url>`.
  ```bash
  trama project :new --loom-remote https://github.com/x/loom demo
  ```
- `project :join <url>` — se une a un loom existente. `--from loom|repo` (loom),
  `--dir <carpeta padre>` (`.`); el proyecto se crea en
  `<padre>/<nombre del loom.json>`.
  ```powershell
  trama project :join https://github.com/x/loom --dir .
  ```
- `project :link` — re-materializa todos los agentes activos y quita archivos obsoletos de Trama. `--missing ask|fetch|abort`. Las copias generadas de comandos, subagentes y builtins se reconstruyen siempre, aunque estén editadas; un destino versionado en git no se sobrescribe.
- `project :unlink` — quita todas las materializaciones y deja los agentes activos.
- `project :status` — estado offline del loom, los repos y los agentes.
- `project :doctor` — diagnóstico, versiones de agentes y hallazgos (`materialization.stale` sugiere `project :link`).
- `project :migrate` — respalda los archivos del proyecto y aplica las migraciones de formato pendientes (incluida la configuración global), comitea los punteros migrados y re-materializa los agentes. `--dry-run` muestra el plan sin escribir ni usar la red.
- `project :builtins` — lista los comandos incluidos con Trama.
  `--disable <nombre>` / `--enable <nombre>`.

## loom

- `loom :pull` — trae el loom y re-materializa los agentes.
- `loom :push` - comitea y publica el loom. `--message <texto>`.
  Las migraciones pendientes se muestran como aviso y no bloquean el push;
  ejecuta `project :migrate` después y vuelve a publicar. Antes de comitear
  rechaza archivos cambiados de más de 100 MB (`E_LOOM_FILE_TOO_LARGE`) y
  archivos que parecen secretos (`E_LOOM_SECRET_SUSPECT`); sácalos o usa Git LFS
  por tu cuenta. Los archivos borrados no bloquean el push.
- `loom :relocate <url>` - cambia el origen del loom y reescribe los pointers; reanudable. `--dry-run`, `--from <url-vieja>` cuando el origin ya es la URL nueva.

## repo

- `repo :add <url>` — clona un repositorio y escribe su pointer. `--name <nombre>`.
- `repo :fetch` — clona los repositorios del manifest que faltan.
- `repo :remove <nombre>` — quita el pointer y la entrada del manifest; el clon se conserva.
- `repo :list` — lista repositorios y si tienen clon.
- `repo :check` — comprueba el pointer remoto de cada repositorio.
- `repo :relocate --name <repo> <url>` - cambia la URL de un repositorio en loom.json y el origen del clon.

## agent

- `agent :add <agente>` — activa y materializa un agente.
  `--mode repo|project`, `--repos <a,b>|all`, `--missing ask|fetch|abort`.
- `agent :remove <agente>` — desactiva y quita sus materializaciones.
- `agent :list` — agentes declarados y activos.

## skill

- `skill :add <origen>` — agrega una skill al pool.
  `--from git|path`, `--path <subcarpeta>`, `--ref <rama|tag|sha>`,
  `--knowledge <k>` (main).
- `skill :update <id>` - refresca una skill desde su origen registrado; un sha fijado no se mueve, `--ref` lo cambia.
- `skill :list` — pool, origen, selección y agentes.
- `skill :remove <id>` — quita una skill y sus materializaciones.
- `skill :enable <id>` / `skill :disable <id>` — añade o quita una skill en la
  selección de un knowledge. `--knowledge <k>` (main).
- `skill :segregate` — sustituye la selección `"*"` de `main` por las skills del
  pool que ninguna capa selecciona explícitamente y re-materializa; muestra la
  lista nueva de `main` y lo que deja de recibir cada repositorio. `--dry-run`
  muestra el plan sin escribir. Un `main` explícito o un loom de una sola capa
  no cambian.

## knowledge

- `knowledge :new <k>` — crea una capa vacía en `loom/knowledge/<k>/`.
- `knowledge :assign --to <k> <repo>` — asigna un repositorio a una capa;
  `--to main` quita la asignación.
- `knowledge :list` — capas, repositorios, skills, comandos y MCP.
- `knowledge :remove <k>` — lista los archivos y borra una capa sin repositorios
  tras confirmar.
- `knowledge :import <origen>` — importa conocimiento existente en una capa.
  `--from repo|path`, `--as knowledge|documents|tools`, `--clean ask|yes|no`,
  `--into <k>` (main), `--dry-run`.
- `knowledge :imports` — rutas importadas pendientes de normalizar; `--all`
  incluye las resueltas.
- `knowledge :settle <ruta>` — marca una ruta importada como resuelta; `--all`
  marca todas las pendientes.

## mcp

- `mcp :add` — define un servidor desde un bloque pegado, `--file` (nunca como
  argumento) o un `server.json` del registro MCP; `--name` para un único
  servidor sin nombre, renombrado o derivado de `server.json`, `--knowledge`
  (main), `--dry-run`. Con terminal y varias opciones utilizables de
  `server.json` pregunta cuál usar, y pregunta qué variables opcionales incluir
  (sin terminal o con `--json` se omiten y se listan). Escribe solo el archivo
  canónico e imprime las variables que faltan con un comando para definir cada
  una.
- `mcp :show <nombre>` — por capa: ruta, definición canónica con secretos
  enmascarados, sistemas, repositorios, confianza, baja personal, variables y
  traducciones para Claude Code y OpenCode. Solo lectura.
- `mcp :remove <nombre>` — borra el archivo canónico tras confirmar; sin
  `--knowledge` debe existir en exactamente una capa. No toca archivos de
  agentes ni estado; ejecuta `project :link` después.
- `mcp :list` — servidores del equipo, repos, comando o URL, referencias,
  confianza, opt-out personal y los agentes que recibe cada uno.
- `mcp :disable <nombre>` — lo oculta en esta máquina y re-materializa.
- `mcp :enable <nombre>` — lo vuelve a mostrar; un servidor local pide
  confianza primero.

## config

- `config :lang [<código>]` - muestra o fija el idioma de la interfaz.
- `config :completion <shell>` - imprime por stdout el script de registro del
  autocompletado para `powershell`, `bash`, `zsh` o `fish`.

## help

- `help` - lista los temas de ayuda.
- `help :layers`, `help :mcp`, `help :completion`, `help :modes` - guías
  breves en consola que remiten a `docs/{en,es}/`.
