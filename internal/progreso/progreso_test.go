package progreso

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEdad(t *testing.T) {
	for s, quiero := range map[string]time.Duration{
		"05:09":       5*time.Minute + 9*time.Second,
		"13:26:46":    13*time.Hour + 26*time.Minute + 46*time.Second,
		"05-11:15:16": 5*24*time.Hour + 11*time.Hour + 15*time.Minute + 16*time.Second,
	} {
		if got := edad(s); got != quiero {
			t.Errorf("edad(%q) = %v, quería %v", s, got, quiero)
		}
	}
}

func TestEsClaude(t *testing.T) {
	casos := []struct {
		p      Proceso
		quiero bool
	}{
		{Proceso{Nombre: "claude", Args: "claude --resume 5926543e-31c1-46e4-a965-7ace81b46649"}, true},
		{Proceso{Nombre: "2.1.334", Args: "claude -p hola"}, true}, // macOS: se llama como su versión
		{Proceso{Nombre: "claude", Args: "/x/claude daemon run --json-path /x"}, false},
		{Proceso{Nombre: "claude", Args: "claude bg-pty-host --bg-pty-host /tmp/x.sock 200 50"}, false},
		{Proceso{Nombre: "claude", Args: "claude bg-spare --bg-spare /tmp/x.sock"}, false},
		{Proceso{Nombre: "zsh", Args: "-zsh"}, false},
	}
	for _, c := range casos {
		if c.p.EsClaude() != c.quiero {
			t.Errorf("%q: EsClaude = %v", c.p.Args, !c.quiero)
		}
	}
	if s := SesionDeArgs("claude --resume 5926543e-31c1-46e4-a965-7ace81b46649 --model x"); s != "5926543e-31c1-46e4-a965-7ace81b46649" {
		t.Errorf("SesionDeArgs = %q", s)
	}
	if !EsPorLotes("claude -p 'hola' --output-format json") || EsPorLotes("claude --resume x") {
		t.Error("EsPorLotes")
	}
}

func TestOrquestador(t *testing.T) {
	// el pipeline de auditoria: tmux → zsh → bash audito.sh → (subshell) bash audito.sh → claude -p
	ps := map[int]Proceso{
		1:  {PID: 1, Nombre: "launchd"},
		10: {PID: 10, PPID: 1, Nombre: "tmux", Args: "tmux new-session -A -s trabajo"},
		20: {PID: 20, PPID: 10, Nombre: "-zsh", Args: "-zsh"},
		30: {PID: 30, PPID: 20, Nombre: "bash", Args: "bash ./audito.sh ejecutar --solo NOVA-1526"},
		31: {PID: 31, PPID: 30, Nombre: "bash", Args: "bash ./audito.sh ejecutar --solo NOVA-1526"},
		40: {PID: 40, PPID: 31, Nombre: "2.1.334", Args: "claude -p prompt --output-format json"},
		// un Claude abierto a mano en un panel
		50: {PID: 50, PPID: 10, Nombre: "zsh", Args: "zsh"},
		60: {PID: 60, PPID: 50, Nombre: "claude", Args: "claude --resume 5926543e-31c1-46e4-a965-7ace81b46649"},
		// un orquestador en Python que lanza claude con sh -c
		70: {PID: 70, PPID: 20, Nombre: "python3", Args: "/usr/bin/python3 /x/orquesta.py --n 3"},
		71: {PID: 71, PPID: 70, Nombre: "sh", Args: "sh -c claude -p x"},
		72: {PID: 72, PPID: 71, Nombre: "claude", Args: "claude -p x"},
	}
	if pid, tit := Orquestador(ps, 40); pid != 30 || tit != "audito.sh ejecutar --solo NOVA-1526" {
		t.Errorf("pipeline: %d %q", pid, tit)
	}
	if pid, _ := Orquestador(ps, 60); pid != 0 {
		t.Errorf("a mano: %d, quería 0", pid)
	}
	if pid, tit := Orquestador(ps, 72); pid != 70 || tit != "orquesta.py --n 3" {
		t.Errorf("python: %d %q", pid, tit)
	}
	// terminal de VS Code: bash --init-file …/shellIntegration-bash.sh es interactiva
	ps[80] = Proceso{PID: 80, PPID: 1, Nombre: "code", Args: "/usr/share/code/code"}
	ps[81] = Proceso{PID: 81, PPID: 80, Nombre: "bash", Args: "/bin/bash --init-file /usr/share/code/shellIntegration-bash.sh"}
	ps[82] = Proceso{PID: 82, PPID: 81, Nombre: "claude", Args: "claude --resume"}
	if pid, tit := Orquestador(ps, 82); pid != 0 {
		t.Errorf("VS Code: %d %q, quería 0", pid, tit)
	}
	if c := CarpetaProyecto("/Users/x/Documents/forest/auditoria"); c != "-Users-x-Documents-forest-auditoria" {
		t.Errorf("CarpetaProyecto = %q", c)
	}
}

