// Package tmux envuelve las llamadas al binario tmux y coloca los paneles de
// bht: el panel lateral (sesiones de Claude, a la derecha) y la barra inferior.
package tmux

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Ancho del panel lateral en columnas (o un tercio de la ventana si es estrecha).
const Ancho = 44

// Alto de la barra inferior (sin contar la fila de título de panel).
const AltoBarra = 3

// Valores de la opción de panel @bht. Un hueco es un panel vacío que guarda el
// sitio del lateral o de la barra en las pestañas que no estás mirando: al
// cambiar de pestaña la pieza se intercambia con el hueco (swap-pane) y ningún
// panel de trabajo cambia de tamaño, así Claude Code no se redibuja.
const (
	TipoLateral      = "1"
	TipoBarra        = "barra"
	TipoHuecoLateral = "hueco"
	TipoHuecoBarra   = "hueco-barra"
)

// Run ejecuta tmux y devuelve su salida sin el salto de línea final.
// Si BHT_LOG apunta a un archivo, cada llamada que falla se anota ahí.
// versionClaude: en macOS el proceso de Claude Code se llama como su versión
// (el binario es ~/.local/share/claude/versions/2.1.334), no "claude".
var versionClaude = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// EsClaude dice si el comando de un panel es Claude Code.
func EsClaude(comando string) bool {
	return comando == "claude" || versionClaude.MatchString(comando)
}

func Run(args ...string) (string, error) {
	var stderr strings.Builder
	cmd := exec.Command("tmux", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if log := os.Getenv("BHT_LOG"); log != "" {
			if f, e := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); e == nil {
				fmt.Fprintf(f, "%s tmux %q: %v %s\n", time.Now().Format("15:04:05.000"), args, err, strings.TrimSpace(stderr.String()))
				f.Close()
			}
		}
	}
	return strings.TrimRight(string(out), "\n"), err
}

// Panel es un panel de tmux con los datos que usa bht.
type Panel struct {
	ID, Ventana, Indice, Dir, Comando, Sesion, Agente string
	// Lateral y Barra dicen qué sitio ocupa el panel; Hueco, si es solo el
	// hueco que guarda ese sitio y no la pieza de verdad.
	Activo, Ultimo, Lateral, Barra, Hueco bool
}

// DeBht dice si el panel es de bht (pieza o hueco), no de trabajo.
func (p Panel) DeBht() bool { return p.Lateral || p.Barra }

const formato = "#{pane_id}\t#{window_id}\t#{window_index}\t#{pane_current_path}\t#{pane_current_command}\t#{@claude_sesion}\t#{@agente}\t#{pane_active}\t#{pane_last}\t#{@bht}"

func paneles(args ...string) []Panel {
	out, err := Run(append([]string{"list-panes"}, append(args, "-F", formato)...)...)
	if err != nil || out == "" {
		return nil
	}
	var ps []Panel
	for _, l := range strings.Split(out, "\n") {
		c := strings.Split(l, "\t")
		if len(c) < 10 {
			continue
		}
		comando := c[4]
		if EsClaude(comando) {
			comando = "claude"
		}
		ps = append(ps, Panel{ID: c[0], Ventana: c[1], Indice: c[2], Dir: c[3], Comando: comando,
			Sesion: c[5], Agente: c[6], Activo: c[7] == "1", Ultimo: c[8] == "1",
			Lateral: c[9] == TipoLateral || c[9] == TipoHuecoLateral,
			Barra:   c[9] == TipoBarra || c[9] == TipoHuecoBarra,
			Hueco:   c[9] == TipoHuecoLateral || c[9] == TipoHuecoBarra})
	}
	return ps
}

// PanelesVentana lista los paneles de una pestaña, por número de panel.
func PanelesVentana(v string) []Panel { return paneles("-t", v) }

// PanelesSesion lista los paneles de todas las pestañas de la sesión de v.
func PanelesSesion(v string) []Panel { return paneles("-s", "-t", v) }

// Todos lista los paneles de todo el servidor.
func Todos() []Panel { return paneles("-a") }

// VentanaDe devuelve la pestaña donde está un panel.
func VentanaDe(panel string) string {
	v, _ := Run("display-message", "-p", "-t", panel, "#{window_id}")
	return v
}

