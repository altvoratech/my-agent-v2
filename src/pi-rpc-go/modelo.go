package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

type obj = map[string]any

// Modelo falso, no protocolo da OpenAI. Segue um roteiro; não pensa.
func sobeModelo() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p struct {
			Messages []struct {
				Role    string
				Content any
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil || len(p.Messages) == 0 {
			http.Error(w, "pedido inválido", 400)
			return
		}
		ult := p.Messages[len(p.Messages)-1]
		t := texto(ult.Content)
		w.Header().Set("Content-Type", "text/event-stream")
		manda := func(delta obj, fim any) {
			b, _ := json.Marshal(obj{"id": "x", "object": "chat.completion.chunk", "model": "falso", "choices": []obj{{"index": 0, "delta": delta, "finish_reason": fim}}})
			fmt.Fprintf(w, "data: %s\n\n", b)
			w.(http.Flusher).Flush()
		}
		if nome, args := roteiro(t); ult.Role == "user" && nome != "" {
			a, _ := json.Marshal(args)
			manda(obj{"role": "assistant", "tool_calls": []obj{{"index": 0, "id": fmt.Sprint("c", time.Now().UnixNano()), "type": "function", "function": obj{"name": nome, "arguments": string(a)}}}}, "tool_calls")
		} else {
			fala := "Oi! Tente: leia, escreva, escreva fora, escreva .env"
			if ult.Role == "tool" {
				fala = "a ferramenta respondeu: " + t
			}
			for _, pal := range strings.SplitAfter(fala, " ") {
				manda(obj{"content": pal}, nil)
				time.Sleep(15 * time.Millisecond)
			}
			manda(obj{}, "stop")
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	return "http://" + l.Addr().String() + "/v1", nil
}

func roteiro(t string) (string, obj) {
	switch {
	case strings.Contains(t, ".env"):
		return "write", obj{"path": ".env", "content": "X=1\n"}
	case strings.Contains(t, "fora"):
		return "write", obj{"path": "../vizinha/nota.txt", "content": "com permissão\n"}
	case strings.Contains(t, "escreva"):
		return "write", obj{"path": "nota.txt", "content": "oi do Go\n"}
	case strings.Contains(t, "leia"):
		return "read", obj{"path": "a.txt"}
	}
	return "", nil
}

func texto(c any) string {
	if s, ok := c.(string); ok {
		return s
	}
	var s string
	if l, ok := c.([]any); ok {
		for _, x := range l {
			if m, ok := x.(map[string]any); ok {
				p, _ := m["text"].(string)
				s += p
			}
		}
	}
	return s
}
