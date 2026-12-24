package ui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
)

// La barra inferior: botones con los comandos más usados, con hover, y a la
// derecha la sesión, la rama de git y el número de paneles. La lanza
// `bht alternar-barra` (Alt+n) en un panel de 3 filas a todo el ancho.

type boton struct {
	icono, nombre, tecla string
	accion               func(b *barra)
	disponible           func(b *barra) bool
}

type zona struct{ ini, fin, boton int }

type barra struct {
	yo, ventana, cliente, sesion, home string
	objetivo                           tmux.Panel
	trabajo                            int
	agentes                            int // Claude Code en marcha en todo tmux

	rama, ramaDir string
	ramaHora      time.Time

	ancho, alto int
	hover       int
	movido      time.Time // último movimiento del ratón sobre la barra
	borde       bool      // ese movimiento fue en el borde (el ratón puede haber salido)
	zonas       []zona
	botones     []boton
	aviso       string
	avisoHora   time.Time
	centrar     bool // estilo "bloques": botones centrados
}

func siempre(*barra) bool  { return true }
func varios(b *barra) bool { return b.trabajo > 1 }

func nuevaBarra() *barra {
	home, _ := os.UserHomeDir()
	b := &barra{yo: os.Getenv("TMUX_PANE"), home: home, hover: -1}
	b.botones = []boton{
		{"✳", "Sesiones", "Alt+c", func(b *barra) { tmux.Lateral(b.ventana, "sesiones") }, siempre},
		{"⎇", "Git", "Alt+g", func(b *barra) { tmux.Lateral(b.ventana, "git") }, siempre},
		{"+", "Pestaña", "Alt+t", func(b *barra) {
			tmux.Run("new-window", "-a", "-t", b.ventana, "-c", b.objetivo.Dir)
		}, siempre},
		{"◫", "Al lado", "Alt+\\", func(b *barra) {
			tmux.Run("split-window", "-h", "-t", b.objetivo.ID, "-c", b.objetivo.Dir)
		}, siempre},
		{"⬓", "Debajo", "Alt+-", func(b *barra) {
			tmux.Run("split-window", "-v", "-t", b.objetivo.ID, "-c", b.objetivo.Dir)
		}, siempre},
		{"⤢", "Ampliar", "Alt+z", func(b *barra) {
			tmux.Run("resize-pane", "-Z", "-t", b.objetivo.ID)
			tmux.Ordenar(b.ventana) // al restaurar, el panel lateral y la barra vuelven a su tamaño
		}, varios},
		{"⇱", "Sacar", "Alt+x", func(b *barra) {
			tmux.Run("select-pane", "-t", b.objetivo.ID)
			b.script("mosaico.sh", "sacar", b.cliente)
		}, varios},
		{"⊟", "Separar", "Alt+s", func(b *barra) { b.script("mosaico.sh", "separar", b.cliente) }, varios},
		{"×", "Cerrar", "Alt+w", func(b *barra) { b.script("cerrar.sh", "panel", b.objetivo.ID, b.cliente) }, siempre},
		{"?", "Atajos", "", func(b *barra) { b.atajos() }, siempre},
	}
	for i := range b.botones {
		b.botones[i].tecla = teclas(b.botones[i].tecla)
	}
	return b
}

// script ejecuta uno de los scripts de ~/.config/bht/tmux.
func (b *barra) script(nombre string, args ...string) {
	ruta := filepath.Join(b.home, ".config", "bht", "tmux", nombre)
	if _, err := os.Stat(ruta); err != nil {
		b.avisar("falta " + ruta)
		return
	}
	exec.Command(ruta, args...).Start()
}

func (b *barra) atajos() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	args := []string{"display-popup", "-E", "-b", "rounded", "-w", "66", "-h", "30",
		"-T", " Atajos ", "-S", "fg=" + string(tema.Azul), "-s", "bg=" + string(tema.Base)}
	if b.cliente != "" {
		args = append(args, "-c", b.cliente)
	}
	tmux.Run(append(args, "'"+exe+"' atajos")...)
}

