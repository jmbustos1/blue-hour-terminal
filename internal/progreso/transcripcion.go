package progreso

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Transcripcion es lo que se sabe de una sesión de Claude Code leyendo su
// archivo ~/.claude*/projects/<carpeta>/<sesión>.jsonl, que crece en vivo.
// Se lee de forma incremental: cada vez solo lo nuevo.
type Transcripcion struct {
	Ruta, Sesion string
	Perfil       string // "claude", "work", "personal"… (de ~/.claude-<perfil>)

	Titulo, PrimerPrompt string
	Modo                 string // cómo se lanzó: "cli", "sdk-cli" (claude -p), "claude-desktop"
	Cwd, Rama            string
	Inicio, Ultima       time.Time // primer y último mensaje
	UltimoPrompt         time.Time // último mensaje escrito por la persona (o el orquestador)
	Pasos                int       // herramientas usadas por el agente principal
	Accion               string    // la última, resumida ("$ go test ./...")
	Tokens               int       // tokens de salida

	tareas      map[string]string // id → estado (TaskCreate/TaskUpdate)
	ordenTareas []string
	todos       []string // estados de la última lista de TodoWrite

	offset  int64
	tamano  int64
	ajustes time.Time // última modificación leída
}

// Tareas devuelve cuántas tareas lleva el agente y cuántas terminó (0, 0 si
// no lleva lista).
func (t *Transcripcion) Tareas() (total, hechas int) {
	estados := t.todos
	if len(t.ordenTareas) > 0 {
		estados = nil
		for _, id := range t.ordenTareas {
			if e := t.tareas[id]; e != "deleted" {
				estados = append(estados, e)
			}
		}
	}
	for _, e := range estados {
		total++
		if e == "completed" {
			hechas++
		}
	}
	return
}

type linea struct {
	Type        string    `json:"type"`
	Cwd         string    `json:"cwd"`
	GitBranch   string    `json:"gitBranch"`
	Timestamp   time.Time `json:"timestamp"`
	IsSidechain bool      `json:"isSidechain"`
	Entrypoint  string    `json:"entrypoint"`
	CustomTitle string    `json:"customTitle"`
	AiTitle     string    `json:"aiTitle"`
	Message     struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
		Usage   struct {
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

type bloque struct {
	Type  string          `json:"type"`
	Name  string          `json:"name"`
	ID    string          `json:"id"`
	Text  string          `json:"text"`
	Input json.RawMessage `json:"input"`
}

// Leer lee lo nuevo del archivo. Devuelve false si no cambió.
func (t *Transcripcion) Leer() bool {
	info, err := os.Stat(t.Ruta)
	if err != nil {
		return false
	}
	if info.Size() == t.tamano && info.ModTime().Equal(t.ajustes) {
		return false
	}
	if info.Size() < t.offset { // el archivo se reescribió: empezar de nuevo
		*t = Transcripcion{Ruta: t.Ruta, Sesion: t.Sesion, Perfil: t.Perfil}
	}
	f, err := os.Open(t.Ruta)
	if err != nil {
		return false
	}
	defer f.Close()
	if _, err := f.Seek(t.offset, io.SeekStart); err != nil {
		return false
	}
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		b, err := r.ReadBytes('\n')
		if err != nil {
			break // una línea a medio escribir se lee la próxima vez
		}
		t.offset += int64(len(b))
		t.procesar(b)
	}
	t.tamano, t.ajustes = info.Size(), info.ModTime()
	return true
}

func (t *Transcripcion) procesar(b []byte) {
	var l linea
	if json.Unmarshal(b, &l) != nil {
		return
	}
	switch l.Type {
	case "custom-title":
		if l.CustomTitle != "" {
			t.Titulo = l.CustomTitle
		}
		return
	case "ai-title":
		if l.AiTitle != "" && t.Titulo == "" {
			t.Titulo = l.AiTitle
		}
		return
	case "user", "assistant":
	default:
		return
	}
	if l.Cwd != "" {
		t.Cwd = l.Cwd
	}
	if l.GitBranch != "" {
		t.Rama = l.GitBranch
	}
	if l.Entrypoint != "" && t.Modo == "" {
		t.Modo = l.Entrypoint
	}
	if !l.Timestamp.IsZero() {
		if t.Inicio.IsZero() {
			t.Inicio = l.Timestamp
		}
		t.Ultima = l.Timestamp
	}
	if l.IsSidechain {
		return // subagentes: cuentan en su propia transcripción
	}
	if l.Type == "user" {
		if txt := textoDe(l.Message.Content); txt != "" {
			if t.PrimerPrompt == "" {
				t.PrimerPrompt = txt
			}
			t.UltimoPrompt = l.Timestamp
		}
		return
	}
	t.Tokens += l.Message.Usage.OutputTokens
	var bs []bloque
	if json.Unmarshal(l.Message.Content, &bs) != nil {
		return
	}
	for _, x := range bs {
		if x.Type != "tool_use" {
			continue
		}
		t.Pasos++
		t.Accion = resumen(x.Name, x.Input)
		t.anotarTareas(x)
	}
}

// textoDe saca el texto de un mensaje de usuario (cadena o lista de bloques),
// sin los que son resultados de herramientas.
func textoDe(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return primeraLinea(s)
	}
	var bs []bloque
	if json.Unmarshal(raw, &bs) == nil {
		for _, x := range bs {
			if x.Type == "text" && strings.TrimSpace(x.Text) != "" {
				return primeraLinea(x.Text)
			}
		}
	}
	return ""
}

