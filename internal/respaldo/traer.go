package respaldo

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
)

// Traer una sesión de otro equipo (bht traer): se descarga su conversación del
// bucket y Claude Code la continúa en la carpeta actual como una sesión nueva
// (claude --resume <archivo> --fork-session). La original no se toca. Al
// arrancar, el hook de inicio le pasa a Claude un aviso con lo que cambió
// respecto del origen (Aviso).

// Git es el estado de git de una carpeta.
type Git struct {
	Repo    string // URL del remoto origin, normalizada
	Rama    string
	Commit  string // abreviado
	Cambios bool   // hay cambios sin commitear
	Es      bool   // la carpeta está en un repositorio
}

var (
	gitVisto = map[string]Git{}
	gitMu    sync.Mutex
)

// EstadoGit mira una carpeta con git. Recuerda la respuesta: al armar el índice
// se pregunta por la misma carpeta una vez por sesión.
func EstadoGit(dir string) Git {
	if dir == "" {
		return Git{}
	}
	gitMu.Lock()
	defer gitMu.Unlock()
	if g, ok := gitVisto[dir]; ok {
		return g
	}
	g := Git{}
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		if commit := git(dir, "rev-parse", "--short", "HEAD"); commit != "" {
			g = Git{Es: true, Commit: commit,
				Repo:    NormalizarRepo(git(dir, "config", "--get", "remote.origin.url")),
				Rama:    git(dir, "rev-parse", "--abbrev-ref", "HEAD"),
				Cambios: git(dir, "status", "--porcelain", "--untracked-files=no") != "",
			}
		}
	}
	gitVisto[dir] = g
	return g
}

