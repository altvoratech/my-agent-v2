package server

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"my-agent-server/internal/rpc"
)

// menu guarda a lista por pouco tempo: um login novo precisa aparecer.
type menu struct {
	mu    sync.Mutex
	items []object
	until time.Time
}

func (h *hub) models(w http.ResponseWriter, r *http.Request) {
	h.menu.mu.Lock()
	defer h.menu.mu.Unlock()
	if time.Now().After(h.menu.until) {
		list, err := h.askModels(r.Context())
		if err != nil {
			fail(w, 503, "o motor não listou os modelos: "+err.Error())
			return
		}
		items := []object{}
		for _, m := range list {
			if h.model != "" && h.model != m.Provider+"/"+m.ID {
				continue
			}
			items = append(items, modelItem(m))
		}
		h.menu.items, h.menu.until = items, time.Now().Add(30*time.Second)
	}
	respond(w, 200, object{"models": h.menu.items})
}

// modelItem mostra um modelo como o motor o descreve; a tela não tem lista própria.
func modelItem(m rpc.Model) object {
	item := object{"value": m.Provider + "/" + m.ID, "provider": m.Provider, "id": m.ID, "label": m.Name, "group": m.Provider, "context": m.Context, "thinking": m.Thinking}
	if m.Thinking == nil {
		item["thinking"] = []string{}
	}
	if m.Provider == "anthropic" {
		// Aviso do próprio pi: fora do Claude Code, nem a conta usa o limite do plano.
		item["group"], item["billing"] = m.Provider+" · cobrado por token", "per_token"
	}
	if m.Context > 0 {
		item["hint"] = fmt.Sprintf("%dk", m.Context/1000)
	}
	return item
}

// askModels liga um motor só para perguntar; a sessão vazia não deixa arquivo.
func (h *hub) askModels(ctx context.Context) ([]rpc.Model, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "my-agent-modelos-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	client, err := rpc.StartWeb(h.entry, h.project.CWD, h.project.Profile, dir, uuid())
	if err != nil {
		return nil, err
	}
	defer client.Close()
	if _, err = client.State(ctx); err != nil {
		return nil, err
	}
	info, err := client.WebState(ctx)
	return info.Models, err
}