func TestEtiquetas(t *testing.T) {
	et := Etiquetas("cicd.pipeline.name=auditoria,cicd.pipeline.run.id=NOVA-1526, gen_ai.agent.name=revisor%20ligero")
	if et["cicd.pipeline.name"] != "auditoria" || et["cicd.pipeline.run.id"] != "NOVA-1526" || et["gen_ai.agent.name"] != "revisor ligero" {
		t.Errorf("%v", et)
	}
	if len(Etiquetas("")) != 0 {
		t.Error("vacío")
	}
}

func TestTranscripcionIncremental(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "s1.jsonl")
	escribir := func(ls ...string) {
		f, _ := os.OpenFile(ruta, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		for _, l := range ls {
			f.WriteString(l + "\n")
		}
		f.Close()
	}
	escribir(
		`{"type":"user","cwd":"/x/repo","gitBranch":"nova-1526","timestamp":"2026-12-03T10:00:00Z","message":{"role":"user","content":"Arregla el cálculo de minutos\nmás detalle"}}`,
		`{"type":"assistant","timestamp":"2026-12-03T10:00:05Z","message":{"role":"assistant","usage":{"output_tokens":120},"content":[{"type":"text","text":"Voy"},{"type":"tool_use","name":"TodoWrite","input":{"todos":[{"content":"a","status":"completed"},{"content":"b","status":"in_progress"},{"content":"c","status":"pending"}]}}]}}`,
		`{"type":"ai-title","aiTitle":"Minutos gratis","sessionId":"s1"}`,
	)
	tr := &Transcripcion{Ruta: ruta, Sesion: "s1"}
	tr.Leer()
	if tr.Titulo != "Minutos gratis" || tr.PrimerPrompt != "Arregla el cálculo de minutos" || tr.Cwd != "/x/repo" || tr.Rama != "nova-1526" {
		t.Fatalf("cabecera: %+v", tr)
	}
	if tot, hechas := tr.Tareas(); tot != 3 || hechas != 1 || tr.Pasos != 1 || tr.Tokens != 120 {
		t.Fatalf("tareas %d/%d pasos %d tokens %d", hechas, tot, tr.Pasos, tr.Tokens)
	}
	// crece: solo se lee lo nuevo; una línea a medio escribir espera a la próxima
	escribir(
		`{"type":"assistant","timestamp":"2026-12-03T10:01:00Z","message":{"role":"assistant","content":[{"type":"tool_use","name":"Bash","input":{"command":"go test ./...\necho fin"}}]}}`,
		`{"type":"custom-title","customTitle":"nova-1526","sessionId":"s1"}`,
		`{"type":"assistant","timestamp":"2026-12-03T10:01:30Z","message":{"role":"assistant","content":[{"type":"tool_use","name":"Edit","input":{"file_path":"/x/repo/minutes.go"}},{"type":"tool_use","name":"TodoWrite","input":{"todos":[{"content":"a","status":"completed"},{"content":"b","status":"completed"},{"content":"c","status":"in_progress"}]}}]}}`,
		`{"type":"assistant","isSidechain":true,"message":{"role":"assistant","content":[{"type":"tool_use","name":"Read","input":{"file_path":"/x/otro.go"}}]}}`,
	)
	f, _ := os.OpenFile(ruta, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString(`{"type":"assistant","message":{"role":"assist`) // sin terminar
	f.Close()
	tr.Leer()
	if tr.Titulo != "nova-1526" || tr.Pasos != 4 || tr.Accion != "☐ tareas" {
		t.Fatalf("después: título %q pasos %d acción %q", tr.Titulo, tr.Pasos, tr.Accion)
	}
	if tot, hechas := tr.Tareas(); tot != 3 || hechas != 2 {
		t.Fatalf("tareas %d/%d", hechas, tot)
	}
	if !tr.UltimoPrompt.Equal(time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("último prompt %v", tr.UltimoPrompt)
	}
	if !tr.Ultima.Equal(time.Date(2026, 12, 3, 10, 1, 30, 0, time.UTC)) {
		t.Fatalf("última %v", tr.Ultima)
	}
}

func TestTareasConTaskCreate(t *testing.T) {
	tr := &Transcripcion{}
	for _, b := range []bloque{
		{Name: "TaskCreate", Input: []byte(`{"subject":"uno"}`)},
		{Name: "TaskCreate", Input: []byte(`{"subject":"dos"}`)},
		{Name: "TaskUpdate", Input: []byte(`{"taskId":"1","status":"completed"}`)},
		{Name: "TaskCreate", Input: []byte(`{"subject":"tres"}`)},
		{Name: "TaskUpdate", Input: []byte(`{"taskId":"3","status":"deleted"}`)},
	} {
		tr.anotarTareas(b)
	}
	if tot, hechas := tr.Tareas(); tot != 2 || hechas != 1 {
		t.Fatalf("%d/%d, quería 1/2", hechas, tot)
	}
}
