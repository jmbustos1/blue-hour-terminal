# Pendientes

Ideas sacadas de cmux, Rex y Ghostty, y tareas abiertas del proyecto.

## Funcionalidades propuestas

Orden sugerido (2026-12-03): **10 → 11 → 2**, luego 1 y 4. Después, el resto según interés.

### Prioritarias

| # | Idea | Origen | Qué hace | Esfuerzo |
|---|---|---|---|---|
| 1 | Reanudar los Claudes tras reiniciar | cmux | Guardar qué sesión de Claude corría en cada panel junto al guardado de resurrect. Al restaurar, el panel lateral ofrece reanudar cada Claude en su panel. | Medio |
| 2 | Pestaña "Avisos" en el panel lateral | cmux | Qué pidió cada Claude, cuándo y en qué pestaña (`Alt+u` ya está hecho). | Bajo |
| 10 | Progreso de los agentes | pipeline de auditoria | `Alt+p` abre una ventana a pantalla completa con los Claude en marcha, también los de `claude -p` en segundo plano (sin panel): qué hace cada uno ahora (última herramienta), pasos, tiempo y, si el agente lleva lista de tareas, una barra con su avance. Sale de las transcripciones `~/.claude*/projects/*/<sesión>.jsonl`, que crecen en vivo. Opcional: la etapa de cada ticket del pipeline. | Medio |
| 11 | Revisar el diff de un worktree | Orca | Desde la vista Git (`Alt+g`), ver el diff de un worktree o rama en una ventana flotante (git diff con color; delta o lazygit si están instalados). Base para comparar el trabajo de varios agentes. | Medio |
| 3 | Enlaces clicables (OSC 8) | Ghostty, cmux | Activar `terminal-features hyperlinks` en tmux para que los enlaces de Claude Code y otras herramientas (archivos, PR, URL) se abran con `Ctrl+clic`. | Muy bajo |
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