// ClienteDe devuelve un cliente que esté mirando la pestaña, si lo hay.
func ClienteDe(ventana string) string {
	out, _ := Run("list-clients", "-F", "#{client_name} #{window_id}")
	for _, l := range strings.Split(out, "\n") {
		if c := strings.Fields(l); len(c) == 2 && c[1] == ventana {
			return c[0]
		}
	}
	return ""
}

// buscar devuelve lo que ocupa el sitio del lateral (o de la barra): la pieza
// o su hueco. En una pestaña nunca hay los dos.
func buscar(ps []Panel, barra bool) (Panel, bool) {
	for _, p := range ps {
		if (barra && p.Barra) || (!barra && p.Lateral) {
			return p, true
		}
	}
	return Panel{}, false
}

// pieza devuelve el lateral (o la barra) de verdad, sin contar los huecos.
func pieza(ps []Panel, barra bool) (Panel, bool) {
	for _, p := range ps {
		if !p.Hueco && ((barra && p.Barra) || (!barra && p.Lateral)) {
			return p, true
		}
	}
	return Panel{}, false
}

// hueco devuelve el hueco del lateral (o de la barra).
func hueco(ps []Panel, barra bool) (Panel, bool) {
	for _, p := range ps {
		if p.Hueco && ((barra && p.Barra) || (!barra && p.Lateral)) {
			return p, true
		}
	}
	return Panel{}, false
}

func tipos(barra bool) (pieza, hueco string) {
	if barra {
		return TipoBarra, TipoHuecoBarra
	}
	return TipoLateral, TipoHuecoLateral
}

// Trabajo filtra los paneles que no son de bht.
func Trabajo(ps []Panel) []Panel {
	var t []Panel
	for _, p := range ps {
		if !p.DeBht() {
			t = append(t, p)
		}
	}
	return t
}

func tamano(ventana string) (int, int) {
	g, _ := Run("display-message", "-p", "-t", ventana, "#{window_width} #{window_height}")
	var w, h int
	fmt.Sscan(g, &w, &h)
	return w, h
}

func anchoLateral(ventana string) int {
	w, _ := tamano(ventana)
	if w > 0 && w < Ancho*3 {
		return w / 3
	}
	return Ancho
}

// altoBarra cuenta la fila de título que tmux le pone encima cuando la pestaña
// tiene varios paneles de trabajo, para que la barra conserve sus 3 filas.
func altoBarra(trabajo int) int {
	if trabajo > 1 {
		return AltoBarra + 1
	}
	return AltoBarra
}

// marcar guarda en @bht_w cuántas piezas de bht hay en la pestaña; los hooks
// de ~/.tmux.conf lo restan al decidir si los paneles llevan título.
func marcar(ventana string) {
	n := 0
	for _, p := range PanelesVentana(ventana) {
		if p.DeBht() {
			n++
		}
	}
	if n == 0 {
		Run("set-option", "-w", "-u", "-t", ventana, "@bht_w")
	} else {
		Run("set-option", "-w", "-t", ventana, "@bht_w", strconv.Itoa(n))
	}
}

// ---------- abrir, cerrar, mover ----------

// Alternar (Alt+c para el lateral, Alt+n para la barra):
//   - cerrado: lo abre (el lateral con el foco dentro; la barra sin quitarte el foco)
//   - lateral abierto sin el foco: entra en él; con el foco: lo cierra
//   - barra abierta en esta pestaña: la cierra
//   - abierto en otra pestaña: lo trae
func Alternar(ventana string, barra bool) error {
	p, hay := pieza(PanelesSesion(ventana), barra)
	switch {
	case hay && p.Ventana == ventana && (barra || p.Activo):
		Cerrar(p.ID)
		if barra {
			recordarBarra(false)
		}
		return nil
	case hay && p.Ventana == ventana:
		_, err := Run("select-pane", "-t", p.ID)
		return err
	case hay:
		if err := Mover(p, ventana); err != nil {
			return err
		}
		if !barra {
			Run("select-pane", "-t", p.ID)
		}
		return nil
	default:
		if barra {
			recordarBarra(true)
		}
		return crear(ventana, barra)
	}
}

