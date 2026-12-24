// Package estilo pone en tmux el aspecto de bht: los colores del tema y el
// estilo, "clasico" (paneles con bordes finos) o "bloques" (paneles como
// bloques separados por una franja oscura, con una franja de título y los
// botones a la derecha).
//
// Tema y estilo se guardan en ~/.config/bht/config.yml y bht.conf los vuelve a
// aplicar al arrancar tmux con `bht estilo aplicar`. Todos los colores de tmux
// salen de aquí: bht.conf y barra.sh no tienen colores propios.
package estilo

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
)

// Nombres válidos.
var Nombres = []string{"clasico", "bloques"}

// Guardado devuelve el estilo elegido ("bloques" si no hay ninguno).
func Guardado() string {
	if e := tema.LeerConfig().Estilo; valido(e) {
		return e
	}
	return "bloques"
}

func valido(n string) bool {
	for _, v := range Nombres {
		if v == n {
			return true
		}
	}
	return false
}

// Elegir guarda el estilo y lo aplica en vivo.
func Elegir(nombre string) error {
	if !valido(nombre) {
		return fmt.Errorf("estilo desconocido %q (opciones: %s)", nombre, strings.Join(Nombres, ", "))
	}
	c := tema.LeerConfig()
	c.Estilo = nombre
	if err := tema.GuardarConfig(c); err != nil {
		return err
	}
	return Aplicar()
}

// ElegirTema guarda el tema y lo aplica en vivo.
func ElegirTema(nombre string) error {
	c := tema.LeerConfig()
	if _, err := tema.Cargar(nombre, c.Colores); err != nil {
		return err
	}
	c.Tema = nombre
	if err := tema.GuardarConfig(c); err != nil {
		return err
	}
	if err := Aplicar(); err != nil {
		return err
	}
	// la barra de pestañas se redibuja con los colores nuevos
	tmux.Run("run-shell", "-b", "~/.config/bht/tmux/barra.sh")
	return nil
}

// Aplicar pone en tmux el tema y el estilo guardados, en una sola llamada (un
// solo redibujado). Si el tema tiene un error, aplica el tema por defecto y lo avisa.
func Aplicar() error {
	p, c, errTema := tema.Actual()
	nombre := Guardado()
	ops := Opciones(nombre, p)
	vte := esVTE()
	if vte {
		ops = sinColorDeTexto(ops, p["texto"])
	}
	ops = append(ops,
		[]string{"@bht_estilo", nombre},
		// marca que las interfaces comparan para recargar los colores
		[]string{"@bht_tema", c.Tema + ":" + strconv.FormatInt(time.Now().UnixNano(), 36)},
	)
	var args []string
	for _, o := range ops {
		if len(args) > 0 {
			args = append(args, ";")
		}
		args = append(args, "set-option", "-g", o[0], o[1])
	}
	if _, err := tmux.Run(args...); err != nil {
		return fmt.Errorf("tmux: %w", err)
	}
	if vte {
		ColoresTerminal("", false)
	}
	if errTema != nil {
		return fmt.Errorf("config.yml: %w (se usa %s)", errTema, tema.PorDefecto)
	}
	return nil
}

// ---------- terminales VTE (gnome-terminal y derivados) ----------
//
// VTE solo atenúa el texto tenue (SGR 2: las sugerencias de Claude Code, por
// ejemplo) si lleva el color por defecto del terminal o uno de los 16 básicos.
// Con fg en window-style, tmux manda ese texto con un color RGB y VTE lo deja
// sin atenuar. En VTE el color del texto no va en window-style: se le pone al
// terminal como su color por defecto (OSC 10), junto con el fondo (OSC 11),
// hacia el que VTE atenúa.

// esVTE: tmux arrancó dentro de un terminal VTE.
func esVTE() bool {
	out, _ := tmux.Run("show-environment", "-g", "VTE_VERSION")
	return strings.HasPrefix(out, "VTE_VERSION=")
}

// sinColorDeTexto quita el color del texto del estilo de los paneles.
func sinColorDeTexto(ops [][]string, texto string) [][]string {
	sale := make([][]string, len(ops))
	for i, o := range ops {
		if o[0] == "window-style" || o[0] == "window-active-style" {
			o = []string{o[0], strings.Replace(o[1], ",fg="+texto, "", 1)}
		}
		sale[i] = o
	}
	return sale
}

