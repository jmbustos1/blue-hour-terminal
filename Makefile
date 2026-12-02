# make instalar   compila bht en ~/.local/bin y deja la configuración de tmux
#                 y sus scripts en ~/.config/bht/tmux
BIN     ?= $(HOME)/.local/bin/bht
TMUXDIR ?= $(HOME)/.config/bht/tmux
VERSION := $(shell cat VERSION)
LDFLAGS := -s -w -X main.version=$(VERSION)

instalar: binario tmux

binario:
	go build -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/bht

tmux:
	install -d $(TMUXDIR)
	install -m 755 tmux/*.sh $(TMUXDIR)/
	install -m 644 tmux/bht.conf $(TMUXDIR)/

compilar:
	go build -ldflags "$(LDFLAGS)" -o bin/bht ./cmd/bht

.PHONY: instalar binario tmux compilar
