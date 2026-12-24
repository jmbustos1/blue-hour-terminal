#!/usr/bin/python3
"""Ubuntu (GNOME sobre X11): pantalla completa con la barra lateral (dock) a mano.

Alterna la pantalla completa de la ventana activa. Al entrar, pone antes el dock
en modo ocultación, para que aparezca al empujar el cursor contra su borde; al
salir, lo deja fijo otra vez.

El orden importa: si el dock pasa a ocultación cuando la ventana ya está a
pantalla completa, no aparece. Por eso esto sustituye al F11 del terminal (se
asigna a F11 como atajo del sistema; ver README.md de esta carpeta) en vez de
reaccionar después.

Necesita python3-gi con Wnck (viene con Ubuntu) y que el dock tenga
autohide-in-fullscreen en true.
"""
import subprocess
import sys
import time

import gi

gi.require_version("Gtk", "3.0")
gi.require_version("Wnck", "3.0")
from gi.repository import Gtk, Wnck  # noqa: E402

ESQUEMA = "org.gnome.shell.extensions.dash-to-dock"
ESPERA = 0.4  # segundos: lo que tarda el dock en cambiar de modo


def dock_fijo(valor):
    subprocess.run(["gsettings", "set", ESQUEMA, "dock-fixed", "true" if valor else "false"], check=False)


def esperar(segundos):
    """Deja pasar el tiempo atendiendo los eventos: sin eso las órdenes no salen."""
    fin = time.time() + segundos
    while time.time() < fin:
        while Gtk.events_pending():
            Gtk.main_iteration()
        time.sleep(0.02)


def main():
    pantalla = Wnck.Screen.get_default()
    if pantalla is None:
        sys.exit("sin pantalla X11")
    pantalla.force_update()
    ventana = pantalla.get_active_window()
    if ventana is None:
        sys.exit(0)
    if ventana.is_fullscreen():
        ventana.set_fullscreen(False)
        esperar(ESPERA)
        dock_fijo(True)
    else:
        dock_fijo(False)
        esperar(ESPERA)
        ventana.set_fullscreen(True)
        esperar(0.2)


if __name__ == "__main__":
    main()
