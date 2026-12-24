// bht (blue-hour-terminal): paneles laterales para tmux pensados para
// trabajar con varios agentes de Claude Code.
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/jmbustos1/blue-hour-terminal/internal/claude"
	"github.com/jmbustos1/blue-hour-terminal/internal/estilo"
	"github.com/jmbustos1/blue-hour-terminal/internal/guardado"
	"github.com/jmbustos1/blue-hour-terminal/internal/respaldo"
	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
	"github.com/jmbustos1/blue-hour-terminal/internal/ui"
)

const uso = `uso: bht <orden> [pestaña]

  alternar [pestaña] [vista] abre, entra o cierra el panel lateral en la vista
                            "sesiones" (Alt+c, por defecto), "git" (Alt+g), "agentes" (Alt+p)
                            o "nube" (Alt+o)
  alternar-barra [pestaña]  abre o cierra la barra inferior (Alt+n)
  seguir   [pestaña]        trae el panel y la barra a esta pestaña (hook de tmux)
  siguiente [cliente] [panel]  va al Claude que te necesita o que terminó (Alt+u)
  acoplar  [pestaña]        recoloca cuadrícula, panel y barra (hook de tmux)
  limpiar  [pestaña]        cierra la pestaña si solo le quedan huecos (hook de tmux)
  hueco                     panel vacío que guarda el sitio del panel o la barra
  panel | barra | atajos    interfaces; las lanzan las órdenes de arriba
  estilo [clasico|bloques]  cambia el aspecto en vivo y lo recuerda
  estilo aplicar            vuelve a poner tema y estilo guardados (lo llama bht.conf)
  tema [nombre]             lista los temas de color, o cambia a uno en vivo
                            (~/.config/bht/config.yml; temas propios en ~/.config/bht/temas)
  hooks instalar|quitar [carpeta...]
                      pone o quita los hooks de Claude Code de bht (estado del agente)
  sesiones            lista las sesiones encontradas, para diagnóstico
  progreso            los Claude en marcha y qué hace cada uno (lo de Alt+p, en texto)
  version             muestra la versión de bht
  limpiar-guardado <archivo>
                      quita el panel del guardado de tmux-resurrect y anota qué Claude
                      había en cada panel (hook post-save-layout)
  colores-terminal [tty] [quitar]
                      en gnome-terminal (VTE), pone el texto y el fondo del tema como
                      colores por defecto del terminal, o los quita (hooks de tmux)
  respaldar [panel]   sube al bucket de S3 de config.yml (respaldo: bucket, equipo,
                      perfil_aws) la sesión del Claude de ese panel (Alt+r)
  respaldar todo      sube las sesiones de todos los perfiles (Alt+R)
  traer <equipo> [sesión]
                      sin sesión, lista las que respaldó ese equipo; con ella (id o
                      título), la continúa en esta carpeta como una sesión nueva
  reanudar [archivo]  relanza esos Claude en los paneles recién restaurados
                      (hook post-restore-all)
`

// version la pone el compilador: go build -ldflags "-X main.version=0.1.0"
var version = "dev"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, uso)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "version", "--version", "-v":
		fmt.Println("bht", version)
		return
	case "panel":
		err = ui.Ejecutar()
	case "alternar":
		vista := "sesiones"
		if len(os.Args) > 3 {
			vista = os.Args[3]
		}
		err = tmux.Lateral(ventana(), vista)
	case "alternar-barra":
		err = tmux.Alternar(ventana(), true)
	case "barra":
		err = ui.EjecutarBarra()
	case "progreso":
		// la lista de la vista Agentes (Alt+p), escrita una vez: diagnóstico
		ui.ProgresoTexto()
	case "atajos":
		err = ui.Atajos()
	case "estilo":
		switch {
		case len(os.Args) < 3:
			fmt.Println(estilo.Guardado())
		case os.Args[2] == "aplicar":
			err = estilo.Aplicar()
		default:
			err = estilo.Elegir(os.Args[2])
		}
	case "tema":
		if len(os.Args) < 3 {
			listarTemas()
		} else {
			err = estilo.ElegirTema(os.Args[2])
		}
	case "agentes":
		fmt.Print(estilo.Agentes())
	case "siguiente":
		// bht siguiente <cliente> <panel actual>: lo lanza Alt+u
		cliente, actual := "", ""
		if len(os.Args) > 2 {
			cliente = os.Args[2]
		}
		if len(os.Args) > 3 {
			actual = os.Args[3]
		}
		if a, ok := tmux.SiguienteAviso(tmux.Avisos(), actual); ok {
			tmux.IrAlPanel(cliente, a.Panel)
		} else {
			args := []string{"display-message", "Ningún agente te espera"}
			if cliente != "" {
				args = []string{"display-message", "-c", cliente, "Ningún agente te espera"}
			}
			tmux.Run(args...)
		}
	case "seguir":
		tmux.Seguir(ventana())
	case "acoplar":
		tmux.Ordenar(ventana())
	case "limpiar":
		tmux.Limpiar(ventana())
	case "hueco":
		tmux.Hueco()
	case "sesiones":
		home, _ := os.UserHomeDir()
		for _, s := range claude.NuevoLector(claude.Perfiles(home)).Leer() {
			fmt.Printf("%s\t%s\t%s\t%s\t%s\t%s\n", s.Modificada.Format("2006-01-02 15:04"), s.Perfil.Nombre, s.ID, s.Rama, s.Dir, s.Titulo)
		}
	case "hooks":
		err = hooks()
	case "limpiar-guardado":
		if len(os.Args) < 3 {
			fmt.Fprint(os.Stderr, uso)
			os.Exit(2)
		}
		err = limpiarGuardado(os.Args[2])
	case "reanudar":
		err = reanudar()
	case "respaldar":
		err = respaldar(os.Args[2:])
	case "traer":
		err = traer(os.Args[2:])
	case "aviso":
		// hook de inicio de una sesión traída: bht aviso <ficha> [carpeta]
		if len(os.Args) > 2 {
			carpeta, _ := os.Getwd()
			if len(os.Args) > 3 && os.Args[3] != "" {
				carpeta = os.Args[3]
			}
			if salida, e := respaldo.AvisoDeFicha(os.Args[2], carpeta); e == nil {
				fmt.Print(salida)
			}
		}
	case "colores-terminal":
		tty, quitar := "", false
		if len(os.Args) > 2 {
			tty = os.Args[2]
		}
		if len(os.Args) > 3 {
			quitar = os.Args[3] == "quitar"
		}
		err = estilo.ColoresTerminal(tty, quitar)
	default:
		fmt.Fprint(os.Stderr, uso)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bht:", err)
		os.Exit(1)
	}
}

