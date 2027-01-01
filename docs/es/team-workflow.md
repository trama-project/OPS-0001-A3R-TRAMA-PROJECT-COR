# Flujo de equipo

- Publica cambios del loom con `trama loom :push`; recíbelos con
  `trama loom :pull`.
- `loom :push` rechaza secretos y archivos cambiados de más de 100 MB, comitea
  solo el loom y nunca fuerza. Si el remoto está adelantado pide `:pull`.
- `loom :pull` rechaza un loom sucio, valida los formatos remotos, solo hace
  fast-forward y re-materializa los agentes. Los repos nuevos se avisan pero no
  se clonan; los quitados deshacen solo sus materializaciones y conservan el clon.
- `repo :check` lee el pointer remoto de cada repo e informa
  `ok`, `missing`, `foreign`, `invalid`, `unreachable` o `no-clone`.
- `project :migrate` comprueba cada puntero pendiente antes de escribir,
  respalda `.trama/backup/` (incluido el registro de importaciones), aplica
  migraciones de formato y comitea todos los pointers antes de publicarlos. Si
  falla el primer commit restaura todo; si falla uno posterior conserva los
  commits y archivos migrados y restaura los punteros sin commit, con `trama
  loom :push` y `trama project :migrate` como remedio. Un push fallido avisa con
  el nombre del repositorio y continúa. Publica con `loom :push`.
- `project :doctor` informa migraciones pendientes, pointers inconsistentes y
  archivos de agente inesperados.
- **Migrar al equipo a Cherenkov:** todos los miembros actualizan Trama a 2.0
  primero, porque Trama 1.7.0 no entiende `"format": "cherenkov-1"` y responde
  «formato inválido» (`E_FORMAT_INVALID`). Un miembro ejecuta
  `trama project :migrate` (migra `loom.json`, todos los `knowledge.json`,
  archivos MCP, pointers, `state.json`, el ledger y la config global a
  `cherenkov-1`) y después publica el loom con `trama loom :push`.
  `project :migrate` comitea y empuja los pointers migrados; un push fallido avisa
  `W_PUSH_FAILED` y se puede reintentar tras `loom :push`. Los demás traen el
  loom con `trama loom :pull` y cada repositorio con `git pull`. Si alguien trajo
  un pointer migrado mientras su loom seguía pendiente, los comandos bloqueados
  responden `error.migrate.pending_pull`: ejecuta `loom :pull`; si el loom ya
  está al día, pide a quien migró que lo publique con `loom :push` o ejecuta
  `project :migrate`. Si `project :migrate` encuentra un pointer ya migrado en el
  remoto, se detiene antes de respaldar con `error.migrate.pointer_remote`:
  ejecuta `git pull` en ese repositorio y repite. Mientras un proyecto tiene
  formatos antiguos, `:doctor` y `:status` solo avisan; los demás comandos de
  proyecto se detienen con `E_MIGRATE_PENDING` salvo `loom :pull`, `loom :push`,
  `project :join`, `project :migrate`, `help`, `--version`, `config` y el
  autocompletado.

```bash
trama loom :pull
trama repo :check
trama project :doctor
```
