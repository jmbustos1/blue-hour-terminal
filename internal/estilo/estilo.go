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
	ops = append(ops,
		[]string{"@bht_estilo", nombre},
		// marca que las interfaces comparan para recargar los colores
		[]string{"@bht_tema", c.Tema + ":" + strconv.FormatInt(time.Now().UnixNano(), 36)},
		[]string{"status-right", statusRight(nombre)},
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
	if errTema != nil {
		return fmt.Errorf("config.yml: %w (se usa %s)", errTema, tema.PorDefecto)
	}
	return nil
}

func statusRight(estilo string) string {
	if estilo != "bloques" {
		return ""
	}
	exe, err := os.Executable()
	if err != nil {
		exe = "bht"
	}
	return "#('" + exe + "' agentes)"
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
	nombrePanel := "#{?#{m/r:^(claude)$,#{pane_current_command}},#{pane_title},#{b:pane_current_path}}"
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