// secuencia devuelve lo que se escribe en el terminal: poner el texto y el
// fondo por defecto, o devolverlos a los del perfil.
func secuencia(texto, fondo string, quitar bool) string {
	if quitar {
		return "\033]110\033\\\033]111\033\\"
	}
	return "\033]10;" + texto + "\033\\\033]11;" + fondo + "\033\\"
}

// ColoresTerminal pone en el terminal de un cliente de tmux (o en todos, si
// tty es "") el texto y el fondo del tema como colores por defecto; con quitar,
// vuelve a los del perfil. Fuera de VTE no hace nada.
func ColoresTerminal(tty string, quitar bool) error {
	if !esVTE() {
		return nil
	}
	ttys := []string{tty}
	if tty == "" {
		out, _ := tmux.Run("list-clients", "-F", "#{client_tty}")
		ttys = strings.Fields(out)
	}
	p, _, _ := tema.Actual()
	fondo := p["fondo"]
	if Guardado() == "bloques" {
		fondo = p["fondo_alto"]
	}
	s := secuencia(p["texto"], fondo, quitar)
	var primero error
	for _, t := range ttys {
		if !strings.HasPrefix(t, "/dev/") {
			continue
		}
		f, err := os.OpenFile(t, os.O_WRONLY|syscall.O_NOCTTY, 0)
		if err == nil {
			_, err = f.WriteString(s)
			f.Close()
		}
		if err != nil && primero == nil {
			primero = err
		}
	}
	return primero
}

