#!/usr/bin/env bash
# Instala blue-hour-terminal (bht): el binario, la configuración de tmux, los
# plugins de tmux y los hooks de Claude Code.
#
#   ./install.sh                 instala (pregunta antes de empezar)
#   ./install.sh -y              instala sin preguntar
#   ./install.sh --sin-claude    sin tocar la configuración de Claude Code
#   ./install.sh --desinstalar   quita lo que instaló
#
# Hace copia de seguridad de cada archivo que modifica. Se puede repetir: lo
# que ya está instalado se actualiza, no se duplica.
set -euo pipefail

REPO=$(cd "$(dirname "$0")" && pwd)
BIN="$HOME/.local/bin/bht"
CONF="$HOME/.config/bht"
TMUXDIR="$CONF/tmux"
PLUGINS="$HOME/.tmux/plugins"
TMUXCONF="$HOME/.tmux.conf"
INI='# >>> blue-hour-terminal >>>'
FIN='# <<< blue-hour-terminal <<<'
TMUX_MIN=3.4
GO_MIN=1.21

modo=instalar; si=no; claude=si
for a in "$@"; do
  case "$a" in
    --desinstalar) modo=desinstalar ;;
    -y|--si) si=si ;;
    --sin-claude) claude=no ;;
    -h|--ayuda) sed -n '2,11p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "opción desconocida: $a (ver --ayuda)" >&2; exit 2 ;;
  esac
done

azul=$'\033[34m'; verde=$'\033[32m'; ambar=$'\033[33m'; rojo=$'\033[31m'; nada=$'\033[0m'
[ -t 1 ] || { azul=; verde=; ambar=; rojo=; nada=; }
paso()  { printf '%s==>%s %s\n' "$azul" "$nada" "$*"; }
bien()  { printf '  %s✓%s %s\n' "$verde" "$nada" "$*"; }
aviso() { printf '  %s!%s %s\n' "$ambar" "$nada" "$*"; }
falla() { printf '%s✗ %s%s\n' "$rojo" "$*" "$nada" >&2; exit 1; }
hay()   { command -v "$1" >/dev/null 2>&1; }
marca() { date +%Y%m%d-%H%M%S; }

# version_ok 3.5a 3.4 → verdadero si la primera es >= la segunda
version_ok() {
  awk -v a="$1" -v b="$2" 'BEGIN {
    gsub(/[^0-9.]/, "", a); split(a, x, "."); split(b, y, ".")
    for (i = 1; i <= 3; i++) { if (x[i] + 0 > y[i] + 0) exit 0; if (x[i] + 0 < y[i] + 0) exit 1 }
    exit 0 }'
}

confirmar() {
  [ "$si" = si ] && return 0
  printf '%s [s/N] ' "$1"; read -r r
  case "$r" in s|S|si|sí|y|Y) return 0 ;; esac
  echo "Cancelado."; exit 0
}

sistema=$(uname -s)

comprobar() {
  paso "Comprobando lo necesario"
  local faltan=0
  if hay tmux; then
    local v; v=$(tmux -V | awk '{print $2}')
    if version_ok "$v" "$TMUX_MIN"; then bien "tmux $v"
    else
      aviso "tmux $v: hace falta $TMUX_MIN o más."
      [ "$sistema" = Linux ] && aviso "  En Ubuntu 22.04 viene la 3.2: compila una nueva con parches/compilar-tmux.sh"
      faltan=1
    fi
  else
    aviso "falta tmux ($( [ "$sistema" = Darwin ] && echo 'brew install tmux' || echo 'apt install tmux, o parches/compilar-tmux.sh'))"; faltan=1
  fi
  if hay go; then
    local g; g=$(go env GOVERSION 2>/dev/null | sed 's/^go//')
    if version_ok "$g" "$GO_MIN"; then bien "Go $g (el proyecto descarga la versión que necesita)"
    else aviso "Go $g: hace falta $GO_MIN o más"; faltan=1; fi
  else
    aviso "falta Go ($( [ "$sistema" = Darwin ] && echo 'brew install go' || echo 'https://go.dev/dl'))"; faltan=1
  fi
  for c in git jq; do
    if hay "$c"; then bien "$c"
    else aviso "falta $c ($( [ "$sistema" = Darwin ] && echo "brew install $c" || echo "apt install $c"))"; faltan=1; fi
  done
  # opcionales
  if hay gh; then bien "gh (vista Git: pull requests)"
  else aviso "opcional: gh, para ver las pull requests en la vista Git (Alt+g)"; fi
  if [ "$sistema" = Linux ]; then
    hay xclip || aviso "opcional: xclip, para copiar al portapapeles al seleccionar con el ratón"
    hay notify-send || aviso "opcional: notify-send (libnotify-bin), para los avisos de escritorio"
  fi
  [ "$faltan" = 0 ] || falla "Instala lo que falta y vuelve a ejecutar ./install.sh"
}