func (b *barra) avisar(s string) { b.aviso, b.avisoHora = s, time.Now() }

// EjecutarBarra arranca la barra; la lanza `bht barra` dentro de un panel de tmux.
func EjecutarBarra() error {
	b := nuevaBarra()
	b.contexto()
	_, err := tea.NewProgram(b, tea.WithAltScreen(), tea.WithMouseAllMotion(), tea.WithReportFocus()).Run()
	return err
}

func (b *barra) Init() tea.Cmd { return tick() }

func (b *barra) contexto() {
	if b.yo == "" {
		return
	}
	v, o, ps := objetivoDe(b.yo, b.objetivo.ID)
	b.ventana = v
	if o.ID != "" {
		b.objetivo = o
	}
	b.trabajo = len(tmux.Trabajo(ps))
	b.agentes = 0
	for _, p := range tmux.Todos() {
		if p.Comando == "claude" {
			b.agentes++
		}
	}
	b.sesion, _ = tmux.Run("display-message", "-p", "-t", b.yo, "#{session_name}")
	b.cliente = tmux.ClienteDe(v)
	b.centrar = sincronizarTema(true) == "bloques"
	if d := b.objetivo.Dir; d != b.ramaDir || time.Since(b.ramaHora) > 5*time.Second {
		b.rama, b.ramaDir, b.ramaHora = rama(d), d, time.Now()
	}
	if b.aviso != "" && time.Since(b.avisoHora) > 4*time.Second {
		b.aviso = ""
	}
}

func rama(dir string) string {
	if dir == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (b *barra) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		b.ancho, b.alto = msg.Width, msg.Height
	case tickMsg:
		b.contexto()
		return b, tick()
	case hoverMsg:
		if b.hover >= 0 && b.borde && time.Since(b.movido) >= esperaHover {
			b.hover = -1
		}
	case tea.FocusMsg:
		// la barra no se queda con el foco: un clic en ella devuelve el foco al panel de trabajo
		if b.objetivo.ID != "" {
			tmux.Run("select-pane", "-t", b.objetivo.ID)
		}
	case tea.KeyMsg:
		if b.objetivo.ID != "" {
			tmux.Run("select-pane", "-t", b.objetivo.ID)
		}
	case tea.MouseMsg:
		i := b.botonEn(msg.X)
		switch {
		case msg.Action == tea.MouseActionMotion:
			b.hover, b.movido, b.borde = i, time.Now(), enBorde(msg.X, msg.Y, b.ancho, b.alto)
			return b, revisarHover()
		case msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft && i >= 0:
			bt := b.botones[i]
			if bt.disponible(b) {
				bt.accion(b)
			}
		}
	}
	return b, nil
}

func (b *barra) botonEn(x int) int {
	for _, z := range b.zonas {
		if x >= z.ini && x < z.fin {
			return z.boton
		}
	}
	return -1
}

// ---------- dibujo ----------

func estilo(fg, bg lipgloss.Color, negrita bool) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(fg).Background(bg).Bold(negrita)
}

// contenido devuelve el texto de un botón según el modo (0 completo, 1 sin tecla, 2 solo icono).
func (b *barra) contenido(i, modo int, bg lipgloss.Color) (string, int) {
	bt := b.botones[i]
	ok := bt.disponible(b)
	fIcono, fNombre, fTecla := tema.Azul, tema.Texto, tema.Comentario
	switch {
	case !ok:
		fIcono, fNombre, fTecla = tema.Borde, tema.Comentario, tema.Borde
	case i == b.hover:
		fIcono, fNombre, fTecla = tema.Cian, tema.Azul, tema.Tenue
	}
	partes := []struct {
		t string
		c lipgloss.Color
		n bool
	}{{" " + bt.icono + " ", fIcono, false}}
	if modo < 2 {
		partes = append(partes, struct {
			t string
			c lipgloss.Color
			n bool
		}{bt.nombre + " ", fNombre, i == b.hover && ok})
	}
	if modo == 0 && bt.tecla != "" {
		partes = append(partes, struct {
			t string
			c lipgloss.Color
			n bool
		}{bt.tecla + " ", fTecla, false})
	}
	var s strings.Builder
	w := 0
	for _, p := range partes {
		s.WriteString(estilo(p.c, bg, p.n).Render(p.t))
		w += runewidth.StringWidth(p.t)
	}
	return s.String(), w
}

