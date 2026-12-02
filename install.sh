#!/usr/bin/env bash
# Instala blue-hour-terminal (bht) en macOS y Linux: el binario, tmux 3.8 con el
# parche de bht, la configuración de tmux, los plugins y los hooks de Claude Code.
#
#   ./install.sh                 instala (pregunta antes de empezar)
#   ./install.sh -y              instala sin preguntar (agentes y scripts)
#   ./install.sh --sin-claude    sin tocar la configuración de Claude Code
#   ./install.sh --sin-parche    usa el tmux del sistema (3.4 o más)
#   ./install.sh --compilar      compila bht y tmux aquí en vez de descargarlos
#   ./install.sh --ghostty       macOS: instala también Ghostty (con brew)
#   ./install.sh --desinstalar   quita lo que instaló
#
# No usa sudo. Descarga los binarios de la versión publicada (VERSION) y
# comprueba su suma SHA-256. Hace copia de seguridad de cada archivo que
# modifica y se puede repetir: lo instalado se actualiza, no se duplica.
# Sale con 0 si todo fue bien, 1 si falta algo (dice qué hacer) y 2 si las
# opciones son incorrectas.
set -euo pipefail

REPO=$(cd "$(dirname "$0")" && pwd)
VERSION=$(cat "$REPO/VERSION")
BIN="$HOME/.local/bin/bht"
OPT="$HOME/.local/opt/tmux-3.8-tnt"          # tmux con el parche
CONF="$HOME/.config/bht"
TMUXDIR="$CONF/tmux"
PLUGINS="$HOME/.tmux/plugins"
TMUXCONF="$HOME/.tmux.conf"
INI='# >>> blue-hour-terminal >>>'
FIN='# <<< blue-hour-terminal <<<'
TMUX_MIN=3.4
GO_MIN=1.21
JQ_VERSION=1.7.1

modo=instalar; si=no; claude=si; parche=si; compilar=no; ghostty=no
for a in "$@"; do
  case "$a" in
    --desinstalar) modo=desinstalar ;;
    -y|--si) si=si ;;
    --sin-claude) claude=no ;;
    --sin-parche) parche=no ;;
    --compilar) compilar=si ;;
    --ghostty) ghostty=si ;;
    -h|--ayuda) sed -n '2,18p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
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
  if [ ! -t 0 ]; then
    echo "Sin terminal para preguntar: ejecuta ./install.sh -y para instalar sin preguntas." >&2
    exit 2
  fi
  printf '%s [s/N] ' "$1"; read -r r
  case "$r" in s|S|si|sí|y|Y) return 0 ;; esac
  echo "Cancelado."; exit 0
}

case "$(uname -s)" in
  Darwin) so=darwin ;;
  Linux) so=linux ;;
  *) falla "Sistema no soportado: $(uname -s) (bht funciona en macOS y Linux)" ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arq=amd64 ;;
  arm64|aarch64) arq=arm64 ;;
  *) arq=$(uname -m) ;;
esac
PLAT="$so-$arq"

