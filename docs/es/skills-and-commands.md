# Skills y comandos canónicos

## Skills

Una skill es una carpeta con `SKILL.md` (frontmatter `name` y `description`).

```bash
trama skill :add https://github.com/<org>/<skills> --path spring --ref v1.2.0
trama skill :list
trama skill :remove spring
```

`--from path <carpeta>` acepta una carpeta local y avisa de que otros miembros no
pueden reproducirla. Nunca se copian enlaces; los scripts se listan con
`W_SKILL_SCRIPTS` y nunca se ejecutan.

## Comandos y subagentes canónicos

Escribe `loom/knowledge/main/commands/<nombre>.md` o
`loom/knowledge/main/agents/<nombre>.md`:

```markdown
---
name: review
description: Revisar un cambio
claude:
  allowed-tools: Read
opencode:
  agent: build
---
Cuerpo del prompt.
```

Cada driver lo traduce: Claude Code recibe `name`, `description` y las claves
`claude:`; OpenCode recibe `description` y las claves `opencode:`, más
`mode: subagent` en subagentes. Un archivo con el mismo nombre en
`loom/knowledge/main/adapters/<agente>/commands/` o `agents/` reemplaza la
traducción tal cual. En `adapters/<agente>/`, `README.md` (con cualquier
combinación de mayúsculas) es documentación y nunca se carga; los demás `.md`
son instrucciones. El frontmatter inválido se omite con `W_CANONICAL_INVALID` y
no rompe la materialización.

## Marcador de ruta del loom

Un comando, subagente o builtin que contiene `{{loom-absolute-path}}` recibe, al
materializarse, la ruta absoluta del checkout local de `loom/` con separadores
`/`. Las barras funcionan en Windows y Linux y coinciden con las rutas que
muestra git, así que el archivo versionado queda portable: nunca confirmes una
ruta de máquina, escribe el marcador. Funciona en `knowledge/<capa>/commands/` y
`agents/` de todas las capas, en los overrides de
`adapters/<agente>/commands|agents/` y en los builtins. Un archivo sin el
marcador se materializa igual que antes. El modo repo y el modo project reciben
la misma ruta absoluta.

## Comandos embebidos

Trama embebe `cmd-trama-normalize` y `cmd-create-new-adr`. Un archivo del loom
con el mismo nombre gana (`project :doctor` informa `builtin.overridden`) y
`project :builtins` desactiva uno solo para este miembro.

`cmd-create-new-adr` sirve para cualquier loom. Las decisiones son de todo el
proyecto, así que escribe en `knowledge/main/context/decisions/`, nunca en una
capa:

1. Lee el estándar de ADR del loom: `templates/ADR.md` y las reglas de nombre,
   numeración, enmiendas e índice en `context/decisions/README.md` o
   `context/conventions.md`.
2. Si no hay estándar definido, pregunta con la herramienta de preguntas del
   agente (Claude Code `AskUserQuestion`, OpenCode `question`; nunca una pregunta
   en el chat) ofreciendo Nygard clásico, MADR, Y-statement u otro formato, y
   numeración y ubicación del índice. Con las respuestas escribe el estándar en
   el loom y continúa. El agente nunca inventa un estándar sin preguntar.
3. Si falta contexto u opciones de la decisión, pregunta con la misma
   herramienta.
4. Redacta el ADR (siguiente `ADR####` libre, o enmienda `[V<n>]` si corrige uno
   existente), lo muestra, pide aprobación con la herramienta de preguntas y
   solo entonces escribe el archivo y actualiza el índice.

## Copias generadas y `project :link`

Los comandos, subagentes y builtins son copias generadas registradas en
`state.materialized`. `project :link` (y `agent :add`, `knowledge
:assign/:new/:remove`, `knowledge :import`, `project :migrate` y `loom :pull`)
borra y reconstruye esas copias aunque el hash coincida o el usuario las haya
editado a mano, para que una ruta sustituida nunca quede desactualizada. Un
destino versionado en git sigue sin sobrescribirse. Las skills copiadas y las
referencias conservan la regla de edición local. `project :doctor` informa como
`materialization.stale` una copia generada cuyo hash difiere del regenerado y
sugiere ejecutar `project :link`.