func primeraLinea(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "<") {
			return l
		}
	}
	return ""
}

// resumen describe una llamada a herramienta en pocas palabras.
func resumen(nombre string, raw json.RawMessage) string {
	var in map[string]any
	json.Unmarshal(raw, &in)
	cad := func(k string) string {
		if v, ok := in[k].(string); ok {
			return primeraLinea(v)
		}
		return ""
	}
	switch nombre {
	case "Bash":
		return "$ " + cad("command")
	case "Edit", "MultiEdit", "Write", "NotebookEdit":
		return "✎ " + filepath.Base(cad("file_path"))
	case "Read":
		return "≡ " + filepath.Base(cad("file_path"))
	case "Grep", "Glob":
		return "⌕ " + cad("pattern")
	case "WebSearch":
		return "⌕ " + cad("query")
	case "WebFetch":
		return "↓ " + cad("url")
	case "Task", "Agent":
		return "⇢ " + cad("description")
	case "TodoWrite", "TaskCreate", "TaskUpdate", "TaskList", "TaskGet":
		return "☐ tareas"
	}
	return "· " + nombre
}

func (t *Transcripcion) anotarTareas(x bloque) {
	var in struct {
		Todos []struct {
			Status string `json:"status"`
		} `json:"todos"`
		TaskID string `json:"taskId"`
		Status string `json:"status"`
	}
	json.Unmarshal(x.Input, &in)
	switch x.Name {
	case "TodoWrite":
		t.todos = t.todos[:0]
		for _, td := range in.Todos {
			t.todos = append(t.todos, td.Status)
		}
	case "TaskCreate":
		if t.tareas == nil {
			t.tareas = map[string]string{}
		}
		// el id lo asigna la herramienta (aparece en su resultado); se usa el
		// orden de creación: la tarea n se llama "n"
		id := itoa(len(t.ordenTareas) + 1)
		t.tareas[id] = "pending"
		t.ordenTareas = append(t.ordenTareas, id)
	case "TaskUpdate":
		if t.tareas != nil && in.TaskID != "" && in.Status != "" {
			if _, ok := t.tareas[in.TaskID]; ok {
				t.tareas[in.TaskID] = in.Status
			}
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
