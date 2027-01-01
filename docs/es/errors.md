# Errores y avisos

Los códigos son estables e independientes del idioma. El mensaje se traduce; los
parámetros aparecen en la salida JSON y en el diccionario. Ejecuta el comando
con `--json` para ver `code`, `params` y `message`.

Soluciones habituales:

- Los errores de uso salen con 2: revisa `trama <sujeto> --help`.
- `E_PROJECT_NOT_FOUND`: ejecuta dentro de la raíz del proyecto.
- `E_MIGRATE_PENDING`: ejecuta `trama project :migrate` (antes `trama loom :push` si el loom está sucio; `loom :push` solo avisa de las migraciones pendientes).
- `E_LOOM_BEHIND`: ejecuta `trama loom :pull` antes de empujar.
- `E_LOOM_FILE_TOO_LARGE`: `loom :push` encontró archivos cambiados de más de 100 MB (`{files}`); no se comiteó nada. Sácalos del loom o usa Git LFS por tu cuenta.
- `E_GIT_IDENTITY`: configura `user.name` y `user.email`.
- `E_IMPORT_EXISTS`: borra o renombra `context/imported/<fuente>`.

## Códigos

- `E_AGENT_ACTIVE` — `agent :add` encontró el agente ya activo en modo `{mode}` (un solo modo a la vez, `repo` o `project`). Ejecuta `trama agent :remove <agente>` y después `trama agent :add --mode <repo|project> <agente>` para cambiar su modo o sus repositorios.
- `E_AGENT_NOT_ACTIVE` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_AGENT_NOT_DECLARED` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_AGENT_UNKNOWN` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_ARG_POSITION` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_DUPLICATE_FLAG` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_FLAG_CONFLICT` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_INVALID_VALUE` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_MISSING_ACTION` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_HELP_TRAILING` - a `--help` (o un alias) le siguieron más tokens (`{suggestion}`); la ayuda debe ser el último token. Salida 2.
- `E_CLI_MISSING_ARG` - consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_MISSING_VALUE` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_MULTIPLE_ACTIONS` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_NOT_IMPLEMENTED` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_TOO_MANY_ARGS` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_UNKNOWN_ACTION` - acción desconocida; `{suggestion}` puede apuntar a la acción válida más parecida.
- `E_CLI_UNKNOWN_FLAG` - modificador o bandera global desconocida; un intento de ayuda mal escrito sugiere `--help` en `{suggestion}`.
- `E_CLI_UNKNOWN_SUBJECT` - sujeto desconocido; `{suggestion}` puede apuntar al sujeto válido más parecido.
- `E_CONFIG_INVALID_LANG` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CONFIG_NO_DIR` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CONFIG_UNREADABLE` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_FORMAT_INVALID` — JSON o formato inválido o ilegible en `{file}`. Un formato debe ser un número (familia histórica) o texto `<familia>-<versión>`; un número entre comillas como `"1"` es inválido. `loom :push` lo usa para negarse a comitear un archivo MCP cambiado que no puede revisar (`{file}` es su ruta relativa) antes de comitear nada: JSON inválido, clave duplicada en cualquier objeto, raíz que no es un objeto, campo de primer nivel desconocido (`repos` se admite), tipo erróneo en cualquier campo conocido, clave de override no permitida u `oauth` con un campo desconocido o de tipo erróneo. Nunca muestra valores.
- `E_FORMAT_NEWER` — un archivo usa un formato más nuevo que el que entiende este binario o de una familia desconocida (`{file}`, `{found}`, `{supported}`; una familia desconocida lleva además `{family}`), y no se modificó nada. Actualiza Trama.
- `E_GIT_AUTH` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_GIT_FAILED` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_GIT_HOOK_FAILED` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_GIT_IDENTITY` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_GIT_MISSING` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_GIT_TIMEOUT` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_GIT_TOO_OLD` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_GUARD_PATH` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_IMPORT_EXISTS` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_IMPORT_SOURCE` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_IMPORT_UNKNOWN` - `knowledge :settle` nombra una ruta que no está en el registro de importaciones (`{path}`).
- `E_KNOWLEDGE_EXISTS` - `knowledge :new` nombra una capa que ya existe.
- `E_KNOWLEDGE_IN_USE` - `knowledge :remove` nombra una capa todavía asignada a repositorios (`{repos}`).
- `E_KNOWLEDGE_RESERVED` - `knowledge :new` o `:remove` nombra la base reservada `main`.
- `E_KNOWLEDGE_UNKNOWN` - un repositorio nombra una capa sin `knowledge/<k>/knowledge.json`.
- `E_LOOM_BEHIND` - consulta la ayuda del comando y los parámetros del mensaje.
- `E_LOOM_DIRTY` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_LOOM_DIVERGED` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_LOOM_NO_REMOTE` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_LOOM_FILE_TOO_LARGE` - `loom :push` encontró archivos cambiados de más de 100 MB (`{files}`); no se comiteó nada. Salida 1.
- `E_LOOM_SECRET_SUSPECT` — `loom :push` encontró un secreto literal en un archivo MCP (u otro archivo que parece secreto): `env`/`headers` literales, credenciales de URL, argumentos con nombre sensible (`--nombre=valor`, `--nombre valor`, `NOMBRE=valor`), cabeceras de `--header`/`-H` con nombre sensible (separadas o con `=`; un `Nombre: valor` desnudo es cabecera solo si `Nombre` cumple `^[A-Za-z][A-Za-z0-9-]*$`), `Bearer <literal>`, contraseñas literales en la URL, parámetros sensibles de consulta o fragmento con valor literal o una `authServerMetadataUrl`/`auth_server_metadata_url` sensible (userinfo o parámetro sensible de consulta o fragmento con valor literal). No son secretos los valores vacíos, `true`, `false`, `none`, `${NOMBRE}`, `Bearer ${NOMBRE}` ni un valor formado solo por referencias. El mensaje nombra el archivo, nunca el valor; no se comitea nada.
- `E_MIGRATE_BROKEN` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_MIGRATE_FAILED` — falló una escritura o un commit de la migración. Con `{backup}` se restauró el respaldo; cuando falla un commit posterior, el mensaje también lleva `{confirmed}` y `{pending}`, conserva los commits y archivos migrados, restaura los punteros sin commit y no publica nada: ejecuta `trama loom :push` y después `trama project :migrate` otra vez.
- `E_MIGRATE_MISSING` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_MIGRATE_PENDING` — un comando de proyecto encontró archivos que necesitan migración (`{files}`); no se escribió nada. `project :doctor` y `project :status` solo avisan (salida 0); `project :join`, `project :migrate`, `loom :pull`, `loom :push` (solo avisa), `help`, `--version`, `config` y el autocompletado están exentos. Si un puntero ya está en `cherenkov-1` mientras `loom.json` está pendiente, la clave es `error.migrate.pending_pull` (`repo`) y pide `loom :pull` o, si el loom ya está al día, publicarlo con `loom :push` o ejecutar `project :migrate`. Si un puntero ya está actualizado en el remoto durante `project :migrate`, la clave es `error.migrate.pointer_remote` (`repo`): ejecuta `git pull` en ese repositorio y repite.
- `E_POINTER_FOREIGN` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_POINTER_MISSING` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_POINTER_NOT_OURS` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_PROJECT_DIR_NOT_EMPTY` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_PROJECT_INSIDE_REPO` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_PROJECT_INVALID_NAME` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_PROJECT_NESTED` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_PROJECT_NOT_FOUND` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_REPO_BUSY` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_REPO_EXISTS` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_REPO_FETCH_FAILED` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_REPO_INVALID_NAME` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_REPO_MISSING` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_REPO_MISSING_CLONES` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_REPO_NOT_FOUND` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_SKILL_EXISTS` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_SKILL_INVALID` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_SKILL_MISSING` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_SKILL_SOURCE` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_STORE_NOT_FOUND` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_STORE_READ` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_STORE_WRITE` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_URL_INVALID` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_URL_SCHEME` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_CANONICAL_INVALID` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_CONFIG_WRITE_FAILED` — `project :migrate` no pudo escribir la configuración global migrada (`{file}`); la migración del proyecto se conserva y el comando termina con código 0.
- `W_IMPORT_CLEANUP_SKIPPED` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_IMPORT_CONFLICT` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_IMPORT_LEGACY_ADAPTER` — se importó como contexto un archivo de adaptador
  legado (o las claves restantes de un `adapters/opencode/opencode.json` de
  v0.0.0, listadas en `keys`) (`path`).
