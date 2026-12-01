// Package git lee el estado de un repositorio (rama, cambios, worktrees) con
// el binario git, y sus pull requests con gh. Solo lee: no modifica nada.
package git

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Worktree es una copia de trabajo del repositorio (la principal o una añadida
// con `git worktree add`, como las que crea Claude Code para trabajar en paralelo).
type Worktree struct {
	Ruta, Rama string
	Principal  bool
	Cambios    int
}

// PR es una pull request de GitHub.
type PR struct {
	Numero   int    `json:"number"`
	Titulo   string `json:"title"`
	URL      string `json:"url"`
	Estado   string `json:"state"` // OPEN, MERGED, CLOSED
	Borrador bool   `json:"isDraft"`
	Rama     string `json:"headRefName"`
}

// Info es el estado del repositorio de una carpeta.
type Info struct {
	EsRepo                          bool
	Raiz                            string // raíz del worktree de la carpeta
	Repo                            string // nombre del repositorio (carpeta del worktree principal)
	Rama                            string
	Adelante, Atras                 int
	SinUpstream                     bool
	Preparados, Modificados, Nuevos int
	UltimoCommit                    string
	UltimoHace                      time.Time
	Worktrees                       []Worktree
}

func git(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).Output()
	return strings.TrimRight(string(out), "\n"), err
}

// Leer devuelve el estado del repositorio que contiene dir.
func Leer(dir string) Info {
	var i Info
	if dir == "" {
		return i
	}
	raiz, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return i
	}
	i.EsRepo, i.Raiz = true, raiz
	i.Rama, _ = git(raiz, "rev-parse", "--abbrev-ref", "HEAD")
	if out, err := git(raiz, "rev-list", "--left-right", "--count", "@{upstream}...HEAD"); err == nil {
		fmt.Sscan(out, &i.Atras, &i.Adelante)
	} else {
		i.SinUpstream = true
	}
	i.Preparados, i.Modificados, i.Nuevos = cambios(raiz)
	if out, err := git(raiz, "log", "-1", "--format=%ct%x09%s"); err == nil {
		if p := strings.SplitN(out, "\t", 2); len(p) == 2 {
			if t, err := strconv.ParseInt(p[0], 10, 64); err == nil {
				i.UltimoHace = time.Unix(t, 0)
			}
			i.UltimoCommit = p[1]
		}
	}
	i.Worktrees = worktrees(raiz)
	i.Repo = filepath.Base(raiz)
	if len(i.Worktrees) > 0 {
		i.Repo = filepath.Base(i.Worktrees[0].Ruta)
	}
	return i
}

func cambios(dir string) (preparados, modificados, nuevos int) {
	out, err := git(dir, "status", "--porcelain")
	if err != nil {
		return
	}
	for _, l := range strings.Split(out, "\n") {
		if len(l) < 2 {
			continue
		}
		if l[:2] == "??" {
			nuevos++
			continue
		}
		if l[0] != ' ' {
			preparados++
		}
		if l[1] != ' ' {
			modificados++
		}
	}
	return
}

func worktrees(raiz string) []Worktree {
	out, err := git(raiz, "worktree", "list", "--porcelain")
	if err != nil {
		return nil
	}
	var ws []Worktree
	var w *Worktree
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		l := sc.Text()
		switch {
		case strings.HasPrefix(l, "worktree "):
			ws = append(ws, Worktree{Ruta: strings.TrimPrefix(l, "worktree "), Principal: len(ws) == 0})
			w = &ws[len(ws)-1]
		case w != nil && strings.HasPrefix(l, "branch "):
			w.Rama = strings.TrimPrefix(strings.TrimPrefix(l, "branch "), "refs/heads/")
		case w != nil && l == "detached":
			w.Rama = "(sin rama)"
		}
	}
	// los cambios de cada worktree, solo si son pocos (en repos grandes es caro)
	if len(ws) <= 12 {
		for k := range ws {
			p, m, n := cambios(ws[k].Ruta)
			ws[k].Cambios = p + m + n
		}
	}
	return ws
}

func gh(dir string, args ...string) ([]PR, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", append([]string{"pr", "list", "--state", "all",
		"--json", "number,title,url,state,isDraft,headRefName"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var lista []PR
	err = json.Unmarshal(out, &lista)
	return lista, err
}

// PRs devuelve las pull requests del repositorio por rama (la más reciente de
// cada rama): una llamada con las 100 últimas y, para las ramas pedidas que no
// salgan ahí (PR más antiguas), una consulta por rama.
func PRs(dir string, ramas []string) (map[string]PR, error) {
	lista, err := gh(dir, "--limit", "100")
	if err != nil {
		return nil, err
	}
	m := map[string]PR{}
	for _, p := range lista { // gh las devuelve de la más reciente a la más antigua
		if _, ya := m[p.Rama]; !ya {
			m[p.Rama] = p
		}
	}
	for _, r := range ramas {
		if _, ya := m[r]; ya || r == "" || r == "HEAD" || strings.HasPrefix(r, "(") {
			continue
		}
		if l, err := gh(dir, "--head", r, "--limit", "1"); err == nil && len(l) > 0 {
			m[r] = l[0]
		}
	}
	return m, nil
}
