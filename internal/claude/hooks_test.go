package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const previo = `{
  "model": "opus",
  "hooks": {
    "Stop": [
      {"hooks": [{"type": "command", "command": "~/.config/tmux/agente.sh listo"}]},
      {"hooks": [{"type": "command", "command": "afplay /System/Library/Sounds/Glass.aiff"}]}
    ],
    "PreToolUse": [
      {"matcher": "Bash", "hooks": [{"type": "command", "command": "mi-control.sh"}]}
    ]
  }
}`

func leer(t *testing.T, ruta string) (map[string]any, string) {
	t.Helper()
	b, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("JSON no válido: %v", err)
	}
	return m, string(b)
}

func TestInstalarYQuitarHooks(t *testing.T) {
	dir := t.TempDir()
	ruta := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(ruta, []byte(previo), 0o600); err != nil {
		t.Fatal(err)
	}

	// dos veces: no debe duplicar
	for i := 0; i < 2; i++ {
		if _, err := InstalarHooks(dir); err != nil {
			t.Fatal(err)
		}
	}
	m, txt := leer(t, ruta)
	if n := strings.Count(txt, "bht/tmux/agente.sh"); n != len(eventos) {
		t.Errorf("hooks de bht = %d, quiero %d", n, len(eventos))
	}
	if strings.Contains(txt, ".config/tmux/agente.sh") {
		t.Error("quedó el hook de la versión anterior")
	}
	for _, propio := range []string{"afplay", "mi-control.sh"} {
		if !strings.Contains(txt, propio) {
			t.Errorf("se perdió el hook del usuario %q", propio)
		}
	}
	if m["model"] != "opus" {
		t.Error("se perdió la clave model")
	}
	if b, err := os.ReadFile(ruta + ".bak-bht"); err != nil || string(b) != previo {
		t.Error("la copia .bak-bht no es el archivo original")
	}

	if _, err := QuitarHooks(dir); err != nil {
		t.Fatal(err)
	}
	m, txt = leer(t, ruta)
	if strings.Contains(txt, "agente.sh") {
		t.Error("quedaron hooks de bht")
	}
	h := m["hooks"].(map[string]any)
	if len(h) != 2 || h["Stop"] == nil || h["PreToolUse"] == nil {
		t.Errorf("hooks tras quitar = %v, quiero solo Stop (afplay) y PreToolUse", h)
	}
}

func TestQuitarSinHooksNoToca(t *testing.T) {
	dir := t.TempDir()
	ruta := filepath.Join(dir, "settings.json")
	orig := "{\"model\":   \"opus\"}"
	os.WriteFile(ruta, []byte(orig), 0o600)
	if _, err := QuitarHooks(dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(ruta); string(b) != orig {
		t.Errorf("se reescribió el archivo: %q", b)
	}
}

func TestInstalarSinArchivo(t *testing.T) {
	dir := t.TempDir()
	if _, err := InstalarHooks(dir); err != nil {
		t.Fatal(err)
	}
	_, txt := leer(t, filepath.Join(dir, "settings.json"))
	if strings.Count(txt, "bht/tmux/agente.sh") != len(eventos) {
		t.Error("no instaló los hooks en un settings.json nuevo")
	}
}
