# Adoptar un proyecto existente

Esta guía traslada a un proyecto Trama a un equipo que ya tiene repositorios,
archivos de instrucciones para agentes y quizá una instancia v0.0.0 antigua.
Las advertencias van primero: lee la lista de verificación antes de crear el
proyecto, porque Trama no puede reparar algunas situaciones por sí solo.

## 1. Antes de empezar: lista de verificación previa

- [ ] **Exclusiones locales.** `git clone` no copia `.git/info/exclude`.
  Revisa el `<repo>/.git/info/exclude` del clon viejo (PowerShell:
  `Get-Content .git/info/exclude`; bash: `cat .git/info/exclude`) y pasa al
  `.gitignore` del repositorio lo que deba compartirse.
- [ ] **Pointers de otro loom.** Busca `.trama-loomref.json` en cada repositorio.
  En PowerShell: `Get-ChildItem -Recurse -Force -Filter .trama-loomref.json`; en
  bash: `find . -name .trama-loomref.json`. Si un pointer apunta a otro loom,
  `repo :add` responde `E_POINTER_FOREIGN` (punto 2).
- [ ] **Rutas viejas escritas a mano en el conocimiento**, como `.agents/`.
  Búscalas en la carpeta de conocimiento vieja antes de importar (PowerShell:
  `Get-ChildItem -Recurse -File <carpeta> | Select-String -Pattern '\.agents/'`;
  bash: `grep -R "\.agents/" .`) y corrígelas al normalizar (punto 8).
- [ ] **Symlinks y junctions de la estructura anterior.** El importador los omite
  con `W_IMPORT_LINK_SKIPPED`: importa desde la carpeta real. Quita un enlace o
  una junction sin borrar su destino. Nunca uses `Remove-Item -Recurse` sobre
  una junction; examínala primero con `Get-Item <ruta> | Format-List
  LinkType,Target` en PowerShell, o `ls -l <ruta>` en bash, y elimina solo el
  enlace.
- [ ] **Archivos de agente ya comiteados en los repositorios.** Trama no los pisa
  (`W_TARGET_TRACKED`): límpialos después de importar y publicar (punto 9).
- [ ] **Clones viejos, antes de borrarlos.** Revisa cambios sin comitear (`git
  status`), stashes (`git stash list`), commits sin subir (`git log --branches
  --not --remotes`) y archivos sueltos fuera de los repositorios (kits de
  despliegue, workspaces). Guarda una copia de respaldo antes de borrar nada.

## 2. Pointers viejos

Si un repositorio ya tiene `.trama-loomref.json` de otro loom, `repo :add`
responde `E_POINTER_FOREIGN`.

Si ese otro loom se descarta, quita el pointer con un commit normal:

PowerShell:

```powershell
git rm .trama-loomref.json
git commit -m "chore: remove foreign loom pointer"
```

bash:

```bash
git rm .trama-loomref.json
git commit -m "chore: remove foreign loom pointer"
```

Si es el mismo loom con otra URL, reubícalo con `trama loom :relocate --from
"<url-vieja>" "<url-nueva>"` (consulta
[import-and-migration.md](import-and-migration.md)).

## 3. Crear el proyecto y agregar los repositorios

Crea un repositorio remoto **vacío** para el loom (sin README ni licencia).
Después, fuera de cualquier repositorio git:

PowerShell:

```powershell
trama project :new --loom-remote "<url-del-loom>" demo
Set-Location demo
```

bash:

```bash
trama project :new --loom-remote "<url-del-loom>" demo
cd demo
```

Agrega cada repositorio de código:

PowerShell:

```powershell
trama repo :add "<url-del-repo>"
```

bash:

```bash
trama repo :add "<url-del-repo>"
```

Un clon existente colocado en `repos/<nombre>` se adopta en lugar de clonarlo de
nuevo. La adopción solo funciona si esa carpeta es un repositorio git (`git
rev-parse --git-dir` funciona) y su `origin` se normaliza a la misma URL pasada
a `repo :add`; si no, Trama se detiene con `E_REPO_EXISTS` y no toca nada.
Después de adoptar, `repo :add` escribe y comitea el pointer.

## 4. Elegir capas de conocimiento

Usa `main` para lo que comparten todos los repositorios y una capa por
repositorio o por grupo de repositorios:

PowerShell:

```powershell
trama knowledge :new "backend"
trama knowledge :assign --to "backend" "api"
```

bash:

```bash
trama knowledge :new "backend"
trama knowledge :assign --to "backend" "api"
```

