// Package tema define las paletas de colores de bht y la configuración del
// usuario (~/.config/bht/config.yml).
//
// Un tema es un YAML con 16 colores con nombre según su uso (los Roles). Los
// temas incluidos van dentro del binario (temas/*.yml); el usuario puede añadir
// los suyos en ~/.config/bht/temas/<nombre>.yml y cambiar colores sueltos en
// config.yml. Los colores que un tema no define se toman de Tokyo Night.
package tema

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"gopkg.in/yaml.v3"
)

//go:embed temas/*.yml
var integrados embed.FS

// PorDefecto es el tema que se usa si config.yml no dice otro.
const PorDefecto = "tokyonight"

// Roles son los nombres de los colores de un tema.
var Roles = []string{
	"fondo_oscuro", "fondo", "fondo_alto", "superficie", "seleccion", "borde",
	"comentario", "tenue", "texto_suave", "texto",
	"acento", "verde", "ambar", "rojo", "morado", "cian",
}

// Paleta asigna un color "#rrggbb" a cada rol.
type Paleta map[string]string

type archivoTema struct {
	Nombre      string            `yaml:"nombre"`
	Descripcion string            `yaml:"descripcion"`
	Colores     map[string]string `yaml:"colores"`
}

// Config es ~/.config/bht/config.yml.
type Config struct {
	Tema    string            `yaml:"tema"`
	Estilo  string            `yaml:"estilo"`
	Colores map[string]string `yaml:"colores,omitempty"`
}

