// Package progreso reúne qué hace cada Claude Code en marcha, para la vista de
// progreso (Alt+p). No necesita que el orquestador haga nada (nivel 0): sale de
// los procesos `claude`, de sus transcripciones y de los hooks de bht. Si el
// orquestador pone OTEL_RESOURCE_ATTRIBUTES con las convenciones de
// OpenTelemetry (cicd.pipeline.*, gen_ai.agent.name), se usan esos nombres
// (nivel 1).
package progreso

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Proceso es un proceso del sistema, con lo que hace falta para agrupar.
type Proceso struct {
	PID, PPID int
	Nombre    string // nombre del ejecutable (sin carpeta)
	Args      string // la orden completa
	Edad      time.Duration
}

var versionClaude = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// EsClaude: un proceso de Claude Code que trabaja (no los auxiliares del
// claude daemon de macOS: daemon, bg-pty-host, bg-spare).
func (p Proceso) EsClaude() bool {
	if p.Nombre != "claude" && !versionClaude.MatchString(p.Nombre) {
		return false
	}
	for _, aux := range []string{" daemon ", "--bg-pty-host", "--bg-spare", " mcp serve"} {
		if strings.Contains(" "+p.Args+" ", aux) {
			return false
		}
	}
	return true
}

// Procesos lista los procesos del sistema (ps funciona igual en Linux y macOS).
func Procesos() map[int]Proceso {
	ps := map[int]Proceso{}
	out, err := exec.Command("ps", "-axo", "pid=,ppid=,etime=,comm=").Output()
	if err != nil {
		return ps
	}
	for _, l := range strings.Split(string(out), "\n") {
		c := strings.Fields(l)
		if len(c) < 4 {
			continue
		}
		pid, _ := strconv.Atoi(c[0])
		ppid, _ := strconv.Atoi(c[1])
		ps[pid] = Proceso{PID: pid, PPID: ppid, Edad: edad(c[2]),
			Nombre: filepath.Base(strings.Join(c[3:], " "))}
	}
	if out, err := exec.Command("ps", "-axo", "pid=,args=").Output(); err == nil {
		for _, l := range strings.Split(string(out), "\n") {
			l = strings.TrimSpace(l)
			i := strings.IndexByte(l, ' ')
			if i < 0 {
				continue
			}
			pid, _ := strconv.Atoi(l[:i])
			if p, ok := ps[pid]; ok {
				p.Args = strings.TrimSpace(l[i+1:])
				ps[pid] = p
			}
		}
	}
	return ps
}

// edad convierte el etime de ps ([[dd-]hh:]mm:ss) en una duración.
func edad(s string) time.Duration {
	dias := 0
	if i := strings.IndexByte(s, '-'); i >= 0 {
		dias, _ = strconv.Atoi(s[:i])
		s = s[i+1:]
	}
	seg := 0
	for _, p := range strings.Split(s, ":") {
		n, _ := strconv.Atoi(p)
		seg = seg*60 + n
	}
	return time.Duration(dias*86400+seg) * time.Second
}

// Entorno devuelve las variables de entorno de un proceso del usuario que
// interesan: OTEL_RESOURCE_ATTRIBUTES, CLAUDE_CONFIG_DIR y TMUX_PANE.
func Entorno(pid int) map[string]string {
	quiero := map[string]bool{"OTEL_RESOURCE_ATTRIBUTES": true, "CLAUDE_CONFIG_DIR": true, "TMUX_PANE": true}
	env := map[string]string{}
	var vars []string
	if runtime.GOOS == "linux" {
		b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
		if err != nil {
			return env
		}
		vars = strings.Split(string(b), "\x00")
	} else {
		// macOS: ps eww añade el entorno después de la orden. Los valores con
		// espacios se cortan, pero estas variables no llevan espacios.
		out, err := exec.Command("ps", "eww", "-o", "command=", "-p", strconv.Itoa(pid)).Output()
		if err != nil {
			return env
		}
		vars = strings.Fields(string(out))
	}
	for _, v := range vars {
		if k, val, ok := strings.Cut(v, "="); ok && quiero[k] {
			env[k] = val
		}
	}
	return env
}

// Carpetas devuelve la carpeta de trabajo de cada proceso.
func Carpetas(pids []int) map[int]string {
	dirs := map[int]string{}
	if len(pids) == 0 {
		return dirs
	}
	if runtime.GOOS == "linux" {
		for _, p := range pids {
			if d, err := os.Readlink("/proc/" + strconv.Itoa(p) + "/cwd"); err == nil {
				dirs[p] = d
			}
		}
		return dirs
	}
	lista := make([]string, len(pids))
	for i, p := range pids {
		lista[i] = strconv.Itoa(p)
	}
	out, _ := exec.Command("lsof", "-a", "-d", "cwd", "-Fpn", "-p", strings.Join(lista, ",")).Output()
	pid := 0
	for _, l := range strings.Split(string(out), "\n") {
		switch {
		case strings.HasPrefix(l, "p"):
			pid, _ = strconv.Atoi(l[1:])
		case strings.HasPrefix(l, "n") && pid > 0:
			dirs[pid] = l[1:]
		}
	}
	return dirs
}

