# Ubuntu (GNOME): el terminal a pantalla completa

Ajustes del sistema para que tmux ocupe toda la pantalla en gnome-terminal, como en
macOS. No los pone el instalador: son del escritorio, no de bht. Probado en Ubuntu
22.04 con GNOME sobre X11 y gnome-terminal 3.44.

## Pantalla completa

`F11` (en un portátil, `Fn+F11`) con el terminal enfocado: es el atajo de pantalla
completa de gnome-terminal. Oculta la barra de título
(cerrar, minimizar, maximizar), la barra de menús del terminal y la barra superior de
Ubuntu. Otra vez `F11` para volver. La tecla la captura el terminal: tmux y los
programas de dentro no la ven.

El atajo está en:

```
gsettings get org.gnome.Terminal.Legacy.Keybindings:/org/gnome/terminal/legacy/keybindings/ full-screen
```

## La barra lateral (dock) al acercar el ratón, solo en pantalla completa

En pantalla completa la barra lateral de Ubuntu queda oculta. Para tenerla fija
normalmente y que en pantalla completa aparezca al empujar el cursor contra el borde
(y se esconda al alejarlo) hacen falta tres cosas.

1. Permitirlo en el dock:

   ```
   gsettings set org.gnome.shell.extensions.dash-to-dock autohide-in-fullscreen true
   ```

2. Ese ajuste solo actúa con el dock en modo ocultación (`dock-fixed false`), y "fijo"
   es un único interruptor para todo el escritorio. Además el orden importa: si el dock
   pasa a ocultación cuando la ventana ya está a pantalla completa, no aparece (por eso
   no sirve un programa que reaccione al entrar). `pantalla-completa.py`, en esta
   carpeta, alterna la pantalla completa de la ventana activa en el orden que funciona:
   al entrar, primero pone el dock en ocultación y después la pantalla completa; al
   salir, deja el dock fijo.

   ```
   install -m 755 extras/ubuntu/pantalla-completa.py ~/.local/bin/bht-pantalla-completa
   ```

   Usa el Python del sistema (`/usr/bin/python3`) con `python3-gi` y Wnck, que vienen
   con Ubuntu. Solo en X11.

3. Asignarlo a `F11` como atajo del sistema, que tiene prioridad sobre el F11 del
   terminal (Configuración → Teclado → Atajos personalizados, o por orden):

   ```
   R=/org/gnome/settings-daemon/plugins/media-keys/custom-keybindings/bht-pantalla-completa/
   K=org.gnome.settings-daemon.plugins.media-keys.custom-keybinding:$R
   gsettings set org.gnome.settings-daemon.plugins.media-keys custom-keybindings "['$R']"
   gsettings set $K name 'Pantalla completa con dock (bht)'
   gsettings set $K command "$HOME/.local/bin/bht-pantalla-completa"
   gsettings set $K binding 'F11'
   ```

   Si ya tienes otros atajos personalizados, añade `$R` a la lista en vez de
   reemplazarla. Al ser del sistema, `F11` hace lo mismo en cualquier ventana.

Para quitarlo: `gsettings reset org.gnome.settings-daemon.plugins.media-keys custom-keybindings`
(si era el único), borrar `~/.local/bin/bht-pantalla-completa`,
`gsettings set org.gnome.shell.extensions.dash-to-dock dock-fixed true` y, si quieres,
volver `autohide-in-fullscreen` a `false`.

### Por qué está en Python, y cómo sería en bash

El script tiene que pedirle al gestor de ventanas que ponga una ventana a pantalla
completa. Bash no puede hacerlo solo: necesita `wmctrl` o `xdotool`, que no vienen con
Ubuntu (`sudo apt install wmctrl`). `xprop`, que sí viene, lee el estado de una ventana
pero no lo cambia. En cambio, `/usr/bin/python3` con `python3-gi` y Wnck
(`gir1.2-wnck-3.0`) ya está en un Ubuntu de escritorio recién instalado: lo traen el
lector de pantalla (orca) y el informador de errores (apport). Por eso la versión en
Python no pide instalar nada.

Si algún día hace falta en bash (otra distribución, un escritorio sin esas bibliotecas,
o por tener todo en shell), el equivalente con `wmctrl` sería este. Está sin probar:

```sh
#!/bin/sh
# necesita: sudo apt install wmctrl
esquema=org.gnome.shell.extensions.dash-to-dock
id=$(xprop -root _NET_ACTIVE_WINDOW | awk '{print $NF}')
if xprop -id "$id" _NET_WM_STATE | grep -q _NET_WM_STATE_FULLSCREEN; then
  wmctrl -i -r "$id" -b remove,fullscreen
  sleep 0.4
  gsettings set "$esquema" dock-fixed true
else
  gsettings set "$esquema" dock-fixed false   # antes de entrar: el orden importa
  sleep 0.4
  wmctrl -i -r "$id" -b add,fullscreen
fi
```

Igual que la de Python, solo sirve en X11: en Wayland un programa no puede cambiar el
estado de las ventanas de otro.

## Otros

- **Maximizar sin pantalla completa:** `Super+↑` (Super es la tecla con el logo de
  Windows). Conserva la barra lateral y la superior, pero también la barra de título.
  `Super+↓` vuelve al tamaño anterior.
- **Quitar la barra de menús del terminal en modo ventana:** Preferencias → General →
  desmarcar "Mostrar la barra de menú en terminales nuevos". Por orden:

  ```
  gsettings set org.gnome.Terminal.Legacy.Settings default-show-menubar false
  ```

- **Abrir el terminal ya en pantalla completa:** `gnome-terminal --full-screen`.
