package tmux

import (
	"sort"
	"strconv"
	"strings"
)

// Aviso es un Claude que te necesita (◆ espera) o que terminó (● listo). Lo
// anotan los hooks de Claude Code con agente.sh en las opciones @agente y
// @agente_t (cuándo cambió) de su panel.
type Aviso struct {
	Panel, Ventana, Sesion, Estado string
	Desde                          int64 // segundos desde 1970
}

// Avisos devuelve los avisos de todo tmux en el orden en que conviene
// atenderlos: primero los que esperan una respuesta, luego los que terminaron;
// dentro de cada grupo, el que lleva más rato primero.
func Avisos() []Aviso {
	out, err := Run("list-panes", "-a", "-F", "#{pane_id}\t#{window_id}\t#{session_name}\t#{@agente}\t#{@agente_t}")
	if err != nil {
		return nil
	}
	var as []Aviso
	for _, l := range strings.Split(out, "\n") {
		c := strings.Split(l, "\t")
		if len(c) < 5 || (c[3] != "espera" && c[3] != "listo") {
			continue
		}
		t, _ := strconv.ParseInt(c[4], 10, 64)
		as = append(as, Aviso{Panel: c[0], Ventana: c[1], Sesion: c[2], Estado: c[3], Desde: t})
	}
	OrdenarAvisos(as)
	return as
}

// OrdenarAvisos: espera antes que listo; dentro de cada uno, el más antiguo antes.
func OrdenarAvisos(as []Aviso) {
	sort.SliceStable(as, func(i, j int) bool {
		if as[i].Estado != as[j].Estado {
			return as[i].Estado == "espera"
		}
		return as[i].Desde < as[j].Desde
	})
}

// SiguienteAviso elige a qué aviso ir desde el panel actual: el primero de la
// lista, o el que sigue al actual si ya estás en uno (así, pulsar Alt+u varias
// veces recorre todos).
func SiguienteAviso(as []Aviso, actual string) (Aviso, bool) {
	if len(as) == 0 {
		return Aviso{}, false
	}
	for i, a := range as {
		if a.Panel == actual {
			return as[(i+1)%len(as)], true
		}
	}
	return as[0], true
}

// IrAlPanel lleva al cliente a un panel, esté en la pestaña o sesión que esté.
func IrAlPanel(cliente, panel string) {
	args := []string{"switch-client", "-t", panel}
	if cliente != "" {
		args = []string{"switch-client", "-c", cliente, "-t", panel}
	}
	Run(args...)
	Run("select-window", "-t", panel)
	Run("select-pane", "-t", panel)
}
