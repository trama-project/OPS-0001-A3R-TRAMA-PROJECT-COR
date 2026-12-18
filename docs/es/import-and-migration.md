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

`--dry-run` imprime el plan y no escribe. `--clean` solo aplica a repo. La guía
completa está en `loom/documents/guides/MIGRATING-FROM-V0.md` del loom. Para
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
