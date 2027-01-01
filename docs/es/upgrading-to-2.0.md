# Actualizar a Trama 2.0

Trama 2.0 escribe un formato nuevo en todos los archivos de Trama:
`"format": "cherenkov-1"` (una familia más una versión). Los siete tipos de
archivo son `loom.json`, `knowledge.json` de cada capa de conocimiento, los
archivos MCP canónicos, los punteros de repositorio (`.trama-loomref.json`),
`state.json`, el registro de importaciones
(`knowledge/main/context/imported/ledger.json`) y la configuración global
(`config.json`).

Trama 1.x no entiende este formato: responde «formato inválido»
(`E_FORMAT_INVALID`) y no cambia nada. Actualiza a todo el equipo antes de que
alguien traiga un loom migrado, porque los punteros quedan comiteados en cada
repositorio de código.

## Antes de empezar

- Termina y publica el trabajo pendiente del loom (`trama loom :push`) y de
  cada repositorio de código (`git status`, después comitea y empuja). Cuando
  hay un archivo bajo `loom/` pendiente, `project :migrate` exige un loom
  limpio y no atrasado respecto a `origin`; con solo estado, punteros o la
  configuración global pendientes los migra sin revisar el loom. Antes de
  migrar, todos los repositorios listados en `loom.json` deben tener su clon en
  `repos/`: compruébalo con `trama repo :list` y clona los que falten con
  `trama repo :fetch` mientras sigas en 1.7.0 (Trama 2.0 o posterior bloquea `repo :fetch`
  mientras hay una migración pendiente). Para cada repositorio cuyo puntero se
  vaya a migrar, la comprobación previa exige identidad de git (`user.name`,
  `user.email`) y que no haya una operación en curso (merge, rebase,
  cherry-pick, revert, bisect o `HEAD` separado), no un `git status` vacío.
- Acordad **quién migra en cada proyecto**: esa persona ejecuta la migración y
  publica el resultado; el resto del equipo espera al loom y a los punteros
  migrados antes de traerlos.
- Cada proyecto (con su propio `loom/` y `repos/`) se migra por separado. La
  misma máquina puede migrar varios proyectos, uno tras otro, con los mismos
  comandos.

## Si eres quien migra

### 1. Instala 2.0.0 o posterior

En Linux (bash):

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh
trama --version
```

En Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1 | iex
trama --version
```

Abre un terminal nuevo (o ejecuta el comando `source` que imprime el
instalador) si `trama` aún no se encuentra.

### 2. Revisa el proyecto

Desde la raíz del proyecto (la carpeta que contiene `loom/` y `repos/`):

```bash
trama loom :pull
trama project :doctor
trama project :migrate --dry-run
```

- `loom :pull` trae los cambios pendientes del loom y re-materializa los
  agentes. Necesita un loom limpio.
- `project :doctor` lista las migraciones pendientes (`migration.pending`) sin
  cambiar nada. `project :status` también las informa.
- `project :migrate --dry-run` muestra el plan y cualquier aviso
  `W_MCP_ARGS_REF` sin escribir, crear respaldo ni usar la red. Sigue exigiendo
  un loom limpio cuando hay un archivo bajo `loom/` pendiente.

### 3. Migra

```bash
trama project :migrate
```

Qué hace el comando:

- Comprueba cada puntero pendiente antes de escribir nada (pertenencia,
  enlaces, sin operaciones en curso, identidad de git). En la ejecución real,
  cuando hay un archivo del loom pendiente, también pregunta a `origin` por el
  loom, y pregunta al remoto de cada repositorio pendiente y se detiene con
  `error.migrate.pointer_remote` si el puntero de un repositorio ya está
  migrado en su remoto; `--dry-run` nunca usa la red.
- Copia los archivos del proyecto en `.trama/backup/<AAAAMMDD-HHMMSS>/`
  (estado, `loom.json`, cada `knowledge.json`, archivos MCP, registro y
  punteros) con un `manifest.json` que asocia cada copia con su origen relativo
  al proyecto. Trama conserva los cinco respaldos propios más recientes de
  `.trama/backup/`.
