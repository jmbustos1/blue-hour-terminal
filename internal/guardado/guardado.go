// Package guardado ajusta lo que guarda tmux-resurrect y, al restaurar,
// reanuda los Claude Code que había en cada panel.
//
// Al guardar (hook post-save-layout), Limpiar quita los paneles de bht y
// anota en cada panel de Claude la orden que lo reanuda:
//
//	CLAUDE_CONFIG_DIR=/home/x/.claude-work claude --resume <sesión>
//
// Al restaurar (hook post-restore-all), Reanudar escribe esa orden en el
// panel que resurrect creó para él. resurrect no la lanza por su cuenta:
// "claude" no está en su lista de programas.
package guardado

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/jmbustos1/blue-hour-terminal/internal/progreso"
	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
)

// Columnas de una línea "pane" del guardado de tmux-resurrect.
const (
	cSesion  = 1
	cVentana = 2
	cIndice  = 5
	cTitulo  = 6
	cDir     = 7
	cComando = 9
	cOrden   = 10
	columnas = 11
)

// Limpiar devuelve el guardado sin los paneles de bht, con las líneas de
// título vacío reparadas y, en los paneles de Claude, la orden que da
// orden(sesión, pestaña, índice) si no es vacía.
func Limpiar(texto string, orden func(sesion, ventana, indice string) string) string {
	var quedan []string
	for _, l := range strings.Split(texto, "\n") {
		c := strings.Split(l, "\t")
		if c[0] != "pane" || len(c) != columnas {
			quedan = append(quedan, l)
			continue
		}
		c = reparar(c)
		if c[cTitulo] == "bht" {
			continue
		}
		if tmux.EsClaude(c[cComando]) && orden != nil {
			if o := orden(c[cSesion], c[cVentana], c[cIndice]); o != "" {
				c[cOrden] = ":" + o
			}
		}
		quedan = append(quedan, strings.Join(c, "\t"))
	}
	return strings.Join(quedan, "\n")
}

// reparar: resurrect lee sus columnas separadas por tabuladores con read, que
// se salta las vacías. Un panel sin título queda con todo corrido una columna
// (la carpeta en el título, y se restaura en la carpeta equivocada). Se le
// pone un título de un espacio.
func reparar(c []string) []string {
	if strings.HasPrefix(c[cDir], ":") || !strings.HasPrefix(c[cTitulo], ":") {
		return c
	}
	return []string{c[0], c[1], c[2], c[3], c[4], c[5], " ", c[6], c[7], c[8], ":"}
}

// ---------- al guardar: qué Claude hay en cada panel ----------

// Buscador encuentra la orden que reanuda el Claude de un panel.
type Buscador struct {
	Home     string
	procesos map[int]progreso.Proceso
}

func NuevoBuscador(home string) *Buscador { return &Buscador{Home: home} }

// Orden mira el panel en tmux y devuelve la orden para reanudar su Claude, o
// "" si en el panel no hay ninguno.
func (b *Buscador) Orden(sesion, ventana, indice string) string {
	perfil, anotada, args, dir, titulo, ok := b.panel(sesion + ":" + ventana + "." + indice)
	if !ok {
		return ""
	}
	return b.orden(perfil, anotada, args, dir, titulo)
}

// Sesion dice qué conversación tiene el Claude de un panel (un objetivo de
// tmux, como %3): la carpeta de su perfil y el archivo de la conversación.
// ruta es "" si en el panel no hay un Claude o no se sabe cuál es su sesión.
func (b *Buscador) Sesion(objetivo string) (perfil, ruta string) {
	perfil, anotada, args, dir, titulo, ok := b.panel(objetivo)
	if !ok {
		return "", ""
	}
	if perfil == "" {
		perfil = filepath.Join(b.Home, ".claude")
	}
	_, ruta = resolver(filepath.Join(perfil, "projects"), anotada, args, dir, titulo)
	return perfil, ruta
}

// panel mira un panel en tmux: el perfil de su Claude (CLAUDE_CONFIG_DIR, ""
// si es el de por defecto), la sesión que anotó el hook, la orden del proceso,
// su carpeta y su título. ok es false si en el panel no hay un Claude.
func (b *Buscador) panel(objetivo string) (perfil, anotada, args, dir, titulo string, ok bool) {
	out, err := tmux.Run("display-message", "-p", "-t", objetivo,
		"#{pane_pid}\t#{@claude_sesion}\t#{pane_current_path}\t#{pane_title}")
	if err != nil {
		return
	}
	c := strings.SplitN(out, "\t", 4)
	if len(c) < 4 {
		return
	}
	if b.procesos == nil {
		b.procesos = progreso.Procesos()
	}
	p, hay := claudeBajo(b.procesos, atoi(c[0]))
	if !hay {
		return
	}
	return progreso.Entorno(p.PID)["CLAUDE_CONFIG_DIR"], c[1], p.Args, c[2], c[3], true
}