func ventana() string {
	if len(os.Args) > 2 && os.Args[2] != "" {
		return os.Args[2]
	}
	v, _ := tmux.Run("display-message", "-p", "#{window_id}")
	return v
}

// limpiarGuardado ajusta el archivo de tmux-resurrect recién guardado: quita
// las líneas del panel lateral, de la barra y de sus huecos (título "bht"),
// para que al restaurar no aparezcan como shells vacíos, y anota en cada panel
// de Claude Code la orden que lo reanuda (la usa "bht reanudar").
func limpiarGuardado(ruta string) error {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	return os.WriteFile(ruta, []byte(guardado.Limpiar(string(b), guardado.NuevoBuscador(home).Orden)), 0o644)
}

// respaldar sube sesiones de Claude Code al bucket de S3 configurado.
//
//	bht respaldar [--tmux] [panel]   la sesión del Claude de ese panel (Alt+r)
//	bht respaldar [--tmux] todo      todas, de todos los perfiles (Alt+R)
//
// Con --tmux (los atajos) no escribe en la salida: avisa en la línea de
// mensajes de tmux al empezar y al terminar.
func respaldar(args []string) error {
	enTmux := len(args) > 0 && args[0] == "--tmux"
	if enTmux {
		args = args[1:]
	}
	todo := len(args) > 0 && args[0] == "todo"
	decir := func(ms int, texto string) {
		if enTmux {
			tmux.Run("display-message", "-d", fmt.Sprint(ms), "bht: "+texto)
		} else {
			fmt.Println(texto)
		}
	}
	out := io.Writer(os.Stdout)
	if enTmux {
		out = io.Discard
	}
	var r respaldo.Resumen
	var err error
	if todo {
		decir(3000, "respaldando todas las sesiones…")
		r, err = respaldo.Ejecutar(out)
	} else {
		panel := ""
		if len(args) > 0 {
			panel = args[0]
		}
		if panel == "" {
			panel, _ = tmux.Run("display-message", "-p", "#{pane_id}")
		}
		home, _ := os.UserHomeDir()
		perfil, ruta := guardado.NuevoBuscador(home).Sesion(panel)
		if ruta == "" {
			err = fmt.Errorf("en este panel no hay un Claude con una sesión reconocible (bht respaldar todo, o %s, las respalda todas)", "Alt+R")
		} else {
			decir(3000, "respaldando la sesión de este panel…")
			r, err = respaldo.EjecutarSesion(out, perfil, ruta)
		}
	}
	if err != nil {
		if enTmux {
			decir(8000, strings.TrimPrefix(strings.SplitN(err.Error(), "\n", 2)[0], "respaldo: "))
			return nil
		}
		return err
	}
	decir(6000, "respaldo listo: "+r.String())
	if !enTmux {
		for _, a := range r.Avisos {
			fmt.Println("  aviso: " + a)
		}
	}
	return nil
}

