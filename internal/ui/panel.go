// Package ui dibuja el panel lateral de sesiones de Claude con Bubble Tea.
package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/jmbustos1/blue-hour-terminal/internal/claude"
	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
)

const (
	ambitoCarpeta = iota
	ambitoTodas
)

// filas fijas de la interfaz
const (
	filaPestanas = 2
	filaLista    = 5 // primera fila de la lista
	filasPie     = 2
)

type item struct {
	s     claude.Sesion
	panel *tmux.Panel // la pestaña donde está abierta, si lo está
}

type modelo struct {
	yo, ventana string
	objetivo    tmux.Panel // panel de trabajo al que sigue el panel lateral
	home        string

	lector   *claude.Lector
	sesiones []claude.Sesion
	abiertas map[string]tmux.Panel
	leyendo  bool
	cargado  bool
	ticks    int

	ambito     int
	enPestanas bool // el foco del teclado está en las pestañas de arriba
	buscando   bool
	consulta   string

	items  []item
	cursor int
	desde  int // primera línea visible de la lista
	hover  int
	movido time.Time // último movimiento del ratón sobre el panel
	borde  bool      // ese movimiento fue en el borde (el ratón puede haber salido)

	ancho, alto int
	aviso       string
	enfocado    bool // el panel lateral tiene el foco de tmux

	vista         string // "sesiones" o "git"
	git           estadoGit
	agentes       estadoAgentes
	nube          estadoNube
	todos         []tmux.Panel // todos los paneles del servidor (último refresco)
	pestanasVista []zonaVista

	clicItem int
	clicHora time.Time
}

type tickMsg time.Time
type sesionesMsg []claude.Sesion

// Ejecutar arranca el panel; lo lanza `bht panel` dentro de un panel de tmux.
func Ejecutar() error {
	sincronizarTema(false)
	home, _ := os.UserHomeDir()
	m := &modelo{
		yo:       os.Getenv("TMUX_PANE"),
		home:     home,
		lector:   claude.NuevoLector(claude.Perfiles(home)),
		abiertas: map[string]tmux.Panel{},
		hover:    -1,
		clicItem: -1,
		enfocado: true, // al abrirlo con Alt+c entra con el foco
	}
	m.contexto()
	m.leerVista()
	_, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseAllMotion(), tea.WithReportFocus()).Run()
	return err
}

func (m *modelo) Init() tea.Cmd { return tea.Batch(m.leer(), tick()) }

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *modelo) leer() tea.Cmd {
	m.leyendo = true
	l := m.lector
	return func() tea.Msg { return sesionesMsg(l.Leer()) }
}

// contexto averigua en qué pestaña está el panel, a qué panel de trabajo
// sigue y qué sesiones de Claude están abiertas en algún panel.
func (m *modelo) contexto() {
	if m.yo == "" {
		return
	}
	m.ventana = tmux.VentanaDe(m.yo)
	// foco: además de los avisos de foco, se comprueba si este panel es el
	// activo de la pestaña visible (los avisos no llegan al arrancar)
	if f, err := tmux.Run("display-message", "-p", "-t", m.yo, "#{&&:#{pane_active},#{window_active}}"); err == nil {
		if ahora := f == "1"; ahora != m.enfocado {
			m.enfocado = ahora
			if !ahora {
				m.hover = -1
			}
		}
	}
	if _, o, _ := objetivoDe(m.yo, m.objetivo.ID); o.ID != "" {
		m.objetivo = o
	}
	ab := map[string]tmux.Panel{}
	m.todos = tmux.Todos()
	for _, p := range m.todos {
		if p.Sesion != "" && p.Comando == "claude" {
			ab[p.Sesion] = p
		}
	}
	m.abiertas = ab
}

