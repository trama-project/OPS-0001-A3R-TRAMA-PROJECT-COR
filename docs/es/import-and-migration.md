# Importar y migrar

`knowledge :import` copia conocimiento existente de agentes al loom.

- Desde un repositorio del proyecto (solo lectura):

  ```powershell
  trama knowledge :import --from repo --clean no --dry-run api
  trama knowledge :import --from repo --clean no api
  ```

  Los archivos de agente van a `knowledge/main/context/imported/api/`; las
  skills válidas al pool. `.env`, claves, enlaces y archivos de más de 100 MB se
  omiten con aviso. `.mcp.json`, `opencode.json` y `opencode.jsonc` de la raíz se
  leen para servidores MCP; un `opencode.json` ilegible se omite con
  `W_MCP_INVALID` (su ruta completa en `name`) y nunca se copia. `--clean yes`
  quita solo copias versionadas, sin cambios y con el hash importado, con un
  commit acotado y push bajo candado. `ask` necesita terminal; si no la hay,
  conserva los archivos y avisa.

- Desde una carpeta:

  ```bash
  trama knowledge :import --from path /old/AGT/knowledge-core
  trama knowledge :import --from path --as documents /old/DOC
  trama knowledge :import --from path --as tools /old/TLS
  ```

  Una carpeta con `AGENTS.md` y `context/`, `commands/`, `agents/`, `skills/` o
  `adapters/` se trata como knowledge v0.0.0 y se mapea a `knowledge/main/`.
  Lo que no encaja se copia bajo `context/imported/<carpeta>/`.

  En un origen v0.0.0 la importación lee además, después de los archivos de la
  raíz, `adapters/opencode/opencode.json`, `adapters/opencode/opencode.jsonc` y
  `adapters/claude/.mcp.json` para servidores MCP. El `permission` del adaptador
  se escribe en `knowledge/<capa>/adapters/opencode/opencode.json` conservando el
  orden de las reglas y avisa `W_IMPORT_PERMISSIONS`; `$schema` se descarta. Las
  demás claves (sin `mcp` ni `permission`) se copian bajo `context/imported/`
  con `W_IMPORT_LEGACY_ADAPTER`. Nunca se sobrescribe: lo idéntico se omite y lo
  distinto es un conflicto que queda en `context/imported/`.

`--dry-run` imprime el plan y no escribe. `--clean` solo aplica a repo.

### Reglas de conversión de MCP

- Una cabecera `Bearer <valor>` (prefijo sin distinguir mayúsculas, escrito
  siempre como `Bearer `) conserva el prefijo: `Bearer ${X}`,
  `Bearer ${env:X}` y `Bearer {env:X}` dan `Bearer ${X}`; `Bearer <literal>` da
  `Bearer ${<SERVIDOR>_<CLAVE>}`. En `env` y `headers`, `${env:X}` y `{env:X}`
  solo se convierten si son el valor completo o el resto tras `Bearer `;
  cualquier otra mezcla es literal y pasa a ser una referencia nueva
  `${<SERVIDOR>_<CLAVE>}`.
- En `args` y `url`, `${env:X}` y `{env:X}` pasan a `${X}` en su posición.
- En `args`, un argumento desnudo `Nombre: valor` es cabecera solo si `Nombre`
  cumple `^[A-Za-z][A-Za-z0-9-]*$`. `--header X`, `--header=X`, `-H X` y
  `-H=X` siempre se tratan como cabeceras de forma explícita; cualquier otro
  argumento queda intacto.
- `${X:-defecto}` se guarda como `${X}`; el defecto no se guarda ni se muestra,
  y `W_IMPORT_MCP_DEFAULT` nombra el servidor y la variable.
- Los secretos literales en `args` y en la consulta o fragmento de la URL siguen
  las reglas de `loom :push`: se sustituyen por `${<SERVIDOR>_<CLAVE>}`
  conservando el resto, entran en las variables creadas y la definición
  importada siempre pasa la comprobación de secretos. Ningún motivo de aviso
  contiene un valor.
