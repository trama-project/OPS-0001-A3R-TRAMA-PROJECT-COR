# Autocompletado con tab y ayuda detallada

Trama completa sujetos, `:acciones`, modificadores, valores enumerados y los
nombres de repos, skills, capas, agentes, servidores MCP, builtins e idiomas de
tu proyecto. Las rutas usan el completado nativo de tu shell.

## Activar el autocompletado al instalar

Los instaladores `install.ps1` e `install.sh` ofrecen activar el autocompletado
antes de descargar nada. Solo el instalador puede editar un perfil de shell, y
solo con tu consentimiento mediante un bloque marcado; el binario `trama` sigue
imprimiendo el script de registro pero nunca edita perfiles ni ejecuta shells.

La pregunta es:

```
Enable tab completion for <shell>? It adds a marked block to <file>. [y/N]
```

- **Sí** añade (o actualiza) el bloque entre `# >>> trama completion >>>` y
  `# <<< trama completion <<<`. El bloque llama al binario instalado por su ruta
  absoluta entrecomillada, solo si existe, y pide a Trama el script de registro
  actual en cada inicio de shell, para que se actualice con cada versión. No
  copia el script.
- **No** sigue con la instalación y quita el bloque de Trama si ya existía.
  Nunca se borra lo que escribiste tú en el perfil.
- **Enter** conserva el estado actual: `[y/N]` si no hay bloque, `[Y/n]` si ya
  existe. Reinstalar reemplaza el bloque y nunca lo duplica. Con PowerShell 5.1
  y 7 instalados hay una sola pregunta para la consola actual que nombra los dos
  archivos de perfil; la respuesta se aplica al otro motor si su entorno lo
  permite.
- Si solo falta una marca, el perfil no se modifica y el instalador avisa. Si el
  perfil ya tiene una línea activa con `trama config :completion`, no se agrega
  el bloque y avisa; si pegaste el script completo
  (`Register-ArgumentCompleter -Native -CommandName trama` o `_trama_complete`),
  avisa de que puede estar desactualizado. Un no indica qué línea manual quitar,
  pero nunca la borra.
- Los bytes ajenos al bloque se conservan byte a byte, incluida la codificación
  (UTF-8 con o sin BOM, UTF-16 en Windows), los finales de línea y los permisos.
  Si el archivo es un enlace se escribe a través de él, sin reemplazarlo. Un
  perfil que solo contenía el bloque queda como archivo vacío existente. Si
  falla la escritura se conserva la copia temporal y se muestra su ruta; el
  instalador solo dice que el perfil se restauró cuando la restauración tuvo
  éxito. En Linux, si no se puede hacer la copia previa, no se escribe nada.

### Instalación no interactiva

Usa `TRAMA_COMPLETION=yes|no|ask` (por defecto `ask`; otro valor es error):

- `yes` aplica las mismas comprobaciones que un sí interactivo y se detiene ante
  un bloqueo.
- `no` equivale a responder que no.
- `ask` sin terminal o con `CI` definida no pregunta ni toca el perfil; muestra
  cómo cargar el autocompletado a mano o cómo repetir con `TRAMA_COMPLETION=yes`.

La versión resuelta de Trama (de `TRAMA_VERSION`, o de la tabla de releases
cuando hay `TRAMA_FAMILY` o `TRAMA_FORMATS`) decide esto: anterior a 1.5.0 no
ofrece autocompletado; 1.5.0 y 1.5.1 avisan de que Tab tiene fallos conocidos.
La versión y los formatos se validan y resuelven antes de preguntar, descargar o
escribir nada; consulta [Primeros pasos](getting-started.md) para las variables
y la tabla de releases.

### Qué puede detener el instalador

Si una comprobación falla, no se instala ni cambia nada: ni binario, ni `PATH`,
ni perfil. El mensaje tiene cuatro partes, una por línea: qué lo impide, que no
cambió nada, el comando exacto solo en su línea (con su efecto) cuando existe, y
cómo seguir (corregir y repetir el instalador, o instalar sin autocompletado
respondiendo no o con `TRAMA_COMPLETION=no`). Si falla la consulta de un motor
de PowerShell o de su ruta de perfil, el instalador solo se detiene cuando
aceptaste el autocompletado; en los demás casos avisa y sigue instalando.

