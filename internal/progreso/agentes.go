package progreso

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Cuánto tiempo sigue en la lista un agente que ya terminó.
const SeguirMostrando = 10 * time.Minute

// Agente es una sesión de Claude Code en marcha (o que terminó hace poco).
type Agente struct {
	*Transcripcion
	PID         int    // 0 si el proceso ya terminó
	PorLotes    bool   // claude -p
	Panel       string // panel de tmux donde corre, si corre en uno
	Estado      string // espera, listo, trabajando, terminado
	Nombre      string // gen_ai.agent.name, o el título de la sesión
	Etapa       string // cicd.pipeline.task.name
	Edad        time.Duration
	GrupoClave  string
	GrupoTitulo string
}

// Grupo: los agentes de una misma ejecución (o los lanzados a mano).
type Grupo struct {
	Clave, Titulo string
	Agentes       []*Agente
}

// Panel de tmux, con lo que anotan los hooks de bht.
type Panel struct {
	ID, Sesion, Agente string
}

// Monitor sigue las sesiones de una vuelta a otra para leer las
// transcripciones de forma incremental.
type Monitor struct {
	Home   string
	vistos map[string]*Transcripcion
}

func NuevoMonitor(home string) *Monitor {
	return &Monitor{Home: home, vistos: map[string]*Transcripcion{}}
}

// perfiles: ~/.claude y ~/.claude-<nombre> con carpeta projects.
func (m *Monitor) perfiles() map[string]string {
	ps := map[string]string{}
	ds, _ := filepath.Glob(filepath.Join(m.Home, ".claude*"))
	for _, d := range ds {
		if st, err := os.Stat(filepath.Join(d, "projects")); err == nil && st.IsDir() {
			n := strings.TrimPrefix(strings.TrimPrefix(filepath.Base(d), ".claude"), "-")
			if n == "" {
				n = "claude"
			}
			ps[d] = n
		}
	}
	return ps
}

// recientes: transcripciones cambiadas en los últimos minutos, por sesión.
func (m *Monitor) recientes(desde time.Time) map[string]string {
	rs := map[string]string{}
	for dir := range m.perfiles() {
		archivos, _ := filepath.Glob(filepath.Join(dir, "projects", "*", "*.jsonl"))
		for _, a := range archivos {
			if st, err := os.Stat(a); err == nil && st.ModTime().After(desde) {
				rs[strings.TrimSuffix(filepath.Base(a), ".jsonl")] = a
			}
		}
	}
	return rs
}

func (m *Monitor) transcripcion(sesion, ruta string) *Transcripcion {
	t, ok := m.vistos[sesion]
	if !ok {
		perfil := strings.TrimPrefix(strings.TrimPrefix(filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(ruta)))), ".claude"), "-")
		if perfil == "" {
			perfil = "claude"
		}
		t = &Transcripcion{Ruta: ruta, Sesion: sesion, Perfil: perfil}
		m.vistos[sesion] = t
	}
	t.Leer()
	return t
}

// Leer arma la lista de agentes, agrupados. paneles son los de tmux (para el
// estado que anotan los hooks y para ir al panel).
func (m *Monitor) Leer(paneles []Panel) []Grupo {
	ahora := time.Now()
	recientes := m.recientes(ahora.Add(-SeguirMostrando))
	ps := Procesos()

	// procesos de Claude Code, por sesión
	type proc struct {
		p   Proceso
		env map[string]string
		cwd string
	}
	var sinSesion []proc
	porSesion := map[string]proc{}
	var pids []int
	for _, p := range ps {
		if p.EsClaude() {
			pids = append(pids, p.PID)
		}
	}
	cwds := Carpetas(pids)
	for _, pid := range pids {
		p := ps[pid]
		x := proc{p: p, env: Entorno(pid), cwd: cwds[pid]}
		if s := SesionDeArgs(p.Args); s != "" {
			if prev, ok := porSesion[s]; !ok || p.Edad > prev.p.Edad {
				porSesion[s] = x // si hay varios procesos de la misma sesión, el más antiguo
			}
		} else {
			sinSesion = append(sinSesion, x)
		}
	}
	// los que no dicen su sesión (claude -p, claude a secas): la transcripción
	// más reciente de su carpeta que empezó después que el proceso
	usadas := map[string]bool{}
	for s := range porSesion {
		usadas[s] = true
	}
	sort.Slice(sinSesion, func(i, j int) bool { return sinSesion[i].p.Edad < sinSesion[j].p.Edad })
	for _, x := range sinSesion {
		mejor, mejorT := "", time.Time{}
		for s, ruta := range recientes {
			if usadas[s] {
				continue
			}
			t := m.transcripcion(s, ruta)
			inicio := ahora.Add(-x.p.Edad - 5*time.Second)
			if t.Cwd == x.cwd && t.Ultima.After(inicio) && t.Ultima.After(mejorT) {
				mejor, mejorT = s, t.Ultima
			}
		}
		if mejor == "" {
			// sin actividad reciente: la transcripción más reciente de la
			// carpeta del proyecto (Claude la nombra como la ruta, con "-")
			mejor = m.masReciente(x.env["CLAUDE_CONFIG_DIR"], x.cwd, usadas)
		}
		if mejor != "" {
			usadas[mejor] = true
			porSesion[mejor] = x
		}
	}

	panelDe := map[string]Panel{}
	for _, p := range paneles {
		if p.Sesion != "" {
			panelDe[p.Sesion] = p
		}
	}

	var agentes []*Agente
	sesiones := map[string]bool{}
	for s := range porSesion {
		sesiones[s] = true
	}
	for s := range recientes {
		sesiones[s] = true
	}
	for s := range sesiones {
		ruta := recientes[s]
		if ruta == "" {
			ruta = m.buscar(s)
		}
		if ruta == "" {
			continue
		}
		t := m.transcripcion(s, ruta)
		a := &Agente{Transcripcion: t}
		x, vivo := porSesion[s]
		if vivo {
			a.PID, a.Edad, a.PorLotes = x.p.PID, x.p.Edad, EsPorLotes(x.p.Args)
			a.Panel = x.env["TMUX_PANE"]
		} else if ahora.Sub(t.Ultima) > SeguirMostrando || t.Ultima.IsZero() {
			continue
		}
		if p, ok := panelDe[s]; ok {
			a.Panel = p.ID
			a.Estado = p.Agente
		}
		switch {
		case !vivo:
			a.Estado = "terminado"
		case a.Estado == "" && ahora.Sub(t.Ultima) < 30*time.Second:
			a.Estado = "trabajando"
		}
		// nombre y grupo: primero las etiquetas estándar del orquestador
		et := Etiquetas(x.env["OTEL_RESOURCE_ATTRIBUTES"])
		a.Nombre = primero(et["gen_ai.agent.name"], t.Titulo, t.PrimerPrompt, corto(s))
		a.Etapa = et["cicd.pipeline.task.name"]
		switch {
		case et["cicd.pipeline.run.id"] != "" || et["cicd.pipeline.name"] != "":
			a.GrupoClave = "otel:" + et["cicd.pipeline.name"] + "/" + et["cicd.pipeline.run.id"]
			a.GrupoTitulo = strings.Trim(et["cicd.pipeline.name"]+" · "+et["cicd.pipeline.run.id"], " ·")
		case vivo:
			if pid, titulo := Orquestador(ps, x.p.PID); pid > 0 {
				a.GrupoClave, a.GrupoTitulo = "proc:"+itoa(pid), titulo
			}
		}
		if a.GrupoClave == "" {
			if a.Panel != "" {
				a.GrupoClave, a.GrupoTitulo = "tmux", "En tmux"
			} else {
				a.GrupoClave, a.GrupoTitulo = "otros", "Otros"
			}
		}
		agentes = append(agentes, a)
	}
	return agrupar(agentes)
}

