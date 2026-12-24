package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"

	"github.com/jmbustos1/blue-hour-terminal/internal/respaldo"
	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
)

// Vista Nube del panel lateral (Alt+o): las sesiones que respaldaron los demás
// equipos en S3 (bht respaldar). Enter trae la elegida a la carpeta del panel
// de trabajo, como una sesión nueva. Ver internal/respaldo.

const vistaNube = "nube"

type nubeMsg struct {
	equipos []respaldo.DeEquipo
	err     error
}

type traidaMsg struct {
	t   respaldo.Traida
	err error
}

type estadoNube struct {
	equipos   []respaldo.DeEquipo
	err       string
	leido     bool
	leyendo   bool
	trayendo  bool
	pipelines bool // mostrar también las sesiones de pipeline (claude -p)
	sel       int  // sesión elegida (índice en lista())
	desde     int  // primera fila visible
}

// lista: las sesiones que se muestran, en el orden de las filas.
func (n *estadoNube) lista() []respaldo.Entrada {
	var es []respaldo.Entrada
	for _, d := range n.equipos {
		es = append(es, n.de(d)...)
	}
	return es
}

// de: las sesiones de un equipo que pasan el filtro.
func (n *estadoNube) de(d respaldo.DeEquipo) []respaldo.Entrada {
	if n.pipelines {
		return d.Sesiones
	}
	var es []respaldo.Entrada
	for _, e := range d.Sesiones {
		if e.Modo != "sdk-cli" {
			es = append(es, e)
		}
	}
	return es
}

// actualizarNube lee los índices del bucket: la primera vez que se abre la
// vista y cuando se pide (r). No se relee sola: cada lectura son varias
// llamadas a aws.
func (m *modelo) actualizarNube(forzar bool) tea.Cmd {
	n := &m.nube
	if m.vista != vistaNube || n.leyendo || (n.leido && !forzar) {
		return nil
	}
	n.leyendo = true
	return func() tea.Msg {
		ds, err := respaldo.Nube()
		return nubeMsg{ds, err}
	}
}

func (m *modelo) recibirNube(msg nubeMsg) {
	n := &m.nube
	n.leido, n.leyendo, n.err = true, false, ""
	if msg.err != nil {
		n.err = strings.SplitN(msg.err.Error(), "\n", 2)[0]
		return
	}
	n.equipos = msg.equipos
	m.ajustarNube()
}

func (m *modelo) ajustarNube() {
	n := &m.nube
	if c := len(n.lista()); n.sel >= c {
		n.sel = c - 1
	}
	if n.sel < 0 {
		n.sel = 0
	}
}

// destinoNube: dónde se abre la sesión traída. En el panel de trabajo, si es un
// shell libre (en la carpeta donde esté); si no, en una pestaña nueva en la
// carpeta de ese panel.
func (m *modelo) destinoNube() (dir string, enPanel bool) {
	o := m.objetivo
	dir = o.Dir
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		dir = m.home
	}
	return dir, o.ID != "" && esShell(o.Comando)
}

// traerDeNube descarga la sesión elegida; al terminar (traidaMsg) se abre.
func (m *modelo) traerDeNube(i int) tea.Cmd {
	n := &m.nube
	es := n.lista()
	if i < 0 || i >= len(es) || n.trayendo {
		return nil
	}
	e := es[i]
	n.trayendo = true
	m.aviso = "descargando la sesión…"
	return func() tea.Msg {
		t, err := respaldo.Traer(e.Equipo, e.Sesion)
		return traidaMsg{t, err}
	}
}

func (m *modelo) recibirTraida(msg traidaMsg) {
	m.nube.trayendo = false
	if msg.err != nil {
		m.aviso = strings.SplitN(msg.err.Error(), "\n", 2)[0]
		return
	}
	bin := "claude"
	if b := os.Getenv("BHT_CLAUDE"); b != "" {
		bin = b
	}
	dir, enPanel := m.destinoNube()
	destino := m.objetivo.ID
	if !enPanel {
		id, err := tmux.Run("new-window", "-a", "-t", m.ventana, "-c", dir, "-P", "-F", "#{pane_id}")
		if err != nil {
			m.aviso = "no pude abrir la pestaña"
			return
		}
		destino = id
	}
	tmux.Run("send-keys", "-t", destino, "-l", msg.t.Orden(bin))
	tmux.Run("send-keys", "-t", destino, "Enter")
	tmux.Run("select-pane", "-t", destino)
	m.aviso = "traída como " + msg.t.Nombre
}

