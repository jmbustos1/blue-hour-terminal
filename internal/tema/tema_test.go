package tema

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTemasIncluidosCompletos(t *testing.T) {
	for _, n := range Temas() {
		at, err := leerTema(n)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range Roles {
			if _, ok := at.Colores[r]; !ok {
				t.Errorf("tema %s: falta %s", n, r)
			}
		}
		if _, err := Cargar(n, nil); err != nil {
			t.Errorf("tema %s: %v", n, err)
		}
	}
}

func TestConfigYTemaPropio(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BHT_CONFIG_DIR", dir)
	// sin config.yml: Tokyo Night y el estilo del archivo antiguo
	os.WriteFile(filepath.Join(dir, "estilo"), []byte("bloques\n"), 0o644)
	if c := LeerConfig(); c.Tema != "tokyonight" || c.Estilo != "bloques" {
		t.Errorf("config por defecto = %+v", c)
	}
	// tema propio parcial: lo que falta sale de Tokyo Night
	os.MkdirAll(filepath.Join(dir, "temas"), 0o755)
	os.WriteFile(filepath.Join(dir, "temas", "mio.yml"), []byte("colores:\n  acento: \"#FF9E64\"\n"), 0o644)
	GuardarConfig(Config{Tema: "mio", Estilo: "clasico", Colores: map[string]string{"verde": "#00ff00"}})
	p, c, err := Actual()
	if err != nil || c.Tema != "mio" {
		t.Fatalf("Actual: %v %+v", err, c)
	}
	if p["acento"] != "#ff9e64" || p["verde"] != "#00ff00" || p["fondo"] != "#1a1b26" {
		t.Errorf("paleta = %v", p)
	}
	// errores: color mal escrito o rol desconocido → Tokyo Night y error
	GuardarConfig(Config{Tema: "mio", Colores: map[string]string{"acento": "azul"}})
	if p, _, err := Actual(); err == nil || p["acento"] != "#7aa2f7" {
		t.Errorf("color no válido: err=%v acento=%s", err, p["acento"])
	}
	if _, err := Cargar("tokyonight", map[string]string{"fondoo": "#000000"}); err == nil {
		t.Error("rol desconocido sin error")
	}
	if _, err := Cargar("../x", nil); err == nil {
		t.Error("nombre con ruta sin error")
	}
}
