#!/bin/sh
# Compila tmux 3.8 con el parche de bht (el título de cada panel empieza en el
# borde del panel, no 2 celdas a la derecha). No necesita sudo ni toca el tmux
# que estés usando.
#
#   compilar-tmux.sh [carpeta]     el resultado queda en <carpeta>/bin/tmux
#                                  (por defecto ~/.local/opt/tmux-3.8-tnt)
#
# libevent y ncurses (y utf8proc en macOS) se compilan como librerías estáticas
# dentro del binario: el tmux resultante funciona en otra máquina del mismo
# sistema sin instalar nada. Así se compilan también los binarios de las
# versiones publicadas (.github/workflows/publicar.yml).
#
# Requiere un compilador de C y make: en Ubuntu, build-essential; en macOS, las
# herramientas de Xcode (xcode-select --install).
set -eu
DIR=$(cd "$(dirname "$0")" && pwd)
OUT=${1:-$HOME/.local/opt/tmux-3.8-tnt}
SRC=${BHT_SRC:-$HOME/.local/src/tnt-tmux}
D=$SRC/deps                     # librerías estáticas, solo para compilar
mkdir -p "$SRC"
cd "$SRC"

suma() { if command -v sha256sum >/dev/null; then sha256sum -c - >/dev/null; else shasum -a 256 -c - >/dev/null; fi; }
cpus() { nproc 2>/dev/null || sysctl -n hw.ncpu; }
bajar() {   # siempre en $SRC, que es donde abrir() los busca
  (cd "$SRC"
   [ -f "$2" ] || curl -sSfL -o "$2" "$1"
   echo "$3  $2" | suma) || { echo "suma SHA-256 incorrecta o descarga fallida: $2" >&2; exit 1; }
}
# descomprime de nuevo y entra en la carpeta
abrir() {
  cd "$SRC"
  rm -rf "$1"
  tar xzf "$1.tar.gz"
  cd "$1"
}
paso() { printf '==> %s\n' "$*"; }

bajar https://github.com/libevent/libevent/releases/download/release-2.1.12-stable/libevent-2.1.12-stable.tar.gz libevent-2.1.12-stable.tar.gz 92e6de1be9ec176428fd2367677e61ceffc2ee1cb119035037a27d346b0403bb
bajar https://ftp.gnu.org/gnu/ncurses/ncurses-6.5.tar.gz ncurses-6.5.tar.gz 136d91bc269a9a5785e5f9e980bc76ab57428f604ce3e5a5a90cebc767971cc6
bajar https://github.com/tmux/tmux/releases/download/3.8/tmux-3.8.tar.gz tmux-3.8.tar.gz e79c699c7e949dccd0a4a125e17b8d1261e311b16979dbc8eb34542f3966d82e

paso "libevent"
abrir libevent-2.1.12-stable
./configure --prefix="$D" --disable-shared --disable-openssl --disable-samples --disable-libevent-regress >/dev/null
make -j"$(cpus)" >/dev/null
make install >/dev/null

paso "ncurses"
abrir ncurses-6.5
# --disable-db-install: no escribe la base de datos terminfo (tmux usa la del
# sistema). Escribirla fallaba en macOS y además no hace falta.
./configure --prefix="$D" --without-shared --without-debug --without-ada --without-cxx --without-cxx-binding \
  --without-manpages --without-progs --without-tests --enable-widec --enable-pc-files=no --disable-db-install \
  --with-default-terminfo-dir=/usr/share/terminfo \
  --with-terminfo-dirs=/etc/terminfo:/lib/terminfo:/usr/share/terminfo:/usr/lib/terminfo >/dev/null
make -j"$(cpus)" >/dev/null
make install >/dev/null

CPPFLAGS="-I$D/include -I$D/include/ncursesw"
LDFLAGS="-L$D/lib"
LIBNCURSES_CFLAGS="-I$D/include/ncursesw"
LIBNCURSES_LIBS="-L$D/lib -lncursesw"
# tmux busca primero "tinfo": si el sistema tiene las cabeceras de ncurses, se
# enlazaría con su libtinfo. Así usa también la ncurses estática.
LIBTINFO_CFLAGS=$LIBNCURSES_CFLAGS
LIBTINFO_LIBS=$LIBNCURSES_LIBS
LIBEVENT_CFLAGS="-I$D/include"
LIBEVENT_LIBS="-L$D/lib -levent_core"
EXTRA=
if [ "$(uname -s)" = Darwin ]; then
  # en macOS tmux pide utf8proc (anchos de emoji y caracteres especiales) y
  # decidir sobre jemalloc: sin jemalloc el binario no depende de nada más
  bajar https://github.com/JuliaStrings/utf8proc/archive/refs/tags/v2.10.0.tar.gz utf8proc-2.10.0.tar.gz 6f4f1b639daa6dca9f80bc5db1233e9cbaa31a67790887106160b33ef743f136
  paso "utf8proc"
  abrir utf8proc-2.10.0
  make -j"$(cpus)" libutf8proc.a >/dev/null
  mkdir -p "$D/include" "$D/lib"
  cp utf8proc.h "$D/include/"
  cp libutf8proc.a "$D/lib/"
  export LIBUTF8PROC_CFLAGS="-I$D/include" LIBUTF8PROC_LIBS="$D/lib/libutf8proc.a"
  EXTRA="--enable-utf8proc --disable-jemalloc"
fi
export CPPFLAGS LDFLAGS LIBNCURSES_CFLAGS LIBNCURSES_LIBS LIBTINFO_CFLAGS LIBTINFO_LIBS LIBEVENT_CFLAGS LIBEVENT_LIBS

paso "tmux 3.8 con el parche"
abrir tmux-3.8
patch -p1 < "$DIR/tmux-3.8-titulo-de-panel.patch" >/dev/null
touch cmd-parse.c   # ya viene generado: así no hace falta yacc
YACC=true ./configure --prefix="$OUT" $EXTRA >/dev/null
make -j"$(cpus)" >/dev/null
make install >/dev/null
"$OUT/bin/tmux" -V
echo "Listo: $OUT/bin/tmux"
