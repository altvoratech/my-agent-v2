package chat

import (
	"reflect"
	"time"
)

// Action é uma ferramenta que o modelo quer usar.
type Action struct {
	ID, Tool string
	Input    map[string]any
}

type Approval struct {
	Action
	Request string
	Next    []Action  // o que vem depois na mesma leva
	Risk    bool      // a política pediu: "sempre" não vale
	Auto    bool      // já respondida (leva ou "sempre"), sem abrir a janela
	Sent    bool      // resposta a caminho; tecla ou clique repetido não conta
	Shown   time.Time // quando apareceu
}

// verdict é a resposta dada de uma vez para uma ferramenta que o motor ainda vai pedir.
type verdict struct {
	Action
	ok bool
}

// Open diz se a pessoa precisa responder.
func (a *Approval) Open() bool { return a != nil && !a.Auto }

// Actions é tudo que a resposta vale.
func (a *Approval) Actions() []Action { return append([]Action{a.Action}, a.Next...) }

// ask recebe um pedido do motor e responde sozinho o que a pessoa já respondeu.
func (c *Client) ask(s *State, a *Approval) {
	s.Approval = a
	if s.single[a.ID] {
		a.Next = nil
	}
	given, known := s.given[a.ID]
	delete(s.given, a.ID)
	switch {
	case known && !given.ok:
		a.Auto = true
		c.Answer(s, false)
	case a.Risk: // o que a política marca sempre pergunta
	case known && given.Tool == a.Tool && reflect.DeepEqual(given.Input, a.Input), s.always[a.Tool]:
		a.Auto = true
		c.Answer(s, true)
	}
}

// Single passa a perguntar uma por uma até o fim da leva.
func (s *State) Single() {
	a := s.Approval
	if a == nil || a.Sent {
		return
	}
	if s.single == nil {
		s.single = map[string]bool{}
	}
	for _, x := range a.Next {
		s.single[x.ID] = true
	}
	a.Next = nil
}

// Always aprova e libera, até o fim desta conversa, as ferramentas que estão na janela.
func (c *Client) Always(s *State) {
	a := s.Approval
	if a == nil || a.Sent || a.Risk {
		return
	}
	if s.always == nil {
		s.always = map[string]bool{}
	}
	for _, x := range a.Actions() {
		s.always[x.Tool] = true
	}
	c.Answer(s, true)
}

// Answer responde ao pedido, que só sai da tela depois do envio, e guarda a resposta para
// o resto da leva: o motor ainda vai perguntar uma por uma.
func (c *Client) Answer(s *State, ok bool) {
	a := s.Approval
	if a == nil || a.Sent {
		return
	}
	a.Sent = true
	if !a.Auto {
		if s.given == nil {
			s.given = map[string]verdict{}
		}
		for _, x := range a.Next {
			s.given[x.ID] = verdict{x, ok}
		}
	}
	raw := c.payload(map[string]any{"type": "approval", "id": a.Request, "approved": ok})
	go func() {
		err := c.write(raw)
		c.emit(func(s *State) {
			a.Sent = false
			if s.check(err) {
				if s.Approval == a {
					s.Approval = nil
				}
				return
			}
			a.Auto = false // falhou: a pessoa responde de novo
			for _, x := range a.Next {
				delete(s.given, x.ID)
			}
		})
	}()
}
