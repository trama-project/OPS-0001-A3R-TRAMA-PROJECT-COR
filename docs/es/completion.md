# Autocompletado con tab y ayuda detallada

Trama completa sujetos, `:acciones`, modificadores, valores enumerados y los
nombres de repos, skills, capas, agentes, servidores MCP, builtins e idiomas de
tu proyecto. Las rutas usan el completado nativo de tu shell.

## Cargar el autocompletado en tu shell

Instalar Trama no activa el autocompletado: el instalador solo deja `trama` en el
`PATH`. Los scripts de registro van embebidos en el binario; Trama los imprime
pero nunca edita tu perfil. Agrega la línea de tu shell una vez y abre una
terminal nueva.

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

Agrega esa línea a `~/.bashrc` (Linux) o `~/.bash_profile` (macOS) para
conservarlo. Si el archivo no existe, `touch ~/.bashrc` (o `~/.bash_profile`) lo
crea.

### zsh

```zsh
eval "$(trama config :completion zsh)"
```

Agrega esa línea a `~/.zshrc`; si el archivo no existe, `touch ~/.zshrc` lo crea.
El script usa `compdef` y `_describe`.

### fish

```fish
trama config :completion fish | source
```

Agrega esa línea a `~/.config/fish/config.fish`. Si falta la carpeta, créala con
`mkdir -p ~/.config/fish` (y crea `config.fish` si no existe).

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