// Lateral (Alt+c sesiones, Alt+g git) abre el panel lateral en esa vista:
//   - cerrado: lo abre con el foco dentro
//   - abierto en otra vista o sin el foco: cambia de vista y entra
//   - abierto en esa vista y con el foco: lo cierra
//   - abierto en otra pestaña: lo trae
func Lateral(ventana, vista string) error {
	p, hay := pieza(PanelesSesion(ventana), false)
	actual := ""
	if hay {
		if actual, _ = Run("show-options", "-pqv", "-t", p.ID, "@bht_vista"); actual == "" {
			actual = "sesiones"
		}
	}
	switch {
	case hay && p.Ventana == ventana && p.Activo && actual == vista:
		Cerrar(p.ID)
		return nil
	case hay && p.Ventana != ventana:
		if err := Mover(p, ventana); err != nil {
			return err
		}
	case !hay:
		if err := crear(ventana, false); err != nil {
			return err
		}
		if p, hay = pieza(PanelesVentana(ventana), false); !hay {
			return nil
		}
	}
	Run("set-option", "-p", "-t", p.ID, "@bht_vista", vista)
	_, err := Run("select-pane", "-t", p.ID)
	return err
}

func crear(ventana string, barra bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if h, hay := hueco(PanelesVentana(ventana), barra); hay {
		return ocupar(h, barra)
	}
	args := []string{"split-window", "-f", "-t", ventana, "-c", "#{pane_current_path}", "-P", "-F", "#{pane_id}"}
	orden, tipo := "panel", TipoLateral
	if barra {
		args = append(args, "-v", "-d", "-l", strconv.Itoa(AltoBarra))
		orden, tipo = "barra", TipoBarra
	} else {
		args = append(args, "-h", "-l", strconv.Itoa(anchoLateral(ventana)))
	}
	// @bht_w se adelanta para que el hook de títulos ya cuente esta pieza
	ps := PanelesVentana(ventana)
	Run("set-option", "-w", "-t", ventana, "@bht_w", strconv.Itoa(len(ps)-len(Trabajo(ps))+1))
	id, err := Run(append(args, fmt.Sprintf("exec '%s' %s", exe, orden))...)
	if err != nil {
		marcar(ventana)
		return err
	}
	Run("set-option", "-p", "-t", id, "@bht", tipo)
	Run("select-pane", "-t", id, "-T", "bht") // título "bht": resurrect no lo guarda
	marcar(ventana)
	Ordenar(ventana)
	return nil
}

// ocupar convierte un hueco en la pieza de verdad sin tocar el diseño: el
// proceso del hueco se cambia por el del lateral o la barra.
func ocupar(h Panel, barra bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	orden, tipo := "panel", TipoLateral
	if barra {
		orden, tipo = "barra", TipoBarra
	}
	if _, err := Run("respawn-pane", "-k", "-t", h.ID, fmt.Sprintf("exec '%s' %s", exe, orden)); err != nil {
		return err
	}
	_, err = Run("set-option", "-p", "-t", h.ID, "@bht", tipo)
	return err
}

// Cerrar quita una pieza de bht y los huecos que guardaban su sitio en las
// demás pestañas.
//
// Los huecos se quitan antes que la pieza: si quien llama es la propia pieza
// (q en el panel), muere al cerrarse y no llegaría a hacerlo.
func Cerrar(id string) {
	v := VentanaDe(id)
	for _, q := range PanelesSesion(id) {
		if q.ID == id && !q.Hueco {
			quitarHuecos(id, q.Barra)
		}
	}
	Run("kill-pane", "-t", id)
	if v != "" {
		marcar(v)
	}
}

// quitarHuecos cierra los huecos del lateral (o de la barra) en la sesión de t.
func quitarHuecos(t string, barra bool) {
	for _, q := range PanelesSesion(t) {
		if q.Hueco && q.Barra == barra {
			Run("kill-pane", "-t", q.ID)
			marcar(q.Ventana)
		}
	}
}

// Limpiar cierra la pestaña si solo le quedan huecos (por ejemplo, al llevar
// su último panel a un mosaico). Lo llama el hook window-layout-changed.
func Limpiar(ventana string) {
	ps := PanelesVentana(ventana)
	if len(ps) == 0 {
		return
	}
	for _, p := range ps {
		if !p.Hueco {
			return
		}
	}
	Run("kill-window", "-t", ventana)
}

