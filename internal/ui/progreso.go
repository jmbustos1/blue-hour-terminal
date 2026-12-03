package ui

import (
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/jmbustos1/blue-hour-terminal/internal/progreso"
	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
)

// Vista de progreso (Alt+p): todos los Claude Code en marcha, también los que
// lanza un orquestador sin panel (claude -p), agrupados por la ejecución que
// los lanzó. Se abre en una ventana emergente que cubre todo el terminal.

type progresoMsg []progreso.Grupo

type vistaProgreso struct {
	cliente string
	monitor *progreso.Monitor
	grupos  []progreso.Grupo
	leido   bool
	leyendo bool

	cursor int // índice en agentes()
	desde  int // primera fila visible
	ancho  int
	alto   int
}

// Progreso abre la vista. cliente es el cliente de tmux que la abrió (para ir
// al panel de un agente).
func Progreso(cliente string) error {
	sincronizarTema(false)
	home, _ := os.UserHomeDir()
	v := &vistaProgreso{cliente: cliente, monitor: progreso.NuevoMonitor(home)}
	_, err := tea.NewProgram(v, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}

// ProgresoTexto escribe la lista una vez, sin interfaz (diagnóstico).
func ProgresoTexto() {
	home, _ := os.UserHomeDir()
	for _, g := range progreso.NuevoMonitor(home).Leer(panelesTmux()) {
		fmt.Printf("%s (%d)\n", g.Titulo, len(g.Agentes))
		for _, a := range g.Agentes {
			tot, hechas := a.Tareas()
			tareas := ""
			if tot > 0 {
				tareas = fmt.Sprintf(" · tareas %d/%d", hechas, tot)
			}
			fmt.Printf("  %s %-40s %s · %s · %d pasos%s · %s\n", icono(a.Estado), runewidth.Truncate(a.Nombre, 40, "…"),
				a.Perfil, cuanto(a), a.Pasos, tareas, runewidth.Truncate(a.Accion, 50, "…"))
		}
	}
}

func panelesTmux() []progreso.Panel {
	var ps []progreso.Panel
	for _, p := range tmux.Todos() {
		ps = append(ps, progreso.Panel{ID: p.ID, Sesion: p.Sesion, Agente: p.Agente})
	}
	return ps
}

func (v *vistaProgreso) leer() tea.Cmd {
	v.leyendo = true
	return func() tea.Msg { return progresoMsg(v.monitor.Leer(panelesTmux())) }
}

func (v *vistaProgreso) Init() tea.Cmd { return v.leer() }

func (v *vistaProgreso) agentes() []*progreso.Agente {
	var as []*progreso.Agente
	for _, g := range v.grupos {
		as = append(as, g.Agentes...)
	}
	return as
}

func (v *vistaProgreso) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		v.ancho, v.alto = msg.Width, msg.Height
	case progresoMsg:
		v.grupos, v.leido, v.leyendo = msg, true, false
		if n := len(v.agentes()); v.cursor >= n {
			v.cursor = n - 1
		}
		if v.cursor < 0 {
			v.cursor = 0
		}
		return v, tea.Tick(time.Second, func(time.Time) tea.Msg { return tickMsg(time.Now()) })
	case tickMsg:
		if !v.leyendo {
			return v, v.leer()
		}
	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "q", "ctrl+c", "alt+p":
			return v, tea.Quit
		case "up", "k":
			if v.cursor > 0 {
				v.cursor--
			}
		case "down", "j":
			if v.cursor < len(v.agentes())-1 {
				v.cursor++
			}
		case "enter":
			if as := v.agentes(); v.cursor < len(as) && as[v.cursor].Panel != "" {
				tmux.IrAlPanel(v.cliente, as[v.cursor].Panel)
				return v, tea.Quit
			}
		}
	case tea.MouseMsg:
		switch {
		case msg.Button == tea.MouseButtonWheelUp && v.desde > 0:
			v.desde--
		case msg.Button == tea.MouseButtonWheelDown:
			v.desde++
		case msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft:
			if i := v.agenteEnFila(msg.Y - 2 + v.desde); i >= 0 {
				if i == v.cursor { // segundo clic: ir al panel
					if a := v.agentes()[i]; a.Panel != "" {
						tmux.IrAlPanel(v.cliente, a.Panel)
						return v, tea.Quit
					}
				}
				v.cursor = i
			}
		}
	}
	return v, nil
}