func (m *modelo) teclaNube(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	n := &m.nube
	m.aviso = ""
	switch k.String() {
	case "q", "ctrl+c":
		tmux.Cerrar(m.yo)
		return m, tea.Quit
	case "esc":
		m.volver()
	case "up", "k":
		if n.sel > 0 {
			n.sel--
		}
	case "down", "j":
		if n.sel < len(n.lista())-1 {
			n.sel++
		}
	case "enter":
		return m, m.traerDeNube(n.sel)
	case "p":
		n.pipelines = !n.pipelines
		n.sel, n.desde = 0, 0
	case "r":
		return m, m.actualizarNube(true)
	case "tab":
		m.ponerVista(vistaSesiones)
	}
	return m, nil
}

// filasNube: título de equipo (-1), o dos filas por sesión.
func (m *modelo) filasNube() []renglon {
	n := &m.nube
	var fs []renglon
	i := 0
	for di, d := range n.equipos {
		if di > 0 {
			fs = append(fs, renglon{item: -1, tipo: 'b'})
		}
		es := n.de(d)
		titulo := fmt.Sprintf("%s  %d", strings.ToUpper(d.Equipo), len(es))
		if d.Error != "" {
			titulo = strings.ToUpper(d.Equipo) + "  " + d.Error
		} else if ocultas := len(d.Sesiones) - len(es); ocultas > 0 {
			titulo += fmt.Sprintf("  (+%d de pipeline)", ocultas)
		}
		fs = append(fs, renglon{item: -1, tipo: 's', seccion: titulo})
		for range es {
			fs = append(fs, renglon{item: i, tipo: 't'}, renglon{item: i, tipo: 'd'})
			i++
		}
	}
	return fs
}

// filas fijas encima de la lista: cabecera, raya y la línea del destino
const filasSobreNube = 3

func (m *modelo) ratonNube(e tea.MouseMsg) (tea.Model, tea.Cmd) {
	n := &m.nube
	fs := m.filasNube()
	l := e.Y - filasSobreNube + n.desde
	i := -1
	if e.Y >= filasSobreNube && l >= 0 && l < len(fs) {
		i = fs[l].item
	}
	switch {
	case e.Button == tea.MouseButtonWheelUp && n.desde > 0:
		n.desde--
	case e.Button == tea.MouseButtonWheelDown:
		n.desde++
	case e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft && i >= 0:
		if i == n.sel { // segundo clic: traerla
			return m, m.traerDeNube(i)
		}
		n.sel = i
	}
	return m, nil
}

// vistaNubeCuerpo dibuja la vista debajo de la cabecera.
func (m *modelo) vistaNubeCuerpo(out []string) string {
	n := &m.nube
	out = append(out, m.fila(tema.Fondo, seg{strings.Repeat("─", m.ancho), tema.Borde, false}))
	dir, enPanel := m.destinoNube()
	donde := " → se abre en " + filepath.Base(dir)
	if !enPanel {
		donde += " (pestaña nueva)"
	}
	out = append(out, m.fila(tema.Fondo, seg{runewidth.Truncate(donde, m.ancho, "…"), tema.Comentario, false}))
	cuerpo := m.alto - len(out) - 2
	fs := m.filasNube()
	// que la elegida se vea
	for l, f := range fs {
		if f.item == n.sel {
			if l < n.desde {
				n.desde = l
			} else if l+1 >= n.desde+cuerpo {
				n.desde = l + 2 - cuerpo
			}
			break
		}
	}
	if max := len(fs) - cuerpo; n.desde > max {
		n.desde = max
	}
	if n.desde < 0 {
		n.desde = 0
	}
	es := n.lista()
	switch {
	case !n.leido:
		out = append(out, m.fila(tema.Fondo, seg{"  Leyendo el bucket…", tema.Comentario, false}))
	case n.err != "":
		for _, l := range partir(n.err, m.ancho-4) {
			out = append(out, m.fila(tema.Fondo, seg{"  " + l, tema.Comentario, false}))
		}
	case len(n.equipos) == 0:
		out = append(out, m.fila(tema.Fondo, seg{"  Ningún otro equipo ha respaldado", tema.Comentario, false}))
	}
	if n.err == "" {
		for l := n.desde; l < len(fs) && len(out) < m.alto-2; l++ {
			f := fs[l]
			switch f.tipo {
			case 'b':
				out = append(out, m.fila(tema.Fondo))
			case 's':
				out = append(out, m.fila(tema.Fondo, seg{" " + f.seccion, tema.Comentario, true}))
			default:
				out = append(out, m.filaNube(es[f.item], f.item == n.sel, f.tipo == 't'))
			}
		}
	}
	for len(out) < m.alto-2 {
		out = append(out, m.fila(tema.Fondo))
	}
	out = append(out, m.fila(tema.Fondo, seg{strings.Repeat("─", m.ancho), tema.Borde, false}))
	pie := " ↵ traer  p pipelines  r releer  esc volver"
	if n.pipelines {
		pie = " ↵ traer  p sin pipelines  r releer  esc"
	}
	if !m.enfocado {
		pie = teclas(" Alt+o o Alt+→ para entrar")
	}
	if n.leyendo && n.leido {
		pie = " releyendo el bucket…"
	}
	if m.aviso != "" {
		pie = " " + m.aviso
	}
	out = append(out, m.fila(tema.Fondo, seg{runewidth.Truncate(pie, m.ancho, "…"), tema.Comentario, false}))
	return strings.Join(out, "\n")
}