// Hueco mantiene vivo un panel vacío hasta que tmux lo cierre.
func Hueco() {
	fmt.Print("\033[?25l") // sin cursor
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	<-c
}

// Mover lleva una pieza de bht a otra pestaña cambiándola por el hueco que
// guarda su sitio. Si la pestaña aún no tiene hueco (primera visita), se crea
// uno: es el único momento en que sus paneles de trabajo cambian de tamaño.
func Mover(p Panel, ventana string) error {
	ps := PanelesVentana(ventana)
	h, hay := hueco(ps, p.Barra)
	if !hay {
		t := Trabajo(ps)
		if len(t) == 0 {
			return nil
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		args := []string{"split-window", "-d", "-f", "-t", t[0].ID, "-P", "-F", "#{pane_id}"}
		if p.Barra {
			args = append(args, "-v", "-l", strconv.Itoa(altoBarra(len(t))))
		} else {
			args = append(args, "-h", "-l", strconv.Itoa(anchoLateral(ventana)))
		}
		// @bht_w se adelanta para que el hook de títulos ya cuente el hueco
		Run("set-option", "-w", "-t", ventana, "@bht_w", strconv.Itoa(len(ps)-len(t)+1))
		id, err := Run(append(args, fmt.Sprintf("exec '%s' hueco", exe))...)
		if err != nil {
			marcar(ventana)
			return err
		}
		_, tipo := tipos(p.Barra)
		Run("set-option", "-p", "-t", id, "@bht", tipo)
		Run("select-pane", "-t", id, "-T", "bht") // título "bht": resurrect no lo guarda
		h = Panel{ID: id}
	}
	_, err := Run("swap-pane", "-d", "-s", p.ID, "-t", h.ID)
	// la pieza se lleva su @bht y el hueco el suyo: se cambian de sitio
	if !hay {
		marcar(ventana)
		Ordenar(ventana)
	} else if !enSuSitio(p.ID, ventana, p.Barra) {
		Ordenar(ventana)
	}
	return err
}

// enSuSitio dice si la pieza ya tiene el tamaño que le toca en la pestaña.
func enSuSitio(id, ventana string, barra bool) bool {
	g := geometria(id)
	if barra {
		return g.h == altoBarra(len(Trabajo(PanelesVentana(ventana))))
	}
	return g.w == anchoLateral(ventana)
}

// Seguir trae el lateral y la barra a la pestaña que acabas de abrir. Si la
// barra se dejó abierta y no está (por ejemplo, tras reiniciar tmux), la abre.
//
// Si la pieza ya no existe (por ejemplo, se cerró la pestaña donde estaba):
// la barra recordada se abre de nuevo, ocupando el hueco de esta pestaña si lo
// hay (los de las demás siguen sirviendo); los huecos del lateral sobran.
func Seguir(ventana string) {
	// al arrancar tmux, continuum restaura las pestañas una a una y cada cambio
	// de pestaña lanza un `bht seguir`: sin candado, todos ven que no hay barra
	// y cada uno crea la suya
	defer candado("seguir")()
	for _, barra := range []bool{false, true} {
		ps := PanelesSesion(ventana)
		quitarRepetidas(ps, ventana, barra)
		ps = PanelesSesion(ventana)
		p, hay := pieza(ps, barra)
		switch {
		case hay && p.Ventana != ventana:
			Mover(p, ventana)
		case !hay && barra && BarraRecordada():
			crear(ventana, true)
		case !hay:
			quitarHuecos(ventana, barra)
		}
	}
}

// quitarRepetidas cierra las piezas de más: debe haber un lateral y una barra
// por sesión como mucho. Se queda con la de esta pestaña, si la hay.
func quitarRepetidas(ps []Panel, ventana string, barra bool) {
	var piezas []Panel
	for _, p := range ps {
		if !p.Hueco && ((barra && p.Barra) || (!barra && p.Lateral)) {
			piezas = append(piezas, p)
		}
	}
	if len(piezas) < 2 {
		return
	}
	queda := 0
	for i, p := range piezas {
		if p.Ventana == ventana {
			queda = i
			break
		}
	}
	for i, p := range piezas {
		if i != queda {
			Cerrar(p.ID)
		}
	}
}

// candado pone en fila las órdenes de bht con el mismo nombre, también entre
// procesos. Devuelve la función que lo suelta.
func candado(nombre string) func() {
	f, err := os.OpenFile(filepath.Join(os.TempDir(), fmt.Sprintf("bht-%d-%s.lock", os.Getuid(), nombre)), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX) != nil {
		f.Close()
		return func() {}
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}
}

// La barra se recuerda abierta o cerrada en ~/.config/bht/barra.
func archivoBarra() string {
	dir := os.Getenv("BHT_CONFIG_DIR")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config", "bht")
	}
	return filepath.Join(dir, "barra")
}

