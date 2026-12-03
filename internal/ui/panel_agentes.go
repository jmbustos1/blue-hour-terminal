package ui

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"

	"github.com/jmbustos1/blue-hour-terminal/internal/progreso"
	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
)

// Vista Agentes del panel lateral (Alt+p): todos los Claude Code en marcha,
// también los que lanza un orquestador sin panel (claude -p), agrupados por el
// programa que los lanzó. Ver internal/progreso.

const vistaAgentes = "agentes"

type agentesMsg []progreso.Grupo

type estadoAgentes struct {
	monitor *progreso.Monitor
	grupos  []progreso.Grupo
	leido   bool
	leyendo bool
	sel     int // agente elegido (índice en lista())
	desde   int // primera fila visible
}

func (a *estadoAgentes) lista() []*progreso.Agente {
	var as []*progreso.Agente
	for _, g := range a.grupos {
		as = append(as, g.Agentes...)
	}
	return as
}

// actualizarAgentes relee los agentes en segundo plano (solo con la vista abierta).
func (m *modelo) actualizarAgentes() tea.Cmd {
	a := &m.agentes
	if m.vista != vistaAgentes || a.leyendo {
		return nil
	}
	if a.monitor == nil {
		home, _ := os.UserHomeDir()
		a.monitor = progreso.NuevoMonitor(home)
	}
	a.leyendo = true
	mon := a.monitor
	return func() tea.Msg { return agentesMsg(mon.Leer(panelesTmux())) }
}

func (m *modelo) recibirAgentes(msg agentesMsg) {
	a := &m.agentes
	a.grupos, a.leido, a.leyendo = msg, true, false
	if n := len(a.lista()); a.sel >= n {
		a.sel = n - 1
	}
	if a.sel < 0 {
		a.sel = 0
	}
}

func (m *modelo) irAlAgente(i int) {
	as := m.agentes.lista()
	if i < 0 || i >= len(as) || as[i].Panel == "" {
		m.aviso = "ese Claude no corre en un panel"
		return
	}
	tmux.IrAlPanel(tmux.ClienteDe(m.ventana), as[i].Panel)
}

func (m *modelo) teclaAgentes(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	a := &m.agentes
	switch k.String() {
	case "q", "ctrl+c":
		tmux.Cerrar(m.yo)
		return m, tea.Quit
	case "esc":
		m.volver()
	case "up", "k":
		if a.sel > 0 {
			a.sel--
		}
	case "down", "j":
		if a.sel < len(a.lista())-1 {
			a.sel++
		}
	case "enter":
		m.irAlAgente(a.sel)
	case "tab":
		m.ponerVista(vistaSesiones)
	}
	return m, nil
}

// filas de la vista: título de grupo (-1), o dos filas por agente.
func (m *modelo) filasAgentes() []renglon {
	var fs []renglon
	i := 0
	for gi, g := range m.agentes.grupos {
		if gi > 0 {
			fs = append(fs, renglon{item: -1, tipo: 'b'})
		}
		fs = append(fs, renglon{item: -1, tipo: 's', seccion: fmt.Sprintf("%s  %d", strings.ToUpper(g.Titulo), len(g.Agentes))})
		for range g.Agentes {
			fs = append(fs, renglon{item: i, tipo: 't'}, renglon{item: i, tipo: 'd'})
			i++
		}
	}
	return fs
}

func (m *modelo) ratonAgentes(e tea.MouseMsg) (tea.Model, tea.Cmd) {
	a := &m.agentes
	fs := m.filasAgentes()
	l := e.Y - 2 + a.desde
	i := -1
	if l >= 0 && l < len(fs) {
		i = fs[l].item
	}
	switch {
	case e.Button == tea.MouseButtonWheelUp && a.desde > 0:
		a.desde--
	case e.Button == tea.MouseButtonWheelDown:
		a.desde++
	case e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft && i >= 0:
		if i == a.sel { // segundo clic: ir a su panel
			m.irAlAgente(i)
		}
		a.sel = i
	}
	return m, nil
}

