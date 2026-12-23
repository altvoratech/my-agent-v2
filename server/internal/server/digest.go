package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"my-agent-server/internal/config"
	"my-agent-server/internal/digest"
	"my-agent-server/internal/history"
)

// digest salva o resumo da conversa em HTML, dentro do perfil, e devolve o caminho.
func (h *hub) digest(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	var p config.Project
	var session string
	if h.db.QueryRowContext(ctx, `SELECT cwd,session FROM chats WHERE id=?`, r.PathValue("id")).Scan(&p.CWD, &session) != nil {
		fail(w, 404, "esta conversa ainda não passou pelo motor; não há o que resumir")
		return
	}
	p.Profile = h.project.Profile
	file, err := digestFile(ctx, p, session)
	if err != nil {
		fail(w, 500, "não foi possível gerar o digest: "+err.Error())
		return
	}
	respond(w, 200, object{"file": file})
}

func digestFile(ctx context.Context, p config.Project, session string) (string, error) {
	source, err := p.SessionDir("")
	if err != nil {
		return "", err
	}
	index, err := history.Open(ctx, p, source)
	if err != nil {
		return "", err
	}
	defer index.Close()
	if err = index.Refresh(ctx, false); err != nil {
		return "", err
	}
	dir := filepath.Join(p.Profile, "digests")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	var out strings.Builder
	if err = digest.Session(ctx, index, session, "", digest.Options{HTML: true, Dir: dir}, &out); err != nil {
		return "", err
	}
	file := strings.TrimSpace(out.String())
	if file == "" {
		return "", errors.New("arquivo não informado")
	}
	return file, nil
}