- `W_IMPORT_LINK_SKIPPED` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_IMPORT_MCP_DEFAULT` — un `${NOMBRE:-defecto}` importado se sustituyó por `${NOMBRE}`; el defecto no se guardó ni se mostró (`{name}`, `{var}`).
- `W_IMPORT_MCP_FIELD` — un servidor MCP importado traía campos desconocidos (descartados), campos no comunes de `oauth` de Claude (omitidos) o un bloque `oauth` de Claude descartado por inválido (nombrado `oauth`, salvo `{}` vacío); solo se nombran los campos (`{name}`, `{fields}`).
- `W_IMPORT_MCP_SKIPPED` — no se pudo importar un servidor MCP porque usa una función no admitida (`{name}`, `{field}`); para `cwd` el mensaje sugiere la ruta completa en `args` o una variable. No se muestra ningún valor.
- `W_IMPORT_NOTHING` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_IMPORT_SECRET_SKIPPED` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_IMPORT_SKILL_INVALID` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_IMPORT_TOO_LARGE` — se omitió un archivo de más de 100 MB (`{path}`).
- `W_IMPORT_PERMISSIONS` — se importaron permisos activos al adaptador de la
  capa; revísalos. `path` es el destino relativo al proyecto
  `loom/knowledge/<capa>/adapters/opencode/opencode.json`.