En Windows el instalador configura el PowerShell que lo ejecuta (5.1 o 7) y
también el otro motor si está instalado; un bloqueo en un motor que no usas solo
es un aviso. Se detiene ante: `Restricted`/`AllSigned` en
`CurrentUser`/`LocalMachine` o el valor por defecto `Restricted` (muestra
`Set-ExecutionPolicy -Scope CurrentUser -ExecutionPolicy RemoteSigned`, que
permite scripts y perfiles locales de ese usuario); directiva de grupo
(`MachinePolicy`/`UserPolicy`) o modo de lenguaje restringido
(AppLocker/WDAC; sin comando, consulta al administrador); perfil en ruta de
red/UNC; perfil existente marcado como descargado de Internet con `RemoteSigned`
(muestra `Unblock-File`); o perfil/carpeta de solo lectura, sin permiso de
escritura o protegidos por «Acceso controlado a carpetas». La política `Process`
(`-ExecutionPolicy Bypass`) se ignora porque solo afecta a la sesión del
instalador. `cmd` no tiene autocompletado programable, así que se configura el
PowerShell que ejecuta el instalador.

En Linux la shell sale de `$SHELL` (respaldo `getent passwd`). `bash` edita
`~/.bashrc`; `zsh` obtiene `ZDOTDIR` con `zsh -c` cuando zsh está instalado
(así respeta un valor sin exportar de `~/.zshenv`, con respaldo a la variable de
entorno y a `$HOME`), edita su `.zshrc` y carga `compinit -i` solo si falta
`compdef` (para no duplicar Oh My Zsh ni un `compinit` existente); `fish` usa
`${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/trama.fish` (si existe sin la
marca de Trama no se toca y se avisa); otra shell continúa sin autocompletado y
avisa. Con `curl … | sh` la pregunta se lee de `/dev/tty`; si no se puede
abrir, la instalación es no interactiva. Se detiene ante: archivo o carpeta `rc`
sin permiso de escritura o de otro usuario (muestra el dueño y el comando
`chown`/`chmod` exacto, sin ejecutarlo); si el `rc` ya existe solo se comprueban
el dueño, el permiso y el sistema de archivos de solo lectura del propio
archivo (una carpeta padre sin escritura para un enlace a dotfiles no bloquea),
y la carpeta solo se comprueba cuando hay que crearlo; inmutable (`chattr +i`),
enlace a `/nix/store` (Nix/Home Manager; un perfil editable normal en NixOS no
se bloquea), o sistema de archivos de solo lectura (muestra la línea para tu
gestor de configuración); `sudo` (`SUDO_USER` con uid 0; pide repetir sin
`sudo`; root real en un contenedor continúa); y carpeta de instalación en un
sistema `noexec` (se detecta con un script temporal propio; sugiere otra carpeta
de ejemplo con un comando `curl … | sh` que define `TRAMA_INSTALL_DIR`, e indica
que debe permitir ejecución y estar en el `PATH`). Estas comprobaciones son del
autocompletado; el bloque de `PATH` de abajo no bloquea la instalación.

Cuando la carpeta de instalación no está en `PATH`, el instalador la resuelve
después de instalar el binario, con independencia de `TRAMA_COMPLETION` y sin
preguntar. Con la carpeta por defecto (`TRAMA_INSTALL_DIR` sin definir) añade al
final del perfil un bloque marcado entre `# >>> trama path >>>` y
`# <<< trama path <<<`: `export PATH="$HOME/.local/bin:$PATH"` en `~/.bashrc` o
en el mismo `.zshrc` del autocompletado, y
`set -gx PATH "$HOME/.local/bin" $PATH` en
`${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/trama-path.fish`. Nunca lo añade
dos veces: si el bloque ya existe no se toca, y si una línea activa del perfil
ya pone `.local/bin` en `PATH` (también `fish_add_path`) no se añade. Reutiliza
la escritura segura de perfil (copia, restauración, enlaces, CRLF) y después
muestra `source <perfil> && which trama && trama --help`. Marcadores
incompletos, perfil no escribible o de otro dueño, enlace a `/nix/store`,
perfil inmutable, `sudo` o shell no soportado no bloquean la instalación: avisa
y muestra el comando para ejecutar. Con `TRAMA_INSTALL_DIR` no edita el perfil y
muestra el comando para añadir esa carpeta absoluta:
`echo 'export PATH="<dir>:$PATH"' >> ~/.bashrc && source ~/.bashrc && which trama && trama --help`
(`.zshrc` para zsh, `fish_add_path` para fish). `--uninstall` deja el bloque de
PATH y lo dice, porque `~/.local/bin` lo comparten otros programas. Bash también
avisa si el perfil de inicio (`~/.bash_profile`, `~/.bash_login` o `~/.profile`)
no menciona `~/.bashrc`.

En Windows la carpeta por defecto sigue yendo al PATH de usuario como hoy. Con
`TRAMA_INSTALL_DIR`, si la carpeta no está en el PATH de usuario, el instalador
muestra (sin ejecutarlo) un comando de PowerShell 5.1 que la añade sin duplicar
y sin expandir las variables que ya tenga el `PATH`
(`DoNotExpandEnvironmentNames`, `ExpandString`).

