# blue-hour-terminal (`bht`)

Un entorno de terminal sobre tmux para trabajar con varios agentes de Claude Code a la vez. Incluye:

- un panel lateral con tus sesiones de Claude Code y su estado;
- una vista Git con la rama, los cambios, la pull request y los worktrees;
- una barra inferior con los comandos más usados;
- pestañas que se arrastran con el ratón y paneles en mosaico;
- temas de color en YAML.

Es un único binario en Go (Bubble Tea + Lip Gloss) más una configuración de tmux. Los paneles de `bht` son paneles normales de tmux.

## Instalación

```bash
git clone https://github.com/jmbustos1/blue-hour-terminal.git
cd blue-hour-terminal
./install.sh
```

Después abre tmux con `tmux new-session -A -s trabajo`. Si ya estabas dentro de tmux, el instalador recarga la configuración.

### Qué necesitas

| Programa | Versión | Para qué |
|---|---|---|
| tmux | 3.4 o superior | todo |
| Go | 1.21 o superior | compilar `bht` (el proyecto descarga la versión que necesita) |
| git, jq | cualquiera | plugins de tmux y hooks de Claude Code |
| gh | opcional | ver la pull request en la vista Git |
| xclip, notify-send | opcional, Linux | copiar al portapapeles y avisos de escritorio |

Ubuntu 22.04 trae tmux 3.2. Para compilar una versión nueva sin sudo, usa `parches/compilar-tmux.sh` (ver [tmux parcheado](#tmux-parcheado)).

### Qué hace `install.sh`

1. Comprueba lo necesario y dice qué falta y cómo instalarlo.
2. Compila `bht` en `~/.local/bin/bht`.
3. Copia la configuración de tmux y sus scripts a `~/.config/bht/tmux/`.
4. Instala los plugins tpm, tmux-resurrect y tmux-continuum, si faltan.
5. Añade a `~/.tmux.conf` un bloque que carga la configuración de bht. Tu configuración queda intacta, y antes hace una copia `~/.tmux.conf.bak-bht-<fecha>`.
6. Instala los hooks de Claude Code en cada perfil (`~/.claude`, `~/.claude-*`), con una copia `settings.json.bak-bht`. Tus hooks propios no se tocan.

Puedes ejecutar el instalador otra vez para actualizar: lo que ya está instalado se reemplaza, no se duplica.

| Opción | Qué hace |
|---|---|
| `-y` | no pregunta antes de empezar |
| `--sin-claude` | no toca la configuración de Claude Code |
| `--desinstalar` | quita el binario, `~/.config/bht`, el bloque de `~/.tmux.conf` y los hooks. Los plugins de tmux se quedan. |

### macOS

Instala las dependencias con `brew install tmux go jq gh`. El resto funciona igual que en Linux: copiar usa `pbcopy`, los avisos de escritorio usan `osascript` y los enlaces se abren con `open`.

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

## Atajos

| Tecla | Qué hace |
|---|---|
| `Alt+c` | panel de sesiones de Claude |
| `Alt+g` | panel Git |
| `Alt+n` | barra inferior de comandos |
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
| ● verde | terminó |
| ◐ / ○ | trabajando |

Los Claude Code que ya estaban abiertos al instalar usan los hooks cuando los reinicias.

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

tmux-resurrect y tmux-continuum guardan las pestañas y paneles cada 15 minutos. También los restauran al abrir tmux. Los paneles de `bht` no se guardan: los abres otra vez con su atajo.

## tmux parcheado

En el estilo bloques, el tmux de serie empieza la franja de título de cada panel 2 celdas a la derecha del borde, y queda una muesca oscura. `parches/tmux-3.8-titulo-de-panel.patch` corrige eso.

`parches/compilar-tmux.sh` compila tmux 3.8 con el parche en `~/.local/opt/tmux-3.8-tnt`, sin sudo y sin tocar el tmux que usas. Necesita gcc y make. Es opcional: sin el parche, todo funciona igual.

## Órdenes

`bht` sin argumentos muestra la lista completa. Las principales:

| Orden | Uso |
|---|---|
| `bht tema [nombre]` | lista los temas o cambia a uno |
| `bht estilo [clasico\|bloques]` | cambia el estilo |
| `bht hooks instalar\|quitar` | pone o quita los hooks de Claude Code |
| `bht sesiones` | lista las sesiones encontradas (diagnóstico) |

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

Las ideas y tareas pendientes están en [PENDIENTES.md](PENDIENTES.md).
