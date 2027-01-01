# Salida JSON

`--json` es una bandera global (antes del sujeto). Toda la salida del comando es
un único objeto JSON en stdout y stderr queda vacío, salvo pánicos. Implica
`--offcolor`, sin tablas ni spinner y sin interacción: las preguntas se comportan
como si no hubiera terminal. Los códigos de salida no cambian.

```json
{"schema":1,"ok":true,"command":"repo :list","data":[...],"warnings":[]}
```

Si falla:

```json
{"schema":1,"ok":false,"command":"repo :add","error":{"code":"E_URL_INVALID","message":"..."},"warnings":[]}
```

Un error de uso (código 2) también es JSON; `command` queda vacío si no se pudo
leer. `--help --json` es `E_CLI_FLAG_CONFLICT`. `--version --json` devuelve
`version`, `commit`, `date`, `go`, `os` y `arch`.

`data` por orden (campos en `snake_case`; rutas con `/`):

Los formatos son familia más versión. Trama 2.0 escribe y muestra la familia y
versión actuales, `"format": "cherenkov-1"`, en los siete tipos de archivo. Los
formatos numéricos históricos siguen siendo números en disco (`2`, `1`) al leer
archivos antiguos y se muestran como texto `-1`, `-2`; una familia con nombre se
escribe y muestra como `<familia>-<versión>` (por ejemplo `cherenkov-1`). Un
número de formato `<= 0`, `null` o una clave ausente son «sin formato»; cualquier
otra forma es inválida, también `"1"` o `"-1"` escritos como texto. Un archivo
legible de una familia desconocida avisa `W_FORMAT_FAMILY_UNKNOWN` (`files`,
`family`, `supported`) en `warnings` y se lee; uno ilegible, cualquier escritura
o borrado sobre él, `project :migrate` y `loom :push` se detienen con
`E_FORMAT_NEWER`; `cherenkov-2` también es más nuevo (`error.format.newer`). En
`project :migrate --json`, `from` y `to` son cadenas como `"-1"` y
`"cherenkov-1"`, y `files[]` puede incluir `kind: "config"` para la configuración
global.


Toda lista en `data` es `[]` cuando está vacía, nunca `null`, también las listas
anidadas. `mcp :list` siempre tiene `os[]` y `knowledge :import` siempre tiene
`plan[]`. `warnings` está siempre presente, también en errores de ejecución y
errores de uso (código 2), y es `[]` si no hay avisos; los errores nunca llevan
`data`. El campo `repos` de un agente se omite cuando el agente cubre todos los
repositorios (o corre en modo `project`), porque `[]` se leería como "ninguno";
está presente cuando el agente nombra repositorios concretos.