- `W_LOCAL_EDIT` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_MIGRATE_PENDING` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_PUBLIC_REPO_PRIVATE_LOOM` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_PUSH_SKIPPED` — el push acotado se omitió (`reason`: `no-upstream` o `foreign-commits`); en `project :migrate` también nombra el repositorio en `repo`.
- `W_PUSH_FAILED` — `project :migrate` no pudo empujar un repositorio (`repo`); conserva el commit y sigue con los demás. El código de salida sigue siendo 0.
- `W_SKILL_LINK_SKIPPED` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_SKILL_LOCAL_SOURCE` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_SKILL_SCRIPTS` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_STRATEGY_FALLBACK` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_TARGET_EXISTS` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_TARGET_TRACKED` — consulta la ayuda del comando y los parámetros del mensaje.

- `E_MCP_AMBIGUOUS` — `mcp :remove` sin `--knowledge` encontró el servidor en varias capas (`{name}`, `{layers}`); pasa `--knowledge <capa>`.
- `E_MCP_EXISTS` — `mcp :add` encontró un nombre existente en la capa, también si solo difiere en mayúsculas o el archivo está dañado (`{layer}`, `{name}`, `{path}`); el archivo no se toca.
- `E_MCP_FIELD` — `mcp :add` rechazó un campo o valor de un servidor, nombrando servidor y campo sin mostrar el valor: campos no admitidos (`cwd` sugiere la ruta completa en `args` o una variable), `sse`/`ws`, `null`, campos en conflicto o ausentes, referencias `${` mal formadas, defectos anidados, `oauth` inválido, definición inválida o un campo de `server.json` con tipo incorrecto, paquete/versión npm inválidos, `registryBaseUrl`/`runtimeHint`/`runtimeArguments` no admitidos, URL/cabecera inválidas o variable de URL no declarada.
- `E_MCP_FORM` — la entrada no es una forma MCP aceptada: entrada no reconocida, clave raíz desconocida (`{key}`), clave duplicada en un objeto o la respuesta envuelta de la API del registro `{"server": ...}`; un `server.json` sí se acepta.
- `E_MCP_INPUT` — no se pudo leer o usar la entrada: archivo inexistente o no regular (`{path}`), de más de 1 MiB (`{max}`), UTF-8/UTF-16 inválido, JSONC inválido, varios bloques Markdown sin terminal (`{count}`), stdin ilegible o selección de bloque no válida. Los valores con `{` o salto de línea nunca se repiten.
- `E_MCP_NAME` — `mcp :add` necesita `--name` para un único servidor sin nombre, se usó `--name` con varios servidores, un `server.json` no tiene un nombre derivado utilizable (pide `--name`) o el nombre no es un segmento seguro (`{name}`).
- `E_MCP_NOT_REGULAR` — `mcp :remove` rechazó un enlace o una carpeta (`{path}`); solo se borran archivos regulares y nunca se toca el destino de un enlace.
- `E_MCP_SECRET` — `mcp :add` rechazó un secreto literal en `command`, `args`, `url`, `oauth`, nombres de servidor, claves de `env` o nombres de campo (`{server}`, `{field}`); el mensaje nunca lleva el valor. También rechaza un argumento sensible `NOMBRE=valor` o `--bandera=valor` con separadores de shell si el prefijo antes del primer separador está vacío, es literal o es un secreto literal (`{server}`, `{field}`, `{reference}`: escribe la referencia `${NOMBRE}` en su lugar), o si el prefijo es una referencia o `true`/`false`/`none` pero el resto lleva un secreto literal (detectores de valor/bandera, credenciales de URL, `Bearer <literal>`, línea `-H`/`--header`) o cualquier `=` con un valor literal (el mensaje dice que el argumento mezcla una variable con otros valores literales y que lo separe o use referencias). El argumento se conserva entero solo si el prefijo no está vacío y es referencia/`true`/`false`/`none` y el resto no tiene secretos literales ni un `=` seguido de un valor literal que no sea referencia o booleano; `HasLiteralSecret` sigue la misma regla.
- `E_MCP_SCHEMA` — `mcp :add` rechazó el esquema de un `server.json`: `$schema` no admitido o mal formado, `2025-07-09` antiguo en snake_case, una versión posterior que exige actualizar Trama o claves antiguas en snake_case sin `$schema`; el mensaje nombra la versión y las aceptadas (`{version}`, `{accepted}`).
- `E_MCP_OPTION` — un `server.json` no trae `packages`/`remotes`, no tiene ningún paquete npm (stdio) ni remoto streamable-http utilizable (el mensaje nombra los tipos encontrados), tiene varias opciones utilizables sin terminal o con `--json` (el mensaje las lista) o la elección no es válida (`{server}`, `{types}`, `{options}`).
- `E_MCP_UNKNOWN` - `mcp :show`, `mcp :remove`, `mcp :enable` o `mcp :disable` nombra un servidor que no existe.
- `E_CLI_INVALID_VALUE` (con `error.mcp.confirm`) — `mcp :remove` sin terminal se niega; no se borró nada.
- `E_MIGRATION_MCP_REPOS` - una definición MCP de formato 1 se limita a repositorios concretos (`{name}`, `{repos}`); crea una capa, mueve el archivo a `knowledge/<capa>/mcp/` y repite `project :migrate`.
- `W_KNOWLEDGE_SKILLS_ALL` - `main` selecciona todas las skills con `"*"`.
  Doctor lo informa cuando existen otras capas; asignar skills a otra capa
  (`knowledge :import --into`, `skill :add --knowledge`, `skill :enable
  --knowledge`, `knowledge :assign`) también avisa una vez sin bloquear. El
  mensaje termina con `trama skill :segregate --dry-run`.