## 5. Importar el conocimiento existente

Cada origen se importa **una sola vez**, a **una sola** capa: nunca ejecutes la
alternativa de `main` y la de capa sobre el mismo repositorio o carpeta. Elige
una de estas dos alternativas para el conocimiento y ejecuta siempre `--dry-run`
primero.

### Conocimiento común en `main` (sin `--into`)

PowerShell, plan:

```powershell
trama knowledge :import --from repo --clean no --dry-run api
trama knowledge :import --from path --dry-run "<carpeta-conocimiento-vieja>"
```

bash, plan:

```bash
trama knowledge :import --from repo --clean no --dry-run api
trama knowledge :import --from path --dry-run "<carpeta-conocimiento-vieja>"
```

PowerShell, importación real:

```powershell
trama knowledge :import --from repo --clean no api
trama knowledge :import --from path "<carpeta-conocimiento-vieja>"
```

bash, importación real:

```bash
trama knowledge :import --from repo --clean no api
trama knowledge :import --from path "<carpeta-conocimiento-vieja>"
```

### Conocimiento de un repositorio en su capa (`--into "backend"`)

PowerShell, plan:

```powershell
trama knowledge :import --from repo --clean no --dry-run --into "backend" api
trama knowledge :import --from path --dry-run --into "backend" "<carpeta-conocimiento-vieja>"
```

bash, plan:

```bash
trama knowledge :import --from repo --clean no --dry-run --into "backend" api
trama knowledge :import --from path --dry-run --into "backend" "<carpeta-conocimiento-vieja>"
```

PowerShell, importación real:

```powershell
trama knowledge :import --from repo --clean no --into "backend" api
trama knowledge :import --from path --into "backend" "<carpeta-conocimiento-vieja>"
```

bash, importación real:

```bash
trama knowledge :import --from repo --clean no --into "backend" api
trama knowledge :import --from path --into "backend" "<carpeta-conocimiento-vieja>"
```

### Documentos y herramientas, aparte

Los documentos y las herramientas se importan aparte con `--as documents` o
`--as tools`, también con `--dry-run` primero:

PowerShell:

```powershell
trama knowledge :import --from path --as documents --dry-run "<carpeta-documentos-vieja>"
trama knowledge :import --from path --as documents "<carpeta-documentos-vieja>"
```

bash:

```bash
trama knowledge :import --from path --as documents --dry-run "<carpeta-documentos-vieja>"
trama knowledge :import --from path --as documents "<carpeta-documentos-vieja>"
```

`--clean no` deja los archivos de agente versionados en el repositorio durante
la importación; no se limpian hasta después de publicar el loom (punto 9). Usa
`--as tools` para carpetas de herramientas de la misma forma.

## 6. Servidores MCP

Una sola importación lee `.mcp.json`, `opencode.json` y `opencode.jsonc` de la
raíz del origen. En una instancia v0.0.0 lee además
`adapters/opencode/opencode.json`, `adapters/opencode/opencode.jsonc` y
`adapters/claude/.mcp.json`; el `adapters/opencode/opencode.json` legado escribe
sus servidores MCP en `knowledge/<capa>/mcp/` y su `permission` en
`knowledge/<capa>/adapters/opencode/opencode.json` por sí solo. Ya no hacen
falta carpetas temporales ni pasar permisos a mano. Revisa
`W_IMPORT_PERMISSIONS`, porque los permisos importados quedan activos de
inmediato. Los `opencode.json` ilegibles se omiten con `W_MCP_INVALID` y nunca se
copian.

Los servidores duplicados se resuelven de forma determinista: lo idéntico se
escribe una vez; lo distinto queda como conflicto en
`context/imported/<origen>/mcp/<nombre>.json` (después `-2`, `-3`…). Un servidor
idéntico al que ya está en `main` no se repite en la capa; uno distinto va a la
capa y gana. Solo esos conflictos y las claves legadas sobrantes requieren
revisión al normalizar.

## 7. Skills

Con `"skills": ["*"]` en `main`, las listas de las demás capas no restringen
nada. Previsualiza el cambio con `trama skill :segregate --dry-run`, que muestra
la lista explícita nueva de `main` y las skills que deja de recibir cada
repositorio, y después ejecuta `trama skill :segregate`. Cambia `"*"` por las
skills del pool que ninguna capa selecciona explícitamente (puede quedar `[]`).
Si una capa tiene `"*"`, sigue recibiendo todo el pool y se avisa con
`W_KNOWLEDGE_LAYER_SKILLS_ALL`. El mismo aviso `W_KNOWLEDGE_SKILLS_ALL` aparece
en doctor y al asignar skills a una capa mientras `main` sigue en comodín.