func git(dir string, args ...string) string {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

var credenciales = regexp.MustCompile(`^(https?://)[^/@]+@`)

// NormalizarRepo deja igual la URL de un mismo repositorio clonado por SSH o
// por HTTPS (git@github.com:a/b.git y https://github.com/a/b → github.com/a/b)
// y le quita las credenciales que pudiera llevar.
func NormalizarRepo(url string) string {
	url = credenciales.ReplaceAllString(strings.TrimSpace(url), "$1")
	url = strings.TrimSuffix(url, ".git")
	for _, p := range []string{"https://", "http://", "ssh://", "git://"} {
		url = strings.TrimPrefix(url, p)
	}
	url = strings.TrimPrefix(url, "git@")
	return strings.Replace(url, ":", "/", 1)
}

// ---------- buscar en el índice de otro equipo ----------

// LeerIndice lee un índice (JSONL).
func LeerIndice(r io.Reader) ([]Entrada, error) {
	var es []Entrada
	dec := json.NewDecoder(r)
	for {
		var e Entrada
		if err := dec.Decode(&e); err == io.EOF {
			return es, nil
		} else if err != nil {
			return es, err
		}
		es = append(es, e)
	}
}

// Buscar encuentra en un índice la sesión que nombra consulta: su id, el
// principio de su id (4 caracteres o más) o su título exacto.
func Buscar(es []Entrada, consulta string) (Entrada, error) {
	var hay []Entrada
	for _, e := range es {
		if e.Sesion == consulta {
			return e, nil
		}
		if (len(consulta) >= 4 && strings.HasPrefix(e.Sesion, consulta)) || (e.Titulo != "" && e.Titulo == consulta) {
			hay = append(hay, e)
		}
	}
	switch len(hay) {
	case 1:
		return hay[0], nil
	case 0:
		return Entrada{}, fmt.Errorf("no hay ninguna sesión %q en ese equipo", consulta)
	}
	lista := ""
	for _, e := range hay {
		lista += fmt.Sprintf("\n  %s  %s  %s", e.Sesion[:8], e.Ultima.Format("2006-01-02"), e.Titulo)
	}
	return Entrada{}, fmt.Errorf("%q coincide con %d sesiones; usa el id:%s", consulta, len(hay), lista)
}

var (
	noNombre = regexp.MustCompile(`[^\p{L}\p{N}._-]+`)
	// la fecha (y el contador) que puso una traída anterior
	yaTraida = regexp.MustCompile(`(-\d{4}-\d{2}-\d{2}(-\d+)?)+$`)
)

// Nombre es el de la sesión nueva: el de la original y la fecha de la traída.
// Una sesión que ya venía de otra traída (rda-2026-12-20) no acumula fechas:
// queda rda-<hoy>. Si en este equipo ya hay una sesión con ese nombre (usados),
// se le añade un contador: rda-<hoy>-2.
func Nombre(e Entrada, hoy time.Time, usados map[string]bool) string {
	base := strings.Trim(noNombre.ReplaceAllString(strings.ToLower(e.Titulo), "-"), "-")
	base = strings.TrimRight(yaTraida.ReplaceAllString(base, ""), "-")
	if base == "" {
		base = "sesion-" + e.Sesion[:min(8, len(e.Sesion))]
	}
	nombre := cortarNombre(base, 60) + "-" + hoy.Format("2006-01-02")
	if !usados[nombre] {
		return nombre
	}
	for n := 2; ; n++ {
		if otro := fmt.Sprintf("%s-%d", nombre, n); !usados[otro] {
			return otro
		}
	}
}

var marcaTitulo = []byte(`"type":"custom-title"`)

// NombresLocales lee los nombres de las sesiones de un perfil de Claude Code
// (el último título que se le puso a cada una).
func NombresLocales(dirPerfil string) map[string]bool {
	usados := map[string]bool{}
	rutas, _ := filepath.Glob(filepath.Join(dirPerfil, "projects", "*", "*.jsonl"))
	for _, r := range rutas {
		f, err := os.Open(r)
		if err != nil {
			continue
		}
		titulo := ""
		lector := bufio.NewReaderSize(f, 1<<20)
		for {
			l, err := lector.ReadBytes('\n')
			if bytes.Contains(l, marcaTitulo) {
				var d struct {
					CustomTitle string `json:"customTitle"`
				}
				if json.Unmarshal(l, &d) == nil && d.CustomTitle != "" {
					titulo = d.CustomTitle
				}
			}
			if err != nil {
				break
			}
		}
		f.Close()
		if titulo != "" {
			usados[titulo] = true
		}
	}
	return usados
}

func cortarNombre(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return strings.TrimRight(string(r[:n]), "-")
	}
	return s
}

// ---------- el aviso ----------

// Aviso es lo que se le dice a Claude al arrancar una sesión traída: de dónde
// viene, dónde está ahora y qué no coincide. o es la sesión de origen, tal como
// quedó en el índice; aquí, el estado de la carpeta actual.
func Aviso(o Entrada, equipo, carpeta string, aqui Git) string {
	var b strings.Builder
	b.WriteString("Aviso de bht: esta conversación se trajo de otro equipo y continúa aquí como una sesión nueva.\n")
	fmt.Fprintf(&b, "- Origen: equipo %s, carpeta %s. Último mensaje allí: %s.\n", o.Equipo, o.Carpeta, o.Ultima.Local().Format("2006-01-02"))
	fmt.Fprintf(&b, "- Ahora: equipo %s, carpeta %s.\n", equipo, carpeta)
	b.WriteString("- Git: " + compararGit(o, aqui) + "\n")
	if o.Cambios {
		b.WriteString("- En el origen había cambios sin commitear cuando se respaldó la sesión: no están aquí.\n")
	}
	b.WriteString("- Las rutas, los archivos y los procesos que aparecen en la conversación son del equipo de origen. " +
		"Comprueba el estado real de esta carpeta antes de darlos por ciertos. " +
		"Los subagentes y las salidas de herramientas guardadas en el origen no se trajeron.")
	return b.String()
}