// vistaAgentesCuerpo dibuja la vista debajo de la cabecera.
func (m *modelo) vistaAgentesCuerpo(out []string) string {
	a := &m.agentes
	out = append(out, m.fila(tema.Fondo, seg{strings.Repeat("─", m.ancho), tema.Borde, false}))
	cuerpo := m.alto - len(out) - 2
	fs := m.filasAgentes()
	// que el elegido se vea
	for l, f := range fs {
		if f.item == a.sel {
			if l < a.desde {
				a.desde = l
			} else if l+1 >= a.desde+cuerpo {
				a.desde = l + 2 - cuerpo
			}
			break
		}
	}
	if max := len(fs) - cuerpo; a.desde > max {
		a.desde = max
	}
	if a.desde < 0 {
		a.desde = 0
	}
	as := a.lista()
	switch {
	case !a.leido:
		out = append(out, m.fila(tema.Fondo, seg{"  Buscando agentes…", tema.Comentario, false}))
	case len(as) == 0:
		out = append(out, m.fila(tema.Fondo, seg{"  No hay ningún Claude en marcha", tema.Comentario, false}))
	}
	for l := a.desde; l < len(fs) && len(out) < m.alto-2; l++ {
		f := fs[l]
		switch f.tipo {
		case 'b':
			out = append(out, m.fila(tema.Fondo))
		case 's':
			out = append(out, m.fila(tema.Fondo, seg{" " + f.seccion, tema.Comentario, true}))
		default:
			out = append(out, m.filaAgente(as[f.item], f.item == a.sel, f.tipo == 't'))
		}
	}
	for len(out) < m.alto-2 {
		out = append(out, m.fila(tema.Fondo))
	}
	out = append(out, m.fila(tema.Fondo, seg{strings.Repeat("─", m.ancho), tema.Borde, false}))
	pie := " ↵ ir al panel  esc volver  q cerrar"
	if !m.enfocado {
		pie = teclas(" Alt+p o Alt+→ para entrar")
	}
	if m.aviso != "" {
		pie = " " + m.aviso
	}
	out = append(out, m.fila(tema.Fondo, seg{pie, tema.Comentario, false}))
	return strings.Join(out, "\n")
}

// filaAgente: 1.ª fila "▌◐ nombre      4m 12s"; 2.ª "  etapa · ███░ 3/5 · $ go test".
func (m *modelo) filaAgente(a *progreso.Agente, elegido, primera bool) string {
	fondo := tema.Fondo
	barra := seg{"  ", tema.Fondo, false}
	if elegido {
		fondo = tema.FondoHover
		barra = seg{"▌ ", tema.Comentario, false}
		if m.enfocado {
			fondo, barra = tema.FondoSel, seg{"▌ ", tema.Azul, false}
		}
	}
	if primera {
		tiempo := " " + cuanto(a) + " "
		nombre := runewidth.Truncate(a.Nombre, m.ancho-4-runewidth.StringWidth(tiempo), "…")
		hueco := m.ancho - 4 - runewidth.StringWidth(nombre) - runewidth.StringWidth(tiempo)
		if hueco < 0 {
			hueco = 0
		}
		fg := tema.Texto
		if a.Estado == "terminado" {
			fg = tema.Comentario
		}
		return m.fila(fondo, barra, seg{icono(a.Estado) + " ", colorEstado(a.Estado), false},
			seg{nombre, fg, elegido && m.enfocado}, seg{strings.Repeat(" ", hueco), fg, false},
			seg{tiempo, tema.Comentario, false})
	}
	var partes []string
	if a.Etapa != "" {
		partes = append(partes, a.Etapa)
	}
	if tot, hechas := a.Tareas(); tot > 0 {
		const ancho = 8
		llenas := hechas * ancho / tot
		partes = append(partes, strings.Repeat("█", llenas)+strings.Repeat("░", ancho-llenas)+fmt.Sprintf(" %d/%d", hechas, tot))
	} else if a.Pasos > 0 {
		partes = append(partes, fmt.Sprintf("%d pasos", a.Pasos))
	}
	if a.Accion != "" {
		partes = append(partes, a.Accion)
	}
	return m.fila(fondo, seg{"    ", tema.Tenue, false}, seg{strings.Join(partes, " · "), tema.Tenue, false})
}
