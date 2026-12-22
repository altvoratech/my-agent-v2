package chat

import "time"

// Asking é um pedido de resposta do modelo: de uma a cinco perguntas, respondidas juntas.
// Os textos chegam como o modelo escreveu; quem desenha neutraliza os códigos de terminal.
type Asking struct {
	ID    string
	List  []Question
	Sent  bool      // resposta a caminho
	Shown time.Time // quando apareceu
}

type Question struct {
	Question, Header string
	Options          []Option
}

type Option struct{ Label, Description string }

// Reply manda as respostas, pela pergunta; a que ficou de fora vale como pulada.
// A janela só fecha depois do envio.
func (c *Client) Reply(s *State, answers map[string]string) {
	a := s.Asking
	if a == nil || a.Sent || s.stopping {
		return
	}
	a.Sent = true
	raw := c.payload(map[string]any{"type": "question_answer", "id": a.ID, "answers": answers})
	go func() {
		err := c.write(raw)
		c.emit(func(s *State) {
			a.Sent = false // se falhou, a pessoa manda de novo
			if s.check(err) && s.Asking == a {
				s.Asking = nil
			}
		})
	}()
}