func compararGit(o Entrada, aqui Git) string {
	origen := o.Commit != "" || o.Rama != ""
	if origen && o.Commit == "" {
		// índice de una versión anterior de bht: se sabe la rama, no el commit
		if !aqui.Es {
			return fmt.Sprintf("el origen era un repositorio (rama %s); esta carpeta no lo es: el código del origen no está aquí.", o.Rama)
		}
		return fmt.Sprintf("el origen era un repositorio en la rama %s (no se anotó su commit); esta carpeta es %s, rama %s, commit %s.", o.Rama, nombreRepo(aqui.Repo), aqui.Rama, aqui.Commit)
	}
	switch {
	case !origen && !aqui.Es:
		return "ni la carpeta de origen ni esta son repositorios."
	case !origen:
		return fmt.Sprintf("la carpeta de origen no era un repositorio; esta sí (%s, rama %s, commit %s).", nombreRepo(aqui.Repo), aqui.Rama, aqui.Commit)
	case !aqui.Es:
		return fmt.Sprintf("el origen era un repositorio (%s, rama %s, commit %s); esta carpeta no lo es: el código del origen no está aquí.", nombreRepo(o.Repo), o.Rama, o.Commit)
	case o.Repo != aqui.Repo:
		return fmt.Sprintf("el origen era otro repositorio (%s, commit %s); esta carpeta es %s.", nombreRepo(o.Repo), o.Commit, nombreRepo(aqui.Repo))
	case o.Commit == aqui.Commit:
		s := fmt.Sprintf("mismo repositorio y mismo commit (%s).", aqui.Commit)
		if aqui.Cambios {
			s += " Aquí hay cambios sin commitear."
		}
		return s
	}
	s := fmt.Sprintf("mismo repositorio, pero el origen estaba en el commit %s (rama %s) y aquí está en %s (rama %s).", o.Commit, o.Rama, aqui.Commit, aqui.Rama)
	if aqui.Cambios {
		s += " Aquí hay cambios sin commitear."
	}
	return s
}

func nombreRepo(r string) string {
	if r == "" {
		return "sin remoto"
	}
	return r
}

// SalidaHook envuelve el aviso como lo espera el hook SessionStart de Claude Code.
func SalidaHook(aviso string) string {
	b, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName": "SessionStart", "additionalContext": aviso}})
	return string(b)
}

// AvisoDeFicha arma la salida del hook para la sesión traída cuya ficha está
// en ruta, arrancada en carpeta.
func AvisoDeFicha(ruta, carpeta string) (string, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return "", err
	}
	var o Entrada
	if err := json.Unmarshal(b, &o); err != nil {
		return "", err
	}
	equipo := tema.LeerConfig().Respaldo.Equipo
	if equipo == "" {
		equipo, _ = os.Hostname()
	}
	return SalidaHook(Aviso(o, equipo, carpeta, EstadoGit(carpeta))), nil
}

// ---------- la orden ----------

func dirNube() string { return filepath.Join(filepath.Dir(archivoCache()), "nube") }

// IndiceDe descarga el índice de un equipo del bucket.
func IndiceDe(c tema.Respaldo, equipo string) ([]Entrada, error) {
	if strings.ContainsAny(equipo, "/ \t") || equipo == "" {
		return nil, fmt.Errorf("equipo no válido %q", equipo)
	}
	dest := filepath.Join(dirNube(), equipo, "indice.jsonl")
	if err := bajar(c, equipo+"/indice.jsonl", dest); err != nil {
		return nil, fmt.Errorf("no se pudo leer el índice de %s: %w", equipo, err)
	}
	f, err := os.Open(dest)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return LeerIndice(f)
}

func bajar(c tema.Respaldo, clave, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return err
	}
	salida, err := exec.Command("aws", conPerfil(c, "s3", "cp", "s3://"+c.Bucket+"/"+clave, dest, "--only-show-errors")...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(salida)))
	}
	return os.Chmod(dest, 0o600)
}

