# blue-hour-terminal (`bht`)

Un entorno de terminal sobre tmux para trabajar con varios agentes de Claude Code a la vez. Incluye:

- un panel lateral con tus sesiones de Claude Code y su estado;
- una vista Git con la rama, los cambios, la pull request y los worktrees;
- una barra inferior con los comandos más usados;
- pestañas que se arrastran con el ratón y paneles en mosaico;
- temas de color en YAML.

Es un único binario en Go (Bubble Tea + Lip Gloss) más una configuración de tmux. Los paneles de `bht` son paneles normales de tmux.

## Instalación

Funciona igual en macOS y en Linux (Ubuntu 22.04 o más nuevo), sin sudo:

```bash
git clone https://github.com/jmbustos1/blue-hour-terminal.git
cd blue-hour-terminal
./install.sh
```

Después, en una ventana nueva del terminal:

```bash
tmux new-session -A -s trabajo
```

### Qué necesitas

Solo `git` y `curl`. El instalador descarga `bht` y tmux 3.8 con el parche de bht ya compilados para tu sistema, de la versión publicada que indica `VERSION`, y comprueba su suma SHA-256. Si falta `jq`, también lo descarga.

| Programa | Para qué |
|---|---|
| gh (opcional) | ver la pull request en la vista Git |
| xclip, notify-send (opcional, Linux) | copiar al portapapeles y avisos de escritorio: `sudo apt install xclip libnotify-bin` |

Hay binarios para Linux (amd64 y arm64) y macOS (Apple Silicon). En otro sistema, o con `--compilar`, el instalador compila aquí: hace falta Go 1.21 o más y un compilador de C con make.

### Qué hace `install.sh`

1. Comprueba lo necesario y dice qué falta y cómo instalarlo.
2. Deja `bht` en `~/.local/bin` y el tmux parcheado en `~/.local/opt/tmux-3.8-tnt`.
3. Copia la configuración de tmux y sus scripts a `~/.config/bht/tmux/`.
4. Instala los plugins tpm, tmux-resurrect y tmux-continuum, si faltan.
5. Añade un bloque a `~/.tmux.conf` que carga la configuración de bht, y otro a `~/.zshrc` o `~/.bashrc` que pone `bht` y su tmux en el PATH. Antes de cambiar un archivo hace una copia `.bak-bht-<fecha>`.
6. Instala los hooks de Claude Code en cada perfil (`~/.claude`, `~/.claude-*`). Tus hooks propios no se tocan.
7. En macOS, si tienes Ghostty y no tiene configuración, le pone la de `extras/ghostty/`.

Puedes ejecutar el instalador otra vez para actualizar: lo instalado se reemplaza, no se duplica.

| Opción | Qué hace |
|---|---|
| `-y` | no pregunta antes de empezar |
| `--sin-claude` | no toca la configuración de Claude Code |
| `--sin-parche` | usa el tmux del sistema (3.4 o más) en vez del parcheado |
| `--compilar` | compila `bht` y tmux aquí en vez de descargarlos |
| `--ghostty` | macOS: instala también Ghostty con brew |
| `--desinstalar` | quita lo instalado y los bloques añadidos. Se quedan los plugins de tmux, jq y la configuración de Ghostty. |

### Con un agente (Claude Code u otro)

Pide al agente que ejecute, desde la carpeta del repo:

```bash
./install.sh -y
```

- No usa sudo, así que no se queda esperando una contraseña.
- Sin terminal y sin `-y`, no pregunta: sale con un mensaje que pide `-y`.
- Sale con `0` si todo fue bien, `1` si falta algo y `2` si las opciones son incorrectas. Si falta algo, el mensaje dice la orden exacta para instalarlo. Si esa orden necesita sudo, tiene que ejecutarla la persona (en Claude Code: `! sudo apt install …`) y después el agente vuelve a ejecutar el instalador.
- Al terminar, la persona tiene que abrir una ventana nueva del terminal y ejecutar `tmux new-session -A -s trabajo`.

### macOS

No necesitas Homebrew: el instalador descarga lo necesario. Todo funciona igual que en Linux: copiar usa `pbcopy`, los avisos de escritorio usan `osascript` y los enlaces se abren con `open`. En macOS la barra y la ventana de atajos escriben `⌥` (Option) en vez de `Alt`.

