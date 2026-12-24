package respaldo

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jmbustos1/blue-hour-terminal/internal/claude"
	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
)

const (
	s1 = "11111111-1111-1111-1111-111111111111"
	s2 = "22222222-2222-2222-2222-222222222222"
)

func escribir(t *testing.T, ruta, texto string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ruta, []byte(texto), 0o644); err != nil {
		t.Fatal(err)
	}
}

func conversacion(sesion, modo, prompt, hora string) string {
	return `{"type":"user","cwd":"/home/x/repo","gitBranch":"main","entrypoint":"` + modo + `","sessionId":"` + sesion +
		`","timestamp":"` + hora + `","message":{"role":"user","content":"` + prompt + `"}}` + "\n" +
		`{"type":"assistant","cwd":"/home/x/repo","sessionId":"` + sesion + `","timestamp":"` + hora +
		`","message":{"role":"assistant","content":[{"type":"text","text":"hola"}]}}` + "\n"
}

func perfilesDePrueba(t *testing.T) (string, []claude.Perfil) {
	home := t.TempDir()
	work := filepath.Join(home, ".claude-work")
	proy := filepath.Join(work, "projects", "-home-x-repo")
	escribir(t, filepath.Join(proy, s1+".jsonl"),
		conversacion(s1, "cli", "arregla el login", "2026-12-01T10:00:00Z")+
			`{"type":"custom-title","customTitle":"login","sessionId":"`+s1+`"}`+"\n")
	escribir(t, filepath.Join(proy, s1, "subagents", "agent-a.jsonl"), "{}\n")
	escribir(t, filepath.Join(proy, s1, "subagents", "agent-a.meta.json"), "{}")
	escribir(t, filepath.Join(proy, s2+".jsonl"), conversacion(s2, "sdk-cli", "# Behaviour review\\n\\nEres un revisor", "2026-12-02T10:00:00Z"))
	escribir(t, filepath.Join(work, "history.jsonl"), "{}\n")
	return home, []claude.Perfil{{Nombre: "work", Dir: work}}
}

func TestSubidas(t *testing.T) {
	_, ps := perfilesDePrueba(t)
	d := ps[0].Dir
	sale := Subidas(tema.Respaldo{Bucket: "b", Equipo: "thinkpad", PerfilAWS: "bht"}, ps)
	quiero := [][]string{
		{"s3", "sync", d + "/projects", "s3://b/thinkpad/claude-work/projects", "--only-show-errors", "--no-follow-symlinks", "--profile", "bht"},
		{"s3", "cp", d + "/history.jsonl", "s3://b/thinkpad/claude-work/history.jsonl", "--only-show-errors", "--profile", "bht"},
	}
	if !reflect.DeepEqual(sale, quiero) {
		t.Errorf("Subidas:\n%v\nquiero:\n%v", sale, quiero)
	}
	// sin perfil de aws no se pasa --profile
	for _, o := range Subidas(tema.Respaldo{Bucket: "b", Equipo: "e"}, ps) {
		if strings.Contains(strings.Join(o, " "), "--profile") {
			t.Errorf("no debía llevar --profile: %v", o)
		}
	}
	// el destino de cada orden es lo que se muestra al respaldar
	c := tema.Respaldo{Bucket: "b", Equipo: "thinkpad", PerfilAWS: "bht"}
	for _, o := range Subidas(c, ps) {
		if dest := o[len(o)-conteoFinal(c, o)-1]; !strings.HasPrefix(dest, "s3://b/thinkpad/") {
			t.Errorf("destino mal sacado: %q de %v", dest, o)
		}
	}
}

