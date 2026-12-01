# make instalar   compila bht en ~/.local/bin y deja la configuración de tmux
#                 y sus scripts en ~/.config/bht/tmux
BIN     ?= $(HOME)/.local/bin/bht
TMUXDIR ?= $(HOME)/.config/bht/tmux

instalar: binario tmux

binario:
	go build -o $(BIN) ./cmd/bht

tmux:
	install -d $(TMUXDIR)
	install -m 755 tmux/*.sh $(TMUXDIR)/
	install -m 644 tmux/bht.conf $(TMUXDIR)/

compilar:
	go build -o bin/bht ./cmd/bht

.PHONY: instalar binario tmux compilar
