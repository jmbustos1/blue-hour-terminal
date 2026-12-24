// Package respaldo sube las sesiones de Claude Code de este equipo a un bucket
// de S3 (bht respaldar) y deja allí un índice, para listarlas desde otro
// equipo sin descargarlas.
//
// En el bucket, cada equipo escribe en su carpeta:
//
//	<equipo>/indice.jsonl                   una línea por sesión
//	<equipo>/<perfil>/projects/...          conversaciones, subagentes, salidas y memoria
//	<equipo>/<perfil>/file-history/...      copias para deshacer ediciones
//	<equipo>/<perfil>/history.jsonl         lo escrito en el prompt
//
// <perfil> es la carpeta de configuración sin el punto (claude, claude-work).
// Las subidas las hace el programa aws (aws s3 sync: solo sube lo que cambió).
package respaldo

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jmbustos1/blue-hour-terminal/internal/claude"
	"github.com/jmbustos1/blue-hour-terminal/internal/progreso"
	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
)

// Entrada es una sesión en el índice.
type Entrada struct {
	Equipo       string `json:"equipo"`
	Perfil       string `json:"perfil"`   // carpeta del perfil en el bucket: claude, claude-work…
	Sesion       string `json:"sesion"`   // id
	Proyecto     string `json:"proyecto"` // carpeta dentro de projects/
	Carpeta      string `json:"carpeta"`  // carpeta de trabajo en el equipo de origen
	Titulo       string `json:"titulo,omitempty"`
	Modo         string `json:"modo,omitempty"` // cli, sdk-cli (claude -p), claude-desktop
	PrimerPrompt string `json:"primer_prompt,omitempty"`
	Rama         string `json:"rama,omitempty"`
	// Cómo estaba la carpeta de origen al respaldar la sesión (si es de git).
	Repo       string    `json:"repo,omitempty"`    // URL del remoto origin
	Commit     string    `json:"commit,omitempty"`  // abreviado
	Cambios    bool      `json:"cambios,omitempty"` // había cambios sin commitear
	Inicio     time.Time `json:"inicio"`
	Ultima     time.Time `json:"ultima"`
	Bytes      int64     `json:"bytes"`
	Subagentes int       `json:"subagentes,omitempty"`
	Clave      string    `json:"clave"` // objeto de S3 con la conversación
}

// NombrePerfil es la carpeta del perfil en el bucket (.claude-work → claude-work).
func NombrePerfil(p claude.Perfil) string {
	return strings.TrimPrefix(filepath.Base(p.Dir), ".")
}

// Validar dice qué falta en la configuración.
func Validar(c tema.Respaldo) error {
	if c.Bucket == "" || c.Equipo == "" {
		return fmt.Errorf("respaldo sin configurar: añade a %s\n\n  respaldo:\n    bucket: <bucket de S3>\n    equipo: <nombre de este equipo>\n    perfil_aws: <perfil de ~/.aws, opcional>",
			filepath.Join(tema.Dir(), "config.yml"))
	}
	if strings.ContainsAny(c.Equipo, "/ \t") {
		return fmt.Errorf("respaldo: equipo no válido %q", c.Equipo)
	}
	return nil
}

// Subidas devuelve las órdenes de aws que suben los perfiles, en orden. Solo
// incluye lo que existe en disco.
func Subidas(c tema.Respaldo, perfiles []claude.Perfil) [][]string {
	var os_ [][]string
	base := "s3://" + c.Bucket + "/" + c.Equipo + "/"
	for _, p := range perfiles {
		dest := base + NombrePerfil(p) + "/"
		for _, carpeta := range []string{"projects", "file-history"} {
			if esDir(filepath.Join(p.Dir, carpeta)) {
				os_ = append(os_, conPerfil(c, "s3", "sync", filepath.Join(p.Dir, carpeta), dest+carpeta,
					"--only-show-errors", "--no-follow-symlinks"))
			}
		}
		if h := filepath.Join(p.Dir, "history.jsonl"); esArchivo(h) {
			os_ = append(os_, conPerfil(c, "s3", "cp", h, dest+"history.jsonl", "--only-show-errors"))
		}
	}
	return os_
}

