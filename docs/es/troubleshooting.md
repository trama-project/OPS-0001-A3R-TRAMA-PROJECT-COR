# Solución de problemas

- **Cambiar el modo de un agente**: un agente tiene un solo modo a la vez,
  `repo` o `project`. `agent :add` sobre un agente activo responde
  `E_AGENT_ACTIVE` con su modo actual; quítalo con `trama agent :remove
  <agente>` y vuelve a agregarlo con `trama agent :add --mode <repo|project>
  <agente>`.
- **Junctions y Modo para desarrolladores**: Trama prueba el soporte de enlaces
  una vez por comando. Si no está disponible usa `copy` y avisa
  `W_STRATEGY_FALLBACK`; no hace falta Modo para desarrolladores.
- **Worktree de Claude (H-51)**: una sesión Worktree solo ve archivos
  versionados, así que las materializaciones bajo `.claude/` pueden no aparecer.
  Usa una sesión normal o la copia propia del repo mientras se investiga.
- **Rutas con espacios**: soportadas; los imports de Claude escapan los espacios
  con `\ `.
- **Credenciales de git**: Trama nunca las guarda. Los comandos de red heredan la
  terminal cuando stdin es un terminal real; una tubería, un archivo redirigido,
  `< /dev/null` (Linux) o `< NUL` (Windows) no lo son, y git usa
  `GIT_TERMINAL_PROMPT=0`.