// Dir es la carpeta de configuración: $BHT_CONFIG_DIR o ~/.config/bht.
func Dir() string {
	if d := os.Getenv("BHT_CONFIG_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "bht")
}

func archivoConfig() string { return filepath.Join(Dir(), "config.yml") }

// LeerConfig lee config.yml. Si no existe, usa el tema por defecto y el
// estilo del archivo "estilo" de versiones anteriores, si lo hay.
func LeerConfig() Config {
	c := Config{Tema: PorDefecto, Estilo: "clasico"}
	if b, err := os.ReadFile(archivoConfig()); err == nil {
		yaml.Unmarshal(b, &c)
	} else if b, err := os.ReadFile(filepath.Join(Dir(), "estilo")); err == nil {
		if e := strings.TrimSpace(string(b)); e != "" {
			c.Estilo = e
		}
	}
	if c.Tema == "" {
		c.Tema = PorDefecto
	}
	if c.Estilo == "" {
		c.Estilo = "clasico"
	}
	return c
}

// GuardarConfig escribe config.yml.
func GuardarConfig(c Config) error {
	b, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	cab := "# Configuración de bht. Temas: `bht tema` · estilo: clasico o bloques.\n" +
		"# En colores: puedes cambiar colores sueltos del tema, por ejemplo\n" +
		"#   colores:\n#     acento: \"#ff9e64\"\n" +
		"# Roles: " + strings.Join(Roles, ", ") + "\n"
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(archivoConfig(), append([]byte(cab), b...), 0o644)
}

func leerTema(nombre string) (archivoTema, error) {
	var t archivoTema
	if strings.ContainsAny(nombre, `/\`) || nombre == "" {
		return t, fmt.Errorf("nombre de tema no válido: %q", nombre)
	}
	b, err := os.ReadFile(filepath.Join(Dir(), "temas", nombre+".yml"))
	if err != nil {
		if b, err = integrados.ReadFile("temas/" + nombre + ".yml"); err != nil {
			return t, fmt.Errorf("no existe el tema %q (temas: %s)", nombre, strings.Join(Temas(), ", "))
		}
	}
	if err := yaml.Unmarshal(b, &t); err != nil {
		return t, fmt.Errorf("tema %q: %w", nombre, err)
	}
	return t, nil
}

// Temas lista los temas incluidos y los del usuario.
func Temas() []string {
	vistos := map[string]bool{}
	if es, err := integrados.ReadDir("temas"); err == nil {
		for _, e := range es {
			vistos[strings.TrimSuffix(e.Name(), ".yml")] = true
		}
	}
	if es, err := os.ReadDir(filepath.Join(Dir(), "temas")); err == nil {
		for _, e := range es {
			if strings.HasSuffix(e.Name(), ".yml") {
				vistos[strings.TrimSuffix(e.Name(), ".yml")] = true
			}
		}
	}
	var ns []string
	for n := range vistos {
		ns = append(ns, n)
	}
	sort.Strings(ns)
	return ns
}

// Descripcion devuelve el nombre legible y la descripción de un tema.
func Descripcion(nombre string) (string, string) {
	t, err := leerTema(nombre)
	if err != nil {
		return nombre, ""
	}
	return t.Nombre, strings.TrimSpace(t.Descripcion)
}

var hex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Cargar arma la paleta de un tema con los cambios de extra encima. Los roles
// que falten se toman de Tokyo Night.
func Cargar(nombre string, extra map[string]string) (Paleta, error) {
	base, err := leerTema(PorDefecto)
	if err != nil {
		return nil, err
	}
	p := Paleta{}
	for k, v := range base.Colores {
		p[k] = v
	}
	t, err := leerTema(nombre)
	if err != nil {
		return nil, err
	}
	for _, capa := range []map[string]string{t.Colores, extra} {
		for k, v := range capa {
			if !esRol(k) {
				return nil, fmt.Errorf("color %q desconocido (roles: %s)", k, strings.Join(Roles, ", "))
			}
			if !hex.MatchString(v) {
				return nil, fmt.Errorf("color %s = %q: tiene que ser #rrggbb", k, v)
			}
			p[k] = strings.ToLower(v)
		}
	}
	return p, nil
}

func esRol(k string) bool {
	for _, r := range Roles {
		if r == k {
			return true
		}
	}
	return false
}

// Actual devuelve la paleta de config.yml. Si el tema o algún color está mal,
// devuelve Tokyo Night junto con el error.
func Actual() (Paleta, Config, error) {
	c := LeerConfig()
	p, err := Cargar(c.Tema, c.Colores)
	if err != nil {
		p, _ = Cargar(PorDefecto, nil)
	}
	return p, c, err
}

// ---------- colores de las interfaces (Bubble Tea / Lip Gloss) ----------

var (
	Fondo      = lipgloss.Color("#16161e") // fondo del panel lateral y de la barra
	Base       = lipgloss.Color("#1a1b26") // fondo de las ventanas emergentes
	FondoSel   = lipgloss.Color("#283457") // elemento seleccionado
	FondoHover = lipgloss.Color("#1f2335") // elemento bajo el ratón
	Texto      = lipgloss.Color("#c0caf5")
	Comentario = lipgloss.Color("#565f89")
	Tenue      = lipgloss.Color("#737aa2")
	Borde      = lipgloss.Color("#3b4261")
	Azul       = lipgloss.Color("#7aa2f7") // el acento del tema
	Verde      = lipgloss.Color("#9ece6a")
	Ambar      = lipgloss.Color("#e0af68")
	Morado     = lipgloss.Color("#bb9af7")
	Cian       = lipgloss.Color("#7dcfff")
	Rojo       = lipgloss.Color("#f7768e")
)

// Usar pone los colores de las interfaces. En el estilo "bloques" el panel
// lateral es un bloque más, con el mismo fondo que los paneles.
func Usar(p Paleta, estilo string) {
	c := func(rol string) lipgloss.Color { return lipgloss.Color(p[rol]) }
	Fondo, FondoHover = c("fondo_oscuro"), c("fondo_alto")
	if estilo == "bloques" {
		Fondo, FondoHover = c("fondo_alto"), c("superficie")
	}
	Base, FondoSel = c("fondo"), c("seleccion")
	Texto, Comentario, Tenue, Borde = c("texto"), c("comentario"), c("tenue"), c("borde")
	Azul, Verde, Ambar, Morado, Cian, Rojo = c("acento"), c("verde"), c("ambar"), c("morado"), c("cian"), c("rojo")
}

var ultimo string

// Sincronizar recarga los colores cuando cambian el tema o el estilo. clave es
// la marca que `bht tema`/`bht estilo` dejan en tmux (@bht_tema) cada vez que
// aplican: las interfaces la consultan en cada refresco.
func Sincronizar(clave, estilo string) {
	if clave+"|"+estilo == ultimo {
		return
	}
	p, _, _ := Actual()
	Usar(p, estilo)
	ultimo = clave + "|" + estilo
}