// SubidasSesion devuelve las órdenes de aws que suben una sola sesión: su
// conversación, su carpeta (subagentes y salidas de herramientas), la memoria
// de su proyecto y sus copias para deshacer ediciones.
func SubidasSesion(c tema.Respaldo, p claude.Perfil, ruta string) [][]string {
	sesion := strings.TrimSuffix(filepath.Base(ruta), ".jsonl")
	dirProyecto := filepath.Dir(ruta)
	dest := "s3://" + c.Bucket + "/" + c.Equipo + "/" + NombrePerfil(p) + "/"
	destProyecto := dest + "projects/" + filepath.Base(dirProyecto) + "/"
	os_ := [][]string{conPerfil(c, "s3", "cp", ruta, destProyecto+sesion+".jsonl", "--only-show-errors")}
	for _, d := range []struct{ local, remoto string }{
		{filepath.Join(dirProyecto, sesion), destProyecto + sesion},
		{filepath.Join(dirProyecto, "memory"), destProyecto + "memory"},
		{filepath.Join(p.Dir, "file-history", sesion), dest + "file-history/" + sesion},
	} {
		if esDir(d.local) {
			os_ = append(os_, conPerfil(c, "s3", "sync", d.local, d.remoto, "--only-show-errors", "--no-follow-symlinks"))
		}
	}
	return os_
}

func conPerfil(c tema.Respaldo, args ...string) []string {
	if c.PerfilAWS != "" {
		args = append(args, "--profile", c.PerfilAWS)
	}
	return args
}

func esDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func esArchivo(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// ---------- índice ----------

// cache guarda lo leído de cada conversación, para no volver a leer las que no
// cambiaron (leerlas todas tarda: son cientos de MB).
type cache map[string]anotada

type anotada struct {
	V       int       `json:"v"` // versionCache con la que se leyó
	Bytes   int64     `json:"bytes"`
	Cambio  time.Time `json:"cambio"`
	Entrada Entrada   `json:"entrada"`
}

// versionCache cambia cuando el índice gana datos: obliga a releer.
const versionCache = 2

func archivoCache() string {
	d := os.Getenv("XDG_CACHE_HOME")
	if d == "" {
		home, _ := os.UserHomeDir()
		d = filepath.Join(home, ".cache")
	}
	return filepath.Join(d, "bht", "indice.json")
}

func leerCache(ruta string) cache {
	c := cache{}
	if b, err := os.ReadFile(ruta); err == nil {
		json.Unmarshal(b, &c)
	}
	return c
}

func (c cache) guardar(ruta string) {
	b, err := json.Marshal(c)
	if err != nil || os.MkdirAll(filepath.Dir(ruta), 0o700) != nil {
		return
	}
	os.WriteFile(ruta, b, 0o600)
}

// Indice lee las sesiones de primer nivel de los perfiles (no los subagentes,
// que van dentro de la carpeta de su sesión). La más reciente primero.
func Indice(equipo string, perfiles []claude.Perfil, c cache) []Entrada {
	var es []Entrada
	vivos := map[string]bool{}
	for _, p := range perfiles {
		nombre := NombrePerfil(p)
		rutas, _ := filepath.Glob(filepath.Join(p.Dir, "projects", "*", "*.jsonl"))
		for _, r := range rutas {
			st, err := os.Stat(r)
			if err != nil {
				continue
			}
			vivos[r] = true
			a, ok := c[r]
			if !ok || a.V != versionCache || a.Bytes != st.Size() || !a.Cambio.Equal(st.ModTime()) || a.Entrada.Equipo != equipo {
				a = anotada{V: versionCache, Bytes: st.Size(), Cambio: st.ModTime(), Entrada: leer(equipo, nombre, r, st.Size())}
				c[r] = a
			}
			es = append(es, a.Entrada)
		}
	}
	for r := range c {
		if !vivos[r] {
			delete(c, r)
		}
	}
	sort.SliceStable(es, func(i, j int) bool { return es[i].Ultima.After(es[j].Ultima) })
	return es
}

// IndiceCon vuelve a leer una sola sesión y devuelve el índice con lo demás
// tal como quedó en el último respaldo (la caché): así el índice describe lo
// que hay en el bucket, no las sesiones que cambiaron y aún no se subieron.
func IndiceCon(equipo string, p claude.Perfil, ruta string, c cache) []Entrada {
	if st, err := os.Stat(ruta); err == nil {
		c[ruta] = anotada{V: versionCache, Bytes: st.Size(), Cambio: st.ModTime(), Entrada: leer(equipo, NombrePerfil(p), ruta, st.Size())}
	}
	es := make([]Entrada, 0, len(c))
	for _, a := range c {
		es = append(es, a.Entrada)
	}
	sort.SliceStable(es, func(i, j int) bool {
		if !es[i].Ultima.Equal(es[j].Ultima) {
			return es[i].Ultima.After(es[j].Ultima)
		}
		return es[i].Clave < es[j].Clave
	})
	return es
}

func leer(equipo, perfil, ruta string, bytes int64) Entrada {
	sesion := strings.TrimSuffix(filepath.Base(ruta), ".jsonl")
	proyecto := filepath.Base(filepath.Dir(ruta))
	t := &progreso.Transcripcion{Ruta: ruta, Sesion: sesion}
	t.Leer()
	subs, _ := filepath.Glob(filepath.Join(filepath.Dir(ruta), sesion, "subagents", "*.jsonl"))
	g := EstadoGit(t.Cwd)
	return Entrada{
		Equipo: equipo, Perfil: perfil, Sesion: sesion, Proyecto: proyecto,
		Carpeta: t.Cwd, Titulo: t.Titulo, Modo: t.Modo, PrimerPrompt: cortar(primeraLinea(t.PrimerPrompt), 160),
		Rama: t.Rama, Repo: g.Repo, Commit: g.Commit, Cambios: g.Cambios,
		Inicio: t.Inicio, Ultima: t.Ultima, Bytes: bytes, Subagentes: len(subs),
		Clave: equipo + "/" + perfil + "/projects/" + proyecto + "/" + sesion + ".jsonl",
	}
}

func primeraLinea(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "<") {
			return l
		}
	}
	return ""
}