// Opciones devuelve las opciones de tmux de un estilo con una paleta.
func Opciones(estilo string, p tema.Paleta) [][]string {
	ops := [][]string{
		{"status-style", "bg=" + p["fondo_oscuro"] + ",fg=" + p["comentario"]},
		{"message-style", "bg=" + p["superficie"] + ",fg=" + p["acento"]},
		{"message-command-style", "bg=" + p["superficie"] + ",fg=" + p["acento"]},
		{"menu-style", "bg=" + p["fondo_alto"] + ",fg=" + p["texto"]},
		{"menu-selected-style", "bg=" + p["seleccion"] + ",fg=" + p["acento"]},
		{"menu-border-style", "fg=" + p["borde"]},
		{"popup-border-style", "fg=" + p["borde"]},
		{"mode-style", "bg=" + p["seleccion"] + ",fg=" + p["texto"]},
		// valor inicial de una pestaña nueva, hasta que barra.sh redibuja la barra
		{"window-status-format", "#[bg=" + p["fondo_alto"] + ",fg=" + p["tenue"] + "]  #I #{p16:#{=/15/…:window_name}}  " +
			"#[range=user|kill#{window_id}] × #[norange]#[fg=" + p["borde"] + "]│" +
			"#{?window_end_flag,#[range=user|new]#[fg=" + p["acento"] + "]  +  #[norange],}"},
		{"window-status-current-format", "#[bg=" + p["superficie"] + ",fg=" + p["texto"] + ",bold]  #I #{p16:#{=/15/…:window_name}}  " +
			"#[nobold]#[range=user|kill#{window_id}] × #[norange]#[bg=" + p["fondo_alto"] + ",fg=" + p["borde"] + "]│" +
			"#{?window_end_flag,#[range=user|new]#[fg=" + p["acento"] + "]  +  #[norange],}"},
	}
	// barra.sh lee los colores de estas opciones
	for _, r := range tema.Roles {
		ops = append(ops, []string{"@bht_c_" + r, p[r]})
	}
	// Claude Code: en macOS su proceso se llama como su versión (2.1.334)
	nombrePanel := "#{?#{m/r:^(claude|[0-9]+[.][0-9]+[.][0-9]+)$,#{pane_current_command}},#{pane_title},#{b:pane_current_path}}"
	if estilo != "bloques" {
		// bordes finos del mismo color (sin resaltar el activo con el borde, que
		// con 4 paneles dibuja una cruz); el activo se distingue por su título
		formato := "#{?#{@bht},,#{?pane_active,#[fg=" + p["acento"] + "]#[bold],#[fg=" + p["comentario"] + "]} " +
			"#{?#{==:#{@agente},espera},#[fg=" + p["ambar"] + "]● ," +
			"#{?#{==:#{@agente},listo},#[fg=" + p["verde"] + "]● ," +
			"#{?#{==:#{@agente},trabajando},○ ,}}}" + nombrePanel + " #[nobold]#[fg=" + p["tenue"] + "]" +
			"#[range=control|1]#[bg=" + p["superficie"] + "] ⤢ #[norange]#[bg=default] " +
			"#[range=control|2]#[bg=" + p["superficie"] + "] ⇱ #[norange]#[bg=default] " +
			"#[range=control|0]#[bg=" + p["superficie"] + "] × #[norange]#[bg=default] #[default]}"
		return append(ops,
			[]string{"pane-border-lines", "single"},
			// el fondo del borde sale del tema, no del terminal (que puede ser de otro color)
			[]string{"pane-border-style", "fg=" + p["borde"] + ",bg=" + p["fondo"]},
			[]string{"pane-active-border-style", "fg=" + p["borde"] + ",bg=" + p["fondo"]},
			// también el color del texto: el perfil del terminal puede ser claro
			// (texto negro), y quedaría negro sobre el fondo oscuro del tema
			// (en VTE va aparte: ver sinColorDeTexto)
			[]string{"window-style", "bg=" + p["fondo"] + ",fg=" + p["texto"]},
			[]string{"window-active-style", "default"},
			[]string{"pane-border-format", formato},
			[]string{"status-interval", "15"},
		)
	}
	franja, bloque, titulo, tituloActivo := p["fondo_oscuro"], p["fondo_alto"], p["superficie"], p["borde"]
	// título de cada panel: estado del agente, nombre (carpeta o sesión de
	// Claude) y, alineados a la derecha, los botones ⤢ ⇱ ×
	estado := "#{?#{==:#{@agente},espera},#[fg=" + p["ambar"] + "]◆ ," +
		"#{?#{==:#{@agente},listo},#[fg=" + p["verde"] + "]● ," +
		"#{?#{==:#{@agente},trabajando},#[fg=" + p["acento"] + "]◐ ,#[fg=" + p["comentario"] + "]○ }}}"
	formato := "#{?#{@bht},," +
		// franja de título clara a todo el ancho del bloque. El tmux de serie
		// la empieza 2 celdas a la derecha del borde (queda una muesca oscura);
		// el tmux parcheado de bht la empieza en el borde (ver parches/).
		"#{?pane_active,#[bg=" + tituloActivo + "]#[fill=" + tituloActivo + "]#[fg=" + p["acento"] + "]#[bold]," +
		"#[bg=" + titulo + "]#[fill=" + titulo + "]#[fg=" + p["texto_suave"] + "]}" +
		" " + estado + "#{?pane_active,#[fg=" + p["acento"] + "],#[fg=" + p["texto_suave"] + "]}" + nombrePanel + " #[nobold]" +
		"#[align=right]#[fg=" + p["tenue"] + "]" +
		"#[range=control|1] ⤢ #[norange]#[range=control|2] ⇱ #[norange]#[range=control|0] × #[norange] }"
	return append(ops,
		[]string{"pane-border-lines", "spaces"},
		[]string{"pane-border-style", "fg=" + franja + ",bg=" + franja},
		[]string{"pane-active-border-style", "fg=" + franja + ",bg=" + franja},
		[]string{"window-style", "bg=" + bloque + ",fg=" + p["texto"]},
		[]string{"window-active-style", "bg=" + bloque + ",fg=" + p["texto"]},
		[]string{"pane-border-format", formato},
		[]string{"status-interval", "5"},
	)
}

// Agentes devuelve el texto "● N agentes" para la barra de pestañas.
func Agentes() string {
	n := 0
	for _, p := range tmux.Todos() {
		if p.Comando == "claude" {
			n++
		}
	}
	if n == 0 {
		return ""
	}
	p, _, _ := tema.Actual()
	s := "agentes"
	if n == 1 {
		s = "agente"
	}
	return fmt.Sprintf("#[fg=%s]● #[fg=%s]%d %s  ", p["verde"], p["texto_suave"], n, s)
}
