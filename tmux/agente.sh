#!/bin/sh
# Estado del agente (Claude Code) de cada panel, para pintarlo en la pestaña.
#   agente.sh trabajando|espera|listo|fin   lo llaman los hooks de Claude Code
#   agente.sh visto <window_id>             lo llama tmux al entrar en una pestaña
#   agente.sh recalcular <window_id>        tras mover paneles entre pestañas
# Guarda el estado en la opción @agente del panel y el resumen de la pestaña
# en @agente_w (espera > listo > trabajando). barra.sh los dibuja.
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
  visto)
    [ -n "$2" ] || exit 0
    tmux list-panes -t "$2" -F '#{pane_id} #{@agente}' 2>/dev/null | while read -r p e; do
      [ "$e" = listo ] && tmux set-option -p -u -t "$p" @agente
    done
    recalc "$2"; exit 0 ;;
esac

# A partir de aquí: llamado por un hook de Claude Code, dentro de un panel de tmux
[ -n "$TMUX_PANE" ] || exit 0
pane=$TMUX_PANE
win=$(tmux display-message -p -t "$pane" '#{window_id}' 2>/dev/null) || exit 0
# Claude pasa por stdin un JSON con el id de la sesión: se anota en el panel
# para que el panel lateral (bht) sepa qué sesión corre en cada pestaña
entrada=$(cat 2>/dev/null)
sid=$(printf '%s' "$entrada" | jq -r '.session_id // empty' 2>/dev/null)
if [ "$est" = fin ]; then tmux set-option -p -u -t "$pane" @claude_sesion 2>/dev/null
elif [ -n "$sid" ]; then tmux set-option -p -t "$pane" @claude_sesion "$sid"; fi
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
  fin) tmux set-option -p -u -t "$pane" @agente 2>/dev/null ;;
  listo)
    if [ "$mirando" = si ]; then tmux set-option -p -u -t "$pane" @agente 2>/dev/null
    else tmux set-option -p -t "$pane" @agente listo; fi ;;
  *) tmux set-option -p -t "$pane" @agente "$est" ;;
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