- Los servidores SSE o WebSocket (también una URL `ws`/`wss`) se omiten con
  `W_IMPORT_MCP_SKIPPED` nombrando el servidor y la función. Un servidor con
  `cwd`, `envFile`, `inputs`, `headersHelper` o `${input:…}` se omite igual,
  nombrando el campo; para `cwd` el mensaje sugiere poner la ruta completa en
  `args` o usar una variable.
- `timeout` pasa a `claude.timeout` u `opencode.timeout`; `enabled`/`disabled`
  pasan a un override de OpenCode. `oauth` pasa al bloque común cuando el
  servidor es `remote`, solo trae claves comunes (`scopes` pasa a `scope`,
  snake_case a camelCase) y sus valores son literales válidos; `clientId` es
  opcional. En un origen OpenCode, una `authServerMetadataUrl` literal limpia
  queda literal en el override `opencode.oauth` para claves no comunes o
  referencias, con los literales de `clientId`, `clientSecret` y `redirectUri`
  convertidos en referencias (`false` y `{}` incluidos). Un origen `.mcp.json`
  de Claude nunca escribe `opencode.oauth`: los campos no comunes se omiten con
  `W_IMPORT_MCP_FIELD`, y un bloque que no puede ser común válido (servidor
  local, valor inválido) o está vacío se descarta nombrando `oauth` en ese aviso
  (un objeto vacío no necesita aviso).
- Cualquier otro campo desconocido se descarta y `W_IMPORT_MCP_FIELD` nombra el
  servidor y solo los nombres de los campos; el servidor se importa igual.

`project :migrate` revisa el manifiesto, el estado, los pointers, el
`knowledge.json` de todas las capas (opcional fuera de `main`), el registro de
importaciones (`knowledge/main/context/imported/ledger.json`, opcional) y la
configuración global (`kind: config`). Un JSON ilegible en ellos se detiene con
`E_FORMAT_INVALID` y su ruta. Un archivo MCP canónico dañado no es una migración
pendiente: `:link`, `:doctor`, `loom :pull`, `mcp :list` y `project :migrate`
continúan con `W_MCP_INVALID` y su ruta relativa, y se retira su materialización
anterior. Solo `loom :push` se niega a comitear un MCP cambiado que no puede
revisar (JSON inválido, clave duplicada en cualquier objeto, raíz que no es un
objeto, campo de primer nivel desconocido, tipo erróneo en un campo conocido,
clave de override no permitida u `oauth` con un campo desconocido o de tipo
erróneo) con `E_FORMAT_INVALID`
nombrando su ruta relativa, porque no puede revisarlo en busca de secretos; un
formato MCP más nuevo sigue deteniendo con `E_FORMAT_NEWER`, uno legible de
familia desconocida avisa `W_FORMAT_FAMILY_UNKNOWN` y se usa, y uno ilegible se
detiene con `E_FORMAT_NEWER` sin contar como dañado. `project :migrate`
(también `--dry-run`) avisa `W_MCP_ARGS_REF` (`name`, `path`) por cada MCP
pendiente cuyo `args` contenga un `${` que no abre una referencia `${NOMBRE}`;
no muestra el argumento ni impide migrar, pero la definición migrada puede quedar
inválida hasta corregir sus argumentos.

### Migrar a Cherenkov

Para el procedimiento completo del equipo, los detalles del respaldo y cómo
seguir en 1.7.0 con `TRAMA_VERSION`, consulta
[Actualizar a 2.0](upgrading-to-2.0.md).

