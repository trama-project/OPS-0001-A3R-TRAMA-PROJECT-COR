# Conceptos

- **Proyecto**: la carpeta local con `.trama/state.json`, el checkout `loom/` y
  los clones `repos/`. No es un repositorio git.
- **Loom**: el repositorio git compartido con el manifest (`loom.json`), el
  conocimiento (`knowledge/main/`), el pool de skills (`skills/`) y los adapters.
- **Repo**: un repositorio de código clonado en `repos/<nombre>/`. Trama solo
  escribe su pointer y los archivos de agente materializados.
- **Pointer**: `.trama-loomref.json`, comiteado en cada repo, dice qué loom lo
  posee.
- **Knowledge**: `knowledge/<k>/knowledge.json` selecciona skills, declara los
  agentes soportados y expone documentos/herramientas. `main` es la base que
  siempre aplica; un repositorio puede sumar una capa (`repos[].knowledge`) con
  instrucciones, comandos, subagentes y servidores MCP. Ver
  [capas de conocimiento](knowledge-layers.md).
- **Driver**: las reglas declarativas de un agente (Claude Code, OpenCode):
  rutas destino, estrategias y sonda de versión.
- **Materialización**: los archivos que Trama escribe en un repo o en la raíz del
  proyecto. Cada entrada queda en `.trama/state.json` y se puede deshacer.
- **Modos**: los agentes `repo` viven en `repos/<nombre>/`; los `project` viven
  en la raíz del proyecto y lo ven todo.
- **Estrategias**: `reference` (import generado), `link` (junction/symlink) y
  `copy`; si una no está disponible se usa `copy` con aviso.
