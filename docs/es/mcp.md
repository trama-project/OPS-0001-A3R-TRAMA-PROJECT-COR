# Servidores MCP

Trama comparte los servidores MCP **del equipo** igual que las instrucciones y
las skills: una definición en el loom, traducida para cada agente y
materializada fuera de git. Los MCP personales se quedan en la configuración de
usuario de cada agente; Trama nunca la lee ni la escribe. Se admiten servidores
`local` (stdio) y `remote` (Streamable HTTP).

Trama nunca ejecuta un comando MCP. Solo escribe la configuración que espera
cada agente.

## Archivo canónico

Un archivo por servidor: `loom/knowledge/<k>/mcp/<nombre>.json`. `<nombre>` es
un segmento seguro y también el nombre del servidor.

```json
{
  "format": "cherenkov-1",
  "type": "local",
  "command": "npx",
  "args": ["-y", "@hovecapital/read-only-postgres-mcp-server"],
  "env": {
    "DB_HOST": "${JLM_DB_DB_HOST}",
    "DB_PASSWORD": "${JLM_DB_DB_PASSWORD}"
  },
  "claude": {},
  "opencode": {}
}
```

Un servidor remoto sustituye `command`, `args` y `env` por `url` y `headers` y
`oauth` opcionales. Trama escribe el formato actual, `cherenkov-1`, en todos los
archivos MCP canónicos; los archivos con los formatos numéricos históricos `1`
o `2` se siguen leyendo y `project :migrate` los actualiza a `cherenkov-1` en un
solo paso.

- `type`: `local` exige `command` y acepta `args` y `env`; `remote` exige una
  `url` `http`/`https` y acepta `headers` y `oauth`. `file://` se rechaza.
- La carpeta es la selección: un archivo en `knowledge/main/mcp/` llega a todos
  los repositorios; uno en `knowledge/<k>/mcp/` solo a los asignados a esa capa.
  El modo project recibe solo `main`. `project :migrate` quita el `repos` de
  formato 1 cuando falta o es `["*"]`; una lista concreta se detiene con
  `E_MIGRATION_MCP_REPOS`.
- `os`: lista opcional de `windows` y/o `linux`; se omite para todos los
  sistemas. Un valor desconocido deja la definición inválida. El servidor no se
  materializa en otro sistema, `mcp :list` muestra la columna y el filtro no
  entra en el hash de confianza.
- **Referencias**: `NOMBRE` cumple `[A-Z_][A-Z0-9_]*`; solo `${NOMBRE}` es
  válido y no se acepta otro texto ni otra expresión con `${`.
  - `env`: solo un `${NOMBRE}` completo.
  - `headers`: exactamente `${NOMBRE}` o `Bearer ${NOMBRE}`.
  - `args` y `url`: `${NOMBRE}` en cualquier posición y tantas veces como haga
    falta. Una URL puede empezar por `${NOMBRE}`, seguido de nada, `/`, `?`, `:`
    o `://`; las credenciales de la URL siguen exigiendo referencias completas.
  - `command` no cambia.
  - `${TRAMA_LOOM}` es reservada y solo se admite en `command` y `args`; al
    materializar se resuelve a la ruta absoluta del loom con separadores
    nativos. En `url`, `env`, `headers` y `oauth` es inválida. El hash de
    confianza usa el texto sin resolver y la pregunta de confianza muestra el
    comando resuelto. OpenCode la escribe resuelta, igual que Claude. `loom
    :push` la acepta porque no es un literal secreto.
  - `References()` devuelve todos los nombres usados en `env`, `headers`
    (también tras `Bearer `), `args` y la `url` entera, ordenados y sin repetir,
    nunca `TRAMA_LOOM`.
- `oauth`: objeto opcional en la raíz, solo para servidores `remote`, con
  campos opcionales `clientId` (texto literal), `scope` (texto), `callbackPort`
  (entero 1–65535) y `authServerMetadataUrl` (URL `https://` literal sin
  userinfo ni parámetro sensible de consulta o fragmento con valor literal).
  Cualquier otro campo (incluido `clientSecret`), u `oauth` en un servidor local, deja la
  definición inválida.
- `claude` / `opencode`: overrides por agente, nunca de forma libre. `claude`
  acepta solo `timeout` (número). `opencode` acepta solo `timeout`,
  `enabled`/`disabled` y `oauth`. Usa `enabled` o `disabled`, nunca ambos.
  - `opencode.timeout`: un número o un objeto con `startup`, `catalog` y
    `execution` opcionales (enteros positivos, al menos uno, ninguna otra
    clave).
  - `opencode.oauth`: `false`, `{}` o un objeto cuyos valores de texto son todos
    referencias `${NOMBRE}`, excepto `scope`, que puede ser literal; `callbackPort`
    también puede ser un entero, y `authServerMetadataUrl`/`auth_server_metadata_url`
    pueden ser una URL `https://` literal limpia (la misma regla que el bloque
    común). Reemplaza al bloque `oauth` común para OpenCode, incluidos `false` y
    `{}`.
  - Cualquier otra clave o valor —incluidos `command`, `args`, `env`,
    `environment`, `url`, `headers` y `type`— deja la definición inválida
    (`W_MCP_INVALID`), así que un override nunca puede cambiar el comando en el
    que se confía, sus argumentos, su entorno ni su URL.
- **Solo referencias** en `env`, `headers` y credenciales de la URL: un valor
  literal, un campo desconocido o un `format` más nuevo hacen la definición
  inválida; se omite con `W_MCP_INVALID` y nunca falla el comando. Un archivo
  canónico dañado (ilegible o sin `format` válido) también se omite con
  `W_MCP_INVALID` y su ruta relativa, se retira su materialización y `:link`,
  `:doctor`, `loom :pull`, `mcp :list` y `project :migrate` continúan; `loom
  :push` se niega a comitearlo si cambió, nombrando su ruta, y un `format` más
  nuevo sigue deteniendo con `E_FORMAT_NEWER`. Un archivo de formato 1 con
  `repos` ausente o `["*"]` se acepta (se descarta el campo) y se migra a
  `cherenkov-1`; una lista concreta se omite con `W_MCP_MIGRATION_PENDING` hasta
  que crees una capa, muevas el archivo y ejecutes `project :migrate`. Un archivo
  de formato 2 también se migra a `cherenkov-1`. Un formato más nuevo como
  `cherenkov-2` se detiene con `E_FORMAT_NEWER` (`error.format.newer`). Un
  archivo legible de una familia desconocida se usa y avisa
  `W_FORMAT_FAMILY_UNKNOWN`; uno ilegible se detiene con `E_FORMAT_NEWER`
  (`error.format.family_unknown`) en vez de contar como archivo MCP dañado, y su
  materialización se conserva.

