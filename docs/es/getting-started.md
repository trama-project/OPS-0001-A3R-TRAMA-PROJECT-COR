# Primeros pasos

Trama requiere git 2.30 o superior en Windows 10/11 o Linux.

## 1. Crea el repositorio del loom

Crea un repositorio **vacío** en GitHub (sin README ni licencia) y copia su URL.
El loom guarda el conocimiento compartido; cada repositorio de código solo
recibe un pointer.

## 2. Instala Trama

PowerShell:

```powershell
irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1 | iex
```

bash:

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh
```

El instalador pregunta si quieres activar el autocompletado y, si aceptas,
añade un bloque marcado a tu perfil de shell (PowerShell 5.1/7 en Windows;
bash, zsh o fish en Linux). Responder no, o definir `TRAMA_COMPLETION=no`,
instala sin tocar el perfil; sin terminal o con CI (por defecto `ask`) no
cambia nada y muestra cómo activarlo. Detalle y comprobaciones que pueden
detener el instalador sin cambiar nada en [completion.md](completion.md).

En Linux, la carpeta por defecto `~/.local/bin` también se añade al perfil con
un bloque marcado `# >>> trama path >>>` cuando todavía no está en `PATH`, con
independencia de `TRAMA_COMPLETION` y sin preguntar; el instalador muestra el
comando `source` para cargarla. Con `TRAMA_INSTALL_DIR` no se edita el perfil y
se muestra el comando para añadir esa carpeta. Desinstalar conserva el bloque de
PATH porque `~/.local/bin` puede compartirse con otros programas. En Windows la
carpeta por defecto sigue yendo al PATH de usuario; con `TRAMA_INSTALL_DIR` se
muestra, sin ejecutarlo, un comando de PowerShell 5.1 que la añade de forma
segura.

Para fijar la release instalada, define variables de entorno antes de ejecutar
el instalador:

- `TRAMA_VERSION`: `N.N.N` o `vN.N.N` (también `V`), con sufijo opcional
  `-[0-9A-Za-z.]+`; vacío o `latest` instala la última. Cualquier otra forma
  detiene el instalador antes de descargar.
- `TRAMA_FAMILY`: `cherenkov` o `legacy` (los formatos numéricos sin nombre `-1`
  y `-2`), sin distinguir mayúsculas.
- `TRAMA_FORMATS`: lista separada por comas de `tipo=versión` para `loom`,
  `knowledge`, `mcp`, `pointer`, `state`, `ledger` y `config`. La versión es `N`,
  `-N` (legacy) o `<familia>-N`; las entradas vacías (como una coma final) se
  ignoran. Un tipo desconocido, una forma inválida, dos valores distintos para
  un tipo o una familia distinta de `TRAMA_FAMILY` o entre entradas es error.

Lo no indicado no restringe. Con `TRAMA_FAMILY` o `TRAMA_FORMATS` el instalador
elige la release más nueva de su tabla integrada que cumple todos los pines,
dice la versión elegida y los formatos que escribe, y descarga esa release; un
`N` sin familia admite cualquiera (`loom=2` da 1.7.0 y `loom=1` da 2.0.0). Con
`TRAMA_VERSION` además, esa versión debe estar en la tabla y cumplir los pines;
el error muestra lo que escribe esa versión. Si ninguna cumple, el instalador se
detiene, repite lo pedido y dice que nada se instaló ni cambió. Todo se resuelve
antes de preguntar, descargar o escribir nada. La versión resuelta decide si se
ofrece autocompletado (1.5.0 o posterior). `TRAMA_DOWNLOAD_BASE` sigue mandando
sobre la URL. Si la descarga falla, el mensaje nombra la versión y dice que no se
instaló nada.

## 3. Crea el proyecto

Ejecuta esto fuera de cualquier repositorio git.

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

## 4. Agrega los repositorios de código

```powershell
trama repo :add "<url-del-repo>"
```

```bash
trama repo :add "<url-del-repo>"
```

## 5. Añade conocimiento compartido

Edita `loom/knowledge/main/`: `AGENTS.md`, `context/`, `commands/`, `agents/`,
`adapters/`, `mcp/` y `templates/`; el pool de skills está en `loom/skills/`. Los
comandos y subagentes canónicos se traducen para cada agente.

## 6. Activa los agentes

El modo por defecto es `repo`; el agente vive en cada repositorio:

```powershell
trama agent :add "claude"
```

```bash
trama agent :add "claude"
```

Para un solo agente a nivel de proyecto que lo ve todo:

```powershell
trama agent :add --mode project "claude"
```

## 7. Publica y únete

```powershell
trama loom :push
```

Un compañero se une con:

```powershell
trama project :join --dir "." "<url-del-loom>"
trama agent :add "claude"
```

bash:

```bash
trama project :join --dir "." "<url-del-loom>"
trama agent :add "claude"
```

`--dir` es la carpeta padre: Trama crea `<dir>/<nombre del loom.json>` e imprime
ese destino antes de clonar los repositorios.

## 8. Verifica

```powershell
trama project :status
trama repo :check
trama project :doctor
```

## Notas

- **Worktree de Claude (H-51):** una sesión Worktree solo ve archivos
  versionados, así que las materializaciones bajo `.claude/` pueden no aparecer.
  Usa una sesión normal.
- **Migrar una instancia v0.0.0:** consulta
  [import-and-migration.md](import-and-migration.md) y la guía
  `loom/documents/guides/MIGRATING-FROM-V0.md` del loom.
- **Adoptar un proyecto existente:** consulta
  [adopting-existing-projects.md](adopting-existing-projects.md) para la lista
  de verificación previa, pointers viejos, importaciones y modos de agente.
- Los comandos y subagentes importados empiezan en
  `loom/knowledge/main/context/imported/`; mueve los que conserves a `commands/`
  y `agents/`.