Trama 2.0 lee los formatos numéricos históricos (`-1`, `-2`) y escribe solo
`cherenkov-1` en los siete tipos de archivo: `loom.json`, `knowledge.json` (de
todas las capas), archivos MCP canónicos, pointers, `state.json`, registro de
importaciones y configuración global. Las migraciones solo van hacia adelante:
`loom.json` y MCP pasan `-1 → -2 → cherenkov-1`; knowledge, pointer, state,
ledger y config pasan `-1 → cherenkov-1`. El paso a Cherenkov solo cambia el
valor de `format` de primer nivel: el orden de claves, la sangría, `&` y `<` sin
escapar, los números y el salto final quedan byte a byte. Si `format` aparece
varias veces (también con otra caja, que `encoding/json` también lee), se cambia
la última clave coincidente. El salto final original también se conserva tras
los pasos `-1 → -2`. Un MCP `-1` con una lista `repos` concreta sigue dando
`E_MIGRATION_MCP_REPOS`.

Un solo `trama project :migrate` lleva a `cherenkov-1` un proyecto escrito por
1.0.0, 1.2.0 o 1.7.0; repetirlo sobre un proyecto ya migrado dice «al día» sin
cambiar ningún byte, crear respaldo ni comitear. Un respaldo anterior a la
migración (con archivos `-1`/`-2`, con o sin `ledger.json`) se sigue restaurando
byte a byte, y su `manifest.json` conserva el formato entero.

Mientras hay archivos pendientes, `project :doctor` y `project :status` avisan y
terminan con código 0, y todos los demás comandos de proyecto se detienen con
`E_MIGRATE_PENDING` en texto y `--json`, sin cambiar ningún archivo. Las
excepciones son `loom :pull`, `project :join`, `project :migrate`, `loom :push`
(que solo avisa), `help`, `--version`, `config` y el autocompletado. `loom :pull`
y `project :join` funcionan también sobre un loom antiguo; el `state.json` que
escriben es local y ya sale en `cherenkov-1`, y no reescriben `loom/` ni
pointers.

Cuando un compañero ya trajo un pointer migrado (`cherenkov-1`) mientras el
`loom.json` local sigue pendiente, los comandos bloqueados usan
`error.migrate.pending_pull` (`E_MIGRATE_PENDING`, parámetro `repo`): ejecuta
`trama loom :pull` y, si el loom ya está al día, pide al compañero que lo
publique con `trama loom :push` o ejecuta `project :migrate`. Antes de respaldar
o escribir, `project :migrate` hace `git fetch` en cada repositorio con puntero
pendiente (a través de guard y respetando `Interactive`) y lee `@{u}` con
`git show`. Si el puntero remoto ya está en `cherenkov-1` o en uno más nuevo, sale
sin cambios con `error.migrate.pointer_remote` (`E_MIGRATE_PENDING`, parámetro
`repo`), que pide hacer `git pull` en ese repositorio y repetir. Sin upstream, sin
puntero remoto o si el fetch falla se continúa como antes; `--dry-run` no usa la
red. Un loom publicado que está adelantado sigue dando el error de loom atrasado
(`E_LOOM_BEHIND`).

La configuración global también se migra: entra en el plan como `kind: config`,
se copia antes a `config.json.bak` y se escribe por el mismo camino que
`config :lang`. Cuenta en `migrated`; si solo ella está pendiente, el comando la
migra y no dice «al día». No va dentro del respaldo del proyecto porque está
fuera de él. Una config ausente, dañada o de una familia desconocida se ignora
(igual que una más nueva), y si no se puede escribir se avisa con
`W_CONFIG_WRITE_FAILED` sin deshacer la migración del proyecto. `--dry-run` no
escribe nada.

Si un archivo usa la misma familia con una versión más nueva (`cherenkov-2`), el
comando se detiene con `E_FORMAT_NEWER` (`error.format.newer`) y no cambia nada
en todos los comandos. Un archivo legible de una familia desconocida (por
ejemplo `casimir-1`) avisa `W_FORMAT_FAMILY_UNKNOWN` una vez por comando y
familia y se lee: los comandos de lectura y `project :link` cuando no escribe ese
archivo continúan, mientras que cualquier comando que fuera a escribirlo o
borrarlo, `project :migrate` (también `--dry-run`) y `loom :push` se detienen con
`E_FORMAT_NEWER` (`error.format.family_unknown`) antes de cualquier efecto. Un
archivo que no se puede decodificar o validar también se detiene con
`E_FORMAT_NEWER`. `project :status` y `:doctor` avisan y salen con 0, y la
configuración global de familia desconocida se sigue ignorando con su aviso
propio. Trama 1.7.0 no entiende Cherenkov y responde «formato inválido»
(`E_FORMAT_INVALID`); actualiza a todo el equipo a 2.0 antes de traer un loom
migrado.

