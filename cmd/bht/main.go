// bht (blue-hour-terminal): paneles laterales para tmux pensados para
// trabajar con varios agentes de Claude Code.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/jmbustos1/blue-hour-terminal/internal/claude"
	"github.com/jmbustos1/blue-hour-terminal/internal/estilo"
	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
	"github.com/jmbustos1/blue-hour-terminal/internal/ui"
)

const uso = `uso: bht <orden> [pestaña]

  alternar [pestaña] [vista] abre, entra o cierra el panel lateral en la vista
                            "sesiones" (Alt+c, por defecto) o "git" (Alt+g)
  alternar-barra [pestaña]  abre o cierra la barra inferior (Alt+n)
  seguir   [pestaña]        trae el panel y la barra a esta pestaña (hook de tmux)
  acoplar  [pestaña]        recoloca cuadrícula, panel y barra (hook de tmux)
  limpiar  [pestaña]        cierra la pestaña si solo le quedan huecos (hook de tmux)
  hueco                     panel vacío que guarda el sitio del panel o la barra
  panel | barra | atajos    interfaces; las lanzan las órdenes de arriba
  estilo [clasico|bloques]  cambia el aspecto en vivo y lo recuerda
  estilo aplicar            vuelve a poner el estilo guardado (lo llama ~/.tmux.conf)
  hooks instalar|quitar [carpeta...]
                      pone o quita los hooks de Claude Code de bht (estado del agente)
  sesiones            lista las sesiones encontradas, para diagnóstico
  limpiar-guardado <archivo>
                      quita el panel del guardado de tmux-resurrect (hook post-save-layout)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, uso)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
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
	case "agentes":
		fmt.Print(estilo.Agentes())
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

// limpiarGuardado borra del archivo de tmux-resurrect las líneas del panel
// lateral, de la barra y de sus huecos (título "bht"), para que al restaurar no
// aparezcan como shells vacíos.
func limpiarGuardado(ruta string) error {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return err
	}
	var quedan []string
	for _, l := range strings.Split(string(b), "\n") {
		c := strings.Split(l, "\t")
		if len(c) > 6 && c[0] == "pane" && c[6] == "bht" {
			continue
		}
		quedan = append(quedan, l)
	}
	return os.WriteFile(ruta, []byte(strings.Join(quedan, "\n")), 0o644)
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