# descargas de la versión publicada: del mismo repo de GitHub del que se clonó
origen=$(git -C "$REPO" remote get-url origin 2>/dev/null | sed -E 's#^(git@github.com:|https://github.com/)##; s#\.git$##') || true
case "$origen" in */*) ;; *) origen=jmbustos1/blue-hour-terminal ;; esac
DESCARGAS=${BHT_DESCARGAS:-https://github.com/$origen/releases/download/v$VERSION}

bajar() {   # bajar <url> <archivo>
  if hay curl; then curl -fsSL --retry 2 -o "$2" "$1"
  elif hay wget; then wget -q -O "$2" "$1"
  else return 1; fi
}
sha256() { if hay sha256sum; then sha256sum "$1" | awk '{print $1}'; else shasum -a 256 "$1" | awk '{print $1}'; fi; }

# poner <archivo> <destino>: cambia el archivo de una vez (mv), así no falla si
# el programa anterior está en marcha (tmux, bht)
poner() {
  mkdir -p "$(dirname "$2")"
  chmod 755 "$1"
  mv -f "$1" "$2.nuevo"
  mv -f "$2.nuevo" "$2"
}

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

# sumas de la versión publicada; vacío si no hay versión publicada o no se pudo bajar
sumas() {
  [ -f "$TMP/SHA256SUMS" ] || bajar "$DESCARGAS/SHA256SUMS" "$TMP/SHA256SUMS" 2>/dev/null || : > "$TMP/SHA256SUMS"
  cat "$TMP/SHA256SUMS"
}

# descargar <nombre> <destino>: baja un binario de la versión publicada y comprueba su suma
descargar() {
  local esperada
  esperada=$(sumas | awk -v n="$1" '$2 == n {print $1}')
  [ -n "$esperada" ] || return 1
  bajar "$DESCARGAS/$1" "$TMP/$1" || return 1
  [ "$(sha256 "$TMP/$1")" = "$esperada" ] || falla "la suma SHA-256 de $1 no coincide: descarga dañada o alterada"
  poner "$TMP/$1" "$2"
}

# ---------- comprobaciones ----------

tmux_usado() {   # el tmux que usará bht
  if [ "$parche" = si ]; then echo "$OPT/bin/tmux"; else command -v tmux || true; fi
}

comprobar() {
  paso "Comprobando lo necesario ($PLAT)"
  local faltan=0
  for c in git; do
    if hay "$c"; then bien "$c"
    else aviso "falta $c: $( [ $so = darwin ] && echo 'xcode-select --install' || echo 'sudo apt install git')"; faltan=1; fi
  done
  if hay curl || hay wget; then bien "$(hay curl && echo curl || echo wget)"
  else aviso "falta curl: $( [ $so = darwin ] && echo 'viene con macOS' || echo 'sudo apt install curl')"; faltan=1; fi

  if [ "$compilar" = si ] || [ -z "$(sumas | grep " bht-$PLAT\$" || true)" ]; then
    [ "$compilar" = si ] || aviso "no hay binarios publicados de la versión $VERSION para $PLAT: se compilan aquí"
    compilar=si
    if hay go && version_ok "$(go env GOVERSION 2>/dev/null | sed 's/^go//')" "$GO_MIN"; then bien "Go (para compilar bht)"
    else aviso "para compilar bht hace falta Go $GO_MIN o más: $( [ $so = darwin ] && echo 'brew install go' || echo 'https://go.dev/dl')"; faltan=1; fi
    if [ "$parche" = si ]; then
      if hay cc && hay make; then bien "compilador de C y make (para compilar tmux)"
      else aviso "para compilar tmux hace falta un compilador de C y make: $( [ $so = darwin ] && echo 'xcode-select --install' || echo 'sudo apt install build-essential')"; faltan=1; fi
    fi
  else
    bien "binarios publicados de la versión $VERSION para $PLAT"
  fi

  if [ "$parche" = no ]; then
    if hay tmux && version_ok "$(tmux -V | awk '{print $2}')" "$TMUX_MIN"; then bien "tmux $(tmux -V | awk '{print $2}') del sistema"
    else aviso "--sin-parche necesita tmux $TMUX_MIN o más en el sistema"; faltan=1; fi
  fi

  # opcionales
  hay jq && bien "jq" || bien "jq: se descarga a ~/.local/bin (lo usan los hooks de Claude Code)"
  if hay gh; then bien "gh (vista Git: pull requests)"
  else aviso "opcional: gh, para ver las pull requests en la vista Git ($( [ $so = darwin ] && echo 'brew install gh' || echo 'https://cli.github.com'))"; fi
  if [ $so = linux ]; then
    local opc=""
    hay xclip || opc="$opc xclip"
    hay notify-send || opc="$opc libnotify-bin"
    [ -z "$opc" ] || aviso "opcional, para copiar al portapapeles y los avisos de escritorio: sudo apt install$opc"
  fi
  [ "$faltan" = 0 ] || falla "Instala lo que falta y vuelve a ejecutar ./install.sh"
}

# ---------- PATH en la configuración de la shell ----------

archivo_shell() {
  case "$(basename "${SHELL:-}")" in
    zsh) echo "$HOME/.zshrc" ;;
    bash) [ $so = darwin ] && echo "$HOME/.bash_profile" || echo "$HOME/.bashrc" ;;
    *) echo "" ;;
  esac
}

# quitar_bloque <archivo>: quita el bloque de bht y la línea en blanco anterior
quitar_bloque() {
  awk -v ini="$INI" -v fin="$FIN" '
    $0 == ini { fuera = 1; blanco = 0; next }
    $0 == fin { fuera = 0; next }
    fuera     { next }
    $0 == ""  { if (blanco) print ""; blanco = 1; next }
              { if (blanco) print ""; blanco = 0; print }
    ' "$1"
}

poner_path() {
  local rc; rc=$(archivo_shell)
  local dirs='$HOME/.local/bin'
  [ "$parche" = si ] && dirs="\$HOME/.local/opt/tmux-3.8-tnt/bin:$dirs"
  if [ -z "$rc" ]; then
    aviso "shell ${SHELL:-desconocida}: añade tú al PATH $dirs"
    return
  fi
  local linea="export PATH=\"$dirs:\$PATH\""
  if [ -f "$rc" ] && grep -qF "$INI" "$rc"; then
    if grep -qxF "$linea" "$rc"; then bien "$rc ya pone bht en el PATH"; return; fi
    cp "$rc" "$rc.bak-bht-$(marca)"
    quitar_bloque "$rc.bak-bht-$(marca)" > "$rc"
  elif [ -f "$rc" ]; then
    cp "$rc" "$rc.bak-bht-$(marca)"
  fi
  {
    [ -s "$rc" ] && echo
    echo "$INI"
    echo "# bht y su tmux, antes que los del sistema. Lo quita ./install.sh --desinstalar."
    echo "$linea"
    echo "$FIN"
  } >> "$rc"
  bien "$rc: bht y su tmux en el PATH (copia de seguridad .bak-bht-*)"
}

# ---------- instalar ----------

instalar() {
  comprobar
  echo
  echo "Se va a instalar (sin sudo):"
  echo "  - bht $VERSION en $BIN"
  [ "$parche" = si ] && echo "  - tmux 3.8 con el parche de bht en $OPT"
  echo "  - la configuración de tmux y sus scripts en $TMUXDIR"
  echo "  - los plugins tpm, tmux-resurrect y tmux-continuum en $PLUGINS (si faltan)"
  echo "  - un bloque en $TMUXCONF que carga la configuración"
  [ -n "$(archivo_shell)" ] && echo "  - un bloque en $(archivo_shell) que pone bht y su tmux en el PATH"
  [ "$claude" = si ] && echo "  - los hooks de Claude Code en cada perfil (~/.claude, ~/.claude-*)"
  echo "  Cada archivo que se modifica queda con una copia de seguridad."
  echo
  confirmar "¿Continuar?"

  paso "bht"
  if [ "$compilar" = si ]; then
    (cd "$REPO" && GOTOOLCHAIN="${GOTOOLCHAIN:-auto}" go build -ldflags "-s -w -X main.version=$VERSION" -o "$TMP/bht" ./cmd/bht)
    poner "$TMP/bht" "$BIN"
    bien "compilado: $("$BIN" version)"
  else
    descargar "bht-$PLAT" "$BIN" || falla "no se pudo descargar bht-$PLAT de $DESCARGAS (prueba ./install.sh --compilar)"
    bien "descargado: $("$BIN" version)"
  fi

  if [ "$parche" = si ]; then
    paso "tmux con el parche"
    if [ "$compilar" = si ]; then
      echo "  compilando (2–4 minutos)…"
      BHT_SRC="$TMP/src" sh "$REPO/parches/compilar-tmux.sh" "$TMP/tmux" >"$TMP/tmux.log" 2>&1 \
        || { tail -20 "$TMP/tmux.log" >&2; falla "no se pudo compilar tmux"; }
      poner "$TMP/tmux/bin/tmux" "$OPT/bin/tmux"
    else
      descargar "tmux-$PLAT" "$OPT/bin/tmux" || falla "no se pudo descargar tmux-$PLAT (prueba ./install.sh --compilar o --sin-parche)"
    fi
    touch "$OPT/.instalado-por-bht"
    bien "$("$OPT/bin/tmux" -V) en $OPT/bin"
  fi

  if ! hay jq && [ ! -x "$HOME/.local/bin/jq" ]; then
    paso "jq"
    local nombre
    case "$PLAT" in darwin-*) nombre="jq-macos-$arq" ;; *) nombre="jq-linux-$arq" ;; esac
    local base="https://github.com/jqlang/jq/releases/download/jq-$JQ_VERSION"
    if bajar "$base/$nombre" "$TMP/jq" && bajar "$base/sha256sum.txt" "$TMP/jq.sums" \
       && [ "$(sha256 "$TMP/jq")" = "$(awk -v n="$nombre" '$2 == n {print $1}' "$TMP/jq.sums")" ]; then
      poner "$TMP/jq" "$HOME/.local/bin/jq"
      bien "jq $JQ_VERSION en ~/.local/bin"
    else
      aviso "no se pudo descargar jq: el estado del agente en las pestañas no funcionará hasta instalarlo"
    fi
  fi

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
    bien "añadido el bloque que carga bht"
  fi

  paso "PATH"
  poner_path

  if [ "$claude" = si ]; then
    paso "Hooks de Claude Code"
    "$BIN" hooks instalar
  fi

  if [ $so = darwin ]; then
    paso "Terminal"
    if [ "$ghostty" = si ] && [ ! -d /Applications/Ghostty.app ]; then
      if hay brew; then brew install --cask ghostty >/dev/null && bien "Ghostty instalado"
      else aviso "--ghostty necesita Homebrew (https://brew.sh)"; fi
    fi
    if [ -d /Applications/Ghostty.app ]; then
      if [ -e "$HOME/.config/ghostty/config" ]; then
        bien "Ghostty ya tiene configuración: no se toca (la de bht está en extras/ghostty/)"
      else
        mkdir -p "$HOME/.config/ghostty/themes"
        cp "$REPO/extras/ghostty/config" "$HOME/.config/ghostty/config"
        cp "$REPO/extras/ghostty/themes/aetern" "$HOME/.config/ghostty/themes/aetern"
        bien "Ghostty configurado: tema Aetern y Option izquierda como Alt"
      fi
    else
      aviso "recomendado: Ghostty (colores exactos y Option izquierda como Alt): ./install.sh --ghostty"
    fi
  fi

  paso "Listo"
  local t; t=$(tmux_usado)
  if [ -n "${TMUX:-}" ] || { [ -n "$t" ] && "$t" list-sessions >/dev/null 2>&1; }; then
    aviso "Ya hay un tmux abierto: para usar esta versión, ciérralo y ábrelo de nuevo"
    aviso "(tus pestañas se guardan y se restauran):"
    echo "    tmux run-shell ~/.tmux/plugins/tmux-resurrect/scripts/save.sh; tmux kill-server"
  fi
  echo "  En una ventana nueva del terminal (para que cargue el PATH):"
  echo "    tmux new-session -A -s trabajo"
  echo
  echo "  $( [ $so = darwin ] && echo '⌥c sesiones de Claude · ⌥g Git · ⌥n barra de comandos · ⌥t pestaña nueva' || echo 'Alt+c sesiones de Claude · Alt+g Git · Alt+n barra de comandos · Alt+t pestaña nueva')"
  echo "  En cualquier terminal: Ctrl+Espacio y la tecla (Ctrl+Espacio c = $( [ $so = darwin ] && echo '⌥c' || echo 'Alt+c'))"
  [ "$claude" = si ] && aviso "Los Claude Code ya abiertos usan los hooks nuevos al reiniciarlos."
  return 0
}

# ---------- desinstalar ----------

desinstalar() {
  echo "Se va a quitar:"
  echo "  - los paneles de bht abiertos en tmux, el binario $BIN y $CONF"
  [ -f "$OPT/.instalado-por-bht" ] && echo "  - el tmux con el parche de $OPT"
  echo "  - los bloques de bht en $TMUXCONF y en la configuración de la shell (con copia de seguridad)"
  [ "$claude" = si ] && echo "  - los hooks de bht en la configuración de Claude Code"
  echo "Se quedan los plugins de $PLUGINS, jq y la configuración de Ghostty."
  echo
  confirmar "¿Continuar?"

  if [ "$claude" = si ] && [ -x "$BIN" ]; then
    paso "Hooks de Claude Code"
    "$BIN" hooks quitar
  fi

  local t
  for t in "$OPT/bin/tmux" "$(command -v tmux || true)"; do
    [ -x "$t" ] && "$t" list-sessions >/dev/null 2>&1 || continue
    paso "Paneles de bht en tmux"
    local p n=0
    for p in $("$t" list-panes -a -F '#{pane_id} #{@bht}' | awk 'NF == 2 {print $1}'); do
      "$t" kill-pane -t "$p" 2>/dev/null && n=$((n + 1))
    done
    bien "$n cerrados"
    break
  done

  local f
  for f in "$TMUXCONF" "$HOME/.zshrc" "$HOME/.bashrc" "$HOME/.bash_profile"; do
    if [ -f "$f" ] && grep -qF "$INI" "$f"; then
      local copia; copia="$f.bak-bht-$(marca)"
      cp "$f" "$copia"
      quitar_bloque "$copia" > "$f"
      bien "quitado el bloque de bht de $f (copia: $copia)"
    fi
  done

  paso "Archivos"
  rm -f "$BIN"; rm -rf "$CONF"
  bien "borrados $BIN y $CONF"
  if [ -f "$OPT/.instalado-por-bht" ]; then
    rm -rf "$OPT"
    bien "borrado $OPT"
  fi

  paso "Listo"
  aviso "Un tmux abierto conserva la configuración de bht hasta que lo cierres (tmux kill-server)."
}

"$modo"
