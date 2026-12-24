package ui

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/jmbustos1/blue-hour-terminal/internal/git"
	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
)

// Vista Git del panel lateral (Alt+g): rama, cambios y PR de la carpeta del
// panel seleccionado, y los worktrees del repositorio con el agente que
// trabaja en cada uno.

const (
	vistaSesiones = "sesiones"
	vistaGit      = "git"
)

type gitMsg struct {
	dir  string
	info git.Info
}

type prMsg struct {
	repo string
	prs  map[string]git.PR
	err  error
}

// estadoGit guarda lo que la vista Git necesita entre refrescos.
type estadoGit struct {
	info     git.Info
	dir      string
	hora     time.Time
	leyendo  bool
	prs      map[string]git.PR
	prRepo   string
	prHora   time.Time
	prErr    error
	buscando bool
	sel      int
	mapa     []int // por línea del cuerpo, índice de la acción (-1 si no es clicable)
	acciones []accionGit
}

type accionGit struct {
	url string        // abrir una PR en el navegador
	wt  *git.Worktree // ir al worktree
}

func (m *modelo) leerVista() {
	if m.yo == "" {
		return
	}
	v, _ := tmux.Run("show-options", "-pqv", "-t", m.yo, "@bht_vista")
	if v != vistaGit && v != vistaAgentes && v != vistaNube {
		v = vistaSesiones
	}
	m.vista = v
}

func (m *modelo) ponerVista(v string) {
	m.vista = v
	if m.yo != "" {
		tmux.Run("set-option", "-p", "-t", m.yo, "@bht_vista", v)
	}
}

// actualizarGit pide releer el repositorio (cada 3 s o al cambiar de carpeta)
// y sus PR (cada minuto o al cambiar de repositorio).
func (m *modelo) actualizarGit(forzar bool) tea.Cmd {
	if m.vista != vistaGit {
		return nil
	}
	g := &m.git
	var cmds []tea.Cmd
	dir := m.objetivo.Dir
	if !g.leyendo && (forzar || dir != g.dir || time.Since(g.hora) > 3*time.Second) {
		g.leyendo = true
		cmds = append(cmds, func() tea.Msg { return gitMsg{dir, git.Leer(dir)} })
	}
	if c := m.pedirPRs(forzar); c != nil {
		cmds = append(cmds, c)
	}
	return tea.Batch(cmds...)
}

func (m *modelo) pedirPRs(forzar bool) tea.Cmd {
	g := &m.git
	if !g.info.EsRepo || g.buscando {
		return nil
	}
	repo := g.info.Raiz
	if len(g.info.Worktrees) > 0 {
		repo = g.info.Worktrees[0].Ruta
	}
	if !forzar && repo == g.prRepo && time.Since(g.prHora) < time.Minute {
		return nil
	}
	g.buscando = true
	ramas := []string{g.info.Rama}
	for _, w := range g.info.Worktrees {
		ramas = append(ramas, w.Rama)
	}
	return func() tea.Msg {
		prs, err := git.PRs(repo, ramas)
		return prMsg{repo, prs, err}
	}
}

func (m *modelo) recibirGit(msg tea.Msg) tea.Cmd {
	g := &m.git
	switch msg := msg.(type) {
	case gitMsg:
		g.info, g.dir, g.hora, g.leyendo = msg.info, msg.dir, time.Now(), false
		return m.pedirPRs(false)
	case prMsg:
		g.prs, g.prRepo, g.prHora, g.prErr, g.buscando = msg.prs, msg.repo, time.Now(), msg.err, false
	}
	return nil
}

func (m *modelo) teclaGit(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	g := &m.git
	switch k.String() {
	case "q", "ctrl+c":
		tmux.Cerrar(m.yo)
		return m, tea.Quit
	case "esc":
		m.volver()
	case "up", "k":
		if g.sel > 0 {
			g.sel--
		}
	case "down", "j":
		if g.sel < len(g.acciones)-1 {
			g.sel++
		}
	case "enter":
		m.ejecutarGit(g.sel)
	case "r":
		return m, m.actualizarGit(true)
	case "tab":
		m.ponerVista(vistaSesiones)
	}
	return m, nil
}