func (m *modelo) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.ancho, m.alto = msg.Width, msg.Height
	case tickMsg:
		m.ticks++
		m.contexto()
		sincronizarTema(false)

		m.filtrar()
		m.leerVista()
		cmds := []tea.Cmd{tick(), m.actualizarGit(false), m.actualizarAgentes(), m.actualizarNube(false)}
		if m.ticks%3 == 0 && !m.leyendo {
			cmds = append(cmds, m.leer())
		}
		return m, tea.Batch(cmds...)
	case hoverMsg:
		if m.hover >= 0 && m.borde && time.Since(m.movido) >= esperaHover {
			m.hover = -1
		}
	case sesionesMsg:
		m.sesiones, m.leyendo, m.cargado = msg, false, true
		m.filtrar()
	case agentesMsg:
		m.recibirAgentes(msg)
	case nubeMsg:
		m.recibirNube(msg)
	case traidaMsg:
		m.recibirTraida(msg)
	case gitMsg, prMsg:
		return m, m.recibirGit(msg)
	case tea.FocusMsg:
		m.enfocado = true
		m.leerVista() // Alt+c / Alt+g / Alt+p / Alt+o cambian la vista y dan el foco
		return m, tea.Batch(m.actualizarGit(false), m.actualizarAgentes(), m.actualizarNube(false))
	case tea.BlurMsg:
		m.enfocado, m.hover = false, -1
	case tea.KeyMsg:
		return m.tecla(msg)
	case tea.MouseMsg:
		return m.raton(msg)
	}
	return m, nil
}

func (m *modelo) tecla(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.vista == vistaGit {
		return m.teclaGit(k)
	}
	if m.vista == vistaAgentes {
		return m.teclaAgentes(k)
	}
	if m.vista == vistaNube {
		return m.teclaNube(k)
	}
	if m.buscando {
		switch k.Type {
		case tea.KeyEsc:
			m.buscando, m.consulta = false, ""
		case tea.KeyEnter:
			m.buscando = false
		case tea.KeyBackspace:
			if r := []rune(m.consulta); len(r) > 0 {
				m.consulta = string(r[:len(r)-1])
			}
		case tea.KeyRunes:
			m.consulta += string(k.Runes)
		case tea.KeySpace:
			m.consulta += " "
		case tea.KeyUp, tea.KeyDown:
			m.buscando = false
			return m.tecla(k)
		}
		m.cursor, m.desde = 0, 0
		m.filtrar()
		return m, nil
	}
	// Las teclas que llegan muy seguidas vienen juntas ("/rda"): una barra al
	// principio abre la búsqueda con el resto como texto.
	if k.Type == tea.KeyRunes && len(k.Runes) > 1 && k.Runes[0] == '/' {
		m.buscando, m.consulta = true, string(k.Runes[1:])
		m.cursor, m.desde = 0, 0
		m.filtrar()
		return m, nil
	}
	if m.enPestanas {
		switch k.String() {
		case "q", "ctrl+c":
			tmux.Cerrar(m.yo)
			return m, tea.Quit
		case "esc":
			m.volver()
		case "left", "h":
			m.cambiarAmbito(ambitoCarpeta)
		case "right", "l":
			m.cambiarAmbito(ambitoTodas)
		case "tab":
			m.cambiarAmbito(1 - m.ambito)
		case "down", "j", "enter":
			if len(m.items) > 0 {
				m.enPestanas, m.cursor = false, 0
				m.visible()
			}
		case "/":
			m.buscando, m.enPestanas = true, false
		}
		return m, nil
	}
	switch k.String() {
	case "q", "ctrl+c":
		tmux.Cerrar(m.yo)
		return m, tea.Quit
	case "esc":
		m.volver()
	case "up", "k":
		if m.cursor <= 0 {
			m.enPestanas, m.desde = true, 0 // de la primera sesión se sube a las pestañas
		} else {
			m.mover(-1)
		}
	case "down", "j":
		m.mover(1)
	case "pgup":
		m.mover(-5)
	case "pgdown":
		m.mover(5)
	case "home", "g":
		m.mover(-len(m.items))
	case "end", "G":
		m.mover(len(m.items))
	case "tab":
		m.cambiarAmbito(1 - m.ambito)
	case "/":
		m.buscando = true
	case "r":
		if !m.leyendo {
			return m, m.leer()
		}
	case "enter":
		m.abrir()
	}
	return m, nil
}

