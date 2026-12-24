package guardado

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	s1 = "11111111-1111-1111-1111-111111111111"
	s2 = "22222222-2222-2222-2222-222222222222"
	s3 = "33333333-3333-3333-3333-333333333333"
)

func linea(c ...string) string { return strings.Join(c, "\t") }

func TestLimpiar(t *testing.T) {
	guardado := strings.Join([]string{
		// sin título: resurrect deja la línea corrida una columna
		linea("pane", "trabajo", "1", "1", ":*", "0", ":/home/x/repo", "0", "bash", "920068", ":"),
		linea("pane", "trabajo", "1", "1", ":*", "1", "bht", ":/home/x", "0", "bht", ":bht panel"),
		linea("pane", "trabajo", "1", "1", ":*", "3", "✳ algo", ":/home/x/repo", "1", "claude", ":claude"),
		linea("pane", "trabajo", "1", "1", ":*", "4", "vim", ":/home/x/repo", "0", "vim", ":vim a.go"),
		linea("window", "trabajo", "1", ":repo", "1", ":*", "layout", ":"),
		"state\ttrabajo\t",
	}, "\n")
	var pedidos []string
	sale := Limpiar(guardado, func(sesion, ventana, indice string) string {
		pedidos = append(pedidos, sesion+":"+ventana+"."+indice)
		return "claude --resume " + s1
	})
	quiero := strings.Join([]string{
		linea("pane", "trabajo", "1", "1", ":*", "0", " ", ":/home/x/repo", "0", "bash", ":"),
		linea("pane", "trabajo", "1", "1", ":*", "3", "✳ algo", ":/home/x/repo", "1", "claude", ":claude --resume "+s1),
		linea("pane", "trabajo", "1", "1", ":*", "4", "vim", ":/home/x/repo", "0", "vim", ":vim a.go"),
		linea("window", "trabajo", "1", ":repo", "1", ":*", "layout", ":"),
		"state\ttrabajo\t",
	}, "\n")
	if sale != quiero {
		t.Errorf("Limpiar:\n%q\nquiero:\n%q", sale, quiero)
	}
	if len(pedidos) != 1 || pedidos[0] != "trabajo:1.3" {
		t.Errorf("solo se pregunta por el panel de Claude: %v", pedidos)
	}
	// sin Claude que reanudar, la orden guardada no se toca
	if sale := Limpiar(guardado, func(_, _, _ string) string { return "" }); !strings.Contains(sale, "\tclaude\t:claude\n") {
		t.Errorf("la orden debía quedar igual:\n%s", sale)
	}
}