func (m *modelo) ratonGit(e tea.MouseMsg) (tea.Model, tea.Cmd) {
	g := &m.git
	i := -1
	if l := e.Y - 1; l >= 0 && l < len(g.mapa) {
		i = g.mapa[l]
	}
	switch {
	case e.Action == tea.MouseActionMotion:
		m.hover, m.movido, m.borde = i, time.Now(), enBorde(e.X, e.Y, m.ancho, m.alto)
		return m, revisarHover()
	case e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft && i >= 0:
		g.sel = i
		m.ejecutarGit(i)
	}
	return m, nil
}

func (m *modelo) ejecutarGit(i int) {
	g := &m.git
	if i < 0 || i >= len(g.acciones) {
		return
	}
	a := g.acciones[i]
	switch {
	case a.url != "":
		if exec.Command("xdg-open", a.url).Start() != nil {
			exec.Command("open", a.url).Start() // macOS
		}
	case a.wt != nil:
		if p := m.panelEn(a.wt.Ruta); p != nil {
			tmux.Run("select-window", "-t", p.Ventana)
			tmux.Run("select-pane", "-t", p.ID)
		} else {
			tmux.Run("new-window", "-a", "-t", m.ventana, "-c", a.wt.Ruta)
		}
	}
}

// worktreeDe devuelve el worktree que contiene la carpeta (el más específico:
// los que crea Claude Code suelen estar dentro del repositorio principal).
func worktreeDe(dir string, ws []git.Worktree) int {
	mejor, largo := -1, -1
	for i, w := range ws {
		if (dir == w.Ruta || strings.HasPrefix(dir, w.Ruta+"/")) && len(w.Ruta) > largo {
			mejor, largo = i, len(w.Ruta)
		}
	}
	return mejor
}

// panelEn devuelve un panel de trabajo abierto en ese worktree, si lo hay.
func (m *modelo) panelEn(ruta string) *tmux.Panel {
	ws := m.git.info.Worktrees
	for i := range m.todos {
		p := m.todos[i]
		if p.DeBht() {
			continue
		}
		if k := worktreeDe(p.Dir, ws); k >= 0 && ws[k].Ruta == ruta {
			return &p
		}
	}
	return nil
}

// agenteEn resume el estado de los Claude abiertos en un worktree
// (espera > listo > trabajando > abierto).
func (m *modelo) agenteEn(ruta string) (string, lipgloss.Color) {
	ws := m.git.info.Worktrees
	mejor := 0
	for _, p := range m.todos {
		if p.DeBht() || p.Comando != "claude" {
			continue
		}
		if k := worktreeDe(p.Dir, ws); k < 0 || ws[k].Ruta != ruta {
			continue
		}
		n := 1
		switch p.Agente {
		case "trabajando":
			n = 2
		case "listo":
			n = 3
		case "espera":
			n = 4
		}
		if n > mejor {
			mejor = n
		}
	}
	switch mejor {
	case 1:
		return "● ", tema.Cian
	case 2:
		return "◐ ", tema.Azul
	case 3:
		return "● ", tema.Verde
	case 4:
		return "◆ ", tema.Ambar
	}
	return "", tema.Comentario
}

func estadoPR(p git.PR) (string, lipgloss.Color) {
	switch {
	case p.Estado == "MERGED":
		return "fusionada", tema.Morado
	case p.Estado == "CLOSED":
		return "cerrada", tema.Rojo
	case p.Borrador:
		return "borrador", tema.Comentario
	}
	return "abierta", tema.Verde
}