SELinux, AppArmor o fapolicyd no se pueden anticipar sin ejecutar el binario: el
bloque redirige los errores a `/dev/null` para no mostrarlos en cada terminal,
pero si la ejecución está bloqueada el autocompletado no cargará. WSL es un
entorno aparte: instala Trama también ahí.

## Cargar el autocompletado a mano

Si respondiste que no, usas una versión anterior o quieres cargarlo solo para
una sesión, usa directamente los scripts embebidos:

### PowerShell (5.1 y 7)

Agrega a tu perfil (`notepad $PROFILE`). Si la carpeta que contiene `$PROFILE`
no existe, créala primero:

```powershell
New-Item -ItemType Directory -Force -Path (Split-Path $PROFILE)
notepad $PROFILE
```

Para cargar el autocompletado solo en la sesión actual:

```powershell
trama config :completion powershell | Out-String | Invoke-Expression
```

Para conservarlo, pon esa misma línea en `$PROFILE` (o ejecuta
`trama config :completion powershell | Out-File -Append -Encoding utf8 $PROFILE`).

### bash

```bash
eval "$(trama config :completion bash)"
```

Agrega esa línea a `~/.bashrc` para conservarlo. Si el archivo no existe,
`touch ~/.bashrc` lo crea.

### zsh

```zsh
eval "$(trama config :completion zsh)"
```

Agrega esa línea a `~/.zshrc`; si el archivo no existe, `touch ~/.zshrc` lo crea.
El script usa `compdef` y `_describe`; ejecuta antes
`autoload -Uz compinit && compinit -i` si tu configuración de zsh no carga
`compinit`.

### fish

```fish
trama config :completion fish | source
```

Agrega esa línea a `~/.config/fish/config.fish` (o deja que el instalador cree
`~/.config/fish/conf.d/trama.fish`). Si falta la carpeta, créala con
`mkdir -p ~/.config/fish`.

## Cómo funciona

El script solo pasa la línea de comandos actual a un subcomando oculto,
`trama __complete <palabras…>`. Trama responde a partir de su tabla de comandos
y del estado local del proyecto (`.trama/state.json`, `loom.json`,
`knowledge.json`, archivos MCP canónicos y builtins embebidos). Nunca escribe, no
usa la red, no ejecuta git ni servidores MCP ni lee valores de variables de
entorno. Fuera de un proyecto o con el estado dañado sigue completando los
comandos estáticos sin mensajes.

- Antes del sujeto: banderas globales (`--help`, `--version`, `--lang <en|es>`,
  `--colorfull`, `--offcolor`, `--json`).
- Tras el sujeto: sus `:acciones`; tras `-`, `--help`.
- Tras la acción: modificadores aún no escritos (con sus valores cuando el
  modificador es `--modificador=<valor>` o `--modificador <valor>`), o los
  nombres del proyecto para el argumento.
- Los argumentos y modificadores de ruta (por ejemplo `project :join --dir`,
  `skill :add --path`, `knowledge :import --from path`) delegan en el completado
  nativo de archivos o carpetas del shell.
- No se ofrece nada para URL o texto libre, tras el argumento posicional ni tras
  `--help` o cualquier alias de ayuda.

## Límites de Windows PowerShell 5.1

Con la corrección quedan estos comportamientos propios de Windows PowerShell
5.1:

- Con solo `-` o `--` escritos no aparecen sugerencias, ni siquiera con la
  corrección. Con una letra más (`--m`) sí aparecen.
- Si Trama no tiene nada que ofrecer, PowerShell muestra rutas del directorio
  actual en lugar de una lista vacía.

## Alias de ayuda y expansión del shell

Además de `--help`, Trama acepta `-help`, `--h`, `--?`, `-h`, `-?`, `/h` y `/?`
en las mismas posiciones (global, tras el sujeto y tras la acción). Estos alias
existen solo para la ayuda y el completado nunca los sugiere. La ayuda debe ser
el último token:

```bash
trama project :join --help
trama project --help
trama --help
```

En bash y zsh, `-?` y `/?` pueden expandirse con el globbing de rutas si existe
un archivo que coincida (por ejemplo un archivo `-x` en la carpeta actual o `/a`
en la raíz). Escribe `--help`, o entrecomilla el alias (`'-?'`), al usarlo a
mano.

## Ayuda detallada

- `trama help` lista los temas: `:layers`, `:mcp`, `:completion` y `:modes`.
  `trama help :<tema>` muestra una guía breve y remite a `docs/es/` (o
  `docs/en/` en inglés).
- `trama <sujeto> --help` muestra una línea por acción más un ejemplo típico.
- `trama <sujeto> :<acción> --help` muestra la descripción larga, el argumento,
  cada modificador con su explicación, valores permitidos y valor por defecto,
  dos o más ejemplos y comandos relacionados.

Ver también [Comandos](commands.md) y [Errores y avisos](errors.md).