- Reescribe los archivos pendientes a `cherenkov-1`: `loom.json` y los archivos
  MCP pasan `-1 → -2 → cherenkov-1`; los descriptores de conocimiento, los
  punteros, `state.json`, el registro y la configuración global pasan
  `-1 → cherenkov-1`. El paso `-1 → -2` de manifiestos de 1.0 y archivos MCP de
  1.2 reescribe el documento completo: el orden de las claves y el escape de
  `&` pueden cambiar, con el mismo contenido. El paso a Cherenkov solo cambia
  el valor de `format` de primer nivel; el resto de bytes (orden de claves,
  sangría, salto final) se conserva.
- Migra también la configuración global, fuera del respaldo del proyecto: copia
  `config.json` a `config.json.bak` junto a él
  (`%APPDATA%\trama\config.json` en Windows,
  `${XDG_CONFIG_HOME:-~/.config}/trama/config.json` en Linux) y lo reescribe en
  `cherenkov-1`. Una configuración ausente, dañada o de una familia desconocida
  se ignora.
- Comitea cada puntero de repositorio migrado con un commit acotado
  (`chore(trama): migrate loom pointer`) y lo empuja cuando el repositorio tiene
  upstream y todos los commits sin subir son de Trama. Si no se puede empujar
  avisa `W_PUSH_SKIPPED`; si falla un push avisa `W_PUSH_FAILED` con el nombre
  del repositorio, continúa y termina con código 0. Repetir
  `project :migrate`, aunque el proyecto ya esté al día, reintenta esos commits
  de puntero mientras no sea `--dry-run`; un commit de migración que ya está en
  una referencia remota no vuelve a avisar, tampoco en una rama sin upstream.
- Re-materializa todos los agentes activos desde el loom migrado.

Qué **no** hace el comando:

- No comitea ni publica el loom. Los archivos migrados de `loom/` quedan como
  cambios locales hasta que los publiques con `trama loom :push`.
- No comitea ni empuja otros cambios de los repositorios de código, y no empuja
  un puntero si el repositorio no tiene upstream o tiene commits sin subir que
  no son de Trama (`W_PUSH_SKIPPED`). Esos commits quedan locales para que los
  publiques con tu flujo habitual de git.
- No publica releases ni etiquetas.
- No migra nada hacia atrás.

### 4. Publica lo que el comando no publica

Publica el loom:

```bash
trama loom :push
```

Si la migración avisó `W_PUSH_FAILED` o `W_PUSH_SKIPPED` para un repositorio, el
commit del puntero queda en local; empújalo desde ese clon:

```bash
git -C repos/<repo> push
```

Cuando ya no queda nada pendiente, `trama project :migrate` dice que el
proyecto está al día y recuerda publicar el loom si sus archivos versionados de
formato siguen modificados respecto a `HEAD` (un cambio que no sube su `format`
no cuenta). La ejecución al día también reintenta cualquier commit de puntero
sin publicar; si sigue avisando `W_PUSH_FAILED` o `W_PUSH_SKIPPED`, empújalo
desde ese clon. `--dry-run` nunca empuja.

### 5. Comprueba

```bash
trama project :doctor
trama project :status
trama repo :check
```

No debe quedar ninguna migración pendiente, el loom debe estar limpio después
de `loom :push` y `repo :check` debe informar `ok` para cada repositorio. Si
hace falta reconstruir archivos de agentes, ejecuta `trama project :link`.

## Si eres del resto del equipo

Hazlo solo después de que quien migró haya publicado el loom y los punteros
migrados. Instala primero 2.0.0 o posterior (los mismos comandos de arriba): Trama 1.x no
puede leer `cherenkov-1`.

Desde la raíz del proyecto:

```bash
trama loom :pull
git -C repos/<repo> pull
```

Repite `git -C repos/<repo> pull` para cada repositorio (usa `trama repo :list`
para ver los nombres). Después comprueba:

```bash
trama project :doctor
trama project :status
```

`loom :pull` funciona aunque tu loom local siga en un formato antiguo: valida
los formatos remotos, los trae en fast-forward y re-materializa los agentes. Si
un comando responde `error.migrate.pending_pull`, ejecuta `trama loom :pull`;
si el loom ya está al día, pide a quien migró que lo publique con
`trama loom :push` o ejecuta `trama project :migrate`. Si `project :migrate`
responde `error.migrate.pointer_remote`, ejecuta `git pull` en ese repositorio y
repite.

## Varios proyectos en un equipo