// vistaGit dibuja el cuerpo de la vista Git debajo de la cabecera.
func (m *modelo) vistaGit(out []string) string {
	g := &m.git
	g.acciones, g.mapa = nil, nil
	var cuerpo []string
	pon := func(l string, accion int) { cuerpo = append(cuerpo, l); g.mapa = append(g.mapa, accion) }
	vacia := func() { pon(m.fila(tema.Fondo), -1) }
	titulo := func(t string) { pon(m.fila(tema.Fondo, seg{"  " + t, tema.Comentario, true}), -1) }
	// fila clicable: seleccionada o bajo el ratón, con fondo resaltado
	clic := func(i int, segs ...seg) string {
		fondo, barra := tema.Fondo, seg{"  ", tema.Fondo, false}
		switch {
		case i == g.sel && m.enfocado:
			fondo, barra = tema.FondoSel, seg{"▌ ", tema.Azul, false}
		case i == m.hover:
			fondo = tema.FondoHover
		}
		return m.fila(fondo, append([]seg{barra}, segs...)...)
	}

	i := g.info
	pon(m.fila(tema.Fondo, seg{" ↳ ", tema.Azul, false}, seg{m.corto(m.objetivo.Dir), tema.Comentario, false}), -1)
	pon(m.fila(tema.Fondo, seg{strings.Repeat("─", m.ancho), tema.Borde, false}), -1)
	switch {
	case g.dir == "" && g.leyendo:
		vacia()
		pon(m.fila(tema.Fondo, seg{"  Leyendo el repositorio…", tema.Comentario, false}), -1)
	case !i.EsRepo:
		vacia()
		pon(m.fila(tema.Fondo, seg{"  Esta carpeta no es un repositorio git", tema.Comentario, false}), -1)
	default:
		// rama y cambios
		pon(m.fila(tema.Fondo, seg{"  ⎇ ", tema.Morado, false}, seg{i.Rama, tema.Texto, true}), -1)
		var est []seg
		switch {
		case i.SinUpstream:
			est = append(est, seg{"sin rama remota", tema.Comentario, false})
		case i.Adelante == 0 && i.Atras == 0:
			est = append(est, seg{"al día con el remoto", tema.Comentario, false})
		default:
			est = append(est, seg{fmt.Sprintf("↑%d ↓%d", i.Adelante, i.Atras), tema.Cian, false})
		}
		if n := i.Preparados + i.Modificados + i.Nuevos; n == 0 {
			est = append(est, seg{" · sin cambios", tema.Comentario, false})
		} else {
			if i.Preparados > 0 {
				est = append(est, seg{fmt.Sprintf(" · +%d preparados", i.Preparados), tema.Verde, false})
			}
			if i.Modificados > 0 {
				est = append(est, seg{fmt.Sprintf(" · ●%d modificados", i.Modificados), tema.Ambar, false})
			}
			if i.Nuevos > 0 {
				est = append(est, seg{fmt.Sprintf(" · %d nuevos", i.Nuevos), tema.Tenue, false})
			}
		}
		pon(m.fila(tema.Fondo, append([]seg{{"    ", tema.Fondo, false}}, est...)...), -1)
		if i.UltimoCommit != "" {
			pon(m.fila(tema.Fondo, seg{"    " + i.UltimoCommit, tema.Tenue, false}), -1)
			pon(m.fila(tema.Fondo, seg{"    " + hace(i.UltimoHace), tema.Comentario, false}), -1)
		}

		// PR de esta rama
		vacia()
		titulo("PULL REQUEST")
		pr, hay := g.prs[i.Rama]
		switch {
		case g.prErr != nil:
			pon(m.fila(tema.Fondo, seg{"  no pude consultar GitHub (gh)", tema.Comentario, false}), -1)
		case g.prs == nil:
			pon(m.fila(tema.Fondo, seg{"  buscando…", tema.Comentario, false}), -1)
		case !hay:
			pon(m.fila(tema.Fondo, seg{"  sin PR para esta rama", tema.Comentario, false}), -1)
		default:
			k := len(g.acciones)
			g.acciones = append(g.acciones, accionGit{url: pr.URL})
			etiqueta, color := estadoPR(pr)
			pon(clic(k, seg{fmt.Sprintf("#%d ", pr.Numero), tema.Azul, true}, seg{pr.Titulo, tema.Texto, false}), k)
			pon(clic(k, seg{"  ", tema.Fondo, false}, seg{etiqueta, color, false}, seg{" · abrir en el navegador ↗", tema.Comentario, false}), k)
		}

		// worktrees: uno por agente trabajando en paralelo
		if len(i.Worktrees) > 1 {
			vacia()
			titulo(fmt.Sprintf("WORKTREES (%d)", len(i.Worktrees)))
			actual := worktreeDe(m.objetivo.Dir, i.Worktrees)
			for n := range i.Worktrees {
				w := &i.Worktrees[n]
				k := len(g.acciones)
				g.acciones = append(g.acciones, accionGit{wt: w})
				marca, color := m.agenteEn(w.Ruta)
				if marca == "" {
					marca, color = "○ ", tema.Comentario
				}
				nombre := tema.Texto
				if n == actual {
					nombre = tema.Azul
				}
				pon(clic(k, seg{marca, color, false}, seg{w.Rama, nombre, n == actual}), k)
				det := []string{filepath.Base(w.Ruta)}
				if w.Principal {
					det[0] += " (principal)"
				}
				if w.Cambios > 0 {
					det = append(det, fmt.Sprintf("%d cambios", w.Cambios))
				}
				if p, ok := g.prs[w.Rama]; ok {
					e, _ := estadoPR(p)
					det = append(det, fmt.Sprintf("#%d %s", p.Numero, e))
				}
				pon(clic(k, seg{"    " + strings.Join(det, " · "), tema.Tenue, false}), k)
			}
		}
	}
	if g.sel >= len(g.acciones) {
		g.sel = len(g.acciones) - 1
	}
	if g.sel < 0 {
		g.sel = 0
	}

	alto := m.alto - len(out) - filasPie
	for k := 0; k < alto; k++ {
		if k < len(cuerpo) {
			out = append(out, cuerpo[k])
		} else {
			out = append(out, m.fila(tema.Fondo))
		}
	}
	out = append(out, m.fila(tema.Fondo, seg{strings.Repeat("─", m.ancho), tema.Borde, false}))
	pie := " ↵ abrir  r recargar  esc volver  q cerrar"
	if !m.enfocado {
		pie = teclas(" Alt+g o Alt+→ para entrar")
	}
	out = append(out, m.fila(tema.Fondo, seg{pie, tema.Comentario, false}))
	return strings.Join(out, "\n")
}

