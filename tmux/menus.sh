#!/bin/sh
# Los menús del clic derecho de tmux se cierran al soltar el botón si no estás
# encima de una opción. Con -O se quedan abiertos hasta elegir o hacer clic fuera.
# Rehace los atajos de serie MouseDown3* añadiendo -O. Lo carga bht.conf.
f=$(mktemp) || exit 0
tmux list-keys -T root | grep -E '^bind-key +-T root +MouseDown3' |
  sed 's/display-menu -O /display-menu /g; s/display-menu /display-menu -O /g' > "$f"
[ -s "$f" ] && tmux source-file "$f"
rm -f "$f"