- **Elegir SSH o HTTPS al unirse**: `project :join` y `repo :fetch` aceptan
  `--transport ssh|https` para los clones nuevos; no se recuerda nada y sin la
  opción cada URL se clona tal cual. Con `--transport ssh`,
  `https://host[:443]/ruta` pasa a `git@host:ruta`; con `--transport https`,
  `git@host:ruta`, `ssh://git@host[:22]/ruta` y `ssh://host[:22]/ruta` pasan a
  `https://host/ruta`; el host y la ruta se conservan como están escritos,
  incluido `.git`. Una URL que ya está en el transporte pedido se usa tal cual
  sin aviso. No se convierten puertos distintos del estándar, otro usuario SSH,
  hosts IPv6, rutas que empiezan por `~` (o por `/` en `git@host:ruta`), rutas
  con `%`, `?`, `#` o `\`, ni otros esquemas: se clonan tal cual con aviso
  `W_TRANSPORT_UNCHANGED`. Azure DevOps y los hosts cuya ruta SSH difiere de la
  HTTPS no están soportados. La URL convertida solo va a `git clone` y a su
  `origin`; `loom.json`, los punteros y `state.json` conservan la URL original,
  y un `repo :add` posterior escribe en el puntero la URL del `origin` del loom
  de ese miembro, como hoy. `pushInsteadOf` es seguro (con `--transport https`
  el clon va por HTTPS y los push salen por la regla; con `--transport ssh`
  todo va por SSH); `url.insteadOf` reescribe incluso la forma elegida y, como
  los alias de host SSH, no se recomienda.
- **Remoto adelantado**: `loom :push` responde `E_LOOM_BEHIND`; ejecuta
  `loom :pull` antes.
- **Loom sucio**: `loom :pull` responde `E_LOOM_DIRTY`; comitea con
  `loom :push` o descarta los cambios a mano. `project :migrate` (también
  `--dry-run`) solo exige un loom limpio, y solo comprueba que no está atrasado
  respecto a `origin`, cuando hay un archivo bajo `loom/` pendiente; con solo
  estado, punteros o la configuración global pendientes los migra sin revisar
  el loom.
- **Archivo de agente sin actualizar**: nunca se sobrescribe un destino
  versionado o ajeno (`W_TARGET_TRACKED`/`W_TARGET_EXISTS`); una copia editada
  se conserva (`W_LOCAL_EDIT`). Revisa `project :doctor`.
- **Archivo MCP dañado**: un archivo MCP canónico ilegible o sin `format`
  válido se omite con `W_MCP_INVALID` y su ruta relativa; se retira su
  materialización y el comando continúa. Corrige el JSON en
  `loom/knowledge/<capa>/mcp/<nombre>.json`. `loom :push` rechaza un archivo MCP
  cambiado que no puede revisar —JSON inválido, clave duplicada en cualquier
  objeto, raíz que no es un objeto, campo de primer nivel desconocido, tipo
  erróneo en un campo conocido, clave de override no permitida u `oauth` con un
  campo desconocido o de tipo erróneo—
  con `E_FORMAT_INVALID` nombrando la ruta y sin mostrar valores, para no
  publicar secretos sin revisar; un `format` más nuevo de una familia conocida
  sigue pidiendo una Trama actualizada (`E_FORMAT_NEWER`), mientras que un
  archivo legible de familia desconocida avisa `W_FORMAT_FAMILY_UNKNOWN` y se
  usa, y uno ilegible se detiene con `E_FORMAT_NEWER` sin contar como dañado (su
  materialización se conserva). `project :migrate` (también `--dry-run`) avisa
  `W_MCP_ARGS_REF` si una definición pendiente tiene un `${` en `args` que no es
  `${NOMBRE}`; no muestra el argumento ni impide migrar, pero corrige esos
  argumentos antes de enlazar.
- **La migración falla tras algunos commits**: `E_MIGRATE_FAILED` dice qué
  repositorios quedaron confirmados (`confirmed`) y qué punteros se restauraron
  (`pending`), con la ruta del respaldo. Ejecuta `trama project :migrate` otra
  vez; si no queda ningún archivo del loom pendiente, termina los punteros que
  faltan sin exigir un loom limpio y deja el loom como estaba. Publica el loom
  migrado con `trama loom :push` cuando quieras. Un push fallido solo avisa
  `W_PUSH_FAILED` con el nombre del repositorio y la migración continúa;
  repetir `project :migrate` ya al día reintenta los commits de puntero sin
  publicar (nunca con `--dry-run`) y vuelve a avisar si sigue fallando u
  omitido. Un commit de migración que ya está en una referencia remota no se
  vuelve a avisar (`git log --format=%s HEAD --not --remotes`), tampoco en una
  rama sin upstream.
- **La migración al día recuerda publicar el loom**: en una ejecución al día,
  `project :migrate` imprime el recordatorio de `trama loom :push` (y `--json`
  pone `loom_unpublished: true`) cuando un archivo versionado de formato del
  loom (`loom.json`, un `knowledge.json` de capa, un archivo MCP canónico o el
  registro) está modificado con un `format` de trabajo posterior al de `HEAD`.
  Tras `loom :push` desaparece; un cambio ajeno del loom o una modificación que
  no sube el formato no lo activa. Un error de lectura se da por falso y nunca
  detiene el comando.
- **Familia de formato desconocida en un proyecto**: un archivo legible de una
  familia desconocida (por ejemplo `casimir-1`) avisa `W_FORMAT_FAMILY_UNKNOWN`
  una vez por comando y familia, nombrando todos los archivos, y los comandos de
  lectura, `project :link` cuando no escribe ese archivo, `project :status` y
  `project :doctor` continúan. Un archivo ilegible, cualquier comando que fuera a
  escribir o borrar uno de esos archivos, `project :migrate` (también
  `--dry-run`) y `loom :push` se detienen con `E_FORMAT_NEWER` antes de cualquier
  efecto. `cherenkov-2` sigue deteniendo todos los comandos. La configuración
  global se sigue ignorando con su aviso propio y sin `W_FORMAT_FAMILY_UNKNOWN`.
- **Los comandos se detienen con `E_MIGRATE_PENDING`**: el proyecto tiene
  archivos antiguos. Ejecuta `trama project :migrate`; `project :doctor` y
  `project :status` solo avisan, y `loom :pull`, `loom :push` (avisa),
  `project :join`, `help`, `--version`, `config` y el autocompletado siguen
  funcionando. Si el mensaje dice `error.migrate.pending_pull`, ejecuta
  `trama loom :pull`; si el loom ya está al día, pide a un compañero que lo
  publique con `trama loom :push` o ejecuta `project :migrate`. Si
  `project :migrate` responde `error.migrate.pointer_remote`, ejecuta `git pull`
  en ese repositorio y repite.
- **Cherenkov y Trama 1.7.0**: la 2.0 escribe `"format": "cherenkov-1"` y Trama
  1.7.0 responde «formato inválido» (`E_FORMAT_INVALID`) al leerlo. Actualiza a
  todo el equipo a 2.0 antes de traer un loom migrado; no hay migración hacia
  atrás. La 2.0 sigue leyendo los formatos numéricos antiguos.
- **Migración de la config global**: `project :migrate` también migra la config
  con un `config.json.bak`; una config dañada, ausente o de familia desconocida
  se ignora, y un fallo de escritura solo avisa `W_CONFIG_WRITE_FAILED` sin
  deshacer la migración del proyecto. Si solo está pendiente la config global
  (o el estado, o los punteros), el loom puede estar sucio o atrasado y la
  migración igualmente se ejecuta. Repetir `project :migrate` sobre un proyecto
  migrado dice «al día» sin tocar ningún byte ni crear respaldo.
- **Falta una variable de un MCP**: al materializar se avisa
  `W_MCP_VAR_MISSING` por cada variable referenciada sin definir de un servidor
  que llega a un agente activo (`project :link` y todo comando que reutilice el
  plan MCP, en texto y `--json`, sin bloquear ni duplicar) y `project :doctor`
  sigue dando su hallazgo una vez. Solo se comprueba la presencia; nunca se lee
  el valor. Define la variable en tu entorno. Una variable sin asignar llega a
  Claude Code como el texto `${VAR}` y a OpenCode vacía. En Windows, tras crear
  o cambiar una variable de usuario, reabre el agente; en OpenCode 2.x, detén su
  servicio en segundo plano o reinicia el equipo (en la validación real, OpenCode
  no vio la variable hasta reiniciar).
- **Pegar un bloque MCP**: `mcp :add` nunca acepta el bloque como argumento
  (`E_CLI_TOO_MANY_ARGS`). Ejecútalo sin bloque (lee stdin) o usa `--file`. En
  un terminal, una valla Markdown pegada termina en su valla de cierre y un
  objeto JSON pegado termina cuando las llaves cierran sin coma final; en stdin
  termina con `Ctrl+D` en Linux o `Ctrl+Z` y Enter en Windows. Si varios bloques
  Markdown tienen servidores, el terminal pide el número; sin terminal o con
  `--json`, deja solo uno. PowerShell 5.1 convierte a ASCII lo que se canaliza:
  prefiere `--file` (acepta UTF-8 y UTF-16 con BOM) o pegar. Tras `mcp :add`,
  define las variables que faltan y ejecuta `trama project :link` (o
  `trama agent :add <agente>` si no hay agente activo). `mcp :remove` sin
  terminal se niega; con `--json` cancela y no borra nada. `mcp :show` enmascara
  los secretos con `***`; un archivo dañado solo muestra su motivo.
- **Revelar valores MCP**: `mcp :show --reveal` solo funciona en un terminal
  real y nunca con `--json`; si no, falla con `E_MCP_REVEAL`. En Git
  Bash/mintty la salida estándar es una tubería, así que usa PowerShell o
  `cmd.exe`. Lo revelado queda en el historial de la consola; un agente que crea
  su propio terminal puede pedirlo.
- **Claude Code lee vacía una credencial remota**: `mcp :add` avisa
  `W_MCP_VAR_CLAUDE_EMPTY` (`name`, `var`) para `ANTHROPIC_API_KEY`,
  `ANTHROPIC_AUTH_TOKEN`, `AWS_BEARER_TOKEN_BEDROCK`, `HTTPS_PROXY` o
  `NPM_TOKEN` referenciadas en `url` o `headers` remotos; revisa el
  comportamiento de ese agente para esas credenciales.
- **Aviso de opción en OpenCode 1.x**: `W_MCP_OPTION_UNSUPPORTED` (`name`,
  `option`) solo aparece con un agente OpenCode 1.x activo.
  `oauth.authServerMetadataUrl` se omite en V1; un objeto `opencode.timeout` se
  reduce a `catalog`, o `startup`, o `execution`. Actualiza OpenCode a 2.x o
  quita la opción si hace falta.
- **Avisos de importación MCP**: `W_IMPORT_MCP_DEFAULT` significa que un
  `${NOMBRE:-defecto}` importado se guardó como `${NOMBRE}` y el defecto se
  descartó; `W_IMPORT_MCP_FIELD` lista nombres de campos descartados u omitidos
  (nunca valores), incluido `oauth` cuando se descarta un bloque `oauth` de
  Claude (salvo `{}` vacío); `W_IMPORT_MCP_SKIPPED` significa que el servidor usa una
  función no admitida y se omitió (para `cwd`, pon la ruta completa en `args` o
  usa una variable). Ningún aviso contiene un valor.
- **Funciones MCP no admitidas en el loom**: SSE, WebSocket, `cwd`, `envFile`,
  `inputs` y `headersHelper` no se admiten; `knowledge :import` omite esos
  servidores con `W_IMPORT_MCP_SKIPPED`, y `${input:…}` se rechaza igual. Las
  referencias no admiten `${NOMBRE:-defecto}`. Mantén las referencias exactas
  (`${NOMBRE}` en `env`, `Bearer ${NOMBRE}` o `${NOMBRE}` en `headers`,
  `${NOMBRE}` en cualquier posición de `args` y `url`).
- **Caracteres especiales en una variable**: no se ha descartado que los valores
  con `$`, `{`, `}` o `%` fallen en la sustitución `{env:}` de OpenCode. Usa
  contraseñas alfanuméricas en las variables que expande `{env:NOMBRE}`.
  `project :doctor` avisa `W_MCP_VAR_CHARS` para los servidores que llegan a
  OpenCode; el valor solo se examina en memoria y nunca se imprime, guarda ni
  registra.
- **Filtro `os` de un MCP**: una definición cuyo `os` no incluye este sistema no
  se materializa (no es un error); `mcp :list` muestra la columna.
- **`${TRAMA_LOOM}`**: solo vale en `command` y `args`; en `env`, `headers` o
  `url` la definición es inválida (`W_MCP_INVALID`).
- **Permisos de adaptadores**: solo se leen `permission` en
  `knowledge/main/adapters/opencode/opencode.json` y `permissions` en
  `knowledge/main/adapters/claude/settings.json`; cualquier otra clave se ignora
  con `W_ADAPTER_KEY_IGNORED`. Un JSON de adaptador inválido se ignora con
  `W_ADAPTER_INVALID` y nunca se fusiona.
- **Importación de JSONC**: `opencode.jsonc` se normaliza antes de importar; uno
  inválido se omite con `W_IMPORT_JSONC_INVALID` y no se copia.
- **Reubicación**: `loom :relocate` reescribe los pointers de los repos que
  apuntan a la URL vieja y crea el que falta igual que `repo :add`; responde
  `E_POINTER_FOREIGN` solo para un pointer que no es ni la URL vieja ni la nueva.
  Los repos sin clon se reportan con `W_RELOCATE_MISSING_CLONE`; ejecuta
  `repo :fetch` y repite. `E_REPO_BUSY` significa que el repo está en medio de una
  operación. `--dry-run` no escribe nada. Si el origin ya es la URL nueva pero los
  pointers siguen con la vieja (por ejemplo tras `project :join` con la URL
  nueva), pasa `--from "<url-vieja>"`. Si el comando se interrumpe, ejecútalo otra
  vez con la misma URL nueva: la marca pendiente de `.trama/state.json` lo
  reanuda. Tras cualquiera de los dos comandos de reubicación, publica el loom con
  `loom :push`.
- **Conocimiento importado y `/cmd-trama-normalize`**: `knowledge :imports` lista
  las entradas pendientes del registro; `knowledge :settle` las marca resueltas.
  El comando incluido solo trabaja sobre esas entradas y sobre
  `context/imported/`. Si falta, revisa `project :builtins` (puede estar
  desactivado en esta máquina o reemplazado por un archivo del loom).
- **El agente puede leer el entorno**: cuando un MCP falló, OpenCode usó `psql`
  con la contraseña de la base tomada de su propio entorno. Prefiere
  `permission bash: ask` y un usuario de base de datos de solo lectura por MCP.
- **Un MCP con `npx` no arranca en Windows**: el driver de Claude envuelve como
  `cmd /c` los comandos que resuelven a `.cmd`/`.bat`; el de OpenCode no (2.4.x
  lanza `npx` directo). El archivo canónico nunca lleva el envoltorio.
- **Headers y URL de un MCP remoto**: la expansión de variables en `headers` no
  está verificada en la app de escritorio (P-15); prefiere `env` para servidores
  locales y revisa los logs del agente. Claude Code lee vacías algunas variables
  de credenciales en `url`/`headers` remotos en algunos casos. Un loom puede
  pedir cualquier variable de entorno del miembro en la `url` o las `headers` de
  un remoto; revisa el loom antes de confiar en él.
- **Pines de versión y formato del instalador**: `TRAMA_VERSION` acepta `N.N.N`
  o `vN.N.N` con sufijo opcional; `TRAMA_FAMILY` es `cherenkov` o `legacy`;
  `TRAMA_FORMATS` es una lista separada por comas de `tipo=versión` para `loom`,
  `knowledge`, `mcp`, `pointer`, `state`, `ledger` y `config`. Las formas
  inválidas detienen la instalación antes de descargar. Con `TRAMA_FAMILY` o
  `TRAMA_FORMATS`, el instalador elige la release más nueva de su tabla que
  cumple todo y dice la versión y los formatos que escribe; con `TRAMA_VERSION`
  además, esa versión debe estar en la tabla y cumplir los pines. Si ninguna
  cumple, repite lo pedido y dice que nada se instaló ni cambió. Ver
  [Primeros pasos](getting-started.md#2-instala-trama).
- **Fallo de descarga del instalador**: el mensaje nombra la versión de Trama que
  se intentaba instalar y dice que no se instaló nada ni cambió nada; revisa la
  versión, la red o `TRAMA_DOWNLOAD_BASE`.
- **Comando no encontrado tras instalar**: en Linux, la carpeta por defecto
  `~/.local/bin` recibe un bloque `# >>> trama path >>>` en el perfil si no está
  en `PATH`; ejecuta el `source <perfil> && which trama && trama --help` que se
  muestra o abre una shell nueva. Con `TRAMA_INSTALL_DIR` no se edita el perfil:
  ejecuta el comando impreso `echo 'export PATH="<dir>:$PATH"' >> ...` (o
  `fish_add_path`). En Windows, abre una terminal nueva tras añadir la carpeta
  por defecto al PATH de usuario; con `TRAMA_INSTALL_DIR`, ejecuta el comando de
  PowerShell 5.1 que se muestra y abre una terminal nueva. `--uninstall` conserva
  el bloque de PATH de Linux porque `~/.local/bin` puede compartirse con otros
  programas.

Usa `trama --json project :doctor` al reportar un problema.