func TestIndice(t *testing.T) {
	_, ps := perfilesDePrueba(t)
	c := cache{}
	es := Indice("thinkpad", ps, c)
	if len(es) != 2 {
		t.Fatalf("quiero 2 sesiones (los subagentes no cuentan), hay %d: %+v", len(es), es)
	}
	lotes, inter := es[0], es[1] // la más reciente primero
	if lotes.Sesion != s2 || lotes.Modo != "sdk-cli" || lotes.PrimerPrompt != "# Behaviour review" {
		t.Errorf("sesión de pipeline: %+v", lotes)
	}
	quiero := Entrada{
		Equipo: "thinkpad", Perfil: "claude-work", Sesion: s1, Proyecto: "-home-x-repo", Carpeta: "/home/x/repo",
		Titulo: "login", Modo: "cli", PrimerPrompt: "arregla el login", Rama: "main",
		Inicio: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), Ultima: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		Bytes: inter.Bytes, Subagentes: 1,
		Clave: "thinkpad/claude-work/projects/-home-x-repo/" + s1 + ".jsonl",
	}
	if inter != quiero {
		t.Errorf("sesión interactiva:\n%+v\nquiero:\n%+v", inter, quiero)
	}

	// la caché evita volver a leer lo que no cambió, y se entera de lo que sí
	ruta := filepath.Join(ps[0].Dir, "projects", "-home-x-repo", s1+".jsonl")
	a := c[ruta]
	a.Entrada.Titulo = "de la caché"
	c[ruta] = a
	if es := Indice("thinkpad", ps, c); es[1].Titulo != "de la caché" {
		t.Errorf("debía usar la caché: %+v", es[1])
	}
	f, _ := os.OpenFile(ruta, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"type":"custom-title","customTitle":"login-2","sessionId":"` + s1 + `"}` + "\n")
	f.Close()
	if es := Indice("thinkpad", ps, c); es[1].Titulo != "login-2" {
		t.Errorf("debía releer el archivo cambiado: %+v", es[1])
	}
	// una sesión borrada sale de la caché
	os.Remove(ruta)
	if es := Indice("thinkpad", ps, c); len(es) != 1 || len(c) != 1 {
		t.Errorf("la sesión borrada sigue: %d sesiones, %d en caché", len(es), len(c))
	}
}

func TestEscribir(t *testing.T) {
	_, ps := perfilesDePrueba(t)
	var b bytes.Buffer
	if err := Escribir(&b, Indice("thinkpad", ps, cache{})); err != nil {
		t.Fatal(err)
	}
	lineas := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lineas) != 2 {
		t.Fatalf("una línea por sesión: %q", b.String())
	}
	var e Entrada
	if err := json.Unmarshal([]byte(lineas[1]), &e); err != nil || e.Sesion != s1 || e.Subagentes != 1 {
		t.Errorf("línea ilegible o distinta: %v %+v", err, e)
	}
}

func TestValidar(t *testing.T) {
	if Validar(tema.Respaldo{}) == nil || Validar(tema.Respaldo{Bucket: "b"}) == nil {
		t.Error("sin bucket o sin equipo debe fallar")
	}
	if Validar(tema.Respaldo{Bucket: "b", Equipo: "mi equipo"}) == nil || Validar(tema.Respaldo{Bucket: "b", Equipo: "a/b"}) == nil {
		t.Error("un equipo con espacios o barras debe fallar")
	}
	if err := Validar(tema.Respaldo{Bucket: "b", Equipo: "thinkpad"}); err != nil {
		t.Error(err)
	}
}

func TestCortar(t *testing.T) {
	if s := cortar("añadir ñandú", 6); s != "añadi…" {
		t.Errorf("cortar: %q", s)
	}
	if s := cortar("corto", 10); s != "corto" {
		t.Errorf("cortar: %q", s)
	}
}

func TestSubidasSesion(t *testing.T) {
	_, ps := perfilesDePrueba(t)
	d := ps[0].Dir
	proy := filepath.Join(d, "projects", "-home-x-repo")
	escribir(t, filepath.Join(proy, "memory", "MEMORY.md"), "x")
	escribir(t, filepath.Join(d, "file-history", s1, "a@v1"), "x")
	c := tema.Respaldo{Bucket: "b", Equipo: "thinkpad"}
	base := "s3://b/thinkpad/claude-work/"
	quiero := [][]string{
		{"s3", "cp", proy + "/" + s1 + ".jsonl", base + "projects/-home-x-repo/" + s1 + ".jsonl", "--only-show-errors"},
		{"s3", "sync", proy + "/" + s1, base + "projects/-home-x-repo/" + s1, "--only-show-errors", "--no-follow-symlinks"},
		{"s3", "sync", proy + "/memory", base + "projects/-home-x-repo/memory", "--only-show-errors", "--no-follow-symlinks"},
		{"s3", "sync", d + "/file-history/" + s1, base + "file-history/" + s1, "--only-show-errors", "--no-follow-symlinks"},
	}
	if sale := SubidasSesion(c, ps[0], filepath.Join(proy, s1+".jsonl")); !reflect.DeepEqual(sale, quiero) {
		t.Errorf("SubidasSesion:\n%v\nquiero:\n%v", sale, quiero)
	}
	// una sesión sin subagentes ni historial: solo su conversación (y la memoria del proyecto)
	if sale := SubidasSesion(c, ps[0], filepath.Join(proy, s2+".jsonl")); len(sale) != 2 || sale[0][1] != "cp" || !strings.HasSuffix(sale[1][3], "/memory") {
		t.Errorf("SubidasSesion sin carpeta propia: %v", sale)
	}
}

func TestIndiceCon(t *testing.T) {
	_, ps := perfilesDePrueba(t)
	proy := filepath.Join(ps[0].Dir, "projects", "-home-x-repo")
	c := cache{}
	Indice("thinkpad", ps, c) // un respaldo completo anterior
	// cambian las dos sesiones, pero solo se respalda la primera
	for _, s := range []string{s1, s2} {
		f, _ := os.OpenFile(filepath.Join(proy, s+".jsonl"), os.O_APPEND|os.O_WRONLY, 0)
		f.WriteString(`{"type":"custom-title","customTitle":"nuevo-` + s[:1] + `","sessionId":"` + s + `"}` + "\n")
		f.Close()
	}
	es := IndiceCon("thinkpad", ps[0], filepath.Join(proy, s1+".jsonl"), c)
	if len(es) != 2 {
		t.Fatalf("el índice conserva las demás sesiones: %+v", es)
	}
	titulos := map[string]string{}
	for _, e := range es {
		titulos[e.Sesion] = e.Titulo
	}
	if titulos[s1] != "nuevo-1" || titulos[s2] != "" {
		t.Errorf("solo debía actualizarse la sesión respaldada: %v", titulos)
	}
}
