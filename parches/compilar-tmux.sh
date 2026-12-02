#!/bin/sh
# Compila tmux 3.8 con el parche de tnt (el título de cada panel empieza en el
# borde del panel, no 2 celdas a la derecha) sin sudo: libevent y ncurses se
# compilan en ~/.local/opt/tmux-deps y tmux queda en ~/.local/opt/tmux-3.8-tnt.
# Requiere gcc y make. No toca el tmux que estés usando.
set -e
DIR=$(cd "$(dirname "$0")" && pwd)
SRC=$HOME/.local/src/tnt-tmux; D=$HOME/.local/opt/tmux-deps; OUT=$HOME/.local/opt/tmux-3.8-tnt
mkdir -p "$SRC" && cd "$SRC"
# sha256sum (Linux) o shasum (macOS); nproc (Linux) o sysctl (macOS)
suma() { if command -v sha256sum >/dev/null; then sha256sum -c -; else shasum -a 256 -c -; fi; }
nproc() { command nproc 2>/dev/null || sysctl -n hw.ncpu; }
bajar() { [ -f "$2" ] || curl -sSfL -o "$2" "$1"; echo "$3  $2" | suma; }
bajar https://github.com/libevent/libevent/releases/download/release-2.1.12-stable/libevent-2.1.12-stable.tar.gz libevent-2.1.12-stable.tar.gz 92e6de1be9ec176428fd2367677e61ceffc2ee1cb119035037a27d346b0403bb
bajar https://ftp.gnu.org/gnu/ncurses/ncurses-6.5.tar.gz ncurses-6.5.tar.gz 136d91bc269a9a5785e5f9e980bc76ab57428f604ce3e5a5a90cebc767971cc6
bajar https://github.com/tmux/tmux/releases/download/3.8/tmux-3.8.tar.gz tmux-3.8.tar.gz e79c699c7e949dccd0a4a125e17b8d1261e311b16979dbc8eb34542f3966d82e
rm -rf libevent-2.1.12-stable && tar xzf libevent-2.1.12-stable.tar.gz && cd libevent-2.1.12-stable
./configure --prefix="$D" --disable-shared --disable-openssl --disable-samples --disable-libevent-regress && make -j"$(nproc)" && make install && cd ..
rm -rf ncurses-6.5 && tar xzf ncurses-6.5.tar.gz && cd ncurses-6.5
./configure --prefix="$D" --without-shared --without-debug --without-ada --without-cxx --without-cxx-binding --without-manpages --without-progs --without-tests --enable-widec --enable-pc-files=no \
  --with-default-terminfo-dir=/usr/share/terminfo --with-terminfo-dirs=/etc/terminfo:/lib/terminfo:/usr/share/terminfo && make -j"$(nproc)" && make install && cd ..
rm -rf tmux-3.8 && tar xzf tmux-3.8.tar.gz && cd tmux-3.8
patch -p1 < "$DIR/tmux-3.8-titulo-de-panel.patch"
touch cmd-parse.c   # ya viene generado: así no hace falta yacc
YACC=true CPPFLAGS="-I$D/include -I$D/include/ncursesw" LDFLAGS="-L$D/lib" \
  LIBNCURSES_CFLAGS="-I$D/include/ncursesw" LIBNCURSES_LIBS="-L$D/lib -lncursesw" LIBEVENT_CFLAGS="-I$D/include" LIBEVENT_LIBS="-L$D/lib -levent_core" \
  ./configure --prefix="$OUT" && make -j"$(nproc)" && make install
"$OUT/bin/tmux" -V
echo "Listo: $OUT/bin/tmux. Para usarlo: ln -sf $OUT/bin/tmux ~/.local/bin/tmux y reiniciar el servidor de tmux."
