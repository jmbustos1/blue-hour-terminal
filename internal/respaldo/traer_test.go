package respaldo

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNormalizarRepo(t *testing.T) {
	casos := map[string]string{
		"git@github.com:jmbustos1/blue-hour-terminal.git":         "github.com/jmbustos1/blue-hour-terminal",
		"https://github.com/jmbustos1/blue-hour-terminal":         "github.com/jmbustos1/blue-hour-terminal",
		"https://usuario:secreto@github.com/jmbustos1/repo.git\n": "github.com/jmbustos1/repo",
		"ssh://git@gitlab.com/a/b.git":                            "gitlab.com/a/b",
		"":                                                        "",
	}
	for entra, quiero := range casos {
		if sale := NormalizarRepo(entra); sale != quiero {
			t.Errorf("NormalizarRepo(%q) = %q, quiero %q", entra, sale, quiero)
		}
	}
}

func TestBuscar(t *testing.T) {
	es := []Entrada{
		{Sesion: "8b20a372-0000-0000-0000-000000000001", Titulo: "rda"},
		{Sesion: "8b20ffff-0000-0000-0000-000000000002", Titulo: "rda"},
		{Sesion: "12ee8beb-0000-0000-0000-000000000003", Titulo: "tmux-2"},
	}
	for consulta, quiero := range map[string]string{
		"12ee":       es[2].Sesion, // principio del id
		"tmux-2":     es[2].Sesion, // título
		"8b20a3":     es[0].Sesion,
		es[1].Sesion: es[1].Sesion, // id completo
	} {
		if e, err := Buscar(es, consulta); err != nil || e.Sesion != quiero {
			t.Errorf("Buscar(%q) = %q, %v; quiero %q", consulta, e.Sesion, err, quiero)
		}
	}
	if _, err := Buscar(es, "rda"); err == nil || !strings.Contains(err.Error(), "2 sesiones") {
		t.Errorf("dos con el mismo título: debe pedir el id: %v", err)
	}
	if _, err := Buscar(es, "8b20"); err == nil {
		t.Error("un principio de id ambiguo debe fallar")
	}
	if _, err := Buscar(es, "12e"); err == nil {
		t.Error("menos de 4 caracteres no vale como principio de id")
	}
	if _, err := Buscar(es, "nada"); err == nil {
		t.Error("lo que no existe debe fallar")
	}
}

func TestNombre(t *testing.T) {
	hoy := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	usados := map[string]bool{"repetida-2026-12-24": true, "tres-2026-12-24": true, "tres-2026-12-24-2": true}
	casos := []struct{ titulo, quiero string }{
		{"rda", "rda-2026-12-24"},
		{"Conexión con ThinkPad", "conexión-con-thinkpad-2026-12-24"},
		{"  ¿qué/pasa?  ", "qué-pasa-2026-12-24"},
		{"", "sesion-8b20a372-2026-12-24"},
		// ya venía de otra traída: no acumula fechas ni contadores
		{"rda-2026-12-20", "rda-2026-12-24"},
		{"rda-2026-12-20-2", "rda-2026-12-24"},
		{"rda-2026-11-01-2026-12-20", "rda-2026-12-24"},
		{"v2-2026", "v2-2026-2026-12-24"}, // un número suelto no es una fecha
		// ya hay una con ese nombre en este equipo
		{"repetida", "repetida-2026-12-24-2"},
		{"repetida-2026-12-24", "repetida-2026-12-24-2"},
		{"tres", "tres-2026-12-24-3"},
	}
	for _, c := range casos {
		if sale := Nombre(Entrada{Sesion: "8b20a372-0000", Titulo: c.titulo}, hoy, usados); sale != c.quiero {
			t.Errorf("Nombre(%q) = %q, quiero %q", c.titulo, sale, c.quiero)
		}
	}
}

