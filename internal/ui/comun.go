package ui

import (
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
)

// tmux no avisa cuando el ratón sale de un panel (y no deja asociar órdenes al
// movimiento del ratón). Tras cada movimiento se programa una revisión: si el
// último movimiento fue en el borde del panel, el ratón probablemente salió y el
// resaltado se apaga pasado esperaHover; si fue dentro, se queda encendido
// aunque el ratón esté quieto.
const esperaHover = 400 * time.Millisecond

// enBorde dice si la celda x,y está en el borde de un panel de ancho×alto, por
// donde sale el ratón.
func enBorde(x, y, ancho, alto int) bool {
	return x <= 1 || y <= 0 || x >= ancho-2 || y >= alto-1
}

// teclas escribe un atajo con el nombre de tecla de cada sistema: en macOS la
// tecla Alt es Option (⌥).
func teclas(s string) string {
	if runtime.GOOS != "darwin" {
		return s
	}
	s = strings.ReplaceAll(s, "Alt+flechas", "⌥ flechas")
	return strings.ReplaceAll(s, "Alt+", "⌥")
}

type hoverMsg struct{}

func revisarHover() tea.Cmd {
	return tea.Tick(esperaHover, func(time.Time) tea.Msg { return hoverMsg{} })
}

// objetivoDe devuelve la pestaña de un panel de bht y el panel de trabajo al
// que sigue: el activo; si el foco está en una pieza de bht, el último que
// estuvo activo (tmux lo marca con pane_last); si no, el que ya seguía.
func objetivoDe(yo, previo string) (string, tmux.Panel, []tmux.Panel) {
	ventana := tmux.VentanaDe(yo)
	ps := tmux.PanelesVentana(ventana)
	var activo, ultimo, antes, primero *tmux.Panel
	for i := range ps {
		p := &ps[i]
		if p.ID == yo || p.DeBht() {
			continue
		}
		switch {
		case p.Activo:
			activo = p
		case p.Ultimo:
			ultimo = p
		}
		if p.ID == previo {
			antes = p
		}
		if primero == nil {
			primero = p
		}
	}
	for _, p := range []*tmux.Panel{activo, ultimo, antes, primero} {
		if p != nil {
			return ventana, *p, ps
		}
	}
	return ventana, tmux.Panel{}, ps
}

// sincronizarTema recarga los colores si cambió el tema o el estilo (las
// órdenes `bht tema` y `bht estilo` cambian la marca @bht_tema) y devuelve el
// estilo. La barra inferior usa siempre el fondo oscuro, también en bloques.
func sincronizarTema(barra bool) string {
	s, _ := tmux.Run("display-message", "-p", "#{@bht_estilo}\t#{@bht_tema}")
	estilo, clave, _ := strings.Cut(s, "\t")
	if barra {
		tema.Sincronizar(clave, "clasico")
	} else {
		tema.Sincronizar(clave, estilo)
	}
	return estilo
}
