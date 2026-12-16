# Errores y avisos

Los códigos son estables e independientes del idioma. El mensaje se traduce; los
parámetros aparecen en la salida JSON y en el diccionario. Ejecuta el comando
con `--json` para ver `code`, `params` y `message`.

Soluciones habituales:

- Los errores de uso salen con 2: revisa `trama <sujeto> --help`.
- `E_PROJECT_NOT_FOUND`: ejecuta dentro de la raíz del proyecto.
- `E_MIGRATE_PENDING`: ejecuta `trama project :migrate` (antes `trama loom :push` si el loom está sucio; `loom :push` solo avisa de las migraciones pendientes).
- `E_LOOM_BEHIND`: ejecuta `trama loom :pull` antes de empujar.
- `E_GIT_IDENTITY`: configura `user.name` y `user.email`.
- `E_IMPORT_EXISTS`: borra o renombra `context/imported/<fuente>`.

## Códigos

- `E_AGENT_ACTIVE` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_AGENT_NOT_ACTIVE` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_AGENT_NOT_DECLARED` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_AGENT_UNKNOWN` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_ARG_POSITION` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_DUPLICATE_FLAG` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_FLAG_CONFLICT` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_INVALID_VALUE` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_MISSING_ACTION` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_MISSING_ARG` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_MISSING_VALUE` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_MULTIPLE_ACTIONS` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_NOT_IMPLEMENTED` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_TOO_MANY_ARGS` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_UNKNOWN_ACTION` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_UNKNOWN_FLAG` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CLI_UNKNOWN_SUBJECT` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CONFIG_INVALID_LANG` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CONFIG_NO_DIR` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_CONFIG_UNREADABLE` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_FORMAT_INVALID` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_FORMAT_NEWER` — consulta la ayuda del comando y los parámetros del mensaje.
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
- `E_LOOM_SECRET_SUSPECT` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_MIGRATE_BROKEN` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_MIGRATE_FAILED` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_MIGRATE_MISSING` — consulta la ayuda del comando y los parámetros del mensaje.
- `E_MIGRATE_PENDING` — un comando de escritura encontró archivos que necesitan migración (`{files}`); no se escribió nada. `loom :push` y `loom :pull` están exentos: `loom :push` solo avisa. Ejecuta `trama project :migrate`.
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
- `W_IMPORT_CLEANUP_SKIPPED` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_IMPORT_CONFLICT` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_IMPORT_LEGACY_ADAPTER` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_IMPORT_LINK_SKIPPED` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_IMPORT_NOTHING` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_IMPORT_SECRET_SKIPPED` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_IMPORT_SKILL_INVALID` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_IMPORT_TOO_LARGE` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_LOCAL_EDIT` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_MIGRATE_PENDING` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_PUBLIC_REPO_PRIVATE_LOOM` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_PUSH_SKIPPED` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_SKILL_LINK_SKIPPED` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_SKILL_LOCAL_SOURCE` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_SKILL_SCRIPTS` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_STRATEGY_FALLBACK` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_TARGET_EXISTS` — consulta la ayuda del comando y los parámetros del mensaje.
- `W_TARGET_TRACKED` — consulta la ayuda del comando y los parámetros del mensaje.

- `E_MCP_UNKNOWN` - `mcp :enable` o `mcp :disable` nombra un servidor que no existe.
- `E_MIGRATION_MCP_REPOS` - una definición MCP de formato 1 se limita a repositorios concretos (`{name}`, `{repos}`); crea una capa, mueve el archivo a `knowledge/<capa>/mcp/` y repite `project :migrate`.
- `W_KNOWLEDGE_SKILLS_ALL` - (doctor) `main` selecciona todas las skills con `"*"`, así que las capas añadidas no pueden segregarlas.
- `W_MCP_EXE_MISSING` - (doctor) el comando del servidor local no está en `PATH`.
- `W_MCP_INVALID` - se omitió una definición MCP canónica; mira `name` y `reason`.
- `W_MCP_MIGRATION_PENDING` - una definición MCP de formato 1 con una lista concreta de `repos` no se materializó; crea una capa, mueve el archivo y ejecuta `project :migrate` (`name`).
- `W_MCP_UNTRUSTED` - un servidor local no se materializó hasta que el miembro confía en él.
- `W_MCP_VAR_MISSING` - (doctor) una variable referenciada no esta definida; nunca se lee su valor.
- `W_MCP_VAR_CHARS` - (doctor) una variable referenciada contiene `$`, llaves o `%`, que OpenCode podria no expandir; el valor solo se examina en memoria y nunca se imprime, guarda ni registra.
- `W_ADAPTER_KEY_IGNORED` - un archivo de ajustes del adaptador tiene una clave que Trama no lee; se ignora. Los adaptadores solo pueden definir permisos.
- `W_ADAPTER_INVALID` - un archivo de ajustes del adaptador existe pero no es JSON válido; se ignora (`{agent}`, `{path}`).
- `W_IMPORT_JSONC_INVALID` - no se pudo leer un opencode.jsonc como JSONC; no se importo.
- `W_RELOCATE_MISSING_CLONE` - `loom :relocate` omitio repositorios sin clon; ejecuta `repo :fetch` y repite.
