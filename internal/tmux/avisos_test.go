package tmux

import "testing"

func TestOrdenYSiguiente(t *testing.T) {
	as := []Aviso{
		{Panel: "%1", Estado: "listo", Desde: 100},
		{Panel: "%2", Estado: "espera", Desde: 300},
		{Panel: "%3", Estado: "listo", Desde: 50},
		{Panel: "%4", Estado: "espera", Desde: 200},
	}
	OrdenarAvisos(as)
	orden := ""
	for _, a := range as {
		orden += a.Panel
	}
	// primero los que esperan (el más antiguo antes), luego los que terminaron
	if orden != "%4%2%3%1" {
		t.Fatalf("orden %s, quería %%4%%2%%3%%1", orden)
	}
	pasos := []struct{ desde, quiero string }{
		{"%9", "%4"}, // desde un panel sin aviso: el primero
		{"%4", "%2"},
		{"%2", "%3"},
		{"%1", "%4"}, // el último vuelve al primero
	}
	for _, p := range pasos {
		if a, _ := SiguienteAviso(as, p.desde); a.Panel != p.quiero {
			t.Errorf("desde %s fue a %s, quería %s", p.desde, a.Panel, p.quiero)
		}
	}
	if _, ok := SiguienteAviso(nil, "%1"); ok {
		t.Error("sin avisos no debe ir a ninguna parte")
	}
}
