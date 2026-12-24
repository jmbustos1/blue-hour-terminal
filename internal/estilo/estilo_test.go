package estilo

import (
	"testing"

	"github.com/jmbustos1/blue-hour-terminal/internal/tema"
)

// Con Tokyo Night, las opciones generadas desde la paleta tienen que ser
// idénticas a las que estaban escritas a mano antes de los temas.
func TestTokyoNightIgualQueAntes(t *testing.T) {
	p, err := tema.Cargar("tokyonight", nil)
	if err != nil {
		t.Fatal(err)
	}
	casos := []struct{ estilo, opcion, antes string }{
		{"clasico", "mode-style", "bg=#283457,fg=#c0caf5"},
		{"clasico", "status-style", "bg=#16161e,fg=#565f89"},
		{"clasico", "message-style", "bg=#292e42,fg=#7aa2f7"},
		{"clasico", "window-style", "bg=#1a1b26,fg=#c0caf5"},
		{"clasico", "message-command-style", "bg=#292e42,fg=#7aa2f7"},
		{"clasico", "menu-style", "bg=#1f2335,fg=#c0caf5"},
		{"clasico", "menu-selected-style", "bg=#283457,fg=#7aa2f7"},
		{"clasico", "menu-border-style", "fg=#3b4261"},
		{"clasico", "popup-border-style", "fg=#3b4261"},
		{"clasico", "window-status-format", "#[bg=#1f2335,fg=#737aa2]  #I #{p16:#{=/15/…:window_name}}  #[range=user|kill#{window_id}] × #[norange]#[fg=#3b4261]│#{?window_end_flag,#[range=user|new]#[fg=#7aa2f7]  +  #[norange],}"},
		{"clasico", "window-status-current-format", "#[bg=#292e42,fg=#c0caf5,bold]  #I #{p16:#{=/15/…:window_name}}  #[nobold]#[range=user|kill#{window_id}] × #[norange]#[bg=#1f2335,fg=#3b4261]│#{?window_end_flag,#[range=user|new]#[fg=#7aa2f7]  +  #[norange],}"},
		// antes sin fondo (usaba el del terminal)
		{"clasico", "pane-border-style", "fg=#3b4261,bg=#1a1b26"},
		{"clasico", "pane-border-format", "#{?#{@bht},,#{?pane_active,#[fg=#7aa2f7]#[bold],#[fg=#565f89]} #{?#{==:#{@agente},espera},#[fg=#e0af68]● ,#{?#{==:#{@agente},listo},#[fg=#9ece6a]● ,#{?#{==:#{@agente},trabajando},○ ,}}}#{?#{m/r:^(claude|[0-9]+[.][0-9]+[.][0-9]+)$,#{pane_current_command}},#{pane_title},#{b:pane_current_path}} #[nobold]#[fg=#737aa2]#[range=control|1]#[bg=#292e42] ⤢ #[norange]#[bg=default] #[range=control|2]#[bg=#292e42] ⇱ #[norange]#[bg=default] #[range=control|0]#[bg=#292e42] × #[norange]#[bg=default] #[default]}"},
		{"bloques", "pane-border-format", "#{?#{@bht},,#{?pane_active,#[bg=#3b4261]#[fill=#3b4261]#[fg=#7aa2f7]#[bold],#[bg=#292e42]#[fill=#292e42]#[fg=#a9b1d6]} #{?#{==:#{@agente},espera},#[fg=#e0af68]◆ ,#{?#{==:#{@agente},listo},#[fg=#9ece6a]● ,#{?#{==:#{@agente},trabajando},#[fg=#7aa2f7]◐ ,#[fg=#565f89]○ }}}#{?pane_active,#[fg=#7aa2f7],#[fg=#a9b1d6]}#{?#{m/r:^(claude|[0-9]+[.][0-9]+[.][0-9]+)$,#{pane_current_command}},#{pane_title},#{b:pane_current_path}} #[nobold]#[align=right]#[fg=#737aa2]#[range=control|1] ⤢ #[norange]#[range=control|2] ⇱ #[norange]#[range=control|0] × #[norange] }"},
	}
	for _, c := range casos {
		got := ""
		for _, o := range Opciones(c.estilo, p) {
			if o[0] == c.opcion {
				got = o[1]
			}
		}
		if got != c.antes {
			t.Errorf("%s %s:\n  ahora %q\n  antes %q", c.estilo, c.opcion, got, c.antes)
		}
	}
}

func TestSinColorDeTexto(t *testing.T) {
	ops := [][]string{
		{"window-style", "bg=#161d2a,fg=#c2ccd3"},
		{"window-active-style", "default"},
		{"menu-style", "bg=#161d2a,fg=#c2ccd3"},
	}
	sale := sinColorDeTexto(ops, "#c2ccd3")
	if sale[0][1] != "bg=#161d2a" || sale[1][1] != "default" || sale[2][1] != "bg=#161d2a,fg=#c2ccd3" {
		t.Errorf("sinColorDeTexto: %v", sale)
	}
	if ops[0][1] != "bg=#161d2a,fg=#c2ccd3" {
		t.Errorf("no debe cambiar las opciones de entrada: %v", ops)
	}
}

func TestSecuencia(t *testing.T) {
	if s := secuencia("#c2ccd3", "#161d2a", false); s != "\x1b]10;#c2ccd3\x1b\\\x1b]11;#161d2a\x1b\\" {
		t.Errorf("poner: %q", s)
	}
	if s := secuencia("#c2ccd3", "#161d2a", true); s != "\x1b]110\x1b\\\x1b]111\x1b\\" {
		t.Errorf("quitar: %q", s)
	}
}
