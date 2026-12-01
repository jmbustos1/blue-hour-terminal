# make instalar   compila y deja el binario en ~/.local/bin/bht
BIN ?= $(HOME)/.local/bin/bht

instalar:
	go build -o $(BIN) ./cmd/bht

compilar:
	go build -o bin/bht ./cmd/bht

.PHONY: instalar compilar