// cortar deja un texto en n caracteres como mucho, sin partir una letra.
func cortar(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// Escribir vuelca el índice como JSONL.
func Escribir(w io.Writer, es []Entrada) error {
	bw := bufio.NewWriter(w)
	enc := json.NewEncoder(bw)
	enc.SetEscapeHTML(false)
	for _, e := range es {
		if err := enc.Encode(e); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// ---------- la orden ----------

// Resumen es lo que hizo un respaldo.
type Resumen struct {
	Sesion                           string   // título de la sesión, si se respaldó una sola
	Sesiones, Interactivas, PorLotes int      // lo que hay en el índice
	Bytes                            int64    // de lo respaldado esta vez
	Avisos                           []string // lo que aws no pudo subir
	Duracion                         time.Duration
}

func (r Resumen) String() string {
	var s string
	if r.Sesion != "" {
		s = fmt.Sprintf("%s, %s, en %s", r.Sesion, tamano(r.Bytes), r.Duracion.Round(time.Second))
	} else {
		s = fmt.Sprintf("%d sesiones (%d interactivas, %d de pipeline), %s, en %s",
			r.Sesiones, r.Interactivas, r.PorLotes, tamano(r.Bytes), r.Duracion.Round(time.Second))
	}
	if len(r.Avisos) > 0 {
		s += fmt.Sprintf(" · %d avisos", len(r.Avisos))
	}
	return s
}

func tamano(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(b)/(1<<20))
	}
	return fmt.Sprintf("%d KB", b>>10)
}

// preparar comprueba que se puede respaldar.
func preparar() (tema.Respaldo, error) {
	c := tema.LeerConfig().Respaldo
	if err := Validar(c); err != nil {
		return c, err
	}
	if _, err := exec.LookPath("aws"); err != nil {
		return c, fmt.Errorf("respaldo: falta el programa aws (AWS CLI)")
	}
	return c, nil
}

// subir ejecuta las órdenes de aws. Lo que no pudo subir va en r.Avisos y no
// detiene lo demás.
func subir(out io.Writer, c tema.Respaldo, ordenes [][]string, r *Resumen) {
	for _, o := range ordenes {
		fmt.Fprintf(out, "  %s\n", o[len(o)-conteoFinal(c, o)-1])
		salida, err := exec.Command("aws", o...).CombinedOutput()
		if err == nil {
			continue
		}
		antes := len(r.Avisos)
		for _, l := range strings.Split(string(salida), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				r.Avisos = append(r.Avisos, l)
			}
		}
		if len(r.Avisos) == antes {
			r.Avisos = append(r.Avisos, "aws "+strings.Join(o[:2], " ")+": "+err.Error())
		}
	}
}