## 8. Normalizar

Abre tu agente en un repositorio y ejecuta `/cmd-trama-normalize`. Antes y
después, busca en el conocimiento importado rutas de la estructura vieja (como
`.agents/`) y líneas de plantilla en los `AGENTS.md` (por ejemplo "This loom
holds") y corrígelas. Compruébalo con `git grep` o `Get-ChildItem -Recurse
-File loom | Select-String -Pattern '\.agents/'`.

## 9. Publicar y limpiar, en ese orden

Publica el loom primero:

PowerShell:

```powershell
trama loom :push
```

bash:

```bash
trama loom :push
```

Solo después quita de cada repositorio los archivos de agente versionados con
`git rm`, comitea la eliminación con un commit normal (o abre un pull request) y
vuelve a materializar los agentes con `project :link`:

PowerShell:

```powershell
git rm "<archivo-de-agente-versionado>"
git commit -m "chore: remove tracked agent files"
trama project :link
```

bash:

```bash
git rm "<archivo-de-agente-versionado>"
git commit -m "chore: remove tracked agent files"
trama project :link
```

Mientras existan esos archivos versionados, Trama no los pisa y avisa
`W_TARGET_TRACKED`.

## 10. Activar los agentes

Un agente tiene un solo modo a la vez: `repo` o `project`, nunca ambos. El modo
por defecto es `repo`. Elige una de estas dos alternativas.

Modo repo (por defecto), PowerShell:

```powershell
trama agent :add "claude"
```

Modo repo (por defecto), bash:

```bash
trama agent :add "claude"
```

Modo project, PowerShell:

```powershell
trama agent :add --mode project "claude"
```

Modo project, bash:

```bash
trama agent :add --mode project "claude"
```

Si el agente ya está activo, `E_AGENT_ACTIVE` indica su modo actual. Para
cambiarlo:

PowerShell:

```powershell
trama agent :remove "claude"
trama agent :add --mode project "claude"
```

bash:

```bash
trama agent :remove "claude"
trama agent :add --mode project "claude"
```

## 11. Verificar

PowerShell:

```powershell
trama project :status
trama repo :check
trama project :doctor
```

bash:

```bash
trama project :status
trama repo :check
trama project :doctor
```

Por último, abre tu agente dentro de uno de los repositorios y confirma que
carga `AGENTS.md` / `CLAUDE.md`, los comandos, las skills y los servidores MCP
que corresponden a ese repositorio.

## Síntoma, causa y solución

| Síntoma | Causa | Solución |
|---|---|---|
| `E_POINTER_FOREIGN` en `repo :add` | El repositorio tiene un pointer a otro loom. | Descártalo con un commit normal, o reubícalo con `loom :relocate --from` si es el mismo loom con otra URL. |
| `W_IMPORT_LINK_SKIPPED` al importar | La carpeta vieja contiene symlinks o junctions. | Importa desde la carpeta real y quita solo el enlace, nunca su destino. |
| `W_TARGET_TRACKED` al activar agentes | El repositorio ya versiona archivos de agente. | Publica el loom, quita las copias versionadas del repositorio con `git rm` y un commit normal o un pull request, y después ejecuta `trama project :link`. |
| `E_AGENT_ACTIVE` en `agent :add` | El agente ya está activo, en cualquier modo; solo puede tener un modo a la vez. | Para cambiar su modo o repositorios, ejecuta `agent :remove` y vuelve a agregarlo con el `--mode` deseado; si ya tiene el modo deseado, úsalo tal cual. |
| Siguen apareciendo rutas viejas como `.agents/` | Se importaron rutas escritas a mano de la estructura anterior. | Búscalas y corrígelas al normalizar con `/cmd-trama-normalize`. |
| `W_KNOWLEDGE_SKILLS_ALL` en `project :doctor` o al asignar skills | `main` selecciona `"*"` y existen otras capas. | Previsualiza con `trama skill :segregate --dry-run` y ejecuta `trama skill :segregate`; o edita `knowledge/main/knowledge.json` (puede ser `[]`). |
| Conflictos de MCP o permisos tras importar una instancia v0.0.0 | La capa ya tenía otro servidor MCP o permiso de adaptador; Trama nunca lo sobrescribe. | Revisa la propuesta en `knowledge/<capa>/context/imported/<origen>/mcp/` o `.../adapters/opencode/opencode.json` y fusiónala a mano si hace falta. |
