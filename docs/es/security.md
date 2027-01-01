# Seguridad

Trama es conservadora con las escrituras y la ejecución.

- En un repositorio de código solo escribe `.trama-loomref.json` (con commit
  acotado) y los archivos de agente materializados registrados en
  `.trama/state.json`, más el bloque marcado en `.git/info/exclude`.
- Nunca sobrescribe un archivo versionado o ajeno, nunca borra una edición local
  y nunca sigue un enlace al quitar materializaciones.
- Los commits son acotados (`--only`), nunca `--no-verify`; los push son
  explícitos y nunca forzados. El candado solo publica commits con
  `Trama-Generated: true`.
- `knowledge :import` y `skill :add` copian solo archivos regulares, omiten
  enlaces y nombres de secretos, y nunca ejecutan scripts importados.
  `W_SKILL_SCRIPTS` los lista para revisión.
- Las definiciones MCP del loom guardan solo referencias `${NOMBRE}`. `loom
  :push` rechaza un archivo MCP cambiado que no puede revisar (JSON inválido,
  clave duplicada en cualquier objeto, raíz que no es un objeto, campo de primer
  nivel desconocido, tipo erróneo en cualquier campo conocido, clave de override
  no permitida u `oauth` con un campo desconocido o de tipo erróneo) con
  `E_FORMAT_INVALID` nombrando su ruta relativa, y rechaza secretos literales
  con `E_LOOM_SECRET_SUSPECT`: valores o claves literales de `env`/`headers`,
  credenciales de URL y tokens reconocibles en cualquier parte de una URL
  (incluida la ruta), argumentos con nombre sensible (`--nombre=valor`,
  `--nombre valor`, `NOMBRE=valor`), valores que empiezan por un solo `-` tras
  una bandera sensible (`--api-key -abc123`), cabeceras de `--header`/`-H` con
  nombre sensible (separadas o con `=`; un `Nombre: valor` desnudo es cabecera
  solo si `Nombre` cumple `^[A-Za-z][A-Za-z0-9-]*$`), `Bearer <literal>`,
  contraseñas literales en la URL, parámetros sensibles de consulta o fragmento,
  tokens, cadenas de conexión (`Password=`/`Pwd=`) y texto JSON con clave
  sensible en `args`, banderas o asignaciones incrustadas (también dentro de
  `sh -c`) en `args`, todos los detectores aplicados también a `command`, y
  cadenas o claves literales de `oauth` y de los overrides. Una bandera negada
  (`--no-…`) no es sensible salvo que su valor lleve un token reconocible. El
  mismo detector usan `mcp :add`, `:link` y `project :doctor`. El mensaje nunca
  muestra el valor. No se detecta `-k <secreto>`, un token sin prefijo conocido
  en la ruta de una URL, ni un valor que empiece por `--` tras una bandera
  sensible. Los marcadores de ejemplo (`<…>` o prefijos de token con palabras de
  marcador) cuentan como secretos literales en un archivo escrito a mano.
  `knowledge :import` convierte todo literal que encuentra en `env`, `headers`,
  `args` y en la consulta o fragmento de la URL, nunca guarda un valor por
  defecto y lista las variables creadas, nunca sus valores; no cambia en lo
  demás y puede seguir produciendo una definición que `:link` omite o `loom
  :push` rechaza.
- La `url` y las `headers` de un servidor remoto son del autor del loom: un loom
  puede pedir **cualquier** variable de entorno del miembro en la URL o las
  cabeceras de un servidor remoto. Revisa el loom antes de confiar en él; la
  pregunta de confianza solo cubre a los servidores locales. Una variable sin asignar llega como `${VAR}` en Claude Code y vacía
  en OpenCode; Claude Code lee vacías algunas variables de credenciales en
  `url`/`headers` remotos en algunos casos.
