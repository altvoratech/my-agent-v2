package server

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// routes liga as rotas /api que a web e a TUI do my-agent já usam.
func (h *hub) routes(mux *http.ServeMux, init func() error) {
	handle := func(pattern string, fn http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if err := init(); err != nil {
				fail(w, 503, "Não foi possível abrir o perfil do my-agent")
				return
			}
			fn(w, r)
		})
	}
	h.talkRoutes(handle)
	handle("GET /ws", h.socket)
	handle("GET /api/models", h.models)
	handle("GET /api/tools/{id}", h.wholeOutput)
	handle("POST /api/chats/{id}/digest", h.digest)
	handle("GET /api/projects", h.projects)
	handle("GET /api/browse", browse)
	handle("GET /api/files", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("all") == "1" {
			respond(w, 200, object{"files": listFiles(r.Context(), h.folder(r))})
			return
		}
		out, err := git(r.Context(), h.folder(r), "ls-files")
		if err != nil {
			respond(w, 200, object{"files": []string{}, "error": err.Error()})
			return
		}
		respond(w, 200, object{"files": slices.DeleteFunc(strings.Split(out, "\n"), func(s string) bool { return s == "" })})
	})
	handle("GET /api/project/info", func(w http.ResponseWriter, r *http.Request) {
		cwd := h.folder(r)
		out := gits(r.Context(), cwd, []string{"rev-parse", "--abbrev-ref", "HEAD"}, []string{"log", "-1", "--format=%cr"})
		respond(w, 200, object{"cwd": cwd, "branch": strings.TrimSpace(out[0].text), "lastCommit": strings.TrimSpace(out[1].text)})
	})
	handle("GET /api/git/diff", func(w http.ResponseWriter, r *http.Request) {
		out := gits(r.Context(), h.folder(r), []string{"diff", "--relative", "--", "."}, []string{"status", "--porcelain", "--", "."}, []string{"diff", "--numstat", "--relative", "--", "."})
		for _, o := range out {
			if o.err != nil {
				respond(w, 200, object{"diff": "", "status": "", "numstat": "", "error": o.err.Error()})
				return
			}
		}
		respond(w, 200, object{"diff": out[0].text, "status": out[1].text, "numstat": out[2].text})
	})
}

const maxFiles = 20000

// listFiles inclui os arquivos novos e respeita o .gitignore. Fora do git, anda
// pela pasta sem entrar em pastas ocultas nem em node_modules.
func listFiles(ctx context.Context, cwd string) []string {
	files := []string{}
	// -z: sem ele o git escreve nomes com acento em código.
	if out, err := git(ctx, cwd, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--deduplicate"); err == nil {
		files = strings.FieldsFunc(out, func(c rune) bool { return c == 0 })
		return files[:min(len(files), maxFiles)]
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_ = filepath.WalkDir(cwd, func(path string, d os.DirEntry, err error) error {
		if ctx.Err() != nil || len(files) >= maxFiles {
			return filepath.SkipAll
		}
		if err != nil || path == cwd {
			return nil
		}
		if d.IsDir() && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if rel, err := filepath.Rel(cwd, path); err == nil && !d.IsDir() {
			files = append(files, rel)
		}
		return nil
	})
	return files
}

func git(ctx context.Context, cwd string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

type result struct {
	text string
	err  error
}

func gits(ctx context.Context, cwd string, commands ...[]string) []result {
	out := make([]result, len(commands))
	var wg sync.WaitGroup
	for i, args := range commands {
		wg.Go(func() { out[i].text, out[i].err = git(ctx, cwd, args...) })
	}
	wg.Wait()
	return out
}

// folder aceita uma pasta, troca um arquivo pela pasta dele e, no resto, usa a do servidor.
func (h *hub) folder(r *http.Request) string {
	raw := strings.TrimSpace(r.URL.Query().Get("cwd"))
	if info, err := os.Stat(raw); err == nil {
		if info.IsDir() {
			return raw
		}
		return filepath.Dir(raw)
	}
	return h.project.CWD
}

func (h *hub) projects(w http.ResponseWriter, r *http.Request) {
	rows, err := h.talks.QueryContext(r.Context(), `SELECT path,lastOpenedAt FROM recent_projects ORDER BY lastOpenedAt DESC LIMIT 12`)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	type project struct {
		Path         string `json:"path"`
		Name         string `json:"name"`
		LastOpenedAt string `json:"lastOpenedAt"`
		Branch       string `json:"branch"`
	}
	list := []project{}
	for rows.Next() {
		var p project
		if err = rows.Scan(&p.Path, &p.LastOpenedAt); err != nil {
			break
		}
		p.Name = filepath.Base(p.Path)
		list = append(list, p)
	}
	rows.Close()
	if err == nil {
		err = rows.Err()
	}
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	var wg sync.WaitGroup
	for i := range list {
		wg.Go(func() {
			branch, _ := git(r.Context(), list[i].Path, "rev-parse", "--abbrev-ref", "HEAD")
			list[i].Branch = strings.TrimSpace(branch)
		})
	}
	wg.Wait()
	respond(w, 200, object{"projects": list})
}

// Ordem alfabética do português: "água" fica junto de "agua", não depois de "zeta".
var alphabetical = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i",
	"ó", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u", "ç", "c", " ", "\x01", "_", "\x02", "-", "\x03")

// browse lista as subpastas; num caminho ainda sendo digitado, lista as da pasta acima.
func browse(w http.ResponseWriter, r *http.Request) {
	home, _ := os.UserHomeDir()
	dir := strings.TrimSpace(r.URL.Query().Get("path"))
	if dir == "" {
		dir = home
	}
	isDir := func(p string) bool { info, err := os.Stat(p); return err == nil && info.IsDir() }
	if !isDir(dir) {
		if dir = filepath.Dir(dir); !isDir(dir) {
			dir = home
		}
	}
	answer := object{"path": dir, "parent": filepath.Dir(dir), "dirs": []string{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		answer["error"] = err.Error()
		respond(w, 200, answer)
		return
	}
	dirs := []string{}
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			dirs = append(dirs, e.Name())
		}
	}
	key := func(s string) string { return alphabetical.Replace(strings.ToLower(s)) }
	slices.SortFunc(dirs, func(a, b string) int { return strings.Compare(key(a), key(b)) })
	answer["dirs"] = dirs
	respond(w, 200, answer)
}