// resolver busca la conversación de un Claude: la que anotó el hook, la de su
// orden (--resume) o, si no, la del proyecto cuyo título es el del panel.
func resolver(proyectos, anotada, args, dir, titulo string) (sesion, ruta string) {
	for _, s := range []string{anotada, progreso.SesionDeArgs(args)} {
		if r := transcripcion(proyectos, s); r != "" {
			return s, r
		}
	}
	return porTitulo(proyectos, dir, titulo)
}

// orden arma la orden con lo que se sabe del panel: el perfil del proceso, la
// sesión que anotó el hook, la orden del proceso, su carpeta y su título.
func (b *Buscador) orden(perfil, anotada, args, dir, titulo string) string {
	carpeta := perfil
	if carpeta == "" {
		carpeta = filepath.Join(b.Home, ".claude")
	}
	sesion, ruta := resolver(filepath.Join(carpeta, "projects"), anotada, args, dir, titulo)
	o := "claude --resume"
	if sesion != "" {
		o += " " + sesion
	}
	if perfil != "" {
		o = "CLAUDE_CONFIG_DIR=" + comillas(perfil) + " " + o
	}
	// La sesión es de otra carpeta (Claude cambió de carpeta al trabajar):
	// --resume solo la encuentra desde la carpeta donde se creó.
	if ruta != "" && filepath.Base(filepath.Dir(ruta)) != progreso.CarpetaProyecto(dir) {
		t := &progreso.Transcripcion{Ruta: ruta, Sesion: sesion}
		t.Leer()
		if t.Cwd != "" && progreso.CarpetaProyecto(t.Cwd) == filepath.Base(filepath.Dir(ruta)) {
			o = "cd " + comillas(t.Cwd) + " && " + o
		}
	}
	return o
}

// claudeBajo: el proceso de Claude Code que corre en un panel (el del panel o
// uno de sus descendientes).
func claudeBajo(ps map[int]progreso.Proceso, raiz int) (progreso.Proceso, bool) {
	hijos := map[int][]int{}
	for _, p := range ps {
		hijos[p.PPID] = append(hijos[p.PPID], p.PID)
	}
	cola, vistos := []int{raiz}, map[int]bool{}
	for len(cola) > 0 {
		pid := cola[0]
		cola = cola[1:]
		if vistos[pid] {
			continue
		}
		vistos[pid] = true
		if p, ok := ps[pid]; ok && p.EsClaude() {
			return p, true
		}
		cola = append(cola, hijos[pid]...)
	}
	return progreso.Proceso{}, false
}

var idSesion = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// transcripcion: el archivo de una sesión dentro de un perfil, o "".
func transcripcion(proyectos, sesion string) string {
	if !idSesion.MatchString(sesion) {
		return ""
	}
	r, _ := filepath.Glob(filepath.Join(proyectos, "*", sesion+".jsonl"))
	if len(r) == 0 {
		return ""
	}
	return r[0]
}

// porTitulo busca la sesión del proyecto cuyo título es el del panel (Claude
// Code pone "✳ título" en el panel). Solo vale si hay una única.
func porTitulo(proyectos, dir, titulo string) (sesion, ruta string) {
	titulo = sinMarca(titulo)
	if titulo == "" || dir == "" {
		return "", ""
	}
	archivos, _ := filepath.Glob(filepath.Join(proyectos, progreso.CarpetaProyecto(dir), "*.jsonl"))
	for _, a := range archivos {
		s := strings.TrimSuffix(filepath.Base(a), ".jsonl")
		t := &progreso.Transcripcion{Ruta: a, Sesion: s}
		t.Leer()
		if t.Titulo != titulo {
			continue
		}
		if sesion != "" {
			return "", "" // dos con el mismo título: no se sabe cuál
		}
		sesion, ruta = s, a
	}
	return sesion, ruta
}

// sinMarca quita el símbolo que Claude Code pone delante del título.
func sinMarca(titulo string) string {
	r := []rune(strings.TrimSpace(titulo))
	if len(r) > 1 && !unicode.IsLetter(r[0]) && !unicode.IsDigit(r[0]) && r[1] == ' ' {
		return strings.TrimSpace(string(r[2:]))
	}
	return string(r)
}

