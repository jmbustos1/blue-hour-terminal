# Pendientes

Ideas sacadas de cmux, Rex y Ghostty, y tareas abiertas del proyecto.

## Funcionalidades propuestas

Orden sugerido (2026-12-03): **11 → 2**, luego 4. Después, el resto según interés.

### Prioritarias

| # | Idea | Origen | Qué hace | Esfuerzo |
|---|---|---|---|---|
| 2 | Pestaña "Avisos" en el panel lateral | cmux | Qué pidió cada Claude, cuándo y en qué pestaña (`Alt+u` ya está hecho). | Bajo |
| 11 | Revisar el diff de un worktree | Orca | Desde la vista Git (`Alt+g`), ver el diff de un worktree o rama en una ventana flotante (git diff con color; delta o lazygit si están instalados). Base para comparar el trabajo de varios agentes. | Medio |
| 4 | Paleta de comandos | Ghostty | `Alt+k` abre una ventana flotante con buscador de acciones, sesiones de Claude y worktrees. | Medio |

### Otras

| # | Idea | Origen | Qué hace | Esfuerzo |
|---|---|---|---|---|
| 5 | Puertos abiertos por pestaña | cmux | Mostrar los servidores que escuchan en cada pestaña (`localhost:3000`) como enlaces en la vista Git o en la barra. | Medio |
| 6 | Tiempo de trabajo del agente | Ghostty | Mostrar cuánto lleva trabajando cada Claude ("◐ 4m") para ver cuál se atascó. | Bajo |
| 7 | Atenuar los paneles sin foco | Ghostty | Texto más apagado en los paneles inactivos. Opcional. | Muy bajo |
| 8 | Terminal desplegable | Ghostty | `` Alt+` `` abre un shell flotante con bordes redondeados que sigue vivo al cerrarlo. | Bajo |
| 9 | Modo espectador | Rex | Otra persona ve la sesión sin escribir (`tmux attach -r`), con rda como transporte. | Medio (toca rda) |

### Descartadas

- **Navegador integrado (cmux):** no es posible dentro de un terminal. Abrir enlaces en el navegador cubre la necesidad.
- **Pestañas nativas y animaciones (Ghostty, Rex):** necesitan ser el emulador de terminal, no un programa dentro de tmux.

## Por confirmar en uso real

- Los botones ⤢ ⇱ × de cada panel con el tmux parcheado.
- Abrir el navegador desde la vista Git (`Alt+g`).
- El hover del panel lateral y de la barra.

## Otras tareas

- Pestaña "Nube" en el panel lateral: lista el índice de los otros equipos (interactivas por defecto, las de pipeline tras un filtro) y con Enter trae la sesión (`bht traer --orden` ya da la orden).
- Anotar la corrida de las sesiones de pipeline (`claude -p`) para agruparlas en el índice: el hook no recibe `OTEL_RESOURCE_ATTRIBUTES`, pero se puede leer del proceso de Claude que lo lanzó.
- `⌘C` estando arriba en el historial no baja al prompt (lo procesa Ghostty y no llega a tmux). Pendiente probar `keybind = performable:super+c=copy_to_clipboard` con `cat -v` para ver qué secuencia llega.
- WSL: activar enlaces con `WT_SESSION` y avisos con `powershell.exe`; probar Alt+flechas en Windows Terminal.
- Borrar la carpeta vieja `tokyo-night-terminal` y el alias `~/.local/bin/tnt` cuando `bht` lleve un tiempo sin problemas.
- Revisar el guardado automático de tmux-continuum (en un momento pareció detenido).
- Documentar `bht` y los estilos en Notion cuando esté confirmado.
- Primer commit del repositorio.

## Hecho

- 2026-11-30: renombrado a blue-hour-terminal (`bht`).
- 2026-11-30: arrastrar pestañas con el ratón (`~/.config/tmux/arrastrar.sh`).
- 2026-12-01: sin parpadeo al cambiar de pestaña: el panel lateral y la barra se intercambian con un hueco en cada pestaña (swap-pane) en vez de moverse.
- 2026-12-01: la configuración de tmux y los scripts viven en el repo (`tmux/`); `make instalar` los deja en `~/.config/bht/tmux`.
- 2026-12-01: `install.sh` (y `--desinstalar`): comprueba dependencias, compila, instala la configuración y los plugins de tmux, y pone los hooks de Claude Code (`bht hooks`).
- 2026-12-01: temas de color en YAML (`bht tema`, `~/.config/bht/config.yml`, temas propios en `~/.config/bht/temas/`). Incluidos: tokyonight y aetern.
- 2026-12-01: Aetern pasa a ser el tema por defecto (Tokyo Night sigue disponible con `bht tema tokyonight`).
- 2026-12-02: macOS: pbcopy, avisos con osascript, Terminal.app sin color de 24 bits, ⌥ en vez de Alt en la interfaz. Ghostty recomendado (`extras/ghostty/`).
- 2026-12-02: `Ctrl+Espacio` + tecla = Alt + tecla, en cualquier terminal.
- 2026-12-02: estilo bloques por defecto; el tema pone también el color del texto.
- 2026-12-02: arreglos: el panel lateral se recoloca al restaurar con Alt+z; una sola barra al restaurar la sesión; el hover no se apaga con el ratón quieto.
- 2026-12-02: v0.1.0 publicada con GitHub Actions (binarios de bht y tmux parcheado para linux-amd64, linux-arm64 y darwin-arm64). `install.sh` los descarga, sin sudo; probado en Ubuntu 22.04 y 24.04 limpios (arm64 y amd64).
- 2026-12-03: `Alt+u` va al Claude que te necesita (◆) o que terminó (●), el que lleva más rato primero; el ● verde se queda hasta que le escribes o se cierra.
- 2026-12-03: `Alt+p` abre la pestaña Agentes del panel lateral: todos los Claude en marcha (también `claude -p`), agrupados por el programa que los lanzó o por `OTEL_RESOURCE_ATTRIBUTES` (cicd.pipeline.*, gen_ai.agent.name).
- 2026-12-03: enlaces clicables dentro de tmux: `FORCE_HYPERLINK=1` (Claude Code no creaba enlaces OSC 8 con TERM_PROGRAM=tmux); se abren con ⇧+⌘+clic en Ghostty. El perfil work deja `tui: fullscreen` (abría enlaces con un clic normal dentro de tmux).
- 2026-12-23: los Claude se reanudan solos tras reiniciar: al guardar, `bht limpiar-guardado` anota en cada panel su conversación y su perfil; al restaurar, `bht reanudar` la relanza en ese panel. Probado en un tmux aparte con un claude de mentira; y confirmado con un reinicio real del ThinkPad (4 Claude reanudados). En los paneles con conversación conocida se borra el texto restaurado, porque Claude la pinta otra vez.
- 2026-12-23: en gnome-terminal (VTE) el texto tenue vuelve a verse opaco (las sugerencias de Claude Code): el color del texto ya no va en `window-style`, sino como color por defecto del terminal mientras dura la conexión (`bht colores-terminal`).
- 2026-12-24: respaldo de las sesiones en S3: `infra/terraform/` (bucket y un usuario por equipo) y `bht respaldar` (`Alt+r`: la sesión del panel; `Alt+R` o `bht respaldar todo`: todos los perfiles) y un índice por equipo (`<equipo>/indice.jsonl`).
- 2026-12-24: `bht traer <equipo> [sesión]`: continúa en la carpeta actual una sesión respaldada por otro equipo, como sesión nueva (`<nombre>-<fecha>`, con `claude --resume <archivo> --fork-session`). El hook de inicio le pasa a Claude un aviso con el equipo y la carpeta de origen y si el repositorio y el commit coinciden. Probado trayendo al ThinkPad una sesión creada en el Mac.
