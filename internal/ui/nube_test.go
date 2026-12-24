package ui

import (
	"testing"
	"time"

	"github.com/jmbustos1/blue-hour-terminal/internal/respaldo"
)

func nubeDePrueba() *modelo {
	return &modelo{ancho: 44, alto: 20, nube: estadoNube{leido: true, equipos: []respaldo.DeEquipo{
		{Equipo: "macbook", Sesiones: []respaldo.Entrada{
			{Equipo: "macbook", Sesion: "aaaa1111", Titulo: "rda", Modo: "cli"},
			{Equipo: "macbook", Sesion: "bbbb2222", PrimerPrompt: "# Behaviour review", Modo: "sdk-cli"},
			{Equipo: "macbook", Sesion: "cccc3333", Titulo: "escritorio", Modo: "claude-desktop"},
		}},
		{Equipo: "legion", Error: "sin índice"},
	}}}
}

func TestFilasNube(t *testing.T) {
	m := nubeDePrueba()
	if es := m.nube.lista(); len(es) != 2 || es[0].Titulo != "rda" || es[1].Titulo != "escritorio" {
		t.Fatalf("por defecto no se listan las de pipeline: %+v", es)
	}
	fs := m.filasNube()
	// título de macbook, 2 sesiones × 2 filas, línea en blanco, título de legion
	if len(fs) != 7 || fs[0].seccion != "MACBOOK  2  (+1 de pipeline)" || fs[6].seccion != "LEGION  sin índice" {
		t.Errorf("filas: %+v", fs)
	}
	if fs[1].item != 0 || fs[2].item != 0 || fs[3].item != 1 || fs[5].tipo != 'b' {
		t.Errorf("dos filas por sesión y una en blanco entre equipos: %+v", fs)
	}
	m.nube.pipelines = true
	if es := m.nube.lista(); len(es) != 3 {
		t.Errorf("con p se ven todas: %+v", es)
	}
	if fs := m.filasNube(); fs[0].seccion != "MACBOOK  3" {
		t.Errorf("título con todas: %q", fs[0].seccion)
	}
	// la selección no queda fuera de la lista al volver a filtrar
	m.nube.sel = 2
	m.nube.pipelines = false
	m.ajustarNube()
	if m.nube.sel != 1 {
		t.Errorf("sel = %d, quiero 1", m.nube.sel)
	}
}

func TestDetalleNube(t *testing.T) {
	casos := []struct {
		e      respaldo.Entrada
		quiero string
	}{
		{respaldo.Entrada{Perfil: "claude-personal", Carpeta: "/Users/x/remote-dev-access", Rama: "main", Commit: "3f90991", Bytes: 12 << 20},
			"personal · remote-dev-access · 12 MB · main@3f90991"},
		{respaldo.Entrada{Perfil: "claude-work", Carpeta: "/Users/x/repo", Rama: "dev", Commit: "abc1234", Cambios: true, Bytes: 300 << 10},
			"work · repo · 300 KB · dev@abc1234*"},
		{respaldo.Entrada{Perfil: "claude", Carpeta: "/Users/x", Bytes: 2048}, "claude · x · 2 KB"},
		{respaldo.Entrada{Perfil: "claude-personal", Carpeta: "/Users/x/forest", Rama: "main", Modo: "sdk-cli", Bytes: 1 << 20},
			"personal · forest · 1 MB · pipeline · main"},
	}
	for _, c := range casos {
		if sale := detalleNube(c.e); sale != c.quiero {
			t.Errorf("detalleNube = %q, quiero %q", sale, c.quiero)
		}
	}
}

func TestFechaCorta(t *testing.T) {
	ahora := time.Date(2026, 12, 24, 18, 0, 0, 0, time.Local)
	casos := map[time.Time]string{
		time.Date(2026, 12, 24, 9, 5, 0, 0, time.Local): "hoy 09:05",
		time.Date(2026, 12, 4, 9, 5, 0, 0, time.Local):  "04/12",
		time.Date(2025, 12, 24, 9, 5, 0, 0, time.Local): "24/12/25",
		{}: "",
	}
	for entra, quiero := range casos {
		if sale := fechaCorta(entra, ahora); sale != quiero {
			t.Errorf("fechaCorta(%v) = %q, quiero %q", entra, sale, quiero)
		}
	}
}

func TestPartir(t *testing.T) {
	sale := partir("respaldo sin configurar: añade a config.yml", 20)
	if len(sale) != 3 || sale[0] != "respaldo sin" || sale[2] != "config.yml" {
		t.Errorf("partir: %q", sale)
	}
}