// cabecera dibuja las pestañas "✳ Sesiones", "⎇ Git" y "◐ Agentes" y guarda dónde está cada una.
func (m *modelo) cabecera() string {
	nombres := []struct{ texto, vista string }{{" ✳ Sesiones ", vistaSesiones}, {" ⎇ Git ", vistaGit}, {" ◐ Agentes ", vistaAgentes}, {" ☁ Nube ", vistaNube}}
	var b strings.Builder
	x := 0
	m.pestanasVista = m.pestanasVista[:0]
	b.WriteString(lipgloss.NewStyle().Background(tema.Fondo).Render(" "))
	x++
	for _, n := range nombres {
		fg, bg, negrita := tema.Tenue, tema.Fondo, false
		if n.vista == m.vista {
			fg, bg, negrita = tema.Morado, tema.FondoSel, true
			if m.enfocado {
				fg, bg = tema.Fondo, tema.Azul
			}
		}
		b.WriteString(lipgloss.NewStyle().Foreground(fg).Background(bg).Bold(negrita).Render(n.texto))
		w := runewidth.StringWidth(n.texto)
		m.pestanasVista = append(m.pestanasVista, zonaVista{x, x + w, n.vista})
		x += w
	}
	derecha := ""
	if m.vista == vistaSesiones {
		derecha = fmt.Sprintf("%d ", len(m.items))
	} else if m.vista == vistaAgentes {
		derecha = fmt.Sprintf("%d ", len(m.agentes.lista()))
	} else if m.vista == vistaNube {
		derecha = fmt.Sprintf("%d ", len(m.nube.lista()))
	} else if m.git.info.EsRepo {
		derecha = m.git.info.Repo + " "
	}
	if resto := m.ancho - x - runewidth.StringWidth(derecha); resto > 0 {
		b.WriteString(lipgloss.NewStyle().Background(tema.Fondo).Render(strings.Repeat(" ", resto)))
		x += resto
	}
	if x+runewidth.StringWidth(derecha) <= m.ancho {
		b.WriteString(lipgloss.NewStyle().Foreground(tema.Comentario).Background(tema.Fondo).Render(derecha))
	}
	return b.String()
}

type zonaVista struct {
	ini, fin int
	vista    string
}

func (m *modelo) vistaEn(x int) string {
	for _, z := range m.pestanasVista {
		if x >= z.ini && x < z.fin {
			return z.vista
		}
	}
	return ""
}