Antes de escribir, `project :migrate` comprueba cada puntero pendiente (dueño,
enlaces, estado del repositorio e identidad de git). El respaldo incluye el
registro de importaciones como `ledger.json`; los respaldos antiguos sin él
siguen restaurándose. Los commits de los punteros van antes que cualquier push:
si falla un commit posterior se conservan los commits anteriores y los archivos
migrados, se restauran los punteros sin commit y no se publica nada
(`E_MIGRATE_FAILED`, con `confirmed`, `pending` y `backup`). Ejecuta
`trama loom :push` y después `trama project :migrate` otra vez para terminar. En
esa reejecución, un repositorio con un commit de migración del puntero sin subir
(asunto `chore(trama): migrate loom pointer`) se publica aunque su puntero se
comiteara antes; un push omitido o fallido avisa con el nombre del repositorio, y
un repositorio sin ese commit no recibe push ni aviso. Cualquier push fallido
conserva el commit y sigue con los demás repositorios, avisando `W_PUSH_FAILED`
con el nombre del repo; el comando termina con código 0.

La guía completa está en `loom/documents/guides/MIGRATING-FROM-V0.md` del loom. Para
adoptar un proyecto existente con sus propios repositorios, consulta
[adopting-existing-projects.md](adopting-existing-projects.md).

## Skills en capas

Importar skills a una capa mientras `main` sigue seleccionando `"*"` avisa
`W_KNOWLEDGE_SKILLS_ALL`; el comando continúa. Usa
`trama skill :segregate --dry-run` para ver cómo quedaría al cambiar el comodín
por las skills del pool que ninguna capa selecciona explícitamente, y después
`trama skill :segregate`.

## Normalizar el conocimiento importado

Cada importación registra lo que escribió en
`knowledge/main/context/imported/ledger.json`. El comando incluido
`/cmd-trama-normalize` lo usa para distinguir lo importado del resto.

1. Ejecuta la importación:

   ```powershell
   trama knowledge :import --from repo --clean no api
   ```

2. Abre tu agente en el repositorio y ejecuta `/cmd-trama-normalize`.
3. Revisa el informe y las rutas pendientes:

   ```powershell
   trama knowledge :imports
   trama knowledge :imports --all
   ```

4. Publica el loom:

   ```powershell
   trama loom :push
   ```

`knowledge :imports` muestra las entradas pendientes con ruta, tipo, origen,
fecha y si el archivo está sin cambios, cambió o falta. `knowledge :settle
"<ruta>"` marca una ruta como resuelta; `--all` marca todas las pendientes. El
comando nunca borra archivos: solo actualiza el registro. `project :builtins
--disable "cmd-trama-normalize"` oculta el comando incluido en esta máquina.

## Mover repositorios a otra organización

1. Transfiere los repositorios y el loom en GitHub. GitHub mantiene
   redirecciones un tiempo, pero hay que actualizar las URL de `loom.json` y de
   los pointers.
2. Cambia el origen del loom y reescribe todos los pointers de los repos:

   ```powershell
   trama loom :relocate "https://github.com/<org>/<loom>.git" --dry-run
   trama loom :relocate "https://github.com/<org>/<loom>.git"
   ```

   Los repos sin clon se reportan con `W_RELOCATE_MISSING_CLONE`; ejecuta
   `trama repo :fetch` y repite. `--dry-run` no escribe nada.
3. Para cada repositorio, actualiza su URL en `loom.json` y el origen del clon:

   ```powershell
   trama repo :relocate --name "api" "https://github.com/<org>/api.git"
   ```

4. Publica el manifiesto del loom:

   ```powershell
   trama loom :push
   ```