// Traida es lo que hace falta para continuar aquí una sesión de otro equipo.
type Traida struct {
	Entrada      Entrada
	Conversacion string // archivo descargado
	Ficha        string // la entrada del índice, para el aviso (BHT_TRAIDA)
	Nombre       string // de la sesión nueva
	Perfil       string // carpeta de configuración de Claude Code ("" = la de por defecto)
}

// Orden es la orden de shell que continúa la sesión traída, con su entorno.
func (t Traida) Orden(programa string) string {
	o := "BHT_TRAIDA=" + comillas(t.Ficha) + " "
	if t.Perfil != "" {
		o += "CLAUDE_CONFIG_DIR=" + comillas(t.Perfil) + " "
	}
	return o + programa + " --resume " + comillas(t.Conversacion) + " --fork-session -n " + comillas(t.Nombre)
}

var simple = regexp.MustCompile(`^[A-Za-z0-9_./:@%+=-]+$`)

func comillas(s string) string {
	if simple.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Traer descarga la sesión que nombra consulta del equipo dado y deja lista su
// ficha. El perfil de Claude Code es el del mismo nombre que en el origen, si
// existe en este equipo; si no, el de por defecto.
func Traer(equipo, consulta string) (Traida, error) {
	var t Traida
	c, err := preparar()
	if err != nil {
		return t, err
	}
	es, err := IndiceDe(c, equipo)
	if err != nil {
		return t, err
	}
	e, err := Buscar(es, consulta)
	if err != nil {
		return t, err
	}
	base := filepath.Join(dirNube(), equipo, e.Perfil, e.Sesion)
	t = Traida{Entrada: e, Conversacion: base + ".jsonl", Ficha: base + ".ficha.json"}
	if err := bajar(c, e.Clave, t.Conversacion); err != nil {
		return t, fmt.Errorf("no se pudo descargar la sesión: %w", err)
	}
	b, _ := json.MarshalIndent(e, "", "  ")
	if err := os.WriteFile(t.Ficha, b, 0o600); err != nil {
		return t, err
	}
	home, _ := os.UserHomeDir()
	perfil := filepath.Join(home, ".claude")
	if p := filepath.Join(home, "."+e.Perfil); e.Perfil != "claude" && esDir(p) {
		t.Perfil, perfil = p, p
	}
	t.Nombre = Nombre(e, time.Now(), NombresLocales(perfil))
	return t, nil
}

// ---------- lo que hay en el bucket, de los demás equipos ----------

// Equipos lista las carpetas de equipo del bucket.
func Equipos(c tema.Respaldo) ([]string, error) {
	salida, err := exec.Command("aws", conPerfil(c, "s3", "ls", "s3://"+c.Bucket+"/")...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s", strings.TrimSpace(string(salida)))
	}
	return equiposDe(string(salida)), nil
}

// equiposDe saca los nombres de "aws s3 ls" (líneas "PRE nombre/").
func equiposDe(salida string) []string {
	var es []string
	for _, l := range strings.Split(salida, "\n") {
		c := strings.Fields(l)
		if len(c) == 2 && c[0] == "PRE" && strings.HasSuffix(c[1], "/") {
			es = append(es, strings.TrimSuffix(c[1], "/"))
		}
	}
	return es
}

// DeEquipo son las sesiones que respaldó un equipo.
type DeEquipo struct {
	Equipo   string
	Sesiones []Entrada
	Error    string // no se pudo leer su índice
}

// Nube lee los índices de los demás equipos (no el de este).
func Nube() ([]DeEquipo, error) {
	c, err := preparar()
	if err != nil {
		return nil, err
	}
	equipos, err := Equipos(c)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el bucket: %w", err)
	}
	var ds []DeEquipo
	for _, e := range equipos {
		if e == c.Equipo {
			continue
		}
		d := DeEquipo{Equipo: e}
		if d.Sesiones, err = IndiceDe(c, e); err != nil {
			d.Error = "sin índice"
		}
		ds = append(ds, d)
	}
	return ds, nil
}