func (b *barra) info() (string, int) {
	partes := []string{}
	if b.rama != "" && b.rama != "HEAD" {
		partes = append(partes, "⎇ "+b.rama)
	}
	n := b.trabajo
	if n == 1 {
		partes = append(partes, "1 panel")
	} else {
		partes = append(partes, strconv.Itoa(n)+" paneles")
	}
	t := " " + strings.Join(partes, "  ·  ") + "  "
	if b.aviso != "" {
		t = " " + b.aviso + "  "
		return estilo(tema.Ambar, tema.Fondo, false).Render(t), runewidth.StringWidth(t)
	}
	tenue := estilo(tema.Tenue, tema.Fondo, false)
	if b.agentes == 0 {
		return tenue.Render(t), runewidth.StringWidth(t)
	}
	// delante, "● 3 agentes" con el punto verde
	cuantos := strconv.Itoa(b.agentes) + " agentes"
	if b.agentes == 1 {
		cuantos = "1 agente"
	}
	resto := " " + cuantos + "  ·" + t
	return estilo(tema.Verde, tema.Fondo, false).Render(" ●") + tenue.Render(resto), 2 + runewidth.StringWidth(resto)
}

func (b *barra) View() string {
	if b.ancho <= 0 || b.alto <= 0 {
		return ""
	}
	cajas := b.alto >= 3 // con 3 filas, botones con borde redondeado
	nombre := " " + b.sesion + " "
	insignia := estilo(tema.Fondo, tema.Azul, true).Render(nombre)
	wIns := runewidth.StringWidth(nombre)
	info, wInfo := b.info()

	// el modo más completo que quepa
	modo := 0
	for ; modo < 2; modo++ {
		total := wIns + 2 + wInfo
		for i := range b.botones {
			_, w := b.contenido(i, modo, tema.Fondo)
			total += w + 1
			if cajas {
				total += 2
			}
		}
		if total <= b.ancho {
			break
		}
	}

	var arriba, medio, abajo strings.Builder
	vacio := func(n int) string { return estilo(tema.Fondo, tema.Fondo, false).Render(strings.Repeat(" ", n)) }
	x := 0
	pon := func(a, m, ab string, w int) {
		arriba.WriteString(a)
		medio.WriteString(m)
		abajo.WriteString(ab)
		x += w
	}
	pon(vacio(1), vacio(1), vacio(1), 1)
	pon(vacio(wIns), insignia, vacio(wIns), wIns)
	pon(vacio(1), vacio(1), vacio(1), 1)
	if b.centrar {
		// ancho de los botones, para empezarlos de modo que queden centrados
		total := 0
		for i := range b.botones {
			_, w := b.contenido(i, modo, tema.Fondo)
			total += w + 1
			if cajas {
				total += 2
			}
		}
		// centrados en la barra, pero sin tapar el texto de la derecha: si no
		// cabe, los botones se corren a la izquierda lo justo
		ini := (b.ancho-total)/2 - x
		if max := b.ancho - wInfo - total - x; ini > max {
			ini = max
		}
		if ini > 0 {
			pon(vacio(ini), vacio(ini), vacio(ini), ini)
		}
	}
	b.zonas = b.zonas[:0]
	for i := range b.botones {
		bg := tema.Fondo
		borde := tema.Borde
		if i == b.hover && b.botones[i].disponible(b) {
			bg, borde = tema.FondoSel, tema.Azul
		}
		txt, w := b.contenido(i, modo, bg)
		ini := x
		if cajas {
			bs := estilo(borde, tema.Fondo, false)
			pon(bs.Render("╭"+strings.Repeat("─", w)+"╮"), bs.Render("│")+txt+bs.Render("│"),
				bs.Render("╰"+strings.Repeat("─", w)+"╯"), w+2)
		} else {
			pon(vacio(w), txt, vacio(w), w)
		}
		b.zonas = append(b.zonas, zona{ini, x, i})
		pon(vacio(1), vacio(1), vacio(1), 1)
	}
	resto := b.ancho - x - wInfo
	if resto < 0 {
		resto = 0
	}
	lineas := []string{
		arriba.String() + vacio(resto+wInfo),
		medio.String() + vacio(resto) + info,
		abajo.String() + vacio(resto+wInfo),
	}
	switch {
	case b.alto == 1:
		return lineas[1]
	case b.alto == 2:
		return lineas[1] + "\n" + lineas[2]
	}
	out := lineas
	for i := 3; i < b.alto; i++ {
		out = append(out, vacio(b.ancho))
	}
	return strings.Join(out, "\n")
}

