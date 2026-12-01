# blue-hour-terminal (`bht`)

Paneles laterales para tmux, pensados para trabajar con varios agentes de Claude Code a la vez. Es un único binario en Go (Bubble Tea + Lip Gloss) que se ejecuta dentro de un panel normal de tmux.

Estado: **MVP 1**, con el panel de sesiones de Claude y el tema Tokyo Night en el propio panel.

## Qué hace

`Alt+c` abre a la derecha una lista de tus sesiones de Claude Code, de todos los perfiles (`~/.claude`, `~/.claude-work`, `~/.claude-personal`…).

- **Carpeta / Todas** (`Tab` o clic): las sesiones de la carpeta del panel en el que trabajas, o todas.
- **EN CURSO**: las sesiones abiertas en algún panel, con su estado (● ámbar te necesita, ● verde terminó, ◐ trabajando). Al abrir una, saltas a su pestaña.
- **HISTORIAL**: el resto, de la más reciente a la más antigua, con perfil, rama y antigüedad.
- **Abrir** (`Enter` o doble clic): reanuda la sesión con `claude --resume` y el `CLAUDE_CONFIG_DIR` de su perfil. Se abre en el panel actual si es un shell libre en esa carpeta, o si no en una pestaña nueva.
- **Buscar** con `/`, y cerrar con `Esc`, `q` o `Alt+c`.
- **Un solo panel por sesión de tmux:** te sigue al cambiar de pestaña y se mantiene a la derecha aunque el mosaico recoloque los paneles.

## Instalación

Requiere tmux 3.4 o superior, `jq` y Go (cualquier versión con `GOTOOLCHAIN=auto`; el proyecto descarga Go 1.27.4).

```bash
make instalar            # deja el binario en ~/.local/bin/bht
```

En `~/.tmux.conf`:

```tmux
bind -n M-c run-shell -b "~/.local/bin/bht alternar '#{window_id}'"
set-hook -g session-window-changed 'run-shell -b "~/.local/bin/bht seguir #{window_id}"'
set -g @resurrect-hook-post-save-layout '~/.local/bin/bht limpiar-guardado'
```

Para la sección **EN CURSO**, el hook de Claude Code debe anotar la sesión en el panel:
`tmux set-option -p -t "$TMUX_PANE" @claude_sesion <session_id>`. En el ThinkPad lo hace `~/.config/tmux/agente.sh`.

Con el mosaico del ThinkPad, el hook `window-layout-changed` llama a `bht acoplar` después de `select-layout tiled`. La pestaña donde está el panel lleva `@bht_w=1`, y el panel lleva `@bht=1`.

## Órdenes

| Orden | Uso |
|---|---|
| `bht alternar [pestaña]` | Abre o cierra el panel, o lo trae si está en otra pestaña |
| `bht seguir [pestaña]` | Hook: lleva el panel a la pestaña activa |
| `bht acoplar [pestaña]` | Lo vuelve a pegar a la derecha a toda altura |
| `bht sesiones` | Lista las sesiones encontradas (diagnóstico) |
| `bht limpiar-guardado <archivo>` | Hook de tmux-resurrect: no guardar el panel |

Variables para depurar: `BHT_LOG=<archivo>` anota los comandos de tmux que fallan, y `BHT_CLAUDE=<programa>` sustituye a `claude` al reanudar.

## Hoja de ruta

1. ~~Panel de sesiones y tema Tokyo Night en el panel~~
2. Tema Tokyo Night en todo tmux (barra, bordes, títulos)
3. Workspaces por empresa, independientes de la carpeta (SQLite)
4. Ramas de git y worktrees, y explorador de archivos
5. `bht install` / `uninstall` / `doctor` y binarios para Linux y macOS
