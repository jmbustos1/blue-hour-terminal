package claude

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Hooks de Claude Code que avisan a tmux del estado del agente de cada panel
// (trabajando, espera, listo). Los ejecuta agente.sh, que instala bht.
const agente = "~/.config/bht/tmux/agente.sh"

// marcas reconoce un hook puesto por bht, también los de versiones anteriores.
var marcas = []string{"bht/tmux/agente.sh", ".config/tmux/agente.sh"}

var eventos = []struct {
	evento, matcher, estado string
}{
	{"UserPromptSubmit", "", "trabajando"},
	{"PostToolUse", "*", "trabajando"},
	{"Notification", "", "espera"},
	{"Stop", "", "listo"},
	{"SessionStart", "", "inicio"},
	{"SessionEnd", "", "fin"},
}

// DirsConfig devuelve las carpetas de configuración de Claude Code: los
// perfiles con sesiones y, si no hay ninguno, ~/.claude si existe.
func DirsConfig(home string) []string {
	var ds []string
	for _, p := range Perfiles(home) {
		ds = append(ds, p.Dir)
	}
	if len(ds) == 0 && esDir(filepath.Join(home, ".claude")) {
		ds = append(ds, filepath.Join(home, ".claude"))
	}
	return ds
}

// InstalarHooks pone los hooks de bht en settings.json de dir. Quita antes
// los que hubiera de bht, así que se puede repetir sin duplicarlos. El resto
// del archivo se conserva (las claves quedan en orden alfabético).
func InstalarHooks(dir string) (string, error) { return editarHooks(dir, true) }

// QuitarHooks borra de settings.json de dir los hooks de bht.
func QuitarHooks(dir string) (string, error) { return editarHooks(dir, false) }

func editarHooks(dir string, poner bool) (string, error) {
	ruta := filepath.Join(dir, "settings.json")
	cfg := map[string]any{}
	original, err := os.ReadFile(ruta)
	switch {
	case err == nil && len(bytes.TrimSpace(original)) > 0:
		if err := json.Unmarshal(original, &cfg); err != nil {
			return ruta, fmt.Errorf("%s no es JSON válido: %w", ruta, err)
		}
	case err != nil && !os.IsNotExist(err):
		return ruta, err
	}
	hooks, _ := cfg["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}
	// quitar los de bht
	quitados := 0
	for ev, v := range hooks {
		lista, ok := v.([]any)
		if !ok {
			continue
		}
		var quedan []any
		for _, grupo := range lista {
			if g, ok := grupo.(map[string]any); ok {
				if hs, ok := g["hooks"].([]any); ok {
					var otros []any
					for _, h := range hs {
						if esDeBht(h) {
							quitados++
						} else {
							otros = append(otros, h)
						}
					}
					if len(otros) == 0 {
						continue
					}
					g["hooks"] = otros
				}
			}
			quedan = append(quedan, grupo)
		}
		if len(quedan) == 0 {
			delete(hooks, ev)
		} else {
			hooks[ev] = quedan
		}
	}
	if !poner && quitados == 0 {
		return ruta, nil // nada de bht: el archivo no se toca
	}
	if poner {
		for _, e := range eventos {
			g := map[string]any{"hooks": []any{map[string]any{
				"type": "command", "command": agente + " " + e.estado,
			}}}
			if e.matcher != "" {
				g["matcher"] = e.matcher
			}
			lista, _ := hooks[e.evento].([]any)
			hooks[e.evento] = append(lista, g)
		}
	}
	if len(hooks) == 0 {
		delete(cfg, "hooks")
	} else {
		cfg["hooks"] = hooks
	}
	nuevo, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return ruta, err
	}
	nuevo = append(nuevo, '\n')
	if bytes.Equal(nuevo, original) {
		return ruta, nil
	}
	// copia del archivo tal como estaba antes de que bht lo tocara por primera vez
	if original != nil {
		copia := ruta + ".bak-bht"
		if _, err := os.Stat(copia); os.IsNotExist(err) {
			if err := os.WriteFile(copia, original, 0o600); err != nil {
				return ruta, err
			}
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ruta, err
	}
	return ruta, os.WriteFile(ruta, nuevo, 0o600)
}

func esDeBht(h any) bool {
	m, ok := h.(map[string]any)
	if !ok {
		return false
	}
	c, _ := m["command"].(string)
	for _, marca := range marcas {
		if strings.Contains(c, marca) {
			return true
		}
	}
	return false
}