// volver devuelve el foco al panel de trabajo sin cerrar el panel lateral.
func (m *modelo) volver() {
	if m.objetivo.ID != "" {
		tmux.Run("select-pane", "-t", m.objetivo.ID)
	}
}

func (m *modelo) cambiarAmbito(a int) {
	if a == m.ambito {
		return
	}
	m.ambito = a
	m.cursor, m.desde = 0, 0
	m.filtrar()
}

func (m *modelo) mover(d int) {
	m.cursor += d
	if m.cursor >= len(m.items) {
		m.cursor = len(m.items) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.visible()
}

func (m *modelo) raton(e tea.MouseMsg) (tea.Model, tea.Cmd) {
	// fila 0: pestañas "Sesiones" y "Git"
	if e.Y == 0 && e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft {
		if v := m.vistaEn(e.X); v != "" && v != m.vista {
			m.ponerVista(v)
			m.hover = -1
			return m, tea.Batch(m.actualizarGit(false), m.actualizarAgentes(), m.actualizarNube(false))
		}
		return m, nil
	}
	if m.vista == vistaGit {
		return m.ratonGit(e)
	}
	if m.vista == vistaAgentes {
		return m.ratonAgentes(e)
	}
	if m.vista == vistaNube {
		return m.ratonNube(e)
	}
	mapa := m.mapaLista()
	enLista := func() int {
		i := e.Y - filaLista + m.desde
		if e.Y < filaLista || e.Y >= m.alto-filasPie || i < 0 || i >= len(mapa) {
			return -1
		}
		return mapa[i]
	}
	switch {
	case e.Button == tea.MouseButtonWheelUp:
		m.desplazar(-3)
	case e.Button == tea.MouseButtonWheelDown:
		m.desplazar(3)
	case e.Action == tea.MouseActionMotion:
		m.hover, m.movido, m.borde = enLista(), time.Now(), enBorde(e.X, e.Y, m.ancho, m.alto)
		return m, revisarHover()
	case e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft:
		if e.Y == filaPestanas {
			if a := m.pestanaEn(e.X); a >= 0 {
				m.cambiarAmbito(a)
			}
			return m, nil
		}
		i := enLista()
		if i < 0 {
			return m, nil
		}
		m.enPestanas = false
		doble := i == m.clicItem && time.Since(m.clicHora) < 450*time.Millisecond
		m.cursor, m.clicItem, m.clicHora = i, i, time.Now()
		if doble {
			m.clicItem = -1
			m.abrir()
		}
	}
	return m, nil
}

func (m *modelo) desplazar(d int) {
	n := len(m.filas())
	alto := m.alto - filaLista - filasPie
	m.desde += d
	if max := n - alto; m.desde > max {
		m.desde = max
	}
	if m.desde < 0 {
		m.desde = 0
	}
}

// filtrar arma la lista visible: primero las sesiones abiertas, luego el historial.
func (m *modelo) filtrar() {
	var abiertas, resto []item
	q := strings.ToLower(m.consulta)
	for _, s := range m.sesiones {
		if m.ambito == ambitoCarpeta && !m.delPanel(s) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(s.Titulo+" "+s.Dir+" "+s.Rama+" "+s.Perfil.Nombre), q) {
			continue
		}
		it := item{s: s}
		if p, ok := m.abiertas[s.ID]; ok {
			p := p
			it.panel = &p
			abiertas = append(abiertas, it)
		} else {
			resto = append(resto, it)
		}
	}
	m.items = append(abiertas, resto...)
	if len(m.items) == 0 && !m.buscando {
		m.enPestanas = true
	}
	if m.cursor >= len(m.items) {
		m.cursor = len(m.items) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

// delPanel: la sesión se inició en la carpeta del panel seleccionado (exacta,
// sin subcarpetas) o es la que está corriendo en él ahora.
func (m *modelo) delPanel(s claude.Sesion) bool {
	o := m.objetivo
	if o.Sesion != "" && s.ID == o.Sesion {
		return true
	}
	return o.Dir != "" && s.Dir == o.Dir
}

func (m *modelo) abrir() {
	if m.cursor < 0 || m.cursor >= len(m.items) {
		return
	}
	it := m.items[m.cursor]
	if it.panel != nil {
		tmux.Run("select-window", "-t", it.panel.Ventana)
		tmux.Run("select-pane", "-t", it.panel.ID)
		return
	}
	dir := it.s.Dir
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		dir = m.home
	}
	bin := "claude"
	if b := os.Getenv("BHT_CLAUDE"); b != "" {
		bin = b // para pruebas: sustituir Claude por otro programa
	}
	orden := bin + " --resume " + it.s.ID
	if !it.s.Perfil.PorDefecto {
		orden = "CLAUDE_CONFIG_DIR='" + it.s.Perfil.Dir + "' " + orden
	}
	// Si el panel de trabajo es un shell libre en esa misma carpeta, se reanuda
	// ahí; si no, en una pestaña nueva para no pisar lo que tengas abierto.
	destino := ""
	if o := m.objetivo; o.Dir == dir && esShell(o.Comando) {
		destino = o.ID
	} else {
		id, err := tmux.Run("new-window", "-a", "-t", m.ventana, "-c", dir, "-P", "-F", "#{pane_id}")
		if err != nil {
			m.aviso = "no pude abrir la pestaña"
			return
		}
		destino = id
	}
	tmux.Run("send-keys", "-t", destino, "-l", orden)
	tmux.Run("send-keys", "-t", destino, "Enter")
	tmux.Run("select-pane", "-t", destino)
}

func esShell(c string) bool {
	switch c {
	case "bash", "zsh", "sh", "dash", "fish":
		return true
	}
	return false
}

// ---------- dibujo ----------

type seg struct {
	t       string
	fg      lipgloss.Color
	negrita bool
}

// fila dibuja una línea completa del ancho del panel con un solo fondo,
// para que no queden huecos sin color entre los trozos de texto.
func (m *modelo) fila(fondo lipgloss.Color, segs ...seg) string {
	var b strings.Builder
	usado := 0
	for _, s := range segs {
		t := s.t
		if resto := m.ancho - usado; runewidth.StringWidth(t) > resto {
			t = runewidth.Truncate(t, resto, "…")
		}
		usado += runewidth.StringWidth(t)
		b.WriteString(lipgloss.NewStyle().Foreground(s.fg).Background(fondo).Bold(s.negrita).Render(t))
	}
	if usado < m.ancho {
		b.WriteString(lipgloss.NewStyle().Background(fondo).Render(strings.Repeat(" ", m.ancho-usado)))
	}
	return b.String()
}

// lista devuelve las líneas de la lista y, para cada una, el índice del elemento (-1 si es un título).
// renglon es una fila de la lista de sesiones, sin dibujar: dibujar todas
// las filas en cada movimiento del ratón era lento con cientos de sesiones
// (Historial completo), así que se dibujan solo las visibles.
type renglon struct {
	item    int    // índice en m.items; -1 en títulos de sección y separadores
	tipo    byte   // 's' título de sección, 'b' separador, 't' título de la sesión, 'd' detalle
	seccion string // texto del título de sección
}

// filas arma la lista de filas: barato, no dibuja nada.
func (m *modelo) filas() []renglon {
	fs := make([]renglon, 0, 2*len(m.items)+4)
	seccion := ""
	for i, it := range m.items {
		s := "HISTORIAL"
		if it.panel != nil {
			s = "EN CURSO"
		}
		if s != seccion {
			if seccion != "" {
				fs = append(fs, renglon{item: -1, tipo: 'b'})
			}
			fs = append(fs, renglon{item: -1, tipo: 's', seccion: s})
			seccion = s
		}
		fs = append(fs, renglon{item: i, tipo: 't'}, renglon{item: i, tipo: 'd'})
	}
	return fs
}

// mapaLista: para cada fila de la lista, el índice de su sesión (o -1).
func (m *modelo) mapaLista() []int {
	fs := m.filas()
	mapa := make([]int, len(fs))
	for l, f := range fs {
		mapa[l] = f.item
	}
	return mapa
}

// pintar dibuja una fila de la lista.
func (m *modelo) pintar(f renglon) string {
	switch f.tipo {
	case 'b':
		return m.fila(tema.Fondo)
	case 's':
		return m.fila(tema.Fondo, seg{"  " + f.seccion, tema.Comentario, true})
	}
	i, it := f.item, m.items[f.item]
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
	if f.tipo == 'd' {
		return m.fila(fondo, seg{strings.Repeat(" ", 4), tema.Tenue, false}, seg{m.detalle(it), tema.Tenue, false})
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
	return m.fila(fondo, barra, seg{marca, color, false}, seg{it.s.Titulo, tit, it.panel != nil})
}

func (m *modelo) detalle(it item) string {
	partes := []string{it.s.Perfil.Nombre}
	if m.ambito == ambitoTodas {
		partes = append(partes, filepath.Base(it.s.Dir))
	}
	if it.s.Rama != "" && it.s.Rama != "HEAD" {
		partes = append(partes, it.s.Rama)
	}
	if it.panel != nil {
		partes = append(partes, "pestaña "+it.panel.Indice)
	} else {
		partes = append(partes, hace(it.s.Modificada))
	}
	return strings.Join(partes, " · ")
}

func hace(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "ahora"
	case d < time.Hour:
		return fmt.Sprintf("hace %d min", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("hace %d h", int(d.Hours()))
	case d < 48*time.Hour:
		return "ayer"
	case d < 30*24*time.Hour:
		return fmt.Sprintf("hace %d d", int(d.Hours()/24))
	}
	return t.Format("02/01/2006")
}

// visible ajusta el desplazamiento para que el elemento seleccionado se vea.
func (m *modelo) visible() {
	mapa := m.mapaLista()
	alto := m.alto - filaLista - filasPie
	ini, fin := -1, -1
	for l, i := range mapa {
		if i == m.cursor {
			if ini < 0 {
				ini = l
			}
			fin = l
		}
	}
	if ini < 0 || alto <= 0 {
		return
	}
	if ini > 0 && mapa[ini-1] == -1 {
		ini-- // que se vea también el título de la sección
	}
	if ini < m.desde {
		m.desde = ini
	}
	if fin >= m.desde+alto {
		m.desde = fin - alto + 1
	}
}

var nombresAmbito = [2]string{"Este panel", "Historial completo"}

func (m *modelo) pestanaEn(x int) int {
	ini := 1
	for a, n := range nombresAmbito {
		fin := ini + runewidth.StringWidth(n) + 4
		if x >= ini && x < fin {
			return a
		}
		ini = fin
	}
	return -1
}

func (m *modelo) View() string {
	if m.ancho <= 0 || m.alto <= 0 {
		return ""
	}
	out := []string{m.cabecera()}
	if m.vista == vistaGit {
		return m.vistaGit(out)
	}
	if m.vista == vistaAgentes {
		return m.vistaAgentesCuerpo(out)
	}
	if m.vista == vistaNube {
		return m.vistaNubeCuerpo(out)
	}
	out = append(out, m.fila(tema.Fondo))

	pest := func(nombre string, a int) seg {
		if m.ambito == a {
			return seg{"  " + nombre + "  ", tema.Azul, true}
		}
		return seg{"  " + nombre + "  ", tema.Tenue, false}
	}
	// cada pestaña con su propio fondo: se dibujan por separado
	p1, p2 := pest(nombresAmbito[0], ambitoCarpeta), pest(nombresAmbito[1], ambitoTodas)
	// con el foco del teclado en las pestañas, la activa se dibuja invertida
	if m.enPestanas && m.enfocado {
		if m.ambito == ambitoCarpeta {
			p1.fg = tema.Fondo
		} else {
			p2.fg = tema.Fondo
		}
	}
	fondoDe := func(a int) lipgloss.Color {
		switch {
		case m.ambito == a && m.enPestanas && m.enfocado:
			return tema.Azul
		case m.ambito == a:
			return tema.FondoSel
		}
		return tema.Fondo
	}
	render := func(s seg, f lipgloss.Color) string {
		return lipgloss.NewStyle().Foreground(s.fg).Background(f).Bold(s.negrita).Render(s.t)
	}
	usado := 1 + runewidth.StringWidth(p1.t) + runewidth.StringWidth(p2.t)
	linea := render(seg{" ", tema.Fondo, false}, tema.Fondo) + render(p1, fondoDe(ambitoCarpeta)) + render(p2, fondoDe(ambitoTodas))
	if usado < m.ancho {
		linea += render(seg{strings.Repeat(" ", m.ancho-usado), tema.Fondo, false}, tema.Fondo)
	}
	out = append(out, linea)

	switch {
	case m.buscando || m.consulta != "":
		cursor := ""
		if m.buscando {
			cursor = "▏"
		}
		out = append(out, m.fila(tema.Fondo, seg{" / ", tema.Azul, true}, seg{m.consulta + cursor, tema.Texto, false}))
	case m.ambito == ambitoCarpeta:
		cmd := m.objetivo.Comando
		if cmd == "" {
			cmd = "panel"
		}
		out = append(out, m.fila(tema.Fondo, seg{" ↳ ", tema.Azul, false}, seg{cmd, tema.Tenue, false},
			seg{" · " + m.corto(m.objetivo.Dir), tema.Comentario, false}))
	default:
		out = append(out, m.fila(tema.Fondo, seg{" todos los perfiles y carpetas", tema.Comentario, false}))
	}
	out = append(out, m.fila(tema.Fondo, seg{strings.Repeat("─", m.ancho), tema.Borde, false}))

	fs := m.filas()
	alto := m.alto - filaLista - filasPie
	var lineas []string // solo cuando no hay lista: avisos
	switch {
	case !m.cargado:
		lineas = []string{m.fila(tema.Fondo), m.fila(tema.Fondo, seg{"  Leyendo sesiones…", tema.Comentario, false})}
	case len(fs) == 0:
		vacio := "  No hay sesiones de este panel"
		if m.consulta != "" {
			vacio = "  Nada coincide con la búsqueda"
		}
		lineas = []string{m.fila(tema.Fondo), m.fila(tema.Fondo, seg{vacio, tema.Comentario, false}),
			m.fila(tema.Fondo, seg{"  ↑ → para el historial completo", tema.Comentario, false})}
	}
	for i := 0; i < alto; i++ {
		j := m.desde + i
		switch {
		case lineas != nil && j < len(lineas):
			out = append(out, lineas[j])
		case lineas == nil && j < len(fs):
			out = append(out, m.pintar(fs[j])) // solo las filas visibles
		default:
			out = append(out, m.fila(tema.Fondo))
		}
	}
	out = append(out, m.fila(tema.Fondo, seg{strings.Repeat("─", m.ancho), tema.Borde, false}))
	pie := " ↵ abrir  / buscar  esc volver  q cerrar"
	if !m.enfocado {
		pie = teclas(" Alt+c o Alt+→ para entrar")
	}
	if m.aviso != "" {
		pie = " " + m.aviso
	}
	out = append(out, m.fila(tema.Fondo, seg{pie, tema.Comentario, false}))
	return strings.Join(out, "\n")
}

func (m *modelo) corto(d string) string {
	if d == "" {
		return "(sin carpeta)"
	}
	if m.home != "" && strings.HasPrefix(d, m.home) {
		return "~" + strings.TrimPrefix(d, m.home)
	}
	return d
}
