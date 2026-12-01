#!/bin/sh
# Cierra una pestaña como un terminal nativo: si solo hay un shell esperando,
# la cierra sin preguntar; si hay algo en marcha (claude, docker, vim, ssh...),
# pide confirmación.   uso: cerrar.sh <window_id> [cliente]
#   cerrar.sh panel <pane_id> [cliente]  lo mismo para un solo panel (botón × de su título)
if [ "$1" = panel ]; then
  p=$2; client=$3
  [ -n "$p" ] || exit 0
  busy=$(tmux display-message -p -t "$p" '#{pane_current_command}' 2>/dev/null)
  case "$busy" in
    bash|zsh|sh|dash|fish|bht|'') tmux kill-pane -t "$p" ;;
    *) if [ -n "$client" ]; then
         tmux confirm-before -t "$client" -p "'$busy' sigue en marcha. ¿Cerrar el panel? (y/n)" "kill-pane -t $p"
       else
         tmux confirm-before -p "'$busy' sigue en marcha. ¿Cerrar el panel? (y/n)" "kill-pane -t $p"
       fi ;;
  esac
  exit 0
fi
id=$1; client=$2
[ -n "$id" ] || exit 0
busy=$(tmux list-panes -t "$id" -F '#{pane_current_command}' 2>/dev/null | grep -v -x -E 'bash|zsh|sh|dash|fish|bht' | head -n 1)
if [ -z "$busy" ]; then
  tmux kill-window -t "$id"
elif [ -n "$client" ]; then
  tmux confirm-before -t "$client" -p "'$busy' sigue en marcha. ¿Cerrar la pestaña? (y/n)" "kill-window -t $id"
else
  tmux confirm-before -p "'$busy' sigue en marcha. ¿Cerrar la pestaña? (y/n)" "kill-window -t $id"
fi
exit 0