// BarraRecordada dice si la barra se dejó abierta.
func BarraRecordada() bool {
	b, err := os.ReadFile(archivoBarra())
	return err == nil && strings.TrimSpace(string(b)) == "1"
}

func recordarBarra(abierta bool) {
	v := "0\n"
	if abierta {
		v = "1\n"
	}
	os.MkdirAll(filepath.Dir(archivoBarra()), 0o755)
	os.WriteFile(archivoBarra(), []byte(v), 0o644)
}

// ---------- colocación ----------

// Ordenar deja cada cosa en su sitio: en un mosaico, la cuadrícula de paneles
// de trabajo; el lateral a la derecha a toda altura; la barra abajo a todo el ancho.
func Ordenar(ventana string) {
	// el hook de tmux y bht pueden pedirlo a la vez: si dos recolocaciones se
	// cruzan, los intercambios de paneles se pisan. Un candado las pone en fila.
	defer candado("orden")()
	if z, _ := Run("display-message", "-p", "-t", ventana, "#{window_zoomed_flag}"); z == "1" {
		return // con un panel ampliado no se toca nada
	}
	if m, _ := Run("show-options", "-wqv", "-t", ventana, "@mosaico"); m != "" {
		if cuadricula(ventana) == nil {
			return
		}
	}
	ps := PanelesVentana(ventana)
	lat, hayLat := buscar(ps, false)
	bar, hayBar := buscar(ps, true)
	t := Trabajo(ps)
	if len(t) == 0 {
		return
	}
	W, H := tamano(ventana)
	la := anchoLateral(ventana)
	if hayLat {
		g := geometria(lat.ID)
		limite := H
		if hayBar {
			limite = H - altoBarra(len(t)) - 1
		}
		if !(g.x+g.w == W && g.y <= 1 && g.y+g.h >= limite) {
			Run("join-pane", "-d", "-h", "-f", "-l", strconv.Itoa(la), "-s", lat.ID, "-t", t[0].ID)
			g = geometria(lat.ID)
		}
		if g.w != la {
			Run("resize-pane", "-t", lat.ID, "-x", strconv.Itoa(la))
		}
	}
	if hayBar {
		ab := altoBarra(len(t))
		g := geometria(bar.ID)
		if !(g.x == 0 && g.w == W && g.y+g.h == H) {
			Run("join-pane", "-d", "-v", "-f", "-l", strconv.Itoa(ab), "-s", bar.ID, "-t", t[0].ID)
			g = geometria(bar.ID)
		}
		if g.h != ab {
			Run("resize-pane", "-t", bar.ID, "-y", strconv.Itoa(ab))
		}
	}
}

type geo struct{ x, y, w, h int }

func geometria(id string) geo {
	s, _ := Run("display-message", "-p", "-t", id, "#{pane_left} #{pane_top} #{pane_width} #{pane_height}")
	var g geo
	fmt.Sscan(s, &g.x, &g.y, &g.w, &g.h)
	return g
}

