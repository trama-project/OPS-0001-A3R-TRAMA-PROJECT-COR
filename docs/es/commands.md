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

Trama pregunta solo en un terminal real. Una tubería, un archivo redirigido,
`< /dev/null` (Linux) o `< NUL` (Windows) cuentan como sin terminal, así que las
preguntas toman su respuesta no interactiva y git se ejecuta con
`GIT_TERMINAL_PROMPT=0`.

Un archivo de proyecto legible de una familia de formato desconocida (por
ejemplo `casimir-1`) avisa `W_FORMAT_FAMILY_UNKNOWN` una vez por comando y
familia y se lee; un comando que fuera a escribirlo o borrarlo, `project :migrate`
y `loom :push` se detienen con `E_FORMAT_NEWER` antes de cualquier efecto, y
`project :status`/`:doctor` salen con 0. `cherenkov-2` detiene todos los
comandos, y la configuración global se ignora con su aviso propio.

## project

- `project :new <nombre>` — crea un proyecto y su loom. `--loom-remote <url>`.
  ```bash
  trama project :new --loom-remote https://github.com/x/loom demo
  ```
- `project :join <url>` — se une a un loom existente. `--from loom|repo` (loom),
  `--dir <carpeta padre>` (`.`), `--transport ssh|https` (ninguno: la URL tal
  cual); el proyecto se crea en `<padre>/<nombre del loom.json>`.
  ```powershell
  trama project :join https://github.com/x/loom --dir .
  ```
- `project :link` — re-materializa todos los agentes activos y quita archivos obsoletos de Trama. `--missing ask|fetch|abort`. Las copias generadas de comandos, subagentes y builtins se reconstruyen siempre, aunque estén editadas; un destino versionado en git no se sobrescribe.
- `project :unlink` — quita todas las materializaciones y deja los agentes activos.
- `project :status` — estado offline del loom, los repos y los agentes.
- `project :doctor` — diagnóstico, versiones de agentes y hallazgos (`materialization.stale` sugiere `project :link`).
- `project :migrate` — respalda los archivos del proyecto y aplica las migraciones de formato pendientes (incluida la configuración global), comitea los punteros migrados y re-materializa los agentes. Comprueba que el loom está limpio y no atrasado respecto a `origin` solo cuando hay un archivo bajo `loom/` pendiente; con solo estado, punteros o la configuración global pendientes no revisa el loom. Cuando el proyecto está al día, sigue reintentando los commits de puntero sin publicar (nunca con `--dry-run`) y recuerda publicar el loom migrado cuando un archivo versionado de formato modificado tiene un formato más nuevo que `HEAD`. `--dry-run` muestra el plan sin escribir ni usar la red; `network_pending` solo es verdadero cuando hay un archivo del loom pendiente.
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
  Para escribir un mensaje en varias líneas, en **bash** o **PowerShell**
  escribe `--message "`, pulsa Enter, escribe las líneas y cierra con `"` (la
  comilla de cierre no tiene que ir sola en su línea). Una línea en blanco tras
  la primera deja la primera como título del commit. En bash y en PowerShell un
  `$` literal exige un mensaje entre `'...'`, y para escribir comillas
  interiores en varias líneas abre con `--message '` y cierra con `'`. En bash
  una comilla dentro de un mensaje `"..."` se escribe `\"`, o usa un mensaje
  entre `'...'` con una `"` normal (un `\"` dentro de `'...'` conserva la
  barra). En Windows PowerShell 5.1 una comilla dentro del mensaje se escribe
  `\"` y solo funciona dentro de un mensaje entre `'...'`: una `"` normal dentro
  de `'...'` se pierde sin aviso; PowerShell 7.3 o posterior pasa una `"` normal
  dentro de `'...'` tal cual, sin barra. `cmd.exe` no puede escribir un mensaje
  en varias líneas: usa PowerShell (Trama rechaza una comilla sin cerrar en
  `loom :push` con `E_CLI_UNCLOSED_QUOTE`). CRLF y CR sueltos pasan a LF, los
  saltos de línea de los extremos se quitan, un mensaje en blanco se rechaza con
  `E_CLI_INVALID_VALUE` (`error.cli.message_blank`) antes de preparar el índice,
  comitear o empujar, y las líneas que empiezan por `#` se conservan.
  ```bash
  trama loom :push --message "Resumen

  Detalle con \"comillas\""
  ```
  ```powershell
  trama loom :push --message 'Resumen

  Detalle con $ literal'
  ```
