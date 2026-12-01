package ui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
)

// tmux no avisa cuando el ratón sale de un panel: tras cada movimiento se
// programa una revisión, y el resaltado se apaga si el ratón lleva quieto
// (o fuera) más de esperaHover.
const esperaHover = 400 * time.Millisecond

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