- `mcp :add` nunca imprime ni escribe un valor literal de la entrada salvo la
  definición saneada y los defectos no secretos sugeridos; los tokens
  reconocibles, las cadenas de conexión con `Password=`/`Pwd=` literal y las
  claves JSON de nombre sensible con valor literal se rechazan nombrando solo
  servidor y campo. Los marcadores de ejemplo en posición sensible o con forma
  de token se sustituyen por `${NOMBRE}` antes de las comprobaciones (nunca se
  escriben) con `W_MCP_PLACEHOLDER`, y las banderas negadas (`--no-…`) no son
  sensibles. Los defectos nunca se guardan y los bytes finales se comprueban
  otra vez antes de escribir. `mcp :show` y `mcp :list` enmascaran con `***`
  todo lo que detecta ese detector (también el valor que sigue a una bandera
  sensible aunque empiece por `-`, tokens en la ruta de una URL, cadenas de
  conexión, texto JSON y banderas o asignaciones incrustadas) en texto y
  `--json`; un archivo inválido solo muestra su motivo. `:link` trata una
  definición con un secreto literal como no utilizable: no pide confianza, no
  la escribe, retira lo que había escrito y avisa con `W_MCP_SECRET`; la capa
  ganadora se elige primero, así que una capa de repositorio con secreto nunca
  cae a `main`. `:doctor` informa del mismo hallazgo y no comprueba las
  variables ni el ejecutable de ese servidor. El archivo del loom no se toca.
  `mcp :show` mira si cada variable referenciada existe y está vacía; con
  `--reveal`, aceptado solo en un terminal real (nunca con `--json` ni con una
  tubería o archivo), muestra el valor y quita la máscara `***` de la definición
  y las traducciones; las traducciones conservan las referencias y nunca
  sustituyen valores ni etiquetas de estado. Los valores revelados nunca se guardan ni se escriben y
  nunca aparecen en errores ni avisos, pero quedan en el historial de la consola,
  y un agente que crea su propio terminal puede revelarlos; los caracteres de
  control y de formato se escapan para que nunca lleguen crudos al terminal. Con un `server.json` del registro los metadatos se ignoran y
  nunca se imprimen, se valida el tipo de los campos usados, `value`/`default`/
  `choices` son solo sugerencias no secretas, las sugerencias que parecen
  secretas se ocultan, las cabeceras que no son referencias simples pasan a una
  referencia de cabecera completa y la definición final pasa por las mismas
  comprobaciones de secretos que un bloque pegado. Ningún error, texto, JSON ni
  simulación repite un valor del archivo; cada `${NOMBRE}` de la definición
  generada se informa como variable con dónde se usa. Un argumento sensible
  `NOMBRE=valor` o `--bandera=valor` con separadores de shell se conserva entero
  solo si lo que va antes del primer separador no está vacío y es una referencia
  o `true`/`false`/`none`, y el resto no tiene secretos literales ni un `=`
  seguido de un valor literal; un prefijo vacío o literal se rechaza diciendo
  qué referencia `${NOMBRE}` escribir, y un prefijo con referencia y literales
  en el resto se rechaza diciendo que el argumento mezcla una variable con otros
  valores literales, sin mostrar el valor.
- Trama nunca ejecuta un comando MCP. La primera vez que un servidor local llega
  a una máquina, muestra el comando y pide confianza. Un MCP local hereda
  **todas** las variables de entorno del miembro, y todo lo que devuelve llega al
  proveedor del modelo; la pregunta lo dice. Un servidor remoto no ejecuta nada
  localmente.
- El **propio agente** también puede leer el entorno del usuario. En la
  validación real, cuando un MCP falló, OpenCode usó `psql` con la contraseña de
  la base tomada de su entorno. Prefiere `permission bash: ask` en el repositorio
  y un usuario de base de datos de **solo lectura** para cada MCP.
- No se ha descartado que los valores con `$`, `{`, `}` o `%` fallen en la
  sustitución `{env:}` de OpenCode; usa contraseñas alfanuméricas en las
  variables que expande `{env:NOMBRE}`.
- En Windows, tras crear o cambiar una variable, reabre el agente; en OpenCode
  2.x, detén su servicio en segundo plano o reinicia el equipo.
- `tools/` es dato: Trama nunca ejecuta nada de ahí.
- Las únicas operaciones de red son `clone`, `fetch`, `ls-remote` y `push` de
  git, y las descargas HTTPS de los instaladores verificadas con SHA-256.
- Reporta vulnerabilidades en privado por GitHub Security Advisories; consulta
  `SECURITY.md`.