Cada proyecto tiene su propio loom, repositorios, `state.json` y
`.trama/backup/`; repite los pasos de quien migra en cada proyecto por separado
y coordina cada equipo de forma independiente.

La configuración global es de la cuenta de usuario (no de un proyecto) y solo
guarda el idioma de la interfaz. El primer `project :migrate` que la encuentra
pendiente la migra y escribe `config.json.bak` junto a ella; no está dentro de
ningún respaldo de proyecto y no se versiona. Los proyectos siguientes la
encuentran al día. `trama config :lang` también escribe `cherenkov-1`; si ya existía una
configuración, su contenido anterior queda en `config.json.bak`.

## Problemas

- **Push fallido u omitido**: `W_PUSH_FAILED` nombra el repositorio; el commit se
  conserva y la migración termina con código 0. `W_PUSH_SKIPPED` significa que
  el repositorio no tiene upstream o tiene commits sin subir que no llevan
  `Trama-Generated: true`. Repetir `project :migrate` ya al día reintenta el
  push (salvo con `--dry-run`) y vuelve a avisar si sigue fallando u omitido; un
  commit de migración que ya está en una referencia remota no se vuelve a
  avisar. Si no, empuja tú el commit del puntero con
  `git -C repos/<repo> push` (tras configurar un upstream si hace falta) y
  comprueba con `trama repo :check`.
- **Un repositorio no estaba clonado durante la migración**: `project :migrate`
  solo revisa los punteros de los repositorios clonados en `repos/`; el clon
  ausente conserva su puntero antiguo y al equipo le sale `E_MIGRATE_PENDING`.
  Después de `trama loom :push`, ejecuta `trama repo :fetch` y luego
  `trama project :migrate` otra vez.
- **Loom sucio**: `E_LOOM_DIRTY` sale de `loom :pull` y de `project :migrate`
  (también con `--dry-run`) cuando hay un archivo bajo `loom/` pendiente. Con
  solo estado, punteros o la configuración global pendientes, o sin nada
  pendiente, `project :migrate` no revisa el loom. Publica los cambios
  pendientes del loom con `trama loom :push` (avisa de las migraciones
  pendientes pero no bloquea el push) o descártalos a mano, y repite. Si el
  loom está atrasado respecto a `origin`, ejecuta antes `loom :pull`; sin nada
  pendiente, `project :migrate` tampoco comprueba si el loom está atrasado.
- **`W_MCP_ARGS_REF`**: una definición MCP pendiente tiene un valor de `args`
  con un `${` que no abre una referencia `${NOMBRE}`. El aviso nombra el
  servidor y su ruta relativa, nunca el argumento, y no bloquea la migración; la
  definición migrada puede quedar inválida hasta que corrijas sus `args`. Edita
  `loom/knowledge/<capa>/mcp/<nombre>.json` y después ejecuta
  `trama project :link`. `project :doctor` y `mcp :show` informan una definición
  inválida con su motivo.
- **Archivo MCP dañado**: un JSON inválido o una `format` ilegible o ausente se
  omite con `W_MCP_INVALID` y su ruta relativa; el comando continúa y retira su
  materialización anterior. `loom :push` se niega a comitear un archivo MCP
  cambiado que no puede revisar con `E_FORMAT_INVALID` nombrando la ruta (y no
  comitea nada). Corrige el JSON en
  `loom/knowledge/<capa>/mcp/<nombre>.json`. Un formato más nuevo (`cherenkov-2`)
  se detiene con `E_FORMAT_NEWER`; un archivo legible de familia desconocida avisa
  `W_FORMAT_FAMILY_UNKNOWN` y se usa, mientras que uno ilegible se detiene con
  `E_FORMAT_NEWER` sin contar como dañado (su materialización se conserva).
- **Familia de formato desconocida en un proyecto**: un archivo legible (por
  ejemplo `casimir-1`) avisa `W_FORMAT_FAMILY_UNKNOWN` una vez por familia y lo
  usan los comandos de lectura, incluido `project :link` cuando no escribe ese
  archivo; `project :status` y `:doctor` salen con 0. Un archivo ilegible,
  cualquier comando que fuera a escribirlo o borrarlo, `project :migrate`
  (también `--dry-run`) y `loom :push` se detienen con `E_FORMAT_NEWER` antes de
  cualquier efecto. `cherenkov-2` sigue deteniendo todos los comandos, y la
  configuración global de familia desconocida se sigue ignorando con su aviso
  propio.