var noAlfanumerico = regexp.MustCompile(`[^A-Za-z0-9-]`)

// CarpetaProyecto: el nombre que Claude Code da a la carpeta de un proyecto
// (/Users/x/repo → -Users-x-repo).
func CarpetaProyecto(cwd string) string { return noAlfanumerico.ReplaceAllString(cwd, "-") }

// masReciente: la sesión más reciente de un proyecto en un perfil, sin contar
// las ya asignadas a otro proceso.
func (m *Monitor) masReciente(perfil, cwd string, usadas map[string]bool) string {
	if cwd == "" {
		return ""
	}
	if perfil == "" {
		perfil = filepath.Join(m.Home, ".claude")
	}
	archivos, _ := filepath.Glob(filepath.Join(perfil, "projects", CarpetaProyecto(cwd), "*.jsonl"))
	mejor, mejorT := "", time.Time{}
	for _, a := range archivos {
		s := strings.TrimSuffix(filepath.Base(a), ".jsonl")
		if st, err := os.Stat(a); err == nil && !usadas[s] && st.ModTime().After(mejorT) {
			mejor, mejorT = s, st.ModTime()
		}
	}
	return mejor
}

// buscar la transcripción de una sesión que no cambió en los últimos minutos.
func (m *Monitor) buscar(sesion string) string {
	if t, ok := m.vistos[sesion]; ok {
		return t.Ruta
	}
	for dir := range m.perfiles() {
		if r, _ := filepath.Glob(filepath.Join(dir, "projects", "*", sesion+".jsonl")); len(r) > 0 {
			return r[0]
		}
	}
	return ""
}

func primero(v ...string) string {
	for _, s := range v {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

// agrupar ordena: grupos de orquestadores primero (por título), luego "En
// tmux" y "Otros"; dentro, los que te necesitan arriba y los terminados abajo.
func agrupar(as []*Agente) []Grupo {
	idx := map[string]int{}
	var gs []Grupo
	for _, a := range as {
		i, ok := idx[a.GrupoClave]
		if !ok {
			i = len(gs)
			idx[a.GrupoClave] = i
			gs = append(gs, Grupo{Clave: a.GrupoClave, Titulo: a.GrupoTitulo})
		}
		gs[i].Agentes = append(gs[i].Agentes, a)
	}
	peso := func(c string) int {
		switch c {
		case "tmux":
			return 1
		case "otros":
			return 2
		}
		return 0
	}
	sort.SliceStable(gs, func(i, j int) bool {
		if peso(gs[i].Clave) != peso(gs[j].Clave) {
			return peso(gs[i].Clave) < peso(gs[j].Clave)
		}
		return gs[i].Titulo < gs[j].Titulo
	})
	orden := map[string]int{"espera": 0, "listo": 1, "trabajando": 2, "": 3, "terminado": 4}
	for _, g := range gs {
		sort.SliceStable(g.Agentes, func(i, j int) bool {
			a, b := g.Agentes[i], g.Agentes[j]
			if orden[a.Estado] != orden[b.Estado] {
				return orden[a.Estado] < orden[b.Estado]
			}
			return a.Inicio.Before(b.Inicio)
		})
	}
	return gs
}

func corto(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}