// ---------- ventana de atajos ----------

type atajos struct{ ancho, alto int }

// Atajos muestra la lista de atajos; la abre el botón "?" en una ventana emergente.
func Atajos() error {
	sincronizarTema(false)
	_, err := tea.NewProgram(&atajos{}, tea.WithAltScreen()).Run()
	return err
}

func (a *atajos) Init() tea.Cmd { return nil }

func (a *atajos) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.ancho, a.alto = msg.Width, msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "enter", "?", "ctrl+c":
			return a, tea.Quit
		}
	}
	return a, nil
}

var listaAtajos = []struct{ seccion, tecla, que string }{
	{"Pestañas", "Alt+t", "nueva pestaña"},
	{"", "Alt+1…9", "ir a la pestaña"},
	{"", "clic ⊞ / ⊟", "juntar en mosaico / separar"},
	{"", "clic ×", "cerrar (pregunta si hay algo en marcha)"},
	{"Paneles", "Alt+\\  Alt+-", "nuevo panel al lado / debajo"},
	{"", "Alt+flechas", "moverse entre paneles"},
	{"", "Alt+z", "ampliar / restaurar"},
	{"", "Alt+x", "sacar el panel a su pestaña"},
	{"", "Alt+s", "separar el mosaico en pestañas"},
	{"", "Alt+w", "cerrar el panel"},
	{"", "título ⤢ ⇱ ×", "ampliar, sacar, cerrar ese panel"},
	{"bht", "Alt+c", "panel de sesiones de Claude"},
	{"", "Alt+g", "panel git: rama, PR y worktrees"},
	{"", "Alt+n", "esta barra"},
	{"", "Alt+u", "ir al Claude que te necesita o que terminó"},
	{"", "Alt+p", "panel de agentes: qué hace cada Claude"},
	{"", "Alt+r", "respaldar en S3 la sesión de este panel (Alt+R: todas)"},
	{"", "Alt+o", "panel nube: traer una sesión de otro equipo"},
	{"", "en el panel", "↑↓ ↵ abrir · / buscar · esc volver · q cerrar"},
	{"tmux", "Ctrl+Espacio", "luego la tecla: igual que Alt+tecla"},
	{"", "Ctrl+b d", "salir sin cerrar nada"},
	{"", "tmux attach", "volver a tu sesión"},
}

func (a *atajos) View() string {
	var out []string
	t := lipgloss.NewStyle().Foreground(tema.Morado).Bold(true)
	k := lipgloss.NewStyle().Foreground(tema.Azul)
	d := lipgloss.NewStyle().Foreground(tema.Texto)
	c := lipgloss.NewStyle().Foreground(tema.Comentario)
	for _, l := range listaAtajos {
		if l.seccion != "" {
			if len(out) > 0 {
				out = append(out, "")
			}
			out = append(out, " "+t.Render(l.seccion))
		}
		out = append(out, "   "+k.Render(runewidth.FillRight(teclas(l.tecla), 16))+d.Render(teclas(l.que)))
	}
	out = append(out, "", " "+c.Render("esc o q para cerrar"))
	return strings.Join(out, "\n")
}