func transcribir(t *testing.T, perfil, dir, sesion, titulo string) {
	t.Helper()
	carpeta := filepath.Join(perfil, "projects", strings.NewReplacer("/", "-", "_", "-", ".", "-").Replace(dir))
	if err := os.MkdirAll(carpeta, 0o755); err != nil {
		t.Fatal(err)
	}
	texto := `{"type":"user","cwd":"` + dir + `","sessionId":"` + sesion + `","message":{"role":"user","content":"hola"}}` + "\n"
	if titulo != "" {
		texto += `{"type":"custom-title","customTitle":"` + titulo + `","sessionId":"` + sesion + `"}` + "\n"
	}
	if err := os.WriteFile(filepath.Join(carpeta, sesion+".jsonl"), []byte(texto), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOrden(t *testing.T) {
	home := t.TempDir()
	work := filepath.Join(home, ".claude-work")
	transcribir(t, work, "/home/x/repo", s1, "uno")
	transcribir(t, work, "/home/x/repo", s2, "dos")
	transcribir(t, work, "/home/x/otro", s3, "tres")
	transcribir(t, filepath.Join(home, ".claude"), "/home/x/repo", s3, "")
	b := NuevoBuscador(home)
	casos := []struct{ nombre, perfil, anotada, args, dir, titulo, quiero string }{
		{"la que anotó el hook", work, s1, "claude --resume " + s2, "/home/x/repo", "✳ dos",
			"CLAUDE_CONFIG_DIR=" + work + " claude --resume " + s1},
		{"la de la orden", work, "", "claude --resume " + s2, "/home/x/repo", "",
			"CLAUDE_CONFIG_DIR=" + work + " claude --resume " + s2},
		{"por el título del panel", work, "", "claude", "/home/x/repo", "✳ dos",
			"CLAUDE_CONFIG_DIR=" + work + " claude --resume " + s2},
		{"sin saber cuál: el selector", work, "", "claude", "/home/x/repo", "✳ nada",
			"CLAUDE_CONFIG_DIR=" + work + " claude --resume"},
		{"anotada de otro perfil: no vale", work, "99999999-9999-9999-9999-999999999999", "claude", "/home/x/repo", "",
			"CLAUDE_CONFIG_DIR=" + work + " claude --resume"},
		{"perfil por defecto", "", s3, "claude", "/home/x/repo", "", "claude --resume " + s3},
		{"sesión de otra carpeta", work, s3, "claude", "/home/x/repo", "",
			"cd /home/x/otro && CLAUDE_CONFIG_DIR=" + work + " claude --resume " + s3},
	}
	for _, c := range casos {
		if sale := b.orden(c.perfil, c.anotada, c.args, c.dir, c.titulo); sale != c.quiero {
			t.Errorf("%s:\n  %s\nquiero:\n  %s", c.nombre, sale, c.quiero)
		}
		if sale := b.orden(c.perfil, c.anotada, c.args, c.dir, c.titulo); !esReanudar.MatchString(sale) {
			t.Errorf("%s: Reanudar no la reconocería: %s", c.nombre, sale)
		}
	}
}

func TestOrdenes(t *testing.T) {
	guardado := strings.Join([]string{
		linea("pane", "trabajo", "1", "1", ":*", "0", " ", ":/home/x/repo", "0", "bash", ":"),
		linea("pane", "trabajo", "1", "1", ":*", "3", "a", ":/home/x/repo", "1", "claude", ":CLAUDE_CONFIG_DIR=/home/x/.claude-work claude --resume "+s1),
		linea("pane", "trabajo", "2", "0", ":-", "0", "b", ":/home/x", "1", "claude", ":claude --resume"),
		linea("pane", "trabajo", "2", "0", ":-", "1", "c", ":/home/x", "0", "claude", ":claude"),
		linea("pane", "trabajo", "2", "0", ":-", "2", "d", ":/home/x", "0", "bash", ":rm -rf x; claude --resume "+s1),
		linea("pane", "trabajo", "2", "0", ":-", "3", "e", ":/home/x", "0", "vim", ":vim"),
	}, "\n")
	sale := Ordenes(guardado)
	if len(sale) != 2 || sale["trabajo:1.3"] != "CLAUDE_CONFIG_DIR=/home/x/.claude-work claude --resume "+s1 || sale["trabajo:2.0"] != "claude --resume" {
		t.Errorf("Ordenes: %v", sale)
	}
}

func TestPanelGuardado(t *testing.T) {
	casos := map[string]string{
		`cat '/home/x/.local/share/tmux/resurrect/restore/pane_contents/pane-trabajo:1.3'; exec bash`: "trabajo:1.3",
		`"cat '/home/x/.tmux/resurrect/restore/pane_contents/pane-mi sesion:12.0'; exec /bin/zsh"`:    "mi sesion:12.0",
		`"cat '/x/res/restore/pane_contents//pane-prueba:0.2'; exec -l /bin/bash"`:                    "prueba:0.2",
		`bash`: "",
		``:     "",
	}
	for arranque, quiero := range casos {
		if sale := PanelGuardado(arranque); sale != quiero {
			t.Errorf("PanelGuardado(%q) = %q, quiero %q", arranque, sale, quiero)
		}
	}
}

func TestSinMarca(t *testing.T) {
	casos := map[string]string{"✳ responde-oferta": "responde-oferta", "⠐ un título": "un título", "sin marca": "sin marca", "a b": "a b", "": ""}
	for entra, quiero := range casos {
		if sale := sinMarca(entra); sale != quiero {
			t.Errorf("sinMarca(%q) = %q, quiero %q", entra, sale, quiero)
		}
	}
}