## Añadir, mostrar y quitar servidores

Define un servidor pegando el bloque de un README en lugar de escribir JSON a
mano:

```powershell
trama mcp :add
trama mcp :add --file readme.md --name db
trama mcp :add --knowledge backend --dry-run
trama mcp :show db
trama mcp :remove db
trama mcp :remove --knowledge backend db
```

`mcp :add [--file <ruta>] [--name <nombre>] [--knowledge <capa>] [--dry-run]`
nunca recibe el bloque como argumento (un argumento de más es
`E_CLI_TOO_MANY_ARGS`). Con `--file` lee un archivo regular de como máximo 1 MiB;
sin él, stdin. Si stdin no es un terminal real (una tubería, un archivo
redirigido, `< /dev/null` en Linux o `< NUL` en Windows) se lee entero. En un
terminal real, Trama muestra cómo terminar (`Ctrl+D` en Linux; `Ctrl+Z` y Enter
en Windows) y lee
solo el bloque pegado. La primera línea no vacía, sin espacios al borde, decide
el modo: si empieza por ```` ``` ````, lee desde esa valla Markdown hasta su
cierre; si empieza por `{` o `"`, lee hasta que las llaves cierren sin coma
final. El modo de llaves no se detiene antes de haber visto al menos un `{`, y
una línea vacía antes de eso tampoco termina la entrada. La coma final se juzga
por el último carácter significativo de la línea, ignorando un comentario
`//` o `/* */` final, así que `}, // x` sigue hasta otra línea que cierre sin
coma o hasta una línea vacía. Cualquier otra primera línea (prosa o un comando
de shell, aunque contenga comillas o llaves) se lee hasta el fin de la entrada,
para que no quede nada pegado para la consola.

Toda entrada se normaliza: BOM UTF-8, UTF-16 LE/BE con BOM (como `Out-File` en
PowerShell 5.1), CRLF y CR a LF, comentarios y comas finales fuera de cadenas.
El UTF-8 inválido se rechaza. **PowerShell 5.1 convierte a ASCII lo que se
canaliza**: prefiere `--file` o pegar el bloque para no perder caracteres no
ASCII. Se usan los bloques Markdown con valla `json`, `jsonc` o sin lenguaje;
si hay varios con servidores, en un terminal se listan por línea y nombres y se
pide el número; sin terminal o con `--json` es un error.

Formas aceptadas, en orden de detección:

1. Bloque completo con `mcpServers`, `servers`, `mcp` o `mcp.servers`. Cualquier
   otra clave en la raíz salvo `$schema` se rechaza nombrándola (`inputs`
   incluida).
2. Fragmento que empieza por `"` (o un mapa `{"nombre": {...}}`): se envuelve;
   vale `"mcpServers": {...}` y una o varias `"nombre": {...}`.
3. Una definición sin nombre con `command` o `url` en la raíz; pasa `--name`.
4. Un `server.json` del registro MCP: un objeto sin esos contenedores que tiene
   `packages`, `remotes` o un `$schema` terminado en `/server.schema.json`. La
   respuesta envuelta de la API (`{"server": ...}`) no se admite y da error de
   forma.
5. Lo demás (TOML, una línea de comando, otro JSON) se rechaza diciendo las
   formas aceptadas.

Las claves duplicadas en cualquier objeto se rechazan. Varios servidores se
añaden todos o ninguno; `--name` solo vale con un servidor y reemplaza su
nombre. El nombre debe ser un segmento seguro. Se admiten `type`, `command`
(texto o lista), `args`, `env`, `environment`, `url`, `headers`, `timeout`,
`enabled`, `disabled` y `oauth`. Se rechazan nombrando servidor y campo, sin
mostrar valores: `cwd` (sugiere la ruta completa en `args`, o `${NOMBRE}` si
cambia entre personas), `headersHelper`, `envFile`, `inputs`, `${input:…}`,
`type` `sse` o `ws`, URL `ws`/`wss`, campos desconocidos, `null`, `command` y
`url` juntos o ninguno, `command` lista con `args`, `env` con `environment`,
`enabled` con `disabled`, `type` contradictorio, referencias `${` mal formadas
y defectos anidados. `cmd /c npx|pnpm|yarn` se guarda como `npx`/`pnpm`/`yarn`
y se dice, porque Trama ya envuelve en Windows.

Referencias y valores por defecto:

- `env`: un valor que ya es `${X}`, `${env:X}` o `{env:X}` se conserva como
  `${X}`; cualquier otro (también vacío) pasa a `${CLAVE}` (saneada a
  `[A-Z_][A-Z0-9_]*`). Se usa `${SERVIDOR_CLAVE}` si otra definición del loom
  u otro servidor del bloque ya usa ese nombre, o si la clave es `PATH`,
  `HOME`, `USER`, `USERPROFILE`, `APPDATA`, `TEMP`, `TMP`, `SHELL` o `LANG`.
- `headers`: `${X}` y `Bearer ${X}` se conservan; `Bearer <literal>` pasa a
  `Bearer ${SERVIDOR_CLAVE}`; lo demás pasa a `${SERVIDOR_CLAVE}` y la salida
  dice que la variable lleva el valor completo de la cabecera.
- `args` y `url` reutilizan la conversión de la importación (`${env:X}`,
  `{env:X}`, credenciales de URL y parámetros sensibles pasan a referencias).
- `${VAR:-defecto}` pasa a `${VAR}` y el defecto solo es una sugerencia: se
  muestra una vez si la variable sigue referenciada y no parece secreto
  (nombre sensible de variable, clave, bandera o parámetro; `Authorization`;
  credenciales o consulta sensible de URL; token reconocible; `Bearer`; URL
  con contraseña; caracteres de control o más de 200 caracteres). Nunca se
  guarda un defecto en el loom.
- Los secretos literales se **rechazan**, no se convierten, nombrando servidor
  y campo y sin el valor: tokens reconocibles (`sk-`, `ghp_`, `gho_`, `ghu_`,
  `ghs_`, `github_pat_`, `glpat-`, `xox[abprs]-`, `AKIA…`, JWT `eyJ….….`), una
  cadena de conexión con `Password=`/`Pwd=` literal o una clave JSON de nombre
  sensible con valor literal, en `command`, `args`, `url`, `oauth`, nombres de
  servidor, claves de `env` y nombres de campo. También se rechaza una bandera
  sensible seguida de un valor literal (aunque empiece por un solo `-`), y una
  bandera sensible o un `NOMBRE=valor` sensible dentro de una misma cadena de
  `command` o `args`; se aceptan una `--bandera` siguiente, una referencia
  `${NOMBRE}` y valores no secretos. Antes de escribir se comprueban
  los bytes finales con el mismo detector. `oauth` reutiliza `convertOAuth`; lo
  que este omitiría también se rechaza. Los parámetros de los errores nunca
  repiten un valor que parezca un secreto literal.
- **Marcadores de ejemplo.** Un valor completo es un marcador (sin distinguir
  mayúsculas) si es `<...>` con solo letras, dígitos, espacios, `-`, `_` y `.`
  dentro (máximo 60 caracteres), o palabras de marcador separadas por `-` o
  `_`, opcionalmente tras un prefijo de token conocido (`sk-`, `ghp_`, `gho_`,
  `ghu_`, `ghs_`, `github_pat_`, `glpat-`, `xox[abprs]-`, `AKIA`). El vocabulario
  es `your`, `my`, `api`, `key`, `apikey`, `token`, `secret`, `password`,
  `access`, `client`, `auth`, `here`, `goes`, `insert`, `replace`, `replaceme`,
  `change`, `changeme`, `me`, `example`, `placeholder` y `xxx` (o más `x`); hace
  falta al menos una palabra que marque (`your`, `replace`, `replaceme`,
  `change`+`me`, `changeme`, `insert`, `example`, `placeholder`, `here` o
  `xxx…`). `password`, `secret`, `token` o `api-key` solos no son marcadores, y
  un token con cualquier tramo fuera del vocabulario se sigue rechazando. En
  `mcp :add` (JSON pegado y `server.json`) un marcador que hoy se rechaza o que
  está en una posición sensible se sustituye por `${NOMBRE}` antes de las
  comprobaciones y nunca queda escrito: el nombre sigue las reglas actuales
  (bandera, parámetro, variable, cabecera) y, sin contexto, es
  `<SERVIDOR>_API_KEY` (`PASSWORD` para una contraseña de cadena de conexión),
  único en el loom. Dentro de un texto mayor (cadena de conexión, texto JSON,
  `--x=…`, ruta o consulta de URL, `sh -c`) se sustituye solo su tramo y el
  resto queda igual. Un marcador en una posición no sensible y sin forma de
  token (`--dir <ruta>`) se queda como está. Cada sustitución emite
  `W_MCP_PLACEHOLDER` (`name`, `var`) en texto y `--json`, sin el valor. En un
  archivo canónico escrito a mano los marcadores siguen contando como literales
  para `loom :push`, `:link` y la máscara.
- **Banderas negadas.** Una `--bandera` cuya primera palabra es `no` y tiene más
  palabras (`--no-auth`, `--no-password`, `--no_token`, `--noAuth`) no es
  sensible para la detección, la conversión (`mcp :add`, `server.json`,
  asignaciones con separadores, banderas dentro de `sh -c`), la máscara y la
  importación. Solo banderas: nombres de variables, cabeceras y parámetros de
  URL no cambian. Un token reconocible en el valor se sigue detectando
  (`--no-auth <token real>` no se acepta). Una bandera sensible seguida de un
  valor que empieza por un solo `-` (`--api-key -abc123`) lo trata como valor; un
  valor que empieza por `--` sigue siendo bandera y una opción corta de una
  letra (`-v`) no es un valor; `mcp :add` aplica la misma regla.

Archivos `server.json` del registro (solo en `mcp :add`; `knowledge :import`
no cambia):

- **Versiones del esquema.** Aceptadas: `2025-09-16`, `2025-09-29`,
  `2025-10-11`, `2025-10-17` y `2025-12-11`. Sin `$schema` el archivo se lee
  como `2025-12-11` y la salida lo dice. `2025-07-09` (claves en snake_case),
  cualquier otra versión —incluidas `draft` y una posterior (actualiza Trama)—
  y un `$schema` que no sea
  `https://static.modelcontextprotocol.io/schemas/<fecha>/server.schema.json` se
  rechazan con `E_MCP_SCHEMA`, nombrando la versión y las aceptadas; las claves
  snake_case como `registry_type` o `environment_variables` sin `$schema` se
  rechazan como formato antiguo. La forma informada es `server.json (<versión>)`.
  Un `server.json` dentro de un bloque Markdown cuenta como bloque con
  servidor. Los metadatos (`description`, `title`, `repository`, `icons`,
  `_meta`, …) se ignoran y nunca se imprimen; se valida el tipo de cada campo
  que se usa y `null` se rechaza donde se usa.
- **Opciones.** Son utilizables los paquetes npm (`registryType: "npm"`) con
  `transport.type: "stdio"` y los remotos con `type: "streamable-http"`.
  `mcpb`, `pypi`, `oci`, `nuget`, cualquier otro `registryType`, npm con otro
  transporte y `sse` u otros remotos se omiten y se listan por tipo. Si
  ninguna es utilizable, el error nombra los tipos encontrados (o dice que el
  archivo no trae `packages` ni `remotes`). Con una utilizable se usa. Con
  varias, un terminal lista número, tipo, paquete y versión o host de la URL y
  pide el número; sin terminal o con `--json` el error las lista. Trama nunca
  elige sola.
- **Nombre.** `--name` lo sustituye; si no, se usa la parte de `name` tras `/`
  y la salida dice que se tomó de ahí. Si falta o no es un segmento seguro, el
  error pide `--name` (`E_MCP_NAME`).
- **Paquete npm → `npx`.** `command` es `npx` y `args` es
  `["-y", <runtimeArguments>, "<identifier>@<version>", <packageArguments>]`.
  `identifier` es un nombre de paquete npm válido con o sin ámbito; nunca
  empieza por `-` ni es una URL o una ruta. `version` es obligatoria, exacta
  (sin rangos, sin `latest`, solo `[0-9A-Za-z.+-]`). `registryBaseUrl` está
  ausente o es `https://registry.npmjs.org` (con o sin `/` final); otro se
  rechaza. `runtimeHint` está ausente o es `npx`; otro se rechaza nombrándolo.
  `runtimeArguments` solo acepta `-y`/`--yes` (sin duplicar), un posicional
  igual a `identifier` o `identifier@version` (sin duplicar) y `-p` o
  `--package` con valor `identifier` o `identifier@version` seguido de un
  posicional fijo con el nombre del binario, que produce
  `-y --package <identifier>@<version> <bin>`. Cualquier otro (`-c`,
  `--registry`, otro `--package`, …) se rechaza porque cambia qué ejecuta
  `npx`. `fileSha256` se ignora.
- **Remoto.** El servidor canónico es remoto con `url` y `headers`; la URL usa
  `http://`, `https://` o empieza por una `{variable}` declarada, y los nombres
  de cabecera son válidos y sin duplicados (sin distinguir mayúsculas).
- **Variables (`{x}` → `${NOMBRE}`).**
  - `environmentVariables`: cada entrada queda `NOMBRE: ${…}` con la misma
    regla que un bloque pegado (`CLAVE`, o `SERVIDOR_CLAVE` si hay colisión o
    es reservada). Un `value` fijo solo es una sugerencia.
  - `headers`: `Bearer {x}` pasa a `Bearer ${SERVIDOR_X}` y `{x}` a
    `${SERVIDOR_X}`. Lo demás (sin `value`, un literal o una plantilla
    compuesta) hace que la cabecera entera sea una variable
    `${SERVIDOR_CABECERA}` con el aviso de valor completo, y la plantilla o el
    literal se muestra como sugerido solo si no parece secreto.
  - `args`: un argumento con `value` es fijo y se incluye siempre; cada `{x}`
    declarada en sus `variables` pasa a `${SERVIDOR_X}` y una `{x}` no
    declarada queda literal. Un posicional sin `value` pasa a
    `${SERVIDOR_<valueHint>}`. Un argumento con nombre sin `value` produce la
    bandera y `${SERVIDOR_<bandera>}` en dos argumentos; con `value: ""` solo
    la bandera. `isRepeated` se incluye una vez y se dice.
  - `url`: cada `{x}` declarada en `variables` pasa a `${SERVIDOR_X}`; un
    `value` fijo se sustituye. Una `{x}` sin declarar se rechaza.
  - `default` y `value` no canónicos solo son sugerencias y nunca se guardan;
    se ocultan si `isSecret` o si las reglas del bloque pegado los consideran
    secretos. `placeholder` y `description` no se imprimen. `choices` se
    muestra junto a la variable, sin caracteres de control y con máximo 200
    caracteres, oculto si `isSecret`. La definición generada pasa por las
    mismas comprobaciones que un bloque pegado, incluido `HasLiteralSecret`
    sobre los bytes finales; ningún mensaje repite un valor del archivo.
- **Variables informadas.** Cada `${NOMBRE}` presente en la definición generada
  (`env`, `headers`, `args`, `url`) aparece en la salida de variables (texto y
  `--json`) con dónde se usa y si está definida, como en un bloque pegado. Una
  plantilla `${x}` cuya `x` es una variable declarada produce `${SERVIDOR_X}`, no
  `$${SERVIDOR_X}`.
- **Variables opcionales.** Una variable es opcional cuando `isRequired` es
  falso (o falta) y no tiene un `value` fijo (variables de entorno, cabeceras,
  argumentos y variables de URL o plantilla; un argumento con plantilla es
  requerido si él o alguna variable suya lo es). Con terminal Trama pregunta
  por cada una (`¿Incluir <nombre>? [s/N]`, mostrando dónde va y si es
  secreto); por defecto, no. Sin terminal o con `--json` no se incluye y se
  lista como omitida (`omitted_optionals`, `[]` si no hay). Una variable
  opcional de la URL usada en la URL, o una variable opcional de una plantilla
  que sí se incluye, se incluye como `${…}` y no se pregunta porque no se
  puede quitar de en medio.
- **Salida.** Además de la salida de un bloque pegado, `mcp :add` informa la
  opción elegida, las opciones omitidas, el nombre derivado, la versión del
  esquema supuesta, los opcionales omitidos y los argumentos repetibles;
  `--json` añade los mismos datos y `--dry-run` pregunta igual sin escribir.

**Asignaciones con separadores de shell (P26, solo en `mcp :add`).** Si un
argumento es `NOMBRE=valor` o `--bandera=valor` de nombre sensible y el valor
(sin un `Bearer ` inicial) tiene espacios, `; & | < >`, un salto de línea, una
comilla inversa o `$(`: el argumento se conserva entero solo si el texto antes
del primer separador no está vacío y es una referencia (o `true`, `false`,
`none`) y el resto no tiene ningún secreto literal —detector de valor, detector
de bandera/asignación, credenciales de URL, un `Bearer <token>` literal o un
secreto literal en una línea `-H`/`--header`— ni un `=` seguido de un valor
literal (solo referencias, `true`, `false` o `none`). Si no, se rechaza con
`E_MCP_SECRET`: un prefijo vacío o literal recibe que escriba `${NOMBRE}` en
lugar del valor, y un prefijo con referencia cuyo resto mezcla literales recibe
que el argumento mezcla una variable con otros valores literales y que lo separe
o use referencias; los mensajes nombran servidor y campo y nunca el valor.
`HasLiteralSecret` sigue la misma regla, así que un valor vacío aislado
(`API_KEY=`) se comporta como antes. No se pierde texto en silencio.
`knowledge :import` no cambia.

`mcp :add` escribe solo `loom/knowledge/<capa>/mcp/<nombre>.json` (formato
actual, validado con `Parse`), sin tocar archivos de agentes, `state.json` ni
confianza. La capa debe existir. No se sigue un enlace en `mcp/` ni en el
destino; un nombre existente en la capa (también si solo difiere en mayúsculas
o el archivo está dañado) es `E_MCP_EXISTS` y no se toca. La creación es
exclusiva; si falla uno de varios servidores se quitan solo los creados en esa
ejecución. El mismo nombre en otra capa se permite y se dice cuál gana. Si el
nombre está desactivado en esta máquina, se dice. Con migraciones pendientes el
comando se detiene; `--dry-run` hace todo menos escribir y muestra la definición
saneada.

La salida informa la forma detectada, los servidores añadidos (tipo, capa,
ruta) y cada variable (nombre, dónde se usa, definida o falta, sugerido si lo
hay). Por cada variable que falta imprime un comando que oculta el valor
mientras se escribe y la define en la sesión actual y en las nuevas, sin que
Trama lo ejecute nunca. En Linux la forma sale de `SHELL` (el nombre base de la
shell de inicio de sesión; cualquier valor distinto de `zsh` o `fish`, incluido
vacío, usa la forma de Bash) y en Windows siempre se usa PowerShell. Quien use
otra shell toma la suya de esta lista:

- Linux (Bash):
  `read -rsp 'NOMBRE: ' v && echo && printf 'export NOMBRE=%q\n' "$v" >> ~/.bashrc && export NOMBRE="$v" && unset v`
- Linux (zsh):
  `read -rs 'v?NOMBRE: ' && echo && printf 'export NOMBRE=%q\n' "$v" >> "${ZDOTDIR:-$HOME}/.zshrc" && export NOMBRE="$v" && unset v`
- Linux (fish):
  `read -s -P 'NOMBRE: ' v && set -Ux NOMBRE "$v" && set -e v`
- Windows (PowerShell 5.1 y 7, sin `&&`):
  `$v = (New-Object System.Net.NetworkCredential('', (Read-Host 'NOMBRE' -AsSecureString))).Password; [Environment]::SetEnvironmentVariable('NOMBRE', $v, 'User'); $env:NOMBRE = $v; Remove-Variable v`

`cmd.exe` no puede ocultar la entrada: en Windows hay que usar PowerShell.
PowerShell y fish muestran un carácter de máscara por cada carácter escrito; al
pegar en la consola de PowerShell hay que comprobar que entró el valor
completo.

`mcp :add` avisa de que el comando de Bash deja el valor en texto plano en
`~/.bashrc`, el de zsh en `.zshrc` (o `$ZDOTDIR/.zshrc`) y el de fish en las
variables universales de fish (`~/.config/fish/fish_variables`), y de que hay
que reiniciar el agente. Sin variables lo dice. El siguiente comando es
`trama project :link`, o `trama agent :add <agente>` si no hay agentes
activos. `W_MCP_VAR_CLAUDE_EMPTY` (`name`, `var`) avisa de que Claude Code lee
`ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `AWS_BEARER_TOKEN_BEDROCK`,
`HTTPS_PROXY` o `NPM_TOKEN` como vacía en `url` o `headers` remotos (ejemplos de
su documentación, no exhaustiva). `W_MCP_PLACEHOLDER` (`name`, `var`) avisa de
que un marcador de ejemplo se convirtió en una referencia. `--json` devuelve
los mismos datos sin preguntas; las listas vacías son `[]`.

`mcp :show [--main | --knowledge <capa>] [--hide | --reveal] [<nombre>]` muestra
un servidor o todos. Sin nombre lista todas las capas de conocimiento, `main`
primero y el resto en orden alfabético, con un encabezado por capa; los
servidores se ordenan por nombre y las capas sin servidores se omiten. `--main`
equivale a `--knowledge main`, y una capa que no existe es
`E_KNOWLEDGE_UNKNOWN` con un mensaje que nombra la capa y cómo crearla, sin
mencionar ningún repositorio. Con nombre muestra las capas que lo tienen dentro del
filtro; si ninguna, es `E_MCP_UNKNOWN`. Sin resultados y sin nombre imprime un
mensaje y sale con 0 (`servers: []` en `--json`); con filtro el mensaje nombra
la capa. `--main` con `--knowledge` y `--hide` con `--reveal` fallan con
`E_CLI_FLAG_CONFLICT` (un booleano escrito como `=false` no cuenta). `--hide` es
el valor por defecto.

Sin nombre, cada servidor muestra capa, ruta, sistemas, repositorios, confianza,
baja personal, variables y definición, pero no traducciones. Con nombre, además,
muestra las traducciones de Claude Code y OpenCode, que conservan las
referencias como las escribe `:link`. Cada variable se muestra como
`variable NOMBRE: <estado>` con una etiqueta fija, sin traducir:
`[DEFINED - SET]`, `[DEFINED - UNSET]` (existe y está vacía) o
`[UNDEFINED - UNSET]`. En la definición mostrada, cada `${NOMBRE}` de esas
variables se sustituye en su sitio (en `env`, `headers`, `args`, `url` y
cualquier otra cadena de la definición) por `NOMBRE <estado>`; `${TRAMA_LOOM}` y
las referencias que no están en la lista se quedan como están. La sustitución es
de una sola pasada: un valor que contiene `${OTRA}` no se vuelve a expandir.

`--reveal` muestra los valores reales: cada `${NOMBRE}` pasa a su valor, o a
`NOMBRE <estado>` si está vacía o no existe, y la línea de la variable muestra el
valor o el estado. También quita la máscara `***`: la definición y las
traducciones salen de la definición sin enmascarar; los motivos de un archivo
dañado siguen enmascarados. Las traducciones conservan siempre las referencias
`${NOMBRE}`/`{env:NOMBRE}`, también con `--reveal`: los valores y las etiquetas
de estado nunca las sustituyen, y solo los secretos literales de la definición
salen sin enmascarar (con Cc/Cf escapados). Solo se acepta en un terminal real: con `--json` y
con la salida estándar que no es un terminal (tubería, archivo, `/dev/null`,
`NUL`) se rechaza con `E_MCP_REVEAL` (salida 2) antes de abrir el proyecto, leer
archivos o leer variables. Los caracteres de control y de formato (categorías
Unicode Cc y Cf, incluidos ESC, DEL, C1 y los de dirección bidireccional) nunca
llegan crudos al terminal: en la línea de la variable salen escapados (`\n`,
`\t`, `\u001b`, `\u202e`; un byte que no es UTF-8 como `\xNN`) y en la
definición y las traducciones como escapes JSON, que siguen siendo válidos;
`&`, `<` y `>` se muestran tal cual. El valor no se guarda, no se escribe en
ningún archivo y no aparece en errores ni avisos. Un agente que crea su propio
terminal puede usar `--reveal`, y lo revelado queda en el historial de la
consola.

Sin `--reveal` se enmascara con `***` en `command`, `args`, `url`, `oauth` y
overrides todo lo que `mcp :add` convertiría o rechazaría, incluidos los
parámetros de consulta y fragmento de cualquier URL o argumento con `?` o `#`
(también si empieza por una referencia `${NOMBRE}`), y además el valor que sigue
a una bandera sensible aunque empiece por `-`. `--json` conserva las referencias
`${NOMBRE}` y la máscara `***` en definiciones y traducciones, añade `set` a cada
variable y `name` a cada servidor, y deja vacío el `name` de arriba cuando no se
pide un servidor; sin nombre no hay `claude` ni `opencode`. Un archivo dañado,
un nombre no válido, un enlace o una carpeta se informan con su nombre y su
motivo, sin contenido, y no detienen la lista; nunca se siguen enlaces. Un
nombre inexistente es `E_MCP_UNKNOWN`; con migración pendiente se comporta como
`mcp :list`. No escribe nada. `mcp :list` usa la misma máscara en su columna de
comando o URL (texto y `--json`) y no lista agentes para un servidor omitido por
un secreto literal.

`mcp :remove <nombre> [--knowledge <capa>]` quita
`knowledge/<capa>/mcp/<nombre>.json`. Sin `--knowledge` el nombre debe existir
en exactamente una capa; si hay varias, error pidiendo `--knowledge`. También se
puede borrar un archivo dañado. Solo se borra un archivo regular (`os.Lstat`):
un enlace o una carpeta se rechazan. Pide confirmación en un terminal mostrando
la ruta; sin terminal se niega igual que `knowledge :remove` (con `--json`
cancela y no borra nada). No toca archivos de agentes ni `state.json`; después
ejecuta `trama project :link`.

## Traducción

| | Claude Code | OpenCode |
|---|---|---|
| Archivo (modo repo) | `.mcp.json` en la raíz del repo | `mcp` en el `opencode.json` generado |
| Archivo (modo proyecto) | `.mcp.json` en la raíz del proyecto | el `opencode.json` del proyecto |
| Local | `command` + `args` + `env` | `type: "local"`, `command` como arreglo, `environment` |
| Remoto | `type: "http"`, `url`, `headers` | `type: "remote"`, `url`, `headers` |
| Referencia en `env`, `headers`, `args`, `url` | `${NOMBRE}` | `{env:NOMBRE}` (el mismo nombre; `Bearer {env:NOMBRE}` en headers) |
| Esquema | — | V2 (`mcp.servers.<nombre>`) para 2.x y desconocida; V1 solo para una 1.x detectada |
| Activar/desactivar | — | V2 usa `disabled`; V1 usa `enabled` |
| `oauth` común | `clientId`, `scopes` (desde `scope`), `callbackPort`, `authServerMetadataUrl` | V2/desconocida: `client_id`, `scope`, `callback_port`, `auth_server_metadata_url`; V1: `clientId`, `scope`, `callbackPort` (omite `authServerMetadataUrl` con `W_MCP_OPTION_UNSUPPORTED`) |
| Override `opencode.oauth` | — | Reemplaza al común; V2 traduce `clientId`→`client_id`, `clientSecret`→`client_secret`, `callbackPort`→`callback_port`, `redirectUri`→`redirect_uri`, `authServerMetadataUrl`→`auth_server_metadata_url`, mientras una `authServerMetadataUrl` literal limpia queda literal; V1 conserva camelCase y omite `authServerMetadataUrl` con `W_MCP_OPTION_UNSUPPORTED` |
| `opencode.timeout` | — | V2/desconocida: el objeto tal cual; un número `n > 0` pasa a `{"startup": n, "catalog": n, "execution": n}`, `0` se omite. V1: el número tal cual; un objeto toma `catalog`, si falta `startup` y si falta `execution`, con `W_MCP_OPTION_UNSUPPORTED` |

OpenCode 2.x y una versión desconocida escriben `disabled` (`enabled: false`
pasa a `disabled: true`); V1 escribe `enabled` (`disabled: true` pasa a
`enabled: false`). Las referencias se traducen siempre con el mismo nombre de
variable en `env`, `headers` (también tras `Bearer `), `args` y `url`; el valor
de la variable nunca se escribe en ningún archivo generado. Una variable sin
asignar llega a Claude Code como el texto `${VAR}` y a OpenCode vacía. Claude
Code lee vacías algunas variables de credenciales en `url`/`headers` remotos en
algunos casos; comprueba el comportamiento del agente con las credenciales que
necesites.

En Windows el driver de Claude envuelve como `command: "cmd"`,
`args: ["/c", ...]` un comando local que resuelve a `.cmd` o `.bat`; resuelve con
`PATHEXT` sin ejecutar nada. El driver de OpenCode nunca envuelve. El archivo
canónico es igual en todos los sistemas.

Los archivos generados siguen las reglas de siempre: registrados en
`state.json` con hash, excluidos de git, sin sobrescribir un archivo versionado o
ajeno, y una edición local se conserva con `W_LOCAL_EDIT`.

## Avisos al materializar

- `W_MCP_VAR_MISSING` (`name`, `var`): al materializar, una vez por cada
  variable referenciada que no está definida en el entorno del miembro en un
  servidor que llega a un agente activo. Solo se comprueba la presencia
  (`os.LookupEnv`); nunca se lee el valor y el aviso no bloquea. Sale en
  `project :link` y en cualquier comando que reutilice el plan MCP, en texto y en
  `--json`, sin duplicados. `project :doctor` sigue dando su hallazgo
  `W_MCP_VAR_MISSING` una sola vez.
- `W_MCP_OPTION_UNSUPPORTED` (`name`, `option`): solo con un agente OpenCode
  activo detectado como 1.x, para `oauth.authServerMetadataUrl` (se omite en V1)
  u `opencode.timeout` como objeto (se reduce a un número en V1).
- `W_MCP_SECRET` (`name`, `path` = `loom/knowledge/<k>/mcp/<name>.json`): una
  definición canónica lleva un secreto literal. Se trata como no utilizable: no
  se pide confianza para ella, no se escribe en `.mcp.json` ni en
  `opencode.json`, y lo que Trama había escrito para ella se retira (como con
  `mcp :disable`). La capa ganadora se elige primero: si gana la del
  repositorio y lleva un secreto, no se sustituye por la de `main`. El aviso
  sale en `project :link`, `agent :add`, `loom :pull`, `mcp :enable`/`:disable`,
  `mcp :list` y `project :doctor`, aunque el servidor no llegue a ningún agente
  activo, en texto y `--json`, sin el valor. `project :doctor` informa del mismo
  hallazgo y no comprueba variables ni ejecutable de ese servidor. El loom no
  se toca, y un archivo de agente editado a mano se conserva con `W_LOCAL_EDIT`.

## Selección y confianza

Un servidor llega a un repo cuando vive en `knowledge/main/mcp/` o en la capa de
ese repositorio, el agente está activo, el miembro no lo desactivó y, para un
servidor local, el miembro confía en él. En modo proyecto se escriben en la raíz
del proyecto solo los servidores de `main`.

La primera vez que un servidor local se materializaría en una máquina, Trama
muestra el comando, sus argumentos y los nombres de las variables referenciadas,
avisa de que el comando podrá leer todas las variables de entorno del miembro y
de que su salida llega al proveedor del modelo, y pregunta
`¿Confiar en el servidor MCP <nombre>? [s/N]` (por defecto no). La respuesta se
guarda como hash de `type + command + args` **y los overrides normalizados de
`claude`/`opencode`** en `.trama/state.json`; un comando, argumento u override
distinto vuelve a preguntar. Sin terminal o con `--json`, un servidor sin
confianza no se materializa y `W_MCP_UNTRUSTED` lo lista. Los remotos no
preguntan. Una definición con un secreto literal nunca se confía, escribe ni
materializa (ver `W_MCP_SECRET`); se omite después de elegir la capa ganadora,
nunca se sustituye por la otra capa.

```powershell
trama mcp :list
trama mcp :disable "posgrados-railway"
trama mcp :enable "posgrados-railway"
```

El opt-out es personal y local; nunca va al loom.

## Conflictos

Si un repo versiona `.mcp.json` o tiene su propio `opencode.json`, Trama no lo
toca: `W_TARGET_TRACKED`, y ese agente no recibe los MCP del loom en ese repo.
Impórtalo con `knowledge :import` y confirma la limpieza si quieres moverlo al
loom.

## Importación

`knowledge :import --from repo|path` reconoce `.mcp.json` y la sección `mcp` de
`opencode.json`/`opencode.jsonc` (V1 y V2). En un origen v0.0.0 con `--from
path` lee también, en orden después de los archivos de la raíz,
`adapters/opencode/opencode.json`, `adapters/opencode/opencode.jsonc` y
`adapters/claude/.mcp.json`; los enlaces, archivos sobredimensionados y
candidatos a secreto se omiten como en el resto. Escribe un archivo canónico por
servidor, nunca escribe un valor en el loom y lista los nombres de las variables
creadas sin sus valores. Consulta [import-and-migration.md](import-and-migration.md)
para las reglas completas de conversión, incluidos los orígenes no admitidos y
los avisos.

- Una cabecera `Bearer <valor>` (prefijo sin distinguir mayúsculas, escrito
  siempre como `Bearer `) conserva el prefijo `Bearer `: `Bearer ${X}`,
  `Bearer ${env:X}` y `Bearer {env:X}` dan `Bearer ${X}`, y `Bearer <literal>`
  da `Bearer ${<SERVIDOR>_<CLAVE>}`. En `env` y `headers`, `${env:X}` y
  `{env:X}` solo se convierten si son el valor completo o el resto tras
  `Bearer `; cualquier otra mezcla es literal y pasa a ser una referencia nueva.
  En `args` y `url`, `${env:X}` y `{env:X}` pasan a `${X}` en su posición. Los
  secretos literales de `args` y de la consulta o fragmento de la URL se
  sustituyen por referencias, y la definición importada normalmente pasa la
  comprobación de secretos de `loom :push`. `knowledge :import` no cambia en lo
  demás: puede seguir escribiendo una definición que `loom :push` y `:link`
  ahora rechazan (por ejemplo un literal que solo detectan las comprobaciones
  nuevas, o un nombre que empieza por `sk-` como `sk-tools`).
- En `args`, un argumento desnudo `Nombre: valor` es cabecera solo si `Nombre`
  cumple `^[A-Za-z][A-Za-z0-9-]*$`. `--header X`, `--header=X`, `-H X` y
  `-H=X` siempre se tratan como cabeceras de forma explícita; cualquier otro
  argumento queda intacto.
- `oauth` pasa al bloque común cuando el servidor es `remote`, solo trae claves
  comunes (`scopes` pasa a `scope`, snake_case a camelCase) y sus valores son
  literales válidos; `clientId` es opcional. En un origen OpenCode, una
  `authServerMetadataUrl` literal limpia queda literal en el override
  `opencode.oauth` que se usa para claves no comunes o referencias, con los
  literales de `clientId`, `clientSecret` y `redirectUri` convertidos en
  referencias (`false` y `{}` incluidos). Un origen `.mcp.json` de Claude nunca
  escribe `opencode.oauth`: los campos no comunes se omiten con
  `W_IMPORT_MCP_FIELD`, y un bloque que no puede ser común válido (servidor
  local, valor inválido) o está vacío se descarta nombrando `oauth` en ese
  aviso (un objeto vacío no necesita aviso).
- `timeout` pasa a `claude.timeout` u `opencode.timeout`; `enabled`/`disabled`
  pasan a un override de OpenCode. Los campos desconocidos se descartan con
  `W_IMPORT_MCP_FIELD` nombrando solo los campos.
- El `.mcp.json` crudo nunca se copia y la sección `mcp` se quita del
  `opencode.json`/`opencode.jsonc` importado.

Define los valores en tu propio entorno. `project :doctor` informa cada variable
referenciada como definida o faltante (solo presencia) y si el ejecutable local
está en `PATH`. Para los servidores que llegan a OpenCode también avisa
`W_MCP_VAR_CHARS` cuando un valor presente contiene `$`, `{`, `}` o `%`; el valor
solo se examina en memoria y nunca se imprime, guarda ni registra, tampoco su
longitud. En Windows, tras crear o cambiar una variable, reabre el agente; en
OpenCode 2.x, detén su servicio en segundo plano o reinicia el equipo (en la
validación real, OpenCode no vio la variable hasta reiniciar).

## Seguridad

- El loom guarda solo referencias. `loom :push` rechaza un archivo MCP cambiado
  que no se puede revisar —JSON inválido, clave duplicada en cualquier objeto,
  raíz que no es un objeto, campo de primer nivel desconocido, tipo erróneo en
  cualquier campo conocido, clave de override no permitida u `oauth` con un
  campo desconocido o de tipo erróneo— con `E_FORMAT_INVALID` nombrando su ruta
  relativa y sin mostrar valores. Rechaza secretos literales con
  `E_LOOM_SECRET_SUSPECT`: valores o claves literales de `env`/`headers`,
  credenciales de URL y tokens reconocibles en cualquier parte de una URL
  (incluida la ruta), argumentos con nombre sensible (`--nombre=valor`,
  `--nombre valor`, `NOMBRE=valor`), valores que empiezan por un solo `-` tras
  una bandera sensible (`--api-key -abc123`), cabeceras de `--header`/`-H` con
  nombre sensible (separadas o con `=`; un `Nombre: valor` desnudo es cabecera
  solo si `Nombre` cumple `^[A-Za-z][A-Za-z0-9-]*$`), `Bearer <literal>`,
  contraseñas literales en URLs, parámetros sensibles de consulta o fragmento
  con valor literal, tokens, cadenas de conexión (`Password=`/`Pwd=`) y texto
  JSON con clave sensible en `args`, banderas o asignaciones incrustadas
  (también dentro de `sh -c`) en `args`, todos los detectores aplicados también
  a `command`, y cadenas o claves literales de `oauth` y de los overrides. No
  son secretos los valores vacíos, `true`, `false`, `none`, `${NOMBRE}`,
  `Bearer ${NOMBRE}` ni un valor formado solo por referencias; una bandera
  negada (`--no-…`) no es sensible salvo que su valor lleve un token
  reconocible. El mismo detector usan `loom :push`, la comprobación final de
  `mcp :add`, `:link` y `project :doctor`. El mensaje nombra el archivo, nunca
  el valor, y no se comitea nada. No se detecta `-k <secreto>`, un token sin
  prefijo conocido en la ruta de una URL, ni un valor que empiece por `--` tras
  una bandera sensible.
- La `url` y las `headers` de un servidor remoto son del autor del loom: un loom
  puede pedir **cualquier** variable de entorno del miembro en esos lugares.
  Revisa el loom antes de confiar en él; la pregunta de confianza solo cubre a
  los servidores locales.
- Trama nunca ejecuta un comando MCP. De una variable comprueba la presencia,
  salvo que `mcp :show` también mira si está vacía y, con `--reveal` en un
  terminal real, muestra su valor; nunca lo guarda ni lo escribe. El aviso de
  caracteres de OpenCode (`W_MCP_VAR_CHARS`) examina un valor en memoria y
  nunca lo imprime, guarda ni registra. Los avisos de variable faltante solo
  comprueban presencia.
- Un proceso MCP local hereda todo el entorno del usuario, así que cualquier
  servidor local de cualquier proyecto puede leer los secretos de los demás. La
  pregunta de confianza lo dice; consulta [security.md](security.md).
- El **propio agente** también puede leer las variables del usuario. En la
  validación real, cuando el MCP falló, OpenCode usó `psql` con la contraseña de
  la base tomada de su entorno. Trata la shell del agente como si tuviera el mismo
  acceso que el miembro: prefiere `permission bash: ask` en el repositorio y un
  usuario de base de datos de **solo lectura** para cada MCP.
- No se ha descartado que los valores con `$`, `{`, `}` o `%` fallen en la
  sustitución `{env:}` de OpenCode. Usa contraseñas alfanuméricas (y evita esos
  caracteres) en las variables que expande una referencia `{env:NOMBRE}`.

Consulta [commands.md](commands.md) para la CLI completa y
[troubleshooting.md](troubleshooting.md) para Windows, `cmd /c` y headers
remotos.