| Orden | `data` |
|---|---|
| `project :new` | `root`, `loom`, `remote_configured` |
| `project :join` | `root`, `destination`, `loom`, `repos[]` (`name`, `path`, `cloned`, `error`) |
| `project :link` / `:unlink` | `agents`, `entries` |
| `project :status` | `branch`, `dirty`, `repos[]`, `agents[]` |
| `project :doctor` | `link_dir`, `link_file`, `versions[]`, `builtins[]`, `findings[]` |
| `project :builtins` | array de `name`, `version`, `description`, `disabled`, `overridden` |
| `project :builtins --disable/--enable` | `name`, `disabled`, `enabled`, `agents`, `entries` |
| `project :migrate` | `backup`, `files[]` (`kind`, `path`, `from`, `to`; formatos como texto), `migrated`, `up_to_date`, `agents`, `entries`, `network_pending`, `loom_unpublished` (`loom_unpublished` está siempre presente: verdadero al día cuando un archivo versionado de formato del loom está modificado con un formato de trabajo posterior al de `HEAD`; `network_pending` es verdadero en `--dry-run` solo cuando hay un archivo del loom pendiente) |
| `repo :add` / `:remove` | campos del repo (`name`, `path`, `branch`, `adopted`, `clone_kept`, `pointer_removed`) |
| `repo :fetch` | array de `name`, `path`, `cloned`, `error` |
| `repo :list` | array de `name`, `url`, `branch`, `clone` |
| `repo :check` | `ok`, `repos[]` con `state` y `loom` |
| `repo :relocate` | `name`, `old_url`, `new_url`, `clone`, `changed` |
| `agent :add` / `:remove` / `:list` | campos del agente (`name`, `mode`, `repos`, `declared`, `active`) |
| `skill :add` | `agents`, `entries` |
| `skill :enable` / `:disable` | `skill`, `knowledge`, `enabled`, `changed`, `agents`, `entries` |
| `skill :segregate` | `knowledge`, `skills[]`, `changed`, `removedByRepo[]` (`repo`, `skills[]`) |
| `skill :update` | `id`, `source`, `old_commit`, `new_commit`, `ref`, `changed`, `pinned`, `up_to_date`, `agents`, `entries` |
| `skill :list` | array de `id`, `source`, `ref`, `selected`, `agents` |
| `skill :remove` | `skill` |
| `loom :push` | `changes`, `subject`, `branch`, `remote`, `committed`, `pushed`, `up_to_date` |
| `loom :pull` | `branch`, `updated`, `up_to_date`, `agents`, `entries`, `new_repos`, `removed_repos` |
| `loom :relocate` | `url`, `from`, `repos[]`, `missing[]`, `changed`, `dry_run` |
| `knowledge :import` | `source`, contadores, `mcp[]`, `mcp_vars[]`, `cleanup`, `cleanup_commit`, `dry_run`, `plan[]` |
| `knowledge :new` | `name`, `path`, `repos[]`, `skills[]`, `agents`, `entries` (re-materializados) |
| `knowledge :assign` | `repo`, `knowledge`, `agents`, `entries` |
| `knowledge :list` | array de `name`, `path`, `repos[]`, `skills[]`, `commands`, `subagents`, `mcp` |
| `knowledge :remove` | `knowledge`, `files[]`, `removed`, `cancelled`, `agents`, `entries` (con `--json` no se borra nada) |
| `knowledge :imports` | array de `path`, `kind`, `source`, `imported_at`, `status`, `file` |
| `knowledge :settle` | `path`, `all`, `settled` |
| `mcp :add` | `form`, `schema_version` (para `server.json`), `schema_assumed`, `dry_run`, `servers[]` (`name`, `type`, `layer`, `path`, `other_layers[]`, `winner`, `disabled`, `command_stripped`, `name_derived`, `chosen_option`, `omitted_options[]`, `omitted_optionals[]` con `name`/`used_in[]`/`secret`/`choices[]`, `repeated_args[]`, `definition`), `variables[]` (`name`, `used_in[]`, `defined`, `suggested`, `full_header`, `secret`, `choices[]`, `set_command`), `next_command` |
| `mcp :show` | `name` (vacío si no se pidió un servidor), `servers[]` (`name`, `layer`, `path`, `valid`, `reason`, `definition`, `systems[]`, `repos[]`, `trusted`, `disabled`, `variables[]` con `name`/`defined`/`set`, `claude`, `opencode` solo si se pidió un nombre; las definiciones conservan `${NOMBRE}` y los secretos enmascarados con `***`; `--reveal` se rechaza con `E_MCP_REVEAL`) |
| `mcp :remove` | `name`, `layer`, `path`, `removed`, `cancelled` (con `--json` cancela y no borra nada) |
| `mcp :list` | array de `name`, `layer`, `type`, `os[]`, `repos[]` (efectivos), `target`, `references[]`, `trusted`, `disabled`, `agents[]` |
| `mcp :disable` / `:enable` | `name`, `disabled`, `enabled`, `agents`, `entries` |
| `config :lang` | `lang`, `origin`, `saved` |

Los avisos siempre tienen `code`, `params` y `message` traducido. En
`project :migrate`, cada aviso de push (`W_PUSH_SKIPPED` y `W_PUSH_FAILED`) lleva
el nombre del repositorio en `params.repo`; también salen en una ejecución al
día que reintenta commits de puntero sin publicar (nunca con `--dry-run`), y el
código de salida sigue siendo 0. Todas las listas siguen siendo arrays (`[]`,
nunca `null`) tanto en el éxito como en `warnings`. Los avisos de
materialización MCP salen en `project :link`, `agent :add`,
`mcp :enable`/`:disable`, `loom :pull` y los demás comandos que reutilizan el
plan MCP: `W_MCP_VAR_MISSING` (`name`, `var`), `W_MCP_OPTION_UNSUPPORTED`
(`name`, `option`) y `W_MCP_SECRET` (`name`, `path`), sin duplicados. `project :migrate` incluye
`W_MCP_ARGS_REF` (`name`, `path`) en `warnings` también con `--dry-run`.
`knowledge :import` incluye `W_IMPORT_MCP_DEFAULT` (`name`, `var`),
`W_IMPORT_MCP_FIELD` (`name`, `fields`) y `W_IMPORT_MCP_SKIPPED` (`name`,
`field`). `mcp :add` incluye `W_MCP_VAR_CLAUDE_EMPTY` (`name`, `var`) y
`W_MCP_PLACEHOLDER` (`name`, `var`) en `warnings`; ningún parámetro ni mensaje de aviso lleva un valor de entorno, un
literal importado ni un secreto. `W_FORMAT_FAMILY_UNKNOWN` lleva `files` (rutas
separadas por comas relativas a la raíz del proyecto), `family` y `supported`;
sale una vez por comando y familia, no al completar con TAB ni cuando el comando
falla con `E_FORMAT_NEWER`. `project :join` y `repo :fetch` incluyen
`W_TRANSPORT_UNCHANGED` (`url`, `transport`) en `warnings` por cada URL distinta
que no se pudo convertir al transporte pedido; los clones existentes no generan
aviso. El número de esquema es 1 y solo cambiará con una versión mayor.
