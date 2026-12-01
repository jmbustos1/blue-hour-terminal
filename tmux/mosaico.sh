#!/bin/sh
# Junta pestañas en una sola pantalla (mosaico) y las vuelve a separar.
#   mosaico.sh unir <window_id> <cliente>   trae esa pestaña a la pestaña actual
#   mosaico.sh separar <cliente>            cada panel de la pestaña actual vuelve a ser una pestaña
#   mosaico.sh sacar <cliente>              saca solo el panel activo a su propia pestaña
AG="$HOME/.config/bht/tmux/agente.sh"
BHT="$HOME/.local/bin/bht"
# paneles de una pestaña sin contar las piezas de bht (panel lateral y barra)
paneles() { tmux list-panes -t "$1" -F '#{pane_id} #{@bht}' | awk 'NF==1{print $1}'; }
actual() {
  w=''
  [ -n "$1" ] && w=$(tmux list-clients -F '#{client_name} #{window_id}' | awk -v c="$1" '$1==c{print $2; exit}')
  [ -n "$w" ] || w=$(tmux display-message -p '#{window_id}')
  printf '%s' "$w"
}
case "$1" in
  unir)
    src=$2; cur=$(actual "$3")
    [ -n "$src" ] && [ -n "$cur" ] && [ "$src" != "$cur" ] || exit 0
    for p in $(paneles "$src"); do
      ultimo=$(paneles "$cur" | tail -n 1)   # al final, para conservar el orden
      tmux join-pane -d -s "$p" -t "$ultimo" || { tmux display-message 'No cabe otro panel en esta pestaña'; break; }
      tmux select-layout -t "$cur" tiled
    done
    # marca la pestaña como mosaico: desde ahora se recoloca sola al cambiar el nº de paneles
    tmux set-option -w -t "$cur" @mosaico "$(tmux display-message -p -t "$cur" '#{window_panes}')"
    [ -x "$BHT" ] && "$BHT" acoplar "$cur"
    "$AG" recalcular "$cur" ;;
  separar)
    cur=$(actual "$2"); [ -n "$cur" ] || exit 0
    inv=''
    for p in $(paneles "$cur" | sed 1d); do inv="$p $inv"; done
    for p in $inv; do
      tmux break-pane -d -a -s "$p" -t "$cur"
      "$AG" recalcular "$(tmux display-message -p -t "$p" '#{window_id}')"
    done
    "$AG" recalcular "$cur" ;;
  sacar)
    cur=$(actual "$2"); [ -n "$cur" ] || exit 0
    [ "$(tmux display-message -p -t "$cur" '#{window_panes}')" -gt 1 ] || exit 0
    p=$(tmux display-message -p -t "$cur" '#{pane_id}')
    [ -n "$(tmux display-message -p -t "$p" '#{@bht}')" ] && exit 0   # las piezas de bht no se sacan
    tmux break-pane -a -s "$p" -t "$cur"
    "$AG" recalcular "$(tmux display-message -p -t "$p" '#{window_id}')"
    "$AG" recalcular "$cur" ;;
esac
exit 0
