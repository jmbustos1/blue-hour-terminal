// Package tema define la paleta Tokyo Night (variante Night).
package tema

import "github.com/charmbracelet/lipgloss"

// UsarEstilo ajusta los fondos del panel lateral al estilo de tmux: en
// "bloques" el panel es un bloque más, con el mismo fondo que los paneles.
func UsarEstilo(nombre string) {
	if nombre == "bloques" {
		Fondo, FondoHover = lipgloss.Color("#1f2335"), lipgloss.Color("#292e42")
	} else {
		Fondo, FondoHover = lipgloss.Color("#16161e"), lipgloss.Color("#1f2335")
	}
}

var (
	Fondo      = lipgloss.Color("#16161e") // fondo del panel lateral
	FondoSel   = lipgloss.Color("#283457") // elemento seleccionado
	FondoHover = lipgloss.Color("#1f2335") // elemento bajo el ratón
	Texto      = lipgloss.Color("#c0caf5")
	Comentario = lipgloss.Color("#565f89")
	Tenue      = lipgloss.Color("#737aa2")
	Borde      = lipgloss.Color("#3b4261")
	Azul       = lipgloss.Color("#7aa2f7")
	Verde      = lipgloss.Color("#9ece6a")
	Ambar      = lipgloss.Color("#e0af68")
	Morado     = lipgloss.Color("#bb9af7")
	Cian       = lipgloss.Color("#7dcfff")
	Rojo       = lipgloss.Color("#f7768e")
)