// traer continúa en la carpeta actual una sesión respaldada por otro equipo.
//
//	bht traer <equipo>                    lista sus sesiones interactivas
//	bht traer <equipo> <sesión>           la descarga y abre Claude Code con ella
//	bht traer --orden <equipo> <sesión>   la descarga y solo escribe la orden
//
// <sesión> es su id, el principio de su id o su título.
func traer(args []string) error {
	soloOrden := len(args) > 0 && args[0] == "--orden"
	if soloOrden {
		args = args[1:]
	}
	if len(args) == 0 {
		return fmt.Errorf("uso: bht traer <equipo> [sesión]")
	}
	if len(args) == 1 {
		c := tema.LeerConfig().Respaldo
		if err := respaldo.Validar(c); err != nil {
			return err
		}
		es, err := respaldo.IndiceDe(c, args[0])
		if err != nil {
			return err
		}
		otras := 0
		for _, e := range es {
			if e.Modo == "sdk-cli" {
				otras++
				continue
			}
			titulo := e.Titulo
			if titulo == "" {
				titulo = e.PrimerPrompt
			}
			fmt.Printf("%s  %s  %-15s  %s  (%s)\n", e.Sesion[:8], e.Ultima.Local().Format("2006-01-02"), e.Perfil, titulo, e.Carpeta)
		}
		if otras > 0 {
			fmt.Printf("y %d sesiones de pipeline (claude -p), que no se listan\n", otras)
		}
		return nil
	}
	t, err := respaldo.Traer(args[0], args[1])
	if err != nil {
		return err
	}
	programa := "claude"
	if b := os.Getenv("BHT_CLAUDE"); b != "" {
		programa = b
	}
	if soloOrden {
		fmt.Println(t.Orden(programa))
		return nil
	}
	ruta, err := exec.LookPath(programa)
	if err != nil {
		return fmt.Errorf("no se encuentra %s", programa)
	}
	entorno := append(os.Environ(), "BHT_TRAIDA="+t.Ficha)
	if t.Perfil != "" {
		entorno = append(entorno, "CLAUDE_CONFIG_DIR="+t.Perfil)
	}
	fmt.Printf("Sesión %q de %s (%s) → aquí como %q\n", t.Entrada.Titulo, t.Entrada.Equipo, t.Entrada.Carpeta, t.Nombre)
	return syscall.Exec(ruta, []string{programa, "--resume", t.Conversacion, "--fork-session", "-n", t.Nombre}, entorno)
}

// reanudar relanza los Claude Code de los paneles recién restaurados por
// tmux-resurrect (hook post-restore-all).
func reanudar() error {
	home, _ := os.UserHomeDir()
	archivo := guardado.UltimoGuardado(home)
	if len(os.Args) > 2 {
		archivo = os.Args[2]
	}
	n, err := guardado.Reanudar(archivo)
	if err == nil && n > 0 {
		tmux.Run("display-message", fmt.Sprintf("bht: %d Claude reanudados", n))
	}
	return err
}

// hooks instala o quita los hooks de Claude Code de bht en cada perfil
// (~/.claude, ~/.claude-*). Uso: bht hooks instalar|quitar [carpeta...]
func hooks() error {
	if len(os.Args) < 3 || (os.Args[2] != "instalar" && os.Args[2] != "quitar") {
		return fmt.Errorf("uso: bht hooks instalar|quitar [carpeta...]")
	}
	dirs := os.Args[3:]
	if len(dirs) == 0 {
		home, _ := os.UserHomeDir()
		dirs = claude.DirsConfig(home)
	}
	if len(dirs) == 0 {
		fmt.Println("no se encontró ninguna configuración de Claude Code (~/.claude)")
		return nil
	}
	for _, d := range dirs {
		f := claude.InstalarHooks
		if os.Args[2] == "quitar" {
			f = claude.QuitarHooks
		}
		ruta, err := f(d)
		if err != nil {
			return err
		}
		fmt.Println("  " + ruta)
	}
	return nil
}

// listarTemas muestra los temas disponibles con una muestra de sus colores.
func listarTemas() {
	actual := tema.LeerConfig().Tema
	for _, n := range tema.Temas() {
		marca := "  "
		if n == actual {
			marca = "▸ "
		}
		muestra := ""
		if p, err := tema.Cargar(n, nil); err == nil {
			for _, r := range []string{"fondo", "superficie", "borde", "texto", "acento", "verde", "ambar", "rojo", "morado", "cian"} {
				var r8, g8, b8 int
				fmt.Sscanf(p[r], "#%02x%02x%02x", &r8, &g8, &b8)
				muestra += fmt.Sprintf("\033[48;2;%d;%d;%dm  \033[0m", r8, g8, b8)
			}
		}
		titulo, desc := tema.Descripcion(n)
		fmt.Printf("%s%-12s %s  %s\n", marca, n, muestra, titulo)
		if desc != "" && n == actual {
			fmt.Printf("               %s\n", desc)
		}
	}
	fmt.Println("\nCambiar: bht tema <nombre>   ·   estilo: bht estilo clasico|bloques")
}
