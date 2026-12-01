// Package claude lee las sesiones de Claude Code guardadas en disco, de
// todos los perfiles (~/.claude y ~/.claude-*), sin modificarlas.
package claude

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Perfil es un directorio de configuración de Claude Code.
type Perfil struct {
	Nombre     string // "claude", "work", "personal"...
	Dir        string // ruta absoluta
	PorDefecto bool   // ~/.claude: se usa sin CLAUDE_CONFIG_DIR
}

// Sesion es una conversación de Claude Code.
type Sesion struct {
	ID         string
	Perfil     Perfil
	Titulo     string
	Dir        string // carpeta donde se inició
	Rama       string // última rama de git vista
	Modificada time.Time
}

// Perfiles busca ~/.claude y ~/.claude-<nombre> que tengan sesiones.
func Perfiles(home string) []Perfil {
	var ps []Perfil
	base := filepath.Join(home, ".claude")
	if esDir(filepath.Join(base, "projects")) {
		ps = append(ps, Perfil{Nombre: "claude", Dir: base, PorDefecto: true})
	}
	otros, _ := filepath.Glob(filepath.Join(home, ".claude-*"))
	for _, d := range otros {
		n := filepath.Base(d)
		if strings.Contains(n, "backup") || !esDir(filepath.Join(d, "projects")) {
			continue
		}
		ps = append(ps, Perfil{Nombre: strings.TrimPrefix(n, ".claude-"), Dir: d})
	}
	return ps
}

func esDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// Lector mantiene una caché por archivo y solo lee lo que se añadió desde
// la última vez, porque las sesiones activas crecen y algunas pesan decenas de MB.
type Lector struct {
	Perfiles []Perfil
	mu       sync.Mutex
	cache    map[string]*entrada
}

type entrada struct {
	leido       int64 // bytes ya procesados (solo líneas completas)
	s           Sesion
	propio      string // título puesto con /rename
	auto        string // título generado por Claude
	primerTexto string // primer mensaje del usuario, si no hay título
}

func NuevoLector(perfiles []Perfil) *Lector {
	return &Lector{Perfiles: perfiles, cache: map[string]*entrada{}}
}

// Leer devuelve todas las sesiones, de la más reciente a la más antigua.
func (l *Lector) Leer() []Sesion {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Sesion
	for _, p := range l.Perfiles {
		archivos, _ := filepath.Glob(filepath.Join(p.Dir, "projects", "*", "*.jsonl"))
		for _, a := range archivos {
			fi, err := os.Stat(a)
			if err != nil {
				continue
			}
			e := l.cache[a]
			if e == nil || fi.Size() < e.leido {
				e = &entrada{s: Sesion{ID: strings.TrimSuffix(filepath.Base(a), ".jsonl"), Perfil: p}}
				l.cache[a] = e
			}
			if fi.Size() > e.leido {
				e.leer(a)
			}
			s := e.s
			s.Modificada = fi.ModTime()
			s.Titulo = primero(e.propio, e.auto, e.primerTexto)
			if s.Titulo == "" {
				continue // sesión vacía: nunca se escribió nada
			}
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Modificada.After(out[j].Modificada) })
	return out
}

func primero(v ...string) string {
	for _, s := range v {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

func (e *entrada) leer(ruta string) {
	f, err := os.Open(ruta)
	if err != nil {
		return
	}
	defer f.Close()
	if _, err := f.Seek(e.leido, io.SeekStart); err != nil {
		return
	}
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		linea, err := r.ReadBytes('\n')
		if err != nil {
			return // línea incompleta o fin: se relee la próxima vez
		}
		e.leido += int64(len(linea))
		e.procesar(linea)
	}
}

var (
	marcaPropio = []byte(`"type":"custom-title"`)
	marcaAuto   = []byte(`"type":"ai-title"`)
	marcaUser   = []byte(`"type":"user"`)
)

func (e *entrada) procesar(b []byte) {
	// Los campos de primer nivel (cwd, gitBranch) van al principio de la línea;
	// buscar solo ahí evita confundirlos con texto citado dentro de un mensaje.
	cabeza := b
	if len(cabeza) > 2048 {
		cabeza = cabeza[:2048]
	}
	if len(b) < 4096 {
		switch {
		case bytes.Contains(b, marcaPropio):
			var v struct {
				T string `json:"customTitle"`
			}
			if json.Unmarshal(b, &v) == nil && v.T != "" {
				e.propio = v.T
			}
			return
		case bytes.Contains(b, marcaAuto):
			var v struct {
				T string `json:"aiTitle"`
			}
			if json.Unmarshal(b, &v) == nil && v.T != "" {
				e.auto = v.T
			}
			return
		}
	}
	if r := campo(cabeza, "gitBranch"); r != "" {
		e.s.Rama = r
	}
	if e.primerTexto == "" && bytes.Contains(cabeza, marcaUser) {
		var v struct {
			Cwd     string `json:"cwd"`
			IsMeta  bool   `json:"isMeta"`
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(b, &v) != nil || v.IsMeta {
			return
		}
		if e.s.Dir == "" {
			e.s.Dir = v.Cwd
		}
		if t := texto(v.Message.Content); t != "" && !strings.HasPrefix(t, "<") {
			e.primerTexto = strings.Join(strings.Fields(t), " ")
		}
	}
	if e.s.Dir == "" {
		e.s.Dir = campo(cabeza, "cwd")
	}
}

// texto extrae el texto de un contenido que puede ser una cadena o una lista de bloques.
func texto(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var bloques []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &bloques) == nil {
		for _, bl := range bloques {
			if bl.Type == "text" && strings.TrimSpace(bl.Text) != "" {
				return bl.Text
			}
		}
	}
	return ""
}

// campo lee el valor de texto de "nombre":"valor" sin decodificar la línea entera.
func campo(b []byte, nombre string) string {
	clave := []byte(`"` + nombre + `":"`)
	i := bytes.Index(b, clave)
	if i < 0 {
		return ""
	}
	resto := b[i+len(clave)-1:] // empieza en la comilla de apertura
	for j := 1; j < len(resto); j++ {
		if resto[j] == '\\' {
			j++
			continue
		}
		if resto[j] == '"' {
			var v string
			if json.Unmarshal(resto[:j+1], &v) == nil {
				return v
			}
			return ""
		}
	}
	return ""
}