Sin configurar nada, puedes usar `Ctrl+Espacio` en vez de `Alt` (ver [Atajos](#atajos)). En macOS, `Ctrl+Espacio` está libre si en Ajustes del Sistema → Teclado → Funciones rápidas → Fuentes de entrada está desactivado "Seleccionar la fuente de entrada anterior".

Para usar `Alt+…` directamente, el terminal tiene que mandar la tecla Option como Alt. Con teclado en español, configura solo la Option izquierda, porque la derecha escribe `@ # [ ] { } \ |`.

| Terminal | Configuración |
|---|---|
| Ghostty | `macos-option-as-alt = left` |
| iTerm2 | Settings → Profiles → Keys → Left Option key → `Esc+` |
| Terminal.app | Ajustes → Perfiles → Teclado → "Usar Option como tecla Meta" (aplica a las dos Option) |
| VS Code | `"terminal.integrated.macOptionIsMeta": true` (aplica a las dos Option) |

Terminal.app no muestra color de 24 bits: en él los colores del tema salen aproximados (el azul marino de Aetern se ve gris). Recomendado: **Ghostty** (`brew install --cask ghostty`), que tiene color de 24 bits y permite usar solo la Option izquierda como Alt. En `extras/ghostty/` hay una configuración lista, con el tema Aetern también para los colores de los programas (prompt, `ls`, Claude Code):

```bash
mkdir -p ~/.config/ghostty/themes
cp extras/ghostty/config ~/.config/ghostty/config
cp extras/ghostty/themes/aetern ~/.config/ghostty/themes/aetern
```

### Ubuntu

Para usar el terminal a pantalla completa en GNOME (`F11`) y que la barra lateral de Ubuntu aparezca al acercar el ratón, ver [`extras/ubuntu/`](extras/ubuntu/README.md).

## Atajos

| Tecla | Qué hace |
|---|---|
| `Alt+c` | panel de sesiones de Claude |
| `Alt+g` | panel Git |
| `Alt+n` | barra inferior de comandos |
| `Alt+u` | ir al Claude que te necesita (◆) o que terminó (●); el que lleva más rato primero. Repetir recorre todos |
| `Alt+p` | panel de agentes: qué hace cada Claude en marcha, también los `claude -p` de un orquestador (ver [Agentes](#agentes-altp)) |
| `Alt+r` | respaldar en S3 la sesión del Claude de este panel; con Mayús (`Alt+R`), las de todos los perfiles (ver [Respaldo en S3](#respaldo-en-s3-altr)). Avisa al terminar |
| `Alt+o` | panel nube: las sesiones que respaldaron tus otros equipos, para traer una a este |
| `Alt+t` | pestaña nueva en la carpeta actual |
| `Alt+1` … `Alt+9` | ir a una pestaña |
| `Alt+\` / `Alt+-` | nuevo panel al lado / debajo |
| `Alt+flechas` | moverse entre paneles |
| `Alt+z` | ampliar o restaurar el panel activo |
| `Alt+x` | sacar el panel activo a su propia pestaña |
| `Alt+s` | separar el mosaico en pestañas |
| `Alt+w` | cerrar el panel (pregunta si hay algo en marcha) |
| `Ctrl+b d` | salir de tmux sin cerrar nada |

**Sin Alt:** `Ctrl+Espacio` y después la tecla hace lo mismo que `Alt` con esa tecla. Por ejemplo, `Ctrl+Espacio c` abre el panel de sesiones y `Ctrl+Espacio 2` va a la pestaña 2. Sirve en cualquier terminal, sin configurarlo. Para mandar `Ctrl+Espacio` al programa, púlsalo dos veces.

Con el ratón:

- **Pestañas:** clic para cambiar, arrastrar para reordenar y botón central para cerrar.
- **Botones de una pestaña:** `⊞` la junta en mosaico con la pestaña actual, `⊟` separa y `×` cierra.
- **Botones del título de un panel:** `⤢` amplía, `⇱` saca el panel a su pestaña y `×` lo cierra.
- **Rueda:** desplaza el historial 1 línea por paso.
- **Selección:** al seleccionar texto, se copia al portapapeles.
- **Enlaces:** como tmux captura el ratón, el terminal los abre con Shift: **⇧+⌘+clic** en Ghostty (macOS), **Ctrl+⇧+clic** en gnome-terminal. Funciona también en el historial y con enlaces cuyo texto no es la URL (bht pone `FORCE_HYPERLINK=1` para que Claude Code y otras herramientas los creen dentro de tmux).

El botón `?` de la barra inferior muestra esta lista dentro de tmux.

## Panel de sesiones (`Alt+c`)

Muestra a la derecha tus sesiones de Claude Code de todos los perfiles (`~/.claude`, `~/.claude-work`, `~/.claude-personal`…).

- **Carpeta / Todas** (`Tab` o clic): las sesiones de la carpeta del panel en el que trabajas, o todas.
- **EN CURSO**: las sesiones abiertas en algún panel, con su estado. Al abrir una, saltas a su pestaña.
- **HISTORIAL**: el resto, de la más reciente a la más antigua, con perfil, rama y antigüedad.
- **Abrir** (`Enter` o doble clic): reanuda la sesión con `claude --resume` y el perfil correcto. Se abre en el panel actual si es un shell libre en esa carpeta. Si no, se abre en una pestaña nueva.
- **Buscar** con `/`. Para cerrar, usa `Esc`, `q` o `Alt+c`.

Hay un solo panel lateral por sesión de tmux. Te sigue al cambiar de pestaña.

### Estado del agente

Los hooks de Claude Code marcan cada panel con el estado del agente. Ese estado aparece en la pestaña, en el título del panel y en el panel de sesiones.

| Marca | Estado |
|---|---|
| ● ámbar (◆ en el estilo bloques) | te necesita (pide permiso o espera respuesta) |
| ● verde | terminó; se queda hasta que le escribes o se cierra |
| ◐ / ○ | trabajando |

Los Claude Code que ya estaban abiertos al instalar usan los hooks cuando los reinicias.

## Agentes (`Alt+p`)

La tercera pestaña del panel lateral (`◐ Agentes`, junto a Sesiones y Git) muestra todos los Claude Code en marcha, también los que corren sin panel (`claude -p` lanzados por un script o un orquestador). Para cada uno: su estado (◆ te necesita, ● terminó, ◐ trabajando), qué hace ahora (`$ go test ./...`, `✎ minutes.go`…), cuántos pasos lleva, cuánto tiempo y, si lleva una lista de tareas (TodoWrite), una barra con su avance. `↵` o doble clic van a su panel.

No hace falta configurar nada: bht lo saca de lo que Claude Code ya produce (sus procesos, sus transcripciones en `~/.claude*/projects` y los hooks de bht). Los agentes se agrupan por el programa que los lanzó (por ejemplo `audito.sh ejecutar --solo NOVA-1526`); los abiertos a mano quedan en "En tmux".

**Para un orquestador (opcional):** si al lanzar cada agente pone la variable estándar de OpenTelemetry `OTEL_RESOURCE_ATTRIBUTES` con las convenciones de CI/CD y de agentes, bht usa esos nombres:

```bash
OTEL_RESOURCE_ATTRIBUTES="cicd.pipeline.name=auditoria,cicd.pipeline.run.id=NOVA-1526,cicd.pipeline.task.name=revisar,gen_ai.agent.name=revisor" \
  claude -p "…"
```

| Clave | Se ve como |
|---|---|
| `cicd.pipeline.name` y `cicd.pipeline.run.id` | el título del grupo |
| `cicd.pipeline.task.name` | la etapa de cada agente |
| `gen_ai.agent.name` | el nombre del agente |

Es la misma variable que Claude Code añade a su telemetría, así que esas etiquetas también aparecen en Grafana, Honeycomb u otro sistema si activas la telemetría.

## Panel Git (`Alt+g`)

Muestra la información de la carpeta del panel seleccionado:

- la rama, y los commits por delante y por detrás del remoto;
- los cambios sin confirmar y el último commit;
- la pull request (con `gh`);
- los worktrees del repositorio, con el agente que trabaja en cada uno.

## Barra inferior (`Alt+n`)

Tiene botones para las acciones de los atajos: pestaña nueva, panel al lado o debajo, ampliar, sacar, separar y cerrar. A la derecha muestra la sesión, la rama de git y el número de paneles.

## Temas y estilos

```bash
bht tema                 # lista los temas, con una muestra de sus colores
bht tema tokyonight      # cambia de tema en vivo
bht estilo bloques       # paneles como bloques separados (por defecto)
bht estilo clasico       # paneles con bordes finos
```

Temas incluidos:

- **aetern:** el tema por defecto, con fondo navy y acento azure.
- **tokyonight:** la variante Night de Tokyo Night.

La elección queda en `~/.config/bht/config.yml`. Ahí también puedes cambiar colores sueltos del tema:

```yaml
tema: aetern
estilo: bloques
colores:
  acento: "#ff9e64"
```

Para crear un tema propio, guarda un archivo `~/.config/bht/temas/<nombre>.yml`:

```yaml
nombre: Mi tema
descripcion: Una línea que sale en `bht tema`.
colores:
  fondo: "#101418"
  acento: "#e0af68"
```

Los colores que no definas se toman de Aetern. Cada color tiene un rol:

| Rol | Uso |
|---|---|
| `fondo_oscuro` | barra de pestañas y franjas entre bloques |
| `fondo` | fondo de los paneles (estilo clásico) y de las ventanas emergentes |
| `fondo_alto` | pestañas y bloques (estilo bloques) |
| `superficie` | pestaña activa y títulos de panel |
| `seleccion` | texto seleccionado y elemento elegido en un menú |
| `borde` | bordes y separadores |
| `comentario`, `tenue`, `texto_suave`, `texto` | textos, de menos a más contraste |
| `acento` | color principal: panel activo, enlaces, botón `+` |
| `verde`, `ambar`, `rojo` | estados del agente y avisos |
| `morado`, `cian` | detalles del panel lateral, la vista Git y la barra |

El tema cambia todo lo que dibuja `bht`:

- las pestañas;
- los títulos y bordes de los paneles;
- el panel lateral y la barra;
- los menús, los mensajes y la selección.

El tema no cambia los colores que imprimen los programas, como el prompt, `ls` o Claude Code. Esos colores salen de la paleta ANSI de tu terminal.

## Guardado de sesiones

tmux-resurrect y tmux-continuum guardan las pestañas y paneles cada 15 minutos, y los restauran al abrir tmux. Para guardar en el momento, por ejemplo antes de apagar: `Ctrl+b` y luego `Ctrl+s`.

Qué vuelve después de apagar el equipo:

- **Pestañas y paneles**, cada uno en su carpeta y con su texto, incluido el historial hacia arriba.
- **Los Claude Code:** cada uno se reanuda solo en su panel, con su conversación y su perfil (`claude --resume <sesión>`). El texto del panel lo vuelve a pintar Claude. Si `bht` no sabe qué conversación tenía un panel, abre el selector de conversaciones de ese perfil. Reanudar no gasta nada hasta que escribes.
- **Los demás programas no vuelven** (un servidor, un `tail -f`): el panel queda en la shell. Para que resurrect relance alguno, añade `@resurrect-processes` en tu `~/.tmux.conf`.

Los paneles de `bht` no se guardan: los abres otra vez con su atajo.

## Respaldo en S3 (`Alt+r`)

Opcional y apagado mientras no lo configures. Hay dos formas:

- **`Alt+r` o `bht respaldar`:** la sesión del Claude del panel donde estás, con sus subagentes, sus salidas de herramientas, la memoria de su proyecto y sus copias para deshacer ediciones.
- **`Alt+R` o `bht respaldar todo`:** las sesiones de todos los perfiles de este equipo, también las que no tienen un panel abierto (las de un pipeline, por ejemplo), y el historial de prompts. Solo sube lo que cambió desde la vez anterior.

Necesita el programa `aws` (AWS CLI) y un bucket. `infra/terraform/` crea el bucket (privado, cifrado, con versiones que caducan) y un usuario limitado por equipo. Después, en `~/.config/bht/config.yml`:

```yaml
respaldo:
  bucket: <bucket de S3>
  equipo: thinkpad          # carpeta de este equipo dentro del bucket
  perfil_aws: bht-sesiones  # perfil de ~/.aws; sin él se usa el de por defecto
```

Cada equipo escribe en su carpeta, `<equipo>/<perfil>/…`, y deja en `<equipo>/indice.jsonl` una línea por sesión: título, proyecto, carpeta de origen, rama, fechas, tamaño, número de subagentes y cómo se lanzó (`cli`: en el terminal; `sdk-cli`: sin interfaz, por ejemplo desde un pipeline con `claude -p`). El índice sirve para ver desde otro equipo qué hay sin descargarlo. Describe lo que está en el bucket: `Alt+r` actualiza solo la línea de la sesión que subió.

El índice anota también cómo estaba la carpeta de cada sesión al respaldarla, si es de git: repositorio, commit y si había cambios sin commitear.

### Traer una sesión de otro equipo

```
bht traer macbook            # lista las sesiones interactivas que respaldó ese equipo
bht traer macbook 8b20a372   # por id, principio del id o título
```

Desde la carpeta donde quieres trabajar. `bht` descarga la conversación y abre Claude Code con ella como una **sesión nueva**, llamada como la original más la fecha (`rda-2026-12-24`); la original no cambia, ni en el bucket ni en su equipo. Usa el perfil del mismo nombre que en el origen, si existe aquí.

Lo mismo desde el panel lateral: `Alt+o` abre la pestaña **☁ Nube**, con las sesiones de los demás equipos agrupadas por equipo (título, fecha, perfil, carpeta, tamaño y rama@commit; un `*` indica cambios sin commitear en el origen). `Enter` trae la elegida al panel de trabajo, si es un shell libre, en la carpeta donde esté; si no, a una pestaña nueva en la carpeta de ese panel. `p` muestra también las sesiones de pipeline y `r` vuelve a leer el bucket.

Al arrancar, Claude recibe un aviso (por el hook de inicio de bht) con lo que cambió: de qué equipo y carpeta viene la conversación, dónde está ahora, y si el repositorio y el commit coinciden. Lo que no viaja con la conversación: los archivos y cambios sin commitear del origen, sus procesos, sus subagentes y las skills o MCP que solo estén instalados allí.

No está pensado para trabajar en la misma sesión desde dos equipos a la vez: cada traída es una sesión aparte.

Las conversaciones pueden contener código y credenciales: usa un bucket privado.

## tmux parcheado

En el estilo bloques, el tmux de serie empieza la franja de título de cada panel 2 celdas a la derecha del borde, y queda una muesca oscura. `parches/tmux-3.8-titulo-de-panel.patch` corrige eso.

El instalador pone este tmux en `~/.local/opt/tmux-3.8-tnt` (sin tocar el tmux del sistema). `parches/compilar-tmux.sh [carpeta]` lo compila: libevent, ncurses y utf8proc van dentro del binario, así funciona en otra máquina del mismo sistema. Así se compilan también los binarios publicados. Con `./install.sh --sin-parche` se usa el tmux del sistema y todo funciona igual, salvo esa muesca.

## Órdenes

`bht` sin argumentos muestra la lista completa. Las principales:

| Orden | Uso |
|---|---|
| `bht tema [nombre]` | lista los temas o cambia a uno |
| `bht estilo [clasico\|bloques]` | cambia el estilo |
| `bht hooks instalar\|quitar` | pone o quita los hooks de Claude Code |
| `bht sesiones` | lista las sesiones encontradas (diagnóstico) |
| `bht respaldar [panel]` | sube al bucket de S3 configurado la sesión del Claude de ese panel (por defecto, el actual) |
| `bht respaldar todo` | sube las sesiones de todos los perfiles |
| `bht traer <equipo> [sesión]` | lista las sesiones que respaldó otro equipo, o continúa una en esta carpeta como sesión nueva |

Las demás órdenes (`alternar`, `seguir`, `acoplar`, `limpiar`…) las llaman los atajos y los hooks de tmux.

Variables para depurar:

- `BHT_LOG=<archivo>` anota los comandos de tmux que fallan.
- `BHT_CLAUDE=<programa>` sustituye a `claude` al reanudar una sesión.
- `BHT_CONFIG_DIR=<carpeta>` usa otra carpeta de configuración en vez de `~/.config/bht`.

## Desarrollo

```bash
make compilar     # compila en bin/bht
make instalar     # instala el binario y la configuración de tmux
go test ./...
```

| Carpeta | Contenido |
|---|---|
| `cmd/bht` | punto de entrada y órdenes |
| `internal/ui` | panel lateral, vista Git y barra (Bubble Tea) |
| `internal/tmux` | colocación de paneles, la barra y sus huecos |
| `internal/tema` | temas YAML (`temas/*.yml`) y `config.yml` |
| `internal/estilo` | opciones de tmux de cada estilo |
| `internal/claude` | sesiones y hooks de Claude Code |
| `internal/git` | rama, cambios, PR y worktrees |
| `tmux/` | `bht.conf` y los scripts de la barra de pestañas, el mosaico y el estado del agente |
| `parches/` | parche y script para compilar tmux 3.8 |

### Publicar una versión

1. Cambia el número en `VERSION` y haz commit.
2. `git tag v$(cat VERSION) && git push --tags`

GitHub Actions (`.github/workflows/publicar.yml`) compila `bht` y el tmux parcheado para cada sistema y los publica en [Releases](https://github.com/jmbustos1/blue-hour-terminal/releases) con `SHA256SUMS`.

Las ideas y tareas pendientes están en [PENDIENTES.md](PENDIENTES.md).
