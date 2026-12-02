#!/bin/sh
# Compila tmux 3.8 con el parche de bht (el título de cada panel empieza en el
# borde del panel, no 2 celdas a la derecha). No necesita sudo ni toca el tmux
# que estés usando: el resultado queda en ~/.local/opt/tmux-3.8-tnt.
#
#   Linux: compila también libevent y ncurses en ~/.local/opt/tmux-deps.
#          Requiere gcc y make.
#   macOS: usa libevent, ncurses y utf8proc de Homebrew
#          (brew install libevent ncurses utf8proc jemalloc; vienen con brew install tmux).
#          Requiere las herramientas de Xcode (xcode-select --install).
set -eu
DIR=$(cd "$(dirname "$0")" && pwd)
SRC=$HOME/.local/src/tnt-tmux; D=$HOME/.local/opt/tmux-deps; OUT=$HOME/.local/opt/tmux-3.8-tnt
mkdir -p "$SRC"
cd "$SRC"

suma() { if command -v sha256sum >/dev/null; then sha256sum -c -; else shasum -a 256 -c -; fi; }
cpus() { nproc 2>/dev/null || sysctl -n hw.ncpu; }
bajar() {
  [ -f "$2" ] || curl -sSfL -o "$2" "$1"
  echo "$3  $2" | suma
}
# descomprime de nuevo y entra en la carpeta
abrir() {
  cd "$SRC"
  rm -rf "$1"
  tar xzf "$1.tar.gz"
  cd "$1"
}

bajar https://github.com/tmux/tmux/releases/download/3.8/tmux-3.8.tar.gz tmux-3.8.tar.gz e79c699c7e949dccd0a4a125e17b8d1261e311b16979dbc8eb34542f3966d82e

if [ "$(uname -s)" = Darwin ]; then
  command -v brew >/dev/null || { echo "Falta Homebrew (https://brew.sh)" >&2; exit 1; }
  B=$(brew --prefix)
  for f in libevent ncurses utf8proc jemalloc; do
    [ -d "$B/opt/$f" ] || { echo "Falta $f: brew install $f" >&2; exit 1; }
  done
  export LIBEVENT_CFLAGS="-I$B/opt/libevent/include" LIBEVENT_LIBS="-L$B/opt/libevent/lib -levent_core"
  export LIBNCURSES_CFLAGS="-I$B/opt/ncurses/include/ncursesw -I$B/opt/ncurses/include" LIBNCURSES_LIBS="-L$B/opt/ncurses/lib -lncursesw"
  export LIBUTF8PROC_CFLAGS="-I$B/opt/utf8proc/include" LIBUTF8PROC_LIBS="-L$B/opt/utf8proc/lib -lutf8proc"
  export JEMALLOC_CFLAGS="-I$B/opt/jemalloc/include" JEMALLOC_LIBS="-L$B/opt/jemalloc/lib -ljemalloc"
  EXTRA="--enable-utf8proc --enable-jemalloc"   # como el tmux de Homebrew
else
  bajar https://github.com/libevent/libevent/releases/download/release-2.1.12-stable/libevent-2.1.12-stable.tar.gz libevent-2.1.12-stable.tar.gz 92e6de1be9ec176428fd2367677e61ceffc2ee1cb119035037a27d346b0403bb
  bajar https://ftp.gnu.org/gnu/ncurses/ncurses-6.5.tar.gz ncurses-6.5.tar.gz 136d91bc269a9a5785e5f9e980bc76ab57428f604ce3e5a5a90cebc767971cc6

  abrir libevent-2.1.12-stable
  ./configure --prefix="$D" --disable-shared --disable-openssl --disable-samples --disable-libevent-regress
  make -j"$(cpus)"
  make install

  abrir ncurses-6.5
  # --disable-db-install: no escribe la base de datos terminfo; tmux usa la del sistema
  ./configure --prefix="$D" --without-shared --without-debug --without-ada --without-cxx --without-cxx-binding \
    --without-manpages --without-progs --without-tests --enable-widec --enable-pc-files=no --disable-db-install \
    --with-default-terminfo-dir=/usr/share/terminfo --with-terminfo-dirs=/etc/terminfo:/lib/terminfo:/usr/share/terminfo
  make -j"$(cpus)"
  make install

  export CPPFLAGS="-I$D/include -I$D/include/ncursesw" LDFLAGS="-L$D/lib"
  export LIBNCURSES_CFLAGS="-I$D/include/ncursesw" LIBNCURSES_LIBS="-L$D/lib -lncursesw"
  export LIBEVENT_CFLAGS="-I$D/include" LIBEVENT_LIBS="-L$D/lib -levent_core"
  EXTRA=
fi

abrir tmux-3.8
patch -p1 < "$DIR/tmux-3.8-titulo-de-panel.patch"
touch cmd-parse.c   # ya viene generado: así no hace falta yacc
YACC=true ./configure --prefix="$OUT" $EXTRA
make -j"$(cpus)"
make install
"$OUT/bin/tmux" -V
echo "Listo: $OUT/bin/tmux"
echo "Para usarlo, ese tmux tiene que ir antes en el PATH que el del sistema, y hay que reiniciar el servidor de tmux."