- `loom :relocate <url>` - cambia el origen del loom y reescribe los pointers; reanudable. `--dry-run`, `--from <url-vieja>` cuando el origin ya es la URL nueva.

## repo

- `repo :add <url>` — clona un repositorio y escribe su pointer. `--name <nombre>`.
- `repo :fetch` — clona los repositorios del manifest que faltan.
  `--transport ssh|https` (ninguno: cada URL tal cual). Los clones existentes no
  se tocan y no producen avisos.
- `repo :remove <nombre>` — quita el pointer y la entrada del manifest; el clon se conserva.
- `repo :list` — lista repositorios y si tienen clon.
- `repo :check` — comprueba el pointer remoto de cada repositorio.
- `repo :relocate --name <repo> <url>` - cambia la URL de un repositorio en loom.json y el origen del clon.

### Elegir SSH o HTTPS al clonar

`--transport ssh|https` en `project :join` y `repo :fetch` elige la forma de la
URL que se pasa a `git clone`; no se recuerda en ningún sitio y sin la opción
cada URL se clona tal cual. Con `--transport ssh`,
`https://host[:443]/ruta` pasa a `git@host:ruta`. Con `--transport https`,
`git@host:ruta`, `ssh://git@host[:22]/ruta` y `ssh://host[:22]/ruta` pasan a
`https://host/ruta` (una URL `ssh://` sin usuario se convierte; HTTPS no lleva
usuario). El host y la ruta se conservan como están escritos, incluido `.git`.
Una URL que ya está en el transporte pedido se usa tal cual sin aviso, aunque
tenga otro puerto u otro usuario.

Estos casos se clonan tal cual y avisan `W_TRANSPORT_UNCHANGED`: un puerto
distinto del estándar, un usuario SSH distinto de `git`, un host IPv6, una ruta
que empieza por `~` (o por `/` en la forma `git@host:ruta`), una ruta con `%`,
`?`, `#` o `\`, y cualquier otro esquema. Azure DevOps y cualquier host cuya
ruta SSH difiera de la HTTPS no están soportados. La URL convertida solo se usa
para `git clone` y queda en el `origin` del clon; `loom.json`, los punteros y
`state.json` conservan la URL original. Un `repo :add` posterior escribe en el
puntero la URL del `origin` del loom de ese miembro, como hasta ahora.

Con la configuración de git, `pushInsteadOf` es seguro: con `--transport https`
el clon va por HTTPS y los push salen por la regla, mientras que con
`--transport ssh` todo va por SSH. `url.insteadOf` reescribe incluso la forma
elegida con `--transport` y, como los alias de host SSH, no se recomienda.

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
  (main), `--dry-run`. Con un terminal real y varias opciones utilizables de
  `server.json` pregunta cuál usar, y pregunta qué variables opcionales incluir
  (sin terminal —por ejemplo una tubería, `< /dev/null` o `< NUL`— o con
  `--json` se omiten y se listan). Escribe solo el archivo canónico e imprime
  las variables que faltan con un comando para definir cada una.
- `mcp :show [--main | --knowledge <capa>] [--hide | --reveal] [<nombre>]` —
  sin nombre, todos los servidores agrupados por capa (main primero y luego en
  orden alfabético, capas sin servidores omitidas); con nombre, capa, ruta,
  definición canónica con secretos enmascarados, sistemas, repositorios,
  confianza, baja personal, variables con etiquetas fijas de estado
  (`[DEFINED - SET]`, `[DEFINED - UNSET]`, `[UNDEFINED - UNSET]`) y traducciones
  para Claude Code y OpenCode. `--main` y `--hide` son el valor por defecto de
  sus pares; `--reveal` muestra los valores solo en un terminal real, las
  traducciones sin máscara conservan las referencias, y se rechaza con `--json`
  o con la salida estándar que no es un terminal (`E_MCP_REVEAL`). Nunca
  escribe nada. Solo lectura.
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