var simple = regexp.MustCompile(`^[A-Za-z0-9_./:@%+=-]+$`)

// comillas deja un texto listo para la shell.
func comillas(s string) string {
	if simple.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// ---------- al restaurar ----------

// esReanudar reconoce las órdenes que escribe Limpiar; ninguna otra se lanza.
var esReanudar = regexp.MustCompile(`^(cd \S.* && )?(CLAUDE_CONFIG_DIR=\S+ )?claude --resume( [0-9a-f-]{36})?$`)

// Ordenes lee del guardado la orden de cada panel de Claude, por
// "sesión:pestaña.índice".
func Ordenes(texto string) map[string]string {
	os := map[string]string{}
	for _, l := range strings.Split(texto, "\n") {
		c := strings.Split(l, "\t")
		if c[0] != "pane" || len(c) != columnas {
			continue
		}
		if o := strings.TrimPrefix(c[cOrden], ":"); esReanudar.MatchString(o) {
			os[c[cSesion]+":"+c[cVentana]+"."+c[cIndice]] = o
		}
	}
	return os
}

// resurrect crea cada panel restaurado con "cat '…/pane_contents/pane-<sesión>:
// <pestaña>.<índice>'; exec <shell>": de ahí sale qué panel guardado es.
var panelGuardado = regexp.MustCompile(`pane_contents/+pane-([^']+)'`)

// PanelGuardado devuelve "sesión:pestaña.índice" del panel guardado que
// resurrect restauró con esta orden de arranque, o "".
func PanelGuardado(arranque string) string {
	if m := panelGuardado.FindStringSubmatch(arranque); m != nil {
		return m[1]
	}
	return ""
}

// conSesion: la orden reanuda una conversación concreta (no abre el selector).
var conSesion = regexp.MustCompile(`claude --resume [0-9a-f-]{36}$`)

var shell = regexp.MustCompile(`^-?(bash|zsh|sh|dash|fish|ksh)$`)

// Reanudar escribe en cada panel recién restaurado la orden que reanuda su
// Claude, y borra antes el texto restaurado si Claude lo va a pintar otra vez. Cada panel se mira una sola vez (@bht_reanudado): los índices del
// guardado cambian con el tiempo y dejarían de corresponder.
func Reanudar(archivo string) (int, error) {
	b, err := os.ReadFile(archivo)
	if err != nil {
		return 0, err
	}
	ordenes := Ordenes(string(b))
	out, err := tmux.Run("list-panes", "-a", "-F",
		"#{pane_id}\t#{@bht_reanudado}\t#{pane_current_command}\t#{pane_start_command}")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, l := range strings.Split(out, "\n") {
		c := strings.SplitN(l, "\t", 4)
		if len(c) < 4 || c[1] != "" {
			continue
		}
		clave := PanelGuardado(c[3])
		if clave == "" {
			continue
		}
		tmux.Run("set-option", "-p", "-t", c[0], "@bht_reanudado", "1")
		o, ok := ordenes[clave]
		if !ok || !shell.MatchString(c[2]) {
			continue
		}
		// Con la sesión conocida, Claude vuelve a pintar la conversación al
		// reanudar: el texto que restauró resurrect quedaría repetido, y con
		// el ancho que tenía el panel al guardar. Se quita antes.
		if conSesion.MatchString(o) {
			tmux.Run("send-keys", "-t", c[0], "-R")
			tmux.Run("clear-history", "-t", c[0])
		}
		tmux.Run("send-keys", "-t", c[0], "-l", o)
		tmux.Run("send-keys", "-t", c[0], "Enter")
		n++
	}
	return n, nil
}

// UltimoGuardado: el archivo "last" de tmux-resurrect, donde él lo busca
// (@resurrect-dir, ~/.tmux/resurrect o la carpeta de datos XDG).
func UltimoGuardado(home string) string {
	dir, _ := tmux.Run("show-option", "-gqv", "@resurrect-dir")
	switch {
	case dir != "":
		dir = strings.ReplaceAll(strings.ReplaceAll(dir, "$HOME", home), "~", home)
	case existe(filepath.Join(home, ".tmux", "resurrect")):
		dir = filepath.Join(home, ".tmux", "resurrect")
	default:
		datos := os.Getenv("XDG_DATA_HOME")
		if datos == "" {
			datos = filepath.Join(home, ".local", "share")
		}
		dir = filepath.Join(datos, "tmux", "resurrect")
	}
	return filepath.Join(dir, "last")
}

func existe(ruta string) bool {
	st, err := os.Stat(ruta)
	return err == nil && st.IsDir()
}
