#!/bin/sh
# Mueve una pestaña a otra posición, como al arrastrarla en un navegador: las
# pestañas de en medio se corren un lugar. Lo llama el arrastre del ratón en la
# barra de pestañas (MouseDrag1Status en bht.conf).
# Uso: arrastrar.sh <sesión> <desde> <hasta>
s=$1; a=$2; d=$3
case "$a$d" in *[!0-9]*|'') exit 0 ;; esac
ultima=$(tmux list-windows -t "$s" -F '#{window_index}' | tail -n 1)
[ "$d" -gt "$ultima" ] && d=$ultima
[ "$a" -eq "$d" ] && exit 0
# intercambios de a uno con la vecina, en una sola llamada a tmux
set --
while [ "$a" -ne "$d" ]; do
  if [ "$a" -lt "$d" ]; then b=$((a + 1)); else b=$((a - 1)); fi
  set -- "$@" swap-window -d -s "$s:$a" -t "$s:$b" \;
  a=$b
done
tmux "$@" select-window -t "$s:$d"