func TestNombresLocales(t *testing.T) {
	_, ps := perfilesDePrueba(t) // s1 se llama "login"; s2 no tiene nombre
	proy := filepath.Join(ps[0].Dir, "projects", "-home-x-repo")
	f, _ := os.OpenFile(filepath.Join(proy, s1+".jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"type":"custom-title","customTitle":"login-2026-12-24","sessionId":"` + s1 + `"}`) // renombrada; sin salto final
	f.Close()
	sale := NombresLocales(ps[0].Dir)
	if len(sale) != 1 || !sale["login-2026-12-24"] {
		t.Errorf("NombresLocales: %v", sale)
	}
}

func TestAviso(t *testing.T) {
	o := Entrada{Equipo: "macbook", Carpeta: "/Users/x/repo", Rama: "main", Repo: "github.com/x/repo", Commit: "aaa1111",
		Ultima: time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)}
	casos := []struct {
		nombre string
		o      Entrada
		aqui   Git
		tiene  []string
		no     []string
	}{
		{"mismo commit", o, Git{Es: true, Repo: "github.com/x/repo", Rama: "main", Commit: "aaa1111"},
			[]string{"equipo macbook, carpeta /Users/x/repo", "equipo thinkpad, carpeta /home/x/repo", "mismo repositorio y mismo commit (aaa1111)"},
			[]string{"cambios sin commitear"}},
		{"otro commit, con cambios aquí", o, Git{Es: true, Repo: "github.com/x/repo", Rama: "dev", Commit: "bbb2222", Cambios: true},
			[]string{"el origen estaba en el commit aaa1111 (rama main) y aquí está en bbb2222 (rama dev)", "Aquí hay cambios sin commitear"}, nil},
		{"aquí no hay repositorio", o, Git{},
			[]string{"esta carpeta no lo es", "el código del origen no está aquí"}, nil},
		{"otro repositorio", o, Git{Es: true, Repo: "github.com/x/otro", Rama: "main", Commit: "ccc3333"},
			[]string{"el origen era otro repositorio (github.com/x/repo, commit aaa1111); esta carpeta es github.com/x/otro"}, nil},
		{"origen sin git", Entrada{Equipo: "macbook", Carpeta: "/Users/x/Documents"}, Git{},
			[]string{"ni la carpeta de origen ni esta son repositorios"}, nil},
		{"origen de un índice antiguo: rama sin commit", Entrada{Equipo: "macbook", Carpeta: "/Users/x/repo", Rama: "main"},
			Git{Es: true, Repo: "github.com/x/repo", Rama: "main", Commit: "bbb2222"},
			[]string{"el origen era un repositorio en la rama main (no se anotó su commit); esta carpeta es github.com/x/repo, rama main, commit bbb2222"}, nil},
		{"cambios sin commitear en el origen", Entrada{Equipo: "macbook", Carpeta: "/Users/x/repo", Repo: "github.com/x/repo", Commit: "aaa1111", Cambios: true},
			Git{Es: true, Repo: "github.com/x/repo", Commit: "aaa1111"},
			[]string{"En el origen había cambios sin commitear cuando se respaldó la sesión: no están aquí"}, nil},
	}
	for _, c := range casos {
		sale := Aviso(c.o, "thinkpad", "/home/x/repo", c.aqui)
		for _, s := range c.tiene {
			if !strings.Contains(sale, s) {
				t.Errorf("%s: falta %q en:\n%s", c.nombre, s, sale)
			}
		}
		for _, s := range c.no {
			if strings.Contains(sale, s) {
				t.Errorf("%s: sobra %q en:\n%s", c.nombre, s, sale)
			}
		}
	}
}

func TestSalidaHook(t *testing.T) {
	var d struct {
		HookSpecificOutput struct{ HookEventName, AdditionalContext string } `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(SalidaHook("hola \"tú\"\notra línea")), &d); err != nil {
		t.Fatal(err)
	}
	if d.HookSpecificOutput.HookEventName != "SessionStart" || d.HookSpecificOutput.AdditionalContext != "hola \"tú\"\notra línea" {
		t.Errorf("SalidaHook: %+v", d)
	}
}

func TestOrdenDeTraida(t *testing.T) {
	tr := Traida{Conversacion: "/home/x/.cache/bht/nube/macbook/claude-work/abc.jsonl", Ficha: "/home/x/.cache/bht/nube/macbook/claude-work/abc.ficha.json",
		Nombre: "conexión-con-thinkpad-2026-12-24", Perfil: "/home/x/.claude-work"}
	quiero := "BHT_TRAIDA=/home/x/.cache/bht/nube/macbook/claude-work/abc.ficha.json CLAUDE_CONFIG_DIR=/home/x/.claude-work claude --resume /home/x/.cache/bht/nube/macbook/claude-work/abc.jsonl --fork-session -n 'conexión-con-thinkpad-2026-12-24'"
	if sale := tr.Orden("claude"); sale != quiero {
		t.Errorf("Orden:\n%s\nquiero:\n%s", sale, quiero)
	}
	tr.Perfil = ""
	if strings.Contains(tr.Orden("claude"), "CLAUDE_CONFIG_DIR") {
		t.Error("sin perfil no va CLAUDE_CONFIG_DIR")
	}
}

func TestLeerIndice(t *testing.T) {
	var b bytes.Buffer
	Escribir(&b, []Entrada{{Sesion: "a", Titulo: "uno", Commit: "abc", Cambios: true}, {Sesion: "b"}})
	es, err := LeerIndice(&b)
	if err != nil || len(es) != 2 || es[0].Titulo != "uno" || !es[0].Cambios || es[1].Sesion != "b" {
		t.Errorf("LeerIndice: %v %+v", err, es)
	}
}

func TestEquiposDe(t *testing.T) {
	salida := "                           PRE macbook/\n                           PRE thinkpad/\n2026-12-24 01:00:00        120 suelto.txt\n"
	if sale := equiposDe(salida); len(sale) != 2 || sale[0] != "macbook" || sale[1] != "thinkpad" {
		t.Errorf("equiposDe: %v", sale)
	}
}
