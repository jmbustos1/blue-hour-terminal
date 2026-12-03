package ui

import (
	"fmt"
	"os"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/jmbustos1/blue-hour-terminal/internal/progreso"
	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
	"github.com/jmbustos1/blue-hour-terminal/internal/tmux"
)

// Ayudantes de la vista Agentes (panel_agentes.go) y bht progreso --texto.

// ProgresoTexto escribe la lista una vez, sin interfaz (diagnóstico).
func ProgresoTexto() {
	home, _ := os.UserHomeDir()
	for _, g := range progreso.NuevoMonitor(home).Leer(panelesTmux()) {
		fmt.Printf("%s (%d)\n", g.Titulo, len(g.Agentes))
		for _, a := range g.Agentes {
			tot, hechas := a.Tareas()
			tareas := ""
			if tot > 0 {
				tareas = fmt.Sprintf(" · tareas %d/%d", hechas, tot)
			}
			fmt.Printf("  %s %-40s %s · %s · %d pasos%s · %s\n", icono(a.Estado), runewidth.Truncate(a.Nombre, 40, "…"),
				a.Perfil, cuanto(a), a.Pasos, tareas, runewidth.Truncate(a.Accion, 50, "…"))
		}
	}
}

func panelesTmux() []progreso.Panel {
	var ps []progreso.Panel
	for _, p := range tmux.Todos() {
		ps = append(ps, progreso.Panel{ID: p.ID, Sesion: p.Sesion, Agente: p.Agente})
	}
	return ps
}

func icono(estado string) string {
	switch estado {
	case "espera":
		return "◆"
	case "listo":
		return "●"
	case "trabajando":
		return "◐"
	case "terminado":
		return "✓"
	}
	return "○"
}

func colorEstado(estado string) lipgloss.Color {
	switch estado {
	case "espera":
		return tema.Ambar
	case "listo":
		return tema.Verde
	case "trabajando":
		return tema.Azul
	}
	return tema.Comentario
}

// cuanto: cuánto lleva trabajando (desde el último mensaje que le escribieron,
// o desde que empezó si es claude -p), o hace cuánto hizo algo si está quieto.
func cuanto(a *progreso.Agente) string {
	if a.Estado == "trabajando" {
		desde := a.UltimoPrompt
		if a.PorLotes || desde.IsZero() {
			desde = a.Inicio
		}
		if !desde.IsZero() {
			return duracion(time.Since(desde))
		}
	}
	if a.Ultima.IsZero() {
		return ""
	}
	return hace(a.Ultima)
}

func duracion(d time.Duration) string {
	d = d.Round(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	if h > 0 {
		return fmt.Sprintf("%dh %02dm", h, m)
	}
	return fmt.Sprintf("%dm %02ds", m, s)
}
