package chat

import "regexp"

// O servidor manda só um trecho das saídas longas. O resto vem quando a pessoa abre a ferramenta.

type loading int

const (
	idle loading = iota
	requested
	failed
)

// Load busca a saída inteira das ferramentas abertas. A tela chama a cada desenho: só o que ainda
// não foi pedido sai daqui, uma por vez e fora do Update.
func (c *Client) Load(s *State) {
	var ids []string
	for i := range s.Messages {
		if t := s.Messages[i].Tool; t != nil && t.Open && t.Cut && t.load == idle {
			t.load = requested
			ids = append(ids, s.Messages[i].ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	go func() {
		for _, id := range ids {
			var whole struct{ Output string }
			err := call(c.ctx, "GET", c.base+"/api/tools/"+id, &whole)
			c.emit(func(s *State) {
				m := s.find(id)
				switch {
				case m == nil || m.Tool == nil || !m.Tool.Cut: // a conversa mudou
				case err != nil:
					m.Tool.load = failed
				default:
					m.Tool.Output, m.Tool.Cut = whole.Output, false
				}
			})
		}
	}()
}

// Partial diz por que uma ferramenta aberta ainda mostra só um trecho; vazio se mostra tudo.
func (t *Tool) Partial() string {
	switch {
	case !t.Cut:
		return ""
	case t.load == failed:
		return "could not load the whole output; this is only part of it"
	}
	return "loading the whole output…"
}

var cutMark = regexp.MustCompile(`… \[(\d+) bytes no original\]`)

// english traduz a marca que o servidor deixa onde cortou.
func english(output string) string {
	return cutMark.ReplaceAllString(output, "… [cut here; $1 bytes in total]")
}
