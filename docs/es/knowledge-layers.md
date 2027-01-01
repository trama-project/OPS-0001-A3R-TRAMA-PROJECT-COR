# Capas de conocimiento

Un loom puede tener varias carpetas de conocimiento. `knowledge/main/` es la
**base** y siempre aplica. Un repositorio puede sumar **una capa**:
`repos[].knowledge` en `loom.json` la nombra (por ejemplo `"backend"`) y esa capa
se aplica encima de `main` solo para ese repositorio. Un repositorio sin capa
explícita usa únicamente `main`.

```
loom/
  knowledge/
    main/        base: instrucciones, contexto, comandos, agentes, mcp, plantillas, adapters
    backend/     capa: el mismo layout, asignada a algunos repositorios
```

## Qué puede llevar una capa

`AGENTS.md`, `context/`, `commands/`, `agents/`, `mcp/`, `templates/`,
`adapters/<agente>/` y su propio `knowledge.json` (`skills`, `expose`).
Los **agentes** soportados y el **ledger** de importaciones se quedan en `main`.

## Qué recibe un agente

Para un repositorio cuya capa es `backend`, en este orden:

- instrucciones: `main/AGENTS.md`, `main/adapters/<agente>/*.md`,
  `backend/AGENTS.md`, `backend/adapters/<agente>/*.md` y los archivos de
  `expose` de ambos. Dentro de `adapters/<agente>/`, `README.md` (con cualquier
  combinación de mayúsculas) es documentación y no se carga;
- comandos y subagentes: la unión; si el mismo nombre existe en ambos, **gana la
  capa**;
- servidores MCP: la unión de `knowledge/main/mcp/` y `knowledge/backend/mcp/`;
  un nombre en ambos se resuelve en la capa;
- skills y `expose`: la unión de ambas selecciones;
- permisos de adaptadores (`opencode.json`, `settings.json`): se fusionan por
  clave y gana la capa.

`project :doctor` informa un nombre que existe en `main` y en una capa como
`knowledge.shadowed` (una nota, no un error).

## Skills

El pool (`loom/skills/`) es compartido. Una selección `"*"` en `main` sigue
significando todo el pool, así que la segregación real exige una lista explícita
en `main`. Doctor avisa `W_KNOWLEDGE_SKILLS_ALL` cuando existen otras capas; el
mismo aviso se emite, una vez por comando, al asignar skills a otra capa
(`knowledge :import --into`, `skill :add --knowledge`, `skill :enable
--knowledge`, `knowledge :assign`) mientras `main` tiene `"*"`. El aviso termina
con el remedio `trama skill :segregate --dry-run`.

`skill :segregate` cambia `"*"` en `main` por las skills del pool que ninguna
capa selecciona explícitamente, en orden alfabético (puede quedar `[]`),
re-materializa y muestra la lista nueva de `main` y las skills que deja de
recibir cada repositorio. `--dry-run` muestra el plan sin escribir. Un `main`
explícito, o un loom sin capas además de `main`, no cambia. Una capa con `"*"`
no aporta nombres explícitos y se avisa con `W_KNOWLEDGE_LAYER_SKILLS_ALL`; esa
capa sigue recibiendo todo el pool. `skill :segregate` exige un formato de manifest que admita capas (formato 2 o `cherenkov-1`; el formato 1 se rechaza hasta migrarlo).

## Modo project

Un agente abierto en la raíz del proyecto carga solo `main`. Cuando hay más de
una capa, Trama genera además `.trama/knowledge-index.md` (local, nunca en el
loom ni en un repositorio) con una fila por capa: nombre, repositorios
asignados, ruta y conteo de comandos, subagentes, servidores MCP y skills. El
`CLAUDE.md`/`opencode.json` generado lo referencia después de `main`. Con solo
`main` el índice no se genera y la salida es idéntica a 1.2.1. `knowledge :new`,
`:assign`, `:remove`, `skill :enable/:disable` y `knowledge :import` (cuando
cambian una capa) rematerializan, así que el índice siempre está al día. `:new` y
`:remove` también ejecutan esa rematerialización.

## Servidores MCP

El archivo MCP canónico no lleva `repos` desde el formato 2 (y `cherenkov-1`
mantiene esa forma): `knowledge/main/mcp/` llega a todos los repositorios y
`knowledge/<k>/mcp/` solo a los asignados a `<k>`. El modo project recibe solo
`main`. `trama project :migrate` quita un filtro de formato 1 que falte o sea
`["*"]` y actualiza el archivo a `cherenkov-1`; una lista concreta se detiene con
`E_MIGRATION_MCP_REPOS` y pide crear una capa, mover el archivo y reintentar.

## Comandos

```bash
trama knowledge :new "backend"
trama knowledge :assign --to "backend" "api"
trama project :link
trama knowledge :list
trama knowledge :assign --to "main" "api"     # quita la asignación
trama knowledge :remove "backend"             # lista archivos y pregunta
trama skill :enable --knowledge "backend" "spring-review"
trama skill :segregate --dry-run
trama skill :segregate
trama knowledge :import --from path --into "backend" ./knowledge-v0
```

Todos los archivos de Trama usan ahora `"format": "cherenkov-1"`. Un loom 1.x
(`-1` o `-2`) se sigue leyendo; `project :migrate` lo actualiza en un solo
comando (un `loom.json` formato 1 pasa por `-2` hasta `cherenkov-1`; todos los
repositorios ya nombran `main`). Trama 1.7.0 no entiende Cherenkov y responde
«formato inválido» (`E_FORMAT_INVALID`), así que actualiza a todo el equipo a
2.0 antes de traer un loom migrado.

## Qué no es

La segregación decide **qué se carga y qué se materializa**, no qué se puede
leer. No es una frontera de acceso ni de seguridad: un agente en modo repo puede
seguir abriendo cualquier archivo del loom por ruta relativa, y `tools/` es dato.