var conSesion = regexp.MustCompile(`--(?:resume|session-id)[ =]([0-9a-f-]{36})`)

// SesionDeArgs devuelve el id de sesión de la orden (claude --resume <id>).
func SesionDeArgs(args string) string {
	if m := conSesion.FindStringSubmatch(args); m != nil {
		return m[1]
	}
	return ""
}

// EsPorLotes: claude -p (sin interfaz, típico de un orquestador).
func EsPorLotes(args string) bool {
	for _, a := range strings.Fields(args) {
		if a == "-p" || a == "--print" {
			return true
		}
	}
	return false
}

// ---------- grupos por árbol de procesos ----------

var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "fish": true, "ksh": true}

// fin de la búsqueda: terminales, multiplexores y el sistema
var limites = map[string]bool{"tmux": true, "screen": true, "launchd": true, "systemd": true, "init": true,
	"login": true, "sshd": true, "ghostty": true, "Ghostty": true, "gnome-terminal-server": true,
	"Terminal": true, "iTerm2": true, "kitty": true, "alacritty": true, "wezterm-gui": true,
	"code": true, "Code Helper": true, "Code Helper (Plugin)": true, "Electron": true}

// transparente: no da nombre al grupo pero no lo corta (sh -c '…', env, nohup)
func transparente(p Proceso) bool {
	if p.Nombre == "env" || p.Nombre == "nohup" || p.Nombre == "timeout" || p.Nombre == "xargs" || p.EsClaude() {
		return true
	}
	if shells[p.Nombre] {
		f := strings.Fields(p.Args)
		return len(f) > 1 && f[1] == "-c"
	}
	return false
}

// interactiva: una shell sin script (la que abre el terminal o tmux)
func interactiva(p Proceso) bool {
	if !shells[strings.TrimPrefix(p.Nombre, "-")] {
		return false
	}
	f := strings.Fields(p.Args)
	for i := 1; i < len(f); i++ {
		switch f[i] {
		case "--init-file", "--rcfile", "-o", "-O", "+O", "+o":
			i++ // la opción lleva un valor (VS Code: --init-file shellIntegration-bash.sh)
			continue
		}
		if !strings.HasPrefix(f[i], "-") {
			return false // hay un script o argumentos: no es interactiva
		}
	}
	return true
}

// Orquestador busca, subiendo por los padres de un proceso, el programa que
// lanzó al agente: el más alto que sea un script u otro programa antes de
// llegar a una shell interactiva, a tmux o al sistema. Devuelve su pid y un
// título (la orden sin el intérprete), o 0 si el agente se lanzó a mano.
func Orquestador(ps map[int]Proceso, pid int) (int, string) {
	mejor, titulo := 0, ""
	visto := map[int]bool{}
	for p, ok := ps[ps[pid].PPID]; ok && !visto[p.PID]; p, ok = ps[p.PPID] {
		visto[p.PID] = true
		if limites[p.Nombre] || interactiva(p) || p.PID <= 1 {
			break
		}
		if transparente(p) {
			continue
		}
		mejor, titulo = p.PID, sinInterprete(p)
	}
	return mejor, titulo
}

// sinInterprete: "bash ./audito.sh ejecutar" → "audito.sh ejecutar";
// "python3 /x/orquesta.py --n 3" → "orquesta.py --n 3".
func sinInterprete(p Proceso) string {
	f := strings.Fields(p.Args)
	if len(f) == 0 {
		return p.Nombre
	}
	base := filepath.Base(f[0])
	interpretes := map[string]bool{"bash": true, "sh": true, "zsh": true, "python": true, "python3": true,
		"node": true, "bun": true, "deno": true, "ruby": true, "perl": true, "uv": true, "npx": true}
	if (interpretes[base] || shells[base]) && len(f) > 1 {
		i := 1
		for i < len(f) && strings.HasPrefix(f[i], "-") {
			i++
		}
		if i < len(f) {
			f = append([]string{filepath.Base(f[i])}, f[i+1:]...)
			return strings.Join(f, " ")
		}
	}
	f[0] = base
	return strings.Join(f, " ")
}

// Etiquetas lee OTEL_RESOURCE_ATTRIBUTES ("k1=v1,k2=v2", valores codificados
// con %XX según la especificación de OpenTelemetry).
func Etiquetas(v string) map[string]string {
	et := map[string]string{}
	for _, par := range strings.Split(v, ",") {
		k, val, ok := strings.Cut(strings.TrimSpace(par), "=")
		if !ok || k == "" {
			continue
		}
		if d, err := urlDecode(val); err == nil {
			val = d
		}
		et[strings.TrimSpace(k)] = val
	}
	return et
}

func urlDecode(s string) (string, error) {
	if !strings.Contains(s, "%") {
		return s, nil
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			n, err := strconv.ParseUint(s[i+1:i+3], 16, 8)
			if err != nil {
				return s, err
			}
			b.WriteByte(byte(n))
			i += 2
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String(), nil
}