func icono(estado string) string {
	switch estado {
	case "espera":
		return "◆"
	case "listo":
		return "●"
	case "trabajando":
		return "◐"
	case "terminado":
		return "✓"
	}
	return "○"
}

func colorEstado(estado string) lipgloss.Color {
	switch estado {
	case "espera":
		return tema.Ambar
	case "listo":
		return tema.Verde
	case "trabajando":
		return tema.Azul
	}
	return tema.Comentario
}

// cuanto: cuánto lleva trabajando (desde el último mensaje que le escribieron,
// o desde que empezó si es claude -p), o hace cuánto hizo algo si está quieto.
func cuanto(a *progreso.Agente) string {
	if a.Estado == "trabajando" {
		desde := a.UltimoPrompt
		if a.PorLotes || desde.IsZero() {
			desde = a.Inicio
		}
		if !desde.IsZero() {
			return duracion(time.Since(desde))
		}
	}
	if a.Ultima.IsZero() {
		return ""
	}
	return hace(a.Ultima)
}

func duracion(d time.Duration) string {
	d = d.Round(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	if h > 0 {
		return fmt.Sprintf("%dh %02dm", h, m)
	}
	return fmt.Sprintf("%dm %02ds", m, s)
}

// filas: la lista dibujada como texto plano + a qué agente pertenece cada fila.
type filaP struct {
	agente int // -1 en títulos de grupo y separadores
	texto  string
}

func (v *vistaProgreso) filas() []filaP {
	var fs []filaP
	i := 0
	for gi, g := range v.grupos {
		if gi > 0 {
			fs = append(fs, filaP{-1, ""})
		}
		fs = append(fs, filaP{-1, "g" + g.Titulo + fmt.Sprintf("  (%d)", len(g.Agentes))})
		for range g.Agentes {
			fs = append(fs, filaP{i, "1"}, filaP{i, "2"})
			i++
		}
	}
	return fs
}

func (v *vistaProgreso) agenteEnFila(l int) int {
	fs := v.filas()
	if l < 0 || l >= len(fs) {
		return -1
	}
	return fs[l].agente
}

func (v *vistaProgreso) View() string {
	if v.ancho <= 0 || v.alto <= 0 {
		return ""
	}
	fondo := tema.Base
	pinta := func(t string, fg lipgloss.Color, negrita bool) string {
		return lipgloss.NewStyle().Foreground(fg).Background(fondo).Bold(negrita).Render(t)
	}
	linea := func(partes ...string) string { // rellena hasta el ancho
		s := strings.Join(partes, "")
		if w := lipgloss.Width(s); w < v.ancho {
			s += pinta(strings.Repeat(" ", v.ancho-w), tema.Texto, false)
		}
		return s
	}
	as := v.agentes()
	espera, trabajando := 0, 0
	for _, a := range as {
		switch a.Estado {
		case "espera", "listo":
			espera++
		case "trabajando":
			trabajando++
		}
	}
	cab := fmt.Sprintf(" Agentes · %d trabajando", trabajando)
	if espera > 0 {
		cab += fmt.Sprintf(" · %d te esperan", espera)
	}
	ayuda := teclas("↑↓ elegir · ↵ ir al panel · Alt+p o Esc cerrar ")
	hueco := v.ancho - runewidth.StringWidth(cab) - runewidth.StringWidth(ayuda)
	if hueco < 1 {
		hueco = 1
	}
	out := []string{
		linea(pinta(cab, tema.Azul, true), pinta(strings.Repeat(" ", hueco), tema.Texto, false), pinta(ayuda, tema.Comentario, false)),
		linea(pinta(strings.Repeat("─", v.ancho), tema.Borde, false)),
	}

	cuerpo := v.alto - len(out)
	fs := v.filas()
	if max := len(fs) - cuerpo; v.desde > max {
		v.desde = max
	}
	if v.desde < 0 {
		v.desde = 0
	}
	// que el elegido se vea
	for l, f := range fs {
		if f.agente == v.cursor {
			if l < v.desde {
				v.desde = l
			} else if l+1 >= v.desde+cuerpo {
				v.desde = l + 2 - cuerpo
			}
			break
		}
	}
	switch {
	case !v.leido:
		out = append(out, linea(pinta("  Buscando agentes…", tema.Comentario, false)))
	case len(as) == 0:
		out = append(out, linea(pinta("  No hay ningún Claude en marcha.", tema.Comentario, false)))
	}
	for l := v.desde; l < len(fs) && len(out) < v.alto; l++ {
		f := fs[l]
		switch {
		case f.agente < 0 && f.texto == "":
			out = append(out, linea())
		case f.agente < 0:
			out = append(out, linea(pinta(" "+f.texto[1:], tema.Morado, true)))
		default:
			out = append(out, v.filaAgente(as[f.agente], f.agente == v.cursor, f.texto == "1", pinta, linea))
		}
	}
	for len(out) < v.alto {
		out = append(out, linea())
	}
	return strings.Join(out, "\n")
}

func (v *vistaProgreso) filaAgente(a *progreso.Agente, elegido, primera bool,
	pinta func(string, lipgloss.Color, bool) string, linea func(...string) string) string {
	marca := "  "
	if elegido {
		marca = "▌ "
	}
	if primera {
		rama := a.Rama
		if rama == "HEAD" { // repo sin rama (commit suelto): no dice nada
			rama = ""
		}
		derecha := strings.Trim(strings.Join([]string{a.Etapa, rama, a.Perfil}, " · "), " ·")
		derecha = strings.ReplaceAll(derecha, " ·  · ", " · ")
		tiempo := cuanto(a)
		resto := v.ancho - 4 - runewidth.StringWidth(derecha) - runewidth.StringWidth(tiempo) - 6
		nombre := runewidth.Truncate(a.Nombre, max(resto, 10), "…")
		hueco := v.ancho - 4 - runewidth.StringWidth(nombre) - runewidth.StringWidth(derecha) - runewidth.StringWidth(tiempo) - 3
		if hueco < 1 {
			hueco = 1
		}
		fgNombre := tema.Texto
		if a.Estado == "terminado" {
			fgNombre = tema.Comentario
		}
		return linea(pinta(marca, tema.Azul, false), pinta(icono(a.Estado)+" ", colorEstado(a.Estado), false),
			pinta(nombre, fgNombre, elegido), pinta(strings.Repeat(" ", hueco), tema.Texto, false),
			pinta(derecha, tema.Tenue, false), pinta("   "+tiempo+" ", tema.Comentario, false))
	}
	var partes []string
	if tot, hechas := a.Tareas(); tot > 0 {
		const ancho = 12
		llenas := hechas * ancho / tot
		partes = append(partes, pinta(strings.Repeat("█", llenas), tema.Verde, false)+
			pinta(strings.Repeat("░", ancho-llenas), tema.Borde, false)+
			pinta(fmt.Sprintf(" %d/%d tareas", hechas, tot), tema.Tenue, false))
	}
	pasos := fmt.Sprintf("%d pasos", a.Pasos)
	if a.Pasos == 1 {
		pasos = "1 paso"
	}
	partes = append(partes, pinta(pasos, tema.Tenue, false))
	if a.Accion != "" {
		usado := 6 + 25 + runewidth.StringWidth(pasos)
		partes = append(partes, pinta(runewidth.Truncate(a.Accion, max(v.ancho-usado, 10), "…"), tema.Comentario, false))
	}
	sep := pinta("  ·  ", tema.Borde, false)
	return linea(pinta("     ", tema.Texto, false), strings.Join(partes, sep))
}