// subirIndice deja el índice en el bucket y cuenta lo que tiene.
func subirIndice(out io.Writer, c tema.Respaldo, es []Entrada, r *Resumen) error {
	tmp, err := os.CreateTemp("", "bht-indice-*.jsonl")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := Escribir(tmp, es); err != nil {
		return err
	}
	tmp.Close()
	dest := "s3://" + c.Bucket + "/" + c.Equipo + "/indice.jsonl"
	fmt.Fprintf(out, "  %s\n", dest)
	if salida, err := exec.Command("aws", conPerfil(c, "s3", "cp", tmp.Name(), dest, "--only-show-errors")...).CombinedOutput(); err != nil {
		return fmt.Errorf("respaldo: no se pudo subir el índice: %s", strings.TrimSpace(string(salida)))
	}
	for _, e := range es {
		r.Sesiones++
		if e.Modo == "sdk-cli" {
			r.PorLotes++
		} else {
			r.Interactivas++
		}
	}
	return nil
}

// Ejecutar sube todas las sesiones de este equipo, de todos los perfiles, y su
// índice. Escribe el progreso en out. El error es para lo que impide respaldar
// (configuración, aws ausente, índice).
func Ejecutar(out io.Writer) (Resumen, error) {
	var r Resumen
	inicio := time.Now()
	c, err := preparar()
	if err != nil {
		return r, err
	}
	home, _ := os.UserHomeDir()
	perfiles := claude.Perfiles(home)
	if len(perfiles) == 0 {
		return r, fmt.Errorf("respaldo: no hay sesiones de Claude Code (~/.claude*/projects)")
	}
	subir(out, c, Subidas(c, perfiles), &r)
	// el índice, después de subir: describe lo que ya está en el bucket
	cc := leerCache(archivoCache())
	es := Indice(c.Equipo, perfiles, cc)
	cc.guardar(archivoCache())
	if err := subirIndice(out, c, es, &r); err != nil {
		return r, err
	}
	for _, e := range es {
		r.Bytes += e.Bytes
	}
	r.Duracion = time.Since(inicio)
	return r, nil
}

// EjecutarSesion sube una sola sesión (la de ruta, del perfil en dirPerfil) y
// actualiza su línea del índice.
func EjecutarSesion(out io.Writer, dirPerfil, ruta string) (Resumen, error) {
	var r Resumen
	inicio := time.Now()
	c, err := preparar()
	if err != nil {
		return r, err
	}
	p := claude.Perfil{Dir: dirPerfil}
	subir(out, c, SubidasSesion(c, p, ruta), &r)
	cc := leerCache(archivoCache())
	es := IndiceCon(c.Equipo, p, ruta, cc)
	cc.guardar(archivoCache())
	if err := subirIndice(out, c, es, &r); err != nil {
		return r, err
	}
	if a, ok := cc[ruta]; ok {
		r.Bytes = a.Bytes
		r.Sesion = a.Entrada.Titulo
		if r.Sesion == "" {
			r.Sesion = cortar(a.Entrada.PrimerPrompt, 40)
		}
	}
	if r.Sesion == "" {
		r.Sesion = strings.TrimSuffix(filepath.Base(ruta), ".jsonl")[:8]
	}
	r.Duracion = time.Since(inicio)
	return r, nil
}

// conteoFinal: cuántos argumentos hay después del destino de una subida.
func conteoFinal(c tema.Respaldo, o []string) int {
	n := 1 // --only-show-errors
	if o[1] == "sync" {
		n++ // --no-follow-symlinks
	}
	if c.PerfilAWS != "" {
		n += 2
	}
	return n
}
