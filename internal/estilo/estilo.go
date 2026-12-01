// Package estilo cambia el aspecto de tmux en vivo: "clasico" (el de
// ~/.tmux.conf) o "bloques" (paneles como bloques separados por una franja
// oscura, con una franja de título y los botones a la derecha).
//
// La elección se guarda en ~/.config/bht/estilo (o $BHT_CONFIG_DIR/estilo) y
// ~/.tmux.conf la vuelve a aplicar al arrancar con `bht estilo aplicar`.
package estilo

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
)

// Nombres válidos.
var Nombres = []string{"clasico", "bloques"}

// Colores del estilo bloques (paleta Tokyo Night).
const (
	franja       = "#16161e" // espacio oscuro entre bloques
	bloque       = "#1f2335" // fondo de cada panel
	titulo       = "#292e42" // franja de título
	tituloActivo = "#3b4261" // franja de título del panel activo
)

func archivo() string {
	dir := os.Getenv("BHT_CONFIG_DIR")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config", "bht")
	}
	return filepath.Join(dir, "estilo")
}

// Guardado devuelve el estilo elegido ("clasico" si no hay ninguno).
func Guardado() string {
	b, err := os.ReadFile(archivo())
	if err != nil {
		return "clasico"
	}
	if n := strings.TrimSpace(string(b)); valido(n) {
		return n
	}
	return "clasico"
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
	if err := os.MkdirAll(filepath.Dir(archivo()), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(archivo(), []byte(nombre+"\n"), 0o644); err != nil {
		return err
	}
	if nombre == "clasico" {
		// volver al clásico = recargar ~/.tmux.conf, que define ese aspecto
		conf := os.Getenv("BHT_TMUX_CONF")
		if conf == "" {
			home, _ := os.UserHomeDir()
			conf = filepath.Join(home, ".tmux.conf")
		}
		_, err := tmux.Run("source-file", conf)
		return err
	}
	return Aplicar()
}

// Aplicar pone en tmux el estilo guardado. Lo llama ~/.tmux.conf al cargar.
func Aplicar() error {
	nombre := Guardado()
	tmux.Run("set-option", "-g", "@bht_estilo", nombre)
	if nombre != "bloques" {
		return nil
	}
	// título de cada panel: estado del agente, nombre (carpeta o sesión de
	// Claude) y, alineados a la derecha, los botones ⤢ ⇱ ×
	estado := "#{?#{==:#{@agente},espera},#[fg=#e0af68]◆ ," +
		"#{?#{==:#{@agente},listo},#[fg=#9ece6a]● ," +
		"#{?#{==:#{@agente},trabajando},#[fg=#7aa2f7]◐ ,#[fg=#565f89]○ }}}"
	nombrePanel := "#{?#{m/r:^(claude)$,#{pane_current_command}},#{pane_title},#{b:pane_current_path}}"
	formato := "#{?#{@bht},," +
		// franja de título clara a todo el ancho del bloque. El tmux de serie
		// la empieza 2 celdas a la derecha del borde (queda una muesca oscura);
		// el tmux parcheado de bht la empieza en el borde (ver parches/).
		"#{?pane_active,#[bg=" + tituloActivo + "]#[fill=" + tituloActivo + "]#[fg=#7aa2f7]#[bold]," +
		"#[bg=" + titulo + "]#[fill=" + titulo + "]#[fg=#a9b1d6]}" +
		" " + estado + "#{?pane_active,#[fg=#7aa2f7],#[fg=#a9b1d6]}" + nombrePanel + " #[nobold]" +
		"#[align=right]#[fg=#737aa2]" +
		"#[range=control|1] ⤢ #[norange]#[range=control|2] ⇱ #[norange]#[range=control|0] × #[norange] }"
	opciones := [][]string{
		{"pane-border-lines", "spaces"},
		{"pane-border-style", "fg=" + franja + ",bg=" + franja},
		{"pane-active-border-style", "fg=" + franja + ",bg=" + franja},
		{"window-style", "bg=" + bloque},
		{"window-active-style", "bg=" + bloque},
		{"pane-border-format", formato},
		{"status-interval", "5"},
		{"status-right", "#('" + exe() + "' agentes)"},
	}
	for _, o := range opciones {
		if _, err := tmux.Run("set-option", "-g", o[0], o[1]); err != nil {
			return fmt.Errorf("%s: %w", o[0], err)
		}
	}
	return nil
}

func exe() string {
	if e, err := os.Executable(); err == nil {
		return e
	}
	return "bht"
}

// Agentes devuelve el texto "● N agentes" para la barra de pestañas.
func Agentes() string {
	n := 0
	for _, p := range tmux.Todos() {
		if p.Comando == "claude" {
			n++
		}
	}
	switch n {
	case 0:
		return ""
	case 1:
		return "#[fg=#9ece6a]● #[fg=#a9b1d6]1 agente  "
	}
	return fmt.Sprintf("#[fg=#9ece6a]● #[fg=#a9b1d6]%d agentes  ", n)
}
