package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/jmbustos1/blue-hour-terminal/internal/claude"
	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
	"github.com/muesli/termenv"
)

// modeloDePrueba: un panel lateral con n sesiones en "Historial completo".
func modeloDePrueba(n int) *modelo {
	m := &modelo{ancho: 44, alto: 60, hover: -1, ambito: ambitoTodas}
	for i := 0; i < n; i++ {
		m.items = append(m.items, item{s: claude.Sesion{
			ID: fmt.Sprint(i), Titulo: fmt.Sprintf("sesión número %d con un título largo", i),
			Dir: "/Users/x/Documents/proyecto", Rama: "main", Perfil: claude.Perfil{Nombre: "personal"},
			Modificada: time.Now().Add(-time.Duration(i) * time.Hour)}})
	}
	return m
}

// Lo que cuesta cada movimiento del ratón sobre el panel: saber qué fila hay
// bajo el ratón y dibujar la pantalla. Antes de dibujar solo las filas visibles,
// con 276 sesiones costaba ~10 ms (el panel se quedaba atrás con el ratón).
func BenchmarkMovimientoRaton276(b *testing.B) {
	lipgloss.SetColorProfile(termenv.TrueColor) // como en un terminal real
	m := modeloDePrueba(276)
	for i := 0; i < b.N; i++ {
		m.mapaLista()
		m.View()
	}
}

// listaVieja: la lista de antes, que dibujaba todas las filas (copiada de git).
func (m *modelo) listaVieja() ([]string, []int) {
	var lineas []string
	var mapa []int
	añadir := func(l string, i int) { lineas = append(lineas, l); mapa = append(mapa, i) }
	seccion := ""
	for i, it := range m.items {
		s := "HISTORIAL"
		if it.panel != nil {
			s = "EN CURSO"
		}
		if s != seccion {
			if seccion != "" {
				añadir(m.fila(tema.Fondo), -1)
			}
			añadir(m.fila(tema.Fondo, seg{"  " + s, tema.Comentario, true}), -1)
			seccion = s
		}
		fondo := tema.Fondo
		barra := seg{"  ", tema.Fondo, false}
		switch {
		case i == m.cursor && !m.enPestanas && m.enfocado:
			fondo = tema.FondoSel
			barra = seg{"▌ ", tema.Azul, false}
		case i == m.cursor && !m.enPestanas:
			fondo = tema.FondoHover // sin foco: la selección se ve apagada
			barra = seg{"▌ ", tema.Comentario, false}
		case i == m.hover:
			fondo = tema.FondoHover
		}
		marca, color := "○ ", tema.Comentario
		if it.panel != nil {
			switch it.panel.Agente {
			case "espera":
				marca, color = "● ", tema.Ambar
			case "listo":
				marca, color = "● ", tema.Verde
			case "trabajando":
				marca, color = "◐ ", tema.Azul
			default:
				marca, color = "● ", tema.Cian
			}
		}
		tit := tema.Texto
		if i == m.cursor && !m.enPestanas && m.enfocado {
			tit = tema.Azul
		}
		añadir(m.fila(fondo, barra, seg{marca, color, false}, seg{it.s.Titulo, tit, it.panel != nil}), i)
		añadir(m.fila(fondo, seg{strings.Repeat(" ", 4), tema.Tenue, false}, seg{m.detalle(it), tema.Tenue, false}), i)
	}
	return lineas, mapa
}

// Las filas visibles se dibujan igual que antes, y el mapa fila → sesión es el mismo.
func TestListaIgualQueAntes(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	m := modeloDePrueba(40)
	for i, estado := range []string{"espera", "listo", "trabajando", ""} {
		m.items[i].panel = &tmux.Panel{Agente: estado, Indice: fmt.Sprint(i + 1)}
	}
	// lo que hace filtrar: primero las abiertas (EN CURSO), luego el historial
	for _, c := range []struct {
		cursor, hover  int
		foco, pestanas bool
	}{
		{0, -1, true, false}, {5, 7, true, false}, {12, 3, false, false}, {2, 2, true, true},
	} {
		m.cursor, m.hover, m.enfocado, m.enPestanas = c.cursor, c.hover, c.foco, c.pestanas
		viejas, mapaViejo := m.listaVieja()
		fs := m.filas()
		if len(fs) != len(viejas) {
			t.Fatalf("%d filas, antes %d", len(fs), len(viejas))
		}
		mapa := m.mapaLista()
		for l := range fs {
			if got := m.pintar(fs[l]); got != viejas[l] {
				t.Fatalf("caso %+v, fila %d distinta:\n ahora %q\n antes %q", c, l, got, viejas[l])
			}
			if mapa[l] != mapaViejo[l] {
				t.Fatalf("mapa distinto en la fila %d", l)
			}
		}
	}
}
