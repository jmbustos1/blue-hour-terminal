#!/bin/sh
# Estado del agente (Claude Code) de cada panel, para pintarlo en la pestaña.
#   agente.sh inicio|trabajando|espera|listo|fin   lo llaman los hooks de Claude Code
#   agente.sh visto <window_id>             lo llama tmux al entrar en una pestaña (recalcula)
#   agente.sh recalcular <window_id>        tras mover paneles entre pestañas
# Guarda el estado en la opción @agente del panel, cuándo cambió en @agente_t
# (para Alt+u: primero el que lleva más rato esperando) y el resumen de la
# pestaña en @agente_w (espera > listo > trabajando). barra.sh los dibuja.
# "listo" (● verde) se queda hasta que le escribes a ese Claude (pasa a
# trabajando) o hasta que se cierra; no se apaga solo por mirarlo.
est=$1

recalc() {
  todos=$(tmux list-panes -t "$1" -F '#{@agente}' 2>/dev/null)
  case "$todos" in
    *espera*) v=espera ;; *listo*) v=listo ;; *trabajando*) v=trabajando ;; *) v='' ;;
  esac
  if [ -n "$v" ]; then tmux set-option -w -t "$1" @agente_w "$v"
  else tmux set-option -w -u -t "$1" @agente_w 2>/dev/null; fi
}

case "$est" in
  recalcular) [ -n "$2" ] && recalc "$2"; exit 0 ;;
  visto) [ -n "$2" ] && recalc "$2"; exit 0 ;;
esac

# A partir de aquí: llamado por un hook de Claude Code.
# Claude pasa por stdin un JSON con el id de la sesión y su carpeta.
entrada=$(cat 2>/dev/null)
sid=$(printf '%s' "$entrada" | jq -r '.session_id // empty' 2>/dev/null)
cwd=$(printf '%s' "$entrada" | jq -r '.cwd // empty' 2>/dev/null)

# Sesión traída de otro equipo (bht traer): al arrancar, Claude recibe un aviso
# con lo que cambió respecto del origen. Solo esa vez ("fork" es el arranque de
# la sesión nueva; al compactar o limpiar no se repite).
if [ "$est" = inicio ] && [ -n "$BHT_TRAIDA" ]; then
  fuente=$(printf '%s' "$entrada" | jq -r '.source // empty' 2>/dev/null)
  [ "$fuente" = fork ] && ~/.local/bin/bht aviso "$BHT_TRAIDA" "$cwd"
fi

# El panel donde corre este Claude. Normalmente lo dice TMUX_PANE, pero a veces
# el hook no lo recibe: en macOS, Claude Code puede ejecutar las sesiones desde un
# proceso en segundo plano (claude daemon) sin las variables de tmux. Entonces:
#   1. el panel ya anotado con esta sesión (@claude_sesion), o
#   2. el panel cuyo Claude se lanzó con este id (claude --resume <id>), o
#   3. el único panel con Claude en la carpeta de la sesión.
es_claude='^(claude|[0-9]+[.][0-9]+[.][0-9]+)$'
buscar_panel() {
  [ -n "$sid" ] || return 0
  tmux list-panes -a -F '#{pane_id} #{@claude_sesion}' 2>/dev/null | awk -v s="$sid" '$2 == s {print $1; exit}' | grep . && return 0
  tmux list-panes -a -F '#{pane_id} #{pane_pid} #{pane_current_command}' 2>/dev/null | while read -r id pid cmd; do
    printf '%s\n' "$cmd" | grep -Eq "$es_claude" || continue
    # el proceso del panel y sus hijos (normalmente Claude es hijo de la shell)
    procs=$( { echo "$pid"; pgrep -P "$pid" 2>/dev/null; } | paste -sd, -)
    ps -o args= -p "$procs" 2>/dev/null | grep -qF -- "$sid" && { echo "$id"; return 0; }
  done | grep . && return 0
  [ -n "$cwd" ] || return 0
  c=$(tmux list-panes -a -F '#{pane_id}	#{pane_current_command}	#{pane_current_path}' 2>/dev/null \
      | awk -F'\t' -v d="$cwd" -v re="$es_claude" '$3 == d && $2 ~ re {print $1}')
  [ "$(printf '%s\n' "$c" | grep -c .)" = 1 ] && printf '%s\n' "$c"
  return 0
}
pane=${TMUX_PANE:-$(buscar_panel)}
[ -n "$pane" ] || exit 0
win=$(tmux display-message -p -t "$pane" '#{window_id}' 2>/dev/null) || exit 0

# el id de la sesión se anota en el panel: el panel lateral (bht) sabe así qué
# sesión corre en cada pestaña
case "$est" in
  fin) tmux set-option -p -u -t "$pane" @claude_sesion 2>/dev/null ;;
  *) [ -n "$sid" ] && tmux set-option -p -t "$pane" @claude_sesion "$sid" ;;
esac
# al empezar (o reanudar) una sesión, sin estado anterior
if [ "$est" = inicio ]; then
  tmux set-option -p -u -t "$pane" @agente 2>/dev/null
  tmux set-option -p -u -t "$pane" @agente_t 2>/dev/null
  recalc "$win"
  exit 0
fi
msg=''
if [ "$est" = espera ]; then
  # el aviso de "lleva un rato esperando" no cuenta: ya está marcado como listo
  datos=$(printf '%s' "$entrada" | jq -r '(.notification_type // "") + "|" + (.message // "")' 2>/dev/null)
  case "$datos" in idle_prompt*|*"waiting for your input"*) exit 0 ;; esac
  msg=${datos#*|}
fi
previo=$(tmux display-message -p -t "$pane" '#{@agente}')
[ "$previo" = "$est" ] && exit 0

# ¿está el usuario mirando esta pestaña ahora mismo?
mirando=no
tmux list-clients -F '#{client_flags} #{window_id}' 2>/dev/null | grep -q "focused.* $win\$" && mirando=si

case "$est" in
  fin) tmux set-option -p -u -t "$pane" @agente 2>/dev/null
       tmux set-option -p -u -t "$pane" @agente_t 2>/dev/null ;;
  *) tmux set-option -p -t "$pane" @agente "$est"
     tmux set-option -p -t "$pane" @agente_t "$(date +%s)" ;;
esac
recalc "$win"

# aviso de escritorio, solo si no estás mirando la pestaña
avisar() {   # avisar <título> [texto]
  if command -v notify-send >/dev/null; then
    notify-send -a 'Claude Code' -i utilities-terminal "$1" "${2:-}"
  elif command -v osascript >/dev/null; then   # macOS
    osascript -e 'on run argv' -e 'display notification (item 2 of argv) with title (item 1 of argv)' \
      -e 'end run' "$1" "${2:-}" >/dev/null 2>&1
  fi
}
if [ "$mirando" = no ] && [ -z "$AGENTE_SIN_NOTIF" ]; then
  donde=$(tmux display-message -p -t "$pane" '#{window_index} · #{b:pane_current_path}')
  case "$est" in
    espera) avisar "Claude te necesita (pestaña $donde)" "${msg:-Está esperando tu respuesta}" ;;
    listo)  avisar "Claude terminó (pestaña $donde)" ;;
  esac
fi
exit 0