// partir corta un texto en líneas de un ancho, por palabras.
func partir(s string, ancho int) []string {
	if ancho < 8 {
		ancho = 8
	}
	var ls []string
	l := ""
	for _, p := range strings.Fields(s) {
		if l != "" && runewidth.StringWidth(l)+1+runewidth.StringWidth(p) > ancho {
			ls = append(ls, l)
			l = ""
		}
		if l != "" {
			l += " "
		}
		l += p
	}
	if l != "" {
		ls = append(ls, l)
	}
	return ls
}

// filaNube: 1.ª fila "▌ título            24/12"; 2.ª "  personal · carpeta · 12 MB · main@abc123".
func (m *modelo) filaNube(e respaldo.Entrada, elegida, primera bool) string {
	fondo := tema.Fondo
	barra := seg{"  ", tema.Fondo, false}
	if elegida {
		fondo = tema.FondoHover
		barra = seg{"▌ ", tema.Comentario, false}
		if m.enfocado {
			fondo, barra = tema.FondoSel, seg{"▌ ", tema.Azul, false}
		}
	}
	if primera {
		fecha := " " + fechaCorta(e.Ultima, time.Now()) + " "
		titulo := e.Titulo
		if titulo == "" {
			titulo = e.PrimerPrompt
		}
		if titulo == "" {
			titulo = e.Sesion[:min(8, len(e.Sesion))]
		}
		titulo = runewidth.Truncate(titulo, m.ancho-2-runewidth.StringWidth(fecha), "…")
		hueco := m.ancho - 2 - runewidth.StringWidth(titulo) - runewidth.StringWidth(fecha)
		if hueco < 0 {
			hueco = 0
		}
		return m.fila(fondo, barra, seg{titulo, tema.Texto, elegida && m.enfocado},
			seg{strings.Repeat(" ", hueco), tema.Texto, false}, seg{fecha, tema.Comentario, false})
	}
	return m.fila(fondo, seg{"    ", tema.Tenue, false},
		seg{runewidth.Truncate(detalleNube(e), m.ancho-4, "…"), tema.Tenue, false})
}

// detalleNube: "personal · remote-dev-access · 12 MB · main@3f90991*" (el * son
// cambios sin commitear en el origen). El tamaño va antes que git: si la fila
// no cabe, se corta por el final.
func detalleNube(e respaldo.Entrada) string {
	partes := []string{strings.TrimPrefix(e.Perfil, "claude-")}
	if e.Carpeta != "" {
		partes = append(partes, filepath.Base(e.Carpeta))
	}
	if e.Bytes >= 1<<20 {
		partes = append(partes, fmt.Sprintf("%d MB", e.Bytes>>20))
	} else {
		partes = append(partes, fmt.Sprintf("%d KB", e.Bytes>>10))
	}
	if e.Modo == "sdk-cli" {
		partes = append(partes, "pipeline")
	}
	if e.Rama != "" || e.Commit != "" {
		g := e.Rama
		if e.Commit != "" {
			g += "@" + e.Commit
		}
		if e.Cambios {
			g += "*"
		}
		partes = append(partes, g)
	}
	return strings.Join(partes, " · ")
}

// fechaCorta: "hoy 14:05", "24/12" o "24/12/25" si es de otro año.
func fechaCorta(t, ahora time.Time) string {
	if t.IsZero() {
		return ""
	}
	t, ahora = t.Local(), ahora.Local()
	switch {
	case t.Year() == ahora.Year() && t.YearDay() == ahora.YearDay():
		return "hoy " + t.Format("15:04")
	case t.Year() == ahora.Year():
		return t.Format("02/01")
	}
	return t.Format("02/01/06")
}