// cuadricula coloca los paneles de trabajo en filas iguales (las de arriba con
// uno más si no es exacto), con el lateral a la derecha y la barra abajo.
// tmux no sabe hacerlo solo: su "tiled" cuenta las piezas de bht como celdas.
func cuadricula(ventana string) error {
	// swap-pane -d le pasa el foco al otro panel si el que se mueve era el
	// activo: se guarda el panel con el foco y se devuelve al terminar.
	activo, _ := Run("display-message", "-p", "-t", ventana, "#{pane_id}")
	defer func() {
		if ahora, _ := Run("display-message", "-p", "-t", ventana, "#{pane_id}"); activo != "" && ahora != activo {
			Run("select-pane", "-t", activo)
		}
	}()
	// select-layout reparte las celdas por número de panel, no por su id:
	// la barra tiene que ser el último panel y el lateral el anterior.
	for _, barra := range []bool{true, false} {
		ps := PanelesVentana(ventana)
		p, hay := buscar(ps, barra)
		if !hay {
			continue
		}
		pos := len(ps) - 1
		if !barra {
			if _, hayBar := buscar(ps, true); hayBar {
				pos--
			}
		}
		if ps[pos].ID != p.ID {
			if _, err := Run("swap-pane", "-d", "-s", p.ID, "-t", ps[pos].ID); err != nil {
				return err
			}
		}
	}
	ps := PanelesVentana(ventana)
	lat, hayLat := buscar(ps, false)
	bar, hayBar := buscar(ps, true)
	var ids []string
	for _, p := range Trabajo(ps) {
		ids = append(ids, strings.TrimPrefix(p.ID, "%"))
	}
	n := len(ids)
	if n == 0 {
		return fmt.Errorf("sin paneles de trabajo")
	}
	W, H := tamano(ventana)
	if W <= 0 || H <= 0 {
		return fmt.Errorf("tamaño de ventana desconocido")
	}
	arriba := H // alto de la zona de trabajo y del lateral
	ab := altoBarra(n)
	if hayBar {
		arriba = H - ab - 1
	}
	iz := W // ancho de la zona de trabajo
	la := anchoLateral(ventana)
	if hayLat {
		iz = W - la - 1
	}
	if iz < n || arriba < 3 {
		return fmt.Errorf("ventana demasiado pequeña")
	}
	l := rejilla(ids, iz, arriba)
	if hayLat {
		l = fmt.Sprintf("%dx%d,0,0{%s,%dx%d,%d,0,%s}", W, arriba, l, la, arriba, iz+1, strings.TrimPrefix(lat.ID, "%"))
	}
	if hayBar {
		l = fmt.Sprintf("%dx%d,0,0[%s,%dx%d,0,%d,%s]", W, H, l, W, ab, arriba+1, strings.TrimPrefix(bar.ID, "%"))
	}
	_, err := Run("select-layout", "-t", ventana, fmt.Sprintf("%04x,%s", sumaLayout(l), l))
	return err
}

// rejilla arma el layout de n paneles en filas iguales dentro de ancho x alto.
func rejilla(ids []string, ancho, alto int) string {
	n := len(ids)
	filas, cols := 1, 1
	for filas*cols < n {
		filas++
		if filas*cols < n {
			cols++
		}
	}
	porFila := make([]int, filas)
	for i := range porFila {
		porFila[i] = n / filas
		if i < n%filas {
			porFila[i]++
		}
	}
	altos := repartir(alto, filas)
	var filasTxt []string
	k, y := 0, 0
	for f, cuantos := range porFila {
		var celdas []string
		x := 0
		for _, a := range repartir(ancho, cuantos) {
			celdas = append(celdas, fmt.Sprintf("%dx%d,%d,%d,%s", a, altos[f], x, y, ids[k]))
			k++
			x += a + 1
		}
		if len(celdas) == 1 {
			filasTxt = append(filasTxt, celdas[0])
		} else {
			filasTxt = append(filasTxt, fmt.Sprintf("%dx%d,0,%d{%s}", ancho, altos[f], y, strings.Join(celdas, ",")))
		}
		y += altos[f] + 1
	}
	if len(filasTxt) == 1 {
		return filasTxt[0]
	}
	return fmt.Sprintf("%dx%d,0,0[%s]", ancho, alto, strings.Join(filasTxt, ","))
}

// repartir divide un total entre n partes separadas por bordes de 1 celda.
func repartir(total, n int) []int {
	util := total - (n - 1)
	out := make([]int, n)
	for i := range out {
		out[i] = util / n
		if i < util%n {
			out[i]++
		}
	}
	return out
}

// sumaLayout es la suma de control que tmux exige delante de un layout.
func sumaLayout(l string) uint16 {
	var c uint16
	for i := 0; i < len(l); i++ {
		c = (c >> 1) + ((c & 1) << 15)
		c += uint16(l[i])
	}
	return c
}