instalar() {
  comprobar
  echo
  echo "Se va a instalar:"
  echo "  - el binario en $BIN"
  echo "  - la configuración de tmux y sus scripts en $TMUXDIR"
  echo "  - los plugins tpm, tmux-resurrect y tmux-continuum en $PLUGINS (si faltan)"
  echo "  - una línea en $TMUXCONF que carga la configuración (con copia de seguridad)"
  [ "$claude" = si ] && echo "  - los hooks de Claude Code en cada perfil (~/.claude, ~/.claude-*), con copia .bak-bht"
  echo
  confirmar "¿Continuar?"

  paso "Compilando bht"
  mkdir -p "$(dirname "$BIN")"
  (cd "$REPO" && GOTOOLCHAIN="${GOTOOLCHAIN:-auto}" go build -o "$BIN" ./cmd/bht)
  bien "$BIN"

  paso "Configuración de tmux"
  mkdir -p "$TMUXDIR"
  cp "$REPO"/tmux/*.sh "$TMUXDIR"/
  chmod 755 "$TMUXDIR"/*.sh
  cp "$REPO/tmux/bht.conf" "$TMUXDIR/bht.conf"
  bien "$TMUXDIR"

  paso "Plugins de tmux"
  local p
  for p in tpm tmux-resurrect tmux-continuum; do
    if [ -d "$PLUGINS/$p" ]; then bien "$p (ya estaba)"
    else
      git clone -q --depth 1 "https://github.com/tmux-plugins/$p" "$PLUGINS/$p"
      bien "$p"
    fi
  done

  paso "$TMUXCONF"
  if [ -f "$TMUXCONF" ] && grep -qF "$INI" "$TMUXCONF"; then
    bien "ya carga bht"
  else
    if [ -f "$TMUXCONF" ]; then
      local copia; copia="$TMUXCONF.bak-bht-$(marca)"
      cp "$TMUXCONF" "$copia"
      bien "copia de seguridad: $copia"
    fi
    {
      [ -s "$TMUXCONF" ] && echo
      echo "$INI"
      echo "# Configuración de tmux de bht (https://github.com/jmbustos1/blue-hour-terminal)."
      echo "# La quita ./install.sh --desinstalar."
      echo "source-file ~/.config/bht/tmux/bht.conf"
      echo "$FIN"
    } >> "$TMUXCONF"
    bien "añadida la línea que carga bht"
  fi

  if [ "$claude" = si ]; then
    paso "Hooks de Claude Code"
    "$BIN" hooks instalar
  fi

  paso "Listo"
  if [ -n "${TMUX:-}" ]; then
    tmux source-file "$TMUXCONF" && bien "configuración recargada en este tmux"
  else
    echo "  Abre tmux con:  tmux new-session -A -s trabajo"
  fi
  echo
  echo "  Alt+c sesiones de Claude · Alt+g Git · Alt+n barra de comandos · Alt+t pestaña nueva"
  echo "  Sin Alt: Ctrl+Espacio y la tecla (Ctrl+Espacio c = Alt+c)"
  echo "  Estilo con bordes finos:  bht estilo clasico   (volver: bht estilo bloques)"
  if [ "$sistema" = Darwin ]; then
    echo
    aviso "En macOS, para usar Alt+… directamente el terminal tiene que mandar Option como Alt."
    aviso "Con teclado en español, usa solo la Option izquierda (la derecha escribe @ # [ ] { } \\ |):"
    aviso "  Ghostty: macos-option-as-alt = left   ·   iTerm2: Left Option key → Esc+"
  fi
  [ "$claude" = si ] && aviso "Los Claude Code ya abiertos usan los hooks nuevos al reiniciarlos."
  return 0
}

desinstalar() {
  echo "Se va a quitar:"
  echo "  - los paneles de bht abiertos en tmux, el binario $BIN y $CONF"
  echo "  - la línea de bht en $TMUXCONF (con copia de seguridad)"
  [ "$claude" = si ] && echo "  - los hooks de bht en la configuración de Claude Code"
  echo "Los plugins de $PLUGINS se quedan (puedes usarlos sin bht)."
  echo
  confirmar "¿Continuar?"

  if [ "$claude" = si ] && [ -x "$BIN" ]; then
    paso "Hooks de Claude Code"
    "$BIN" hooks quitar
  fi

  if hay tmux && tmux list-sessions >/dev/null 2>&1; then
    paso "Paneles de bht en tmux"
    local p n=0
    for p in $(tmux list-panes -a -F '#{pane_id} #{@bht}' | awk 'NF == 2 {print $1}'); do
      tmux kill-pane -t "$p" 2>/dev/null && n=$((n + 1))
    done
    bien "$n cerrados"
  fi

  paso "$TMUXCONF"
  if [ -f "$TMUXCONF" ] && grep -qF "$INI" "$TMUXCONF"; then
    local copia; copia="$TMUXCONF.bak-bht-$(marca)"
    cp "$TMUXCONF" "$copia"
    # quita el bloque y la línea en blanco que la instalación puso antes de él
    awk -v ini="$INI" -v fin="$FIN" '
      $0 == ini { fuera = 1; blanco = 0; next }
      $0 == fin { fuera = 0; next }
      fuera     { next }
      $0 == ""  { if (blanco) print ""; blanco = 1; next }
                { if (blanco) print ""; blanco = 0; print }
      ' "$copia" > "$TMUXCONF"
    bien "quitada la línea de bht (copia: $copia)"
  else
    bien "no cargaba bht"
  fi

  paso "Archivos"
  rm -f "$BIN"; rm -rf "$CONF"
  bien "borrados $BIN y $CONF"

  paso "Listo"
  if [ -n "${TMUX:-}" ] || (hay tmux && tmux list-sessions >/dev/null 2>&1); then
    aviso "El tmux abierto conserva la configuración cargada hasta que lo cierres (tmux kill-server)."
  fi
}

"$modo"