- `W_KNOWLEDGE_LAYER_SKILLS_ALL` - `skill :segregate` encontró una capa con
  `"*"` (`knowledge`); no aporta nombres explícitos y sigue recibiendo todo el
  pool.
- `W_MCP_EXE_MISSING` - (doctor) el comando del servidor local no está en `PATH`.
- `W_MCP_INVALID` - se omitió una definición MCP; mira `name`, `path` y
  `reason`. Un archivo canónico dañado informa su ruta relativa
  (`loom/knowledge/<capa>/mcp/<nombre>.json`), no es una migración pendiente y
  los comandos continúan. Si es un `opencode.json` ilegible (raíz o adaptador),
  `name` y `path` llevan su ruta y el archivo se omite, nunca se copia.
- `W_MCP_MIGRATION_PENDING` - una definición MCP de formato 1 con una lista concreta de `repos` no se materializó; crea una capa, mueve el archivo y ejecuta `project :migrate` (`name`).
- `W_MCP_OPTION_UNSUPPORTED` - una opción no es compatible con OpenCode 1.x en un agente activo: `oauth.authServerMetadataUrl` se omite o un objeto `opencode.timeout` se reduce a un número (`name`, `option`).
- `W_MCP_ARGS_REF` - `project :migrate` (también `--dry-run`) encontró una definición MCP pendiente con un `${` en `args` que no abre una referencia `${NOMBRE}` (`name`, `path`). No se muestra el argumento y la migración continúa; la definición migrada puede quedar inválida.
- `W_MCP_UNTRUSTED` - un servidor local no se materializó hasta que el miembro confía en él.
- `W_MCP_VAR_CLAUDE_EMPTY` — `mcp :add` añadió un servidor remoto que referencia `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `AWS_BEARER_TOKEN_BEDROCK`, `HTTPS_PROXY` o `NPM_TOKEN` en `url` o `headers` (`{name}`, `{var}`); Claude Code lee esas variables como vacías en algunos casos remotos (ejemplos de su documentación, no exhaustiva).
- `W_MCP_VAR_MISSING` - una variable referenciada no está definida (`name`, `var`). Se comprueba al materializar para cada servidor que llega a un agente activo (solo presencia, no bloquea, texto y `--json`, sin duplicados) y `project :doctor` lo informa una vez; nunca se lee el valor.
- `W_MCP_VAR_CHARS` - (doctor) una variable referenciada contiene `$`, llaves o `%`, que OpenCode podría no expandir; el valor solo se examina en memoria y nunca se imprime, guarda ni registra.
- `W_ADAPTER_KEY_IGNORED` - un archivo de ajustes del adaptador tiene una clave que Trama no lee; se ignora. Los adaptadores solo pueden definir permisos.
- `W_ADAPTER_INVALID` - un archivo de ajustes del adaptador existe pero no es JSON válido; se ignora (`{agent}`, `{path}`).
- `W_IMPORT_JSONC_INVALID` - no se pudo leer un opencode.jsonc como JSONC; no se importó.
- `W_RELOCATE_MISSING_CLONE` - `loom :relocate` omitió repositorios sin clon; ejecuta `repo :fetch` y repite.