- **SSE, WebSocket o `cwd`**: el formato canónico del loom admite solo stdio
  local y remotos Streamable HTTP; SSE/WebSocket, `cwd`, `envFile`, `inputs`,
  `headersHelper` y `${input:…}` no se admiten. `knowledge :import` omite esos
  servidores con `W_IMPORT_MCP_SKIPPED`; `mcp :add` los rechaza nombrando el
  campo. Para `cwd`, usa una ruta completa en `args`, o una referencia
  `${NOMBRE}` si la ruta cambia entre personas.
- **Variables sin definir**: al materializar se avisa `W_MCP_VAR_MISSING`
  (`name`, `var`) por cada variable referenciada que no está en tu entorno; solo
  comprueba presencia y no bloquea. `project :doctor` también lo informa.
  Define la variable en tu entorno (o en las variables de usuario del sistema;
  después reabre el agente y, en OpenCode 2.x, detén su servicio en segundo
  plano o reinicia el equipo). Una variable sin asignar llega a Claude Code como
  el texto literal `${VAR}` y a OpenCode vacía. Con OpenCode 1.x,
  `W_MCP_OPTION_UNSUPPORTED` avisa de opciones omitidas; `project :doctor`
  avisa `W_MCP_VAR_CHARS` para valores que OpenCode podría no expandir.
- **Archivos de agentes**: `project :migrate` re-materializa todos los agentes
  activos y reconstruye las copias generadas de comandos, subagentes y builtins.
  Nunca sobrescribe un destino versionado o ajeno (`W_TARGET_TRACKED`,
  `W_TARGET_EXISTS`) y conserva los archivos copiados o de referencia editados
  localmente (`W_LOCAL_EDIT`). Un `.mcp.json` u `opencode.json` versionado en un
  repositorio no se pisa; impórtalo o quítalo del repositorio si quieres los
  servidores del loom ahí. Si `project :doctor` informa
  `materialization.stale`, ejecuta `trama project :link`. Un servidor MCP local
  no se materializa hasta que confías en él (`W_MCP_UNTRUSTED`); los remotos no
  preguntan confianza.

## No hay migración hacia atrás

Trama 2.0 solo migra hacia adelante. Una vez los archivos están en
`cherenkov-1`, Trama 1.7.0 no puede leerlos y responde `E_FORMAT_INVALID`; no
ejecutes la migración hasta que todo el equipo tenga 2.0.0 o posterior.

### Seguir en 1.7.0 con `TRAMA_VERSION` antes de migrar

Para seguir usando 1.7.0 hasta que el equipo migre, fija la release instalada al
ejecutar el instalador.

En Linux (bash):

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | TRAMA_VERSION=1.7.0 sh
trama --version
```

En Windows (PowerShell):

```powershell
$env:TRAMA_VERSION = "1.7.0"
irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1 | iex
Remove-Item Env:TRAMA_VERSION
trama --version
```

### Qué se puede restaurar y cómo

Trama no tiene un comando para restaurar un respaldo de migración; los
respaldos son copias normales. Antes de migrar, `project :migrate` guarda copias
en `.trama/backup/<AAAAMMDD-HHMMSS>/` con un `manifest.json` cuya lista `files`
asocia cada `source` (ruta relativa al proyecto) con su `backup` (ruta dentro de
la carpeta del respaldo). Para restaurar a mano, copia cada archivo del respaldo
a su ruta `source`: `state.json` a `.trama/state.json`, `loom.json` y los
archivos de conocimiento, registro y MCP de vuelta bajo `loom/`, y
`pointers/<repo>.json` a `repos/<repo>/.trama-loomref.json`. La configuración
global se restaura desde `config.json.bak` junto a `config.json` (no está dentro
del respaldo del proyecto). Si un commit de puntero o del loom migrado ya se
publicó, restaurar los archivos locales no borra esos commits del historial
remoto; revertirlos exige trabajo con git en cada repositorio y en el loom,
coordinado con el equipo. Trama 2.0 sigue leyendo los formatos numéricos
antiguos, pero bloquea los comandos con `E_MIGRATE_PENDING` hasta que el
proyecto se migre otra vez.
