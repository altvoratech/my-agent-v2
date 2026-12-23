package server

import (
	"errors"
	"fmt"
	"strings"
)

// problems guarda o texto de cada recusa do /ws. As telas em português mostram o texto; a TUI
// em Go escreve o seu a partir do código. Mudar um código quebra a tela: só acrescente.
var problems = map[string]string{
	"bad_message":          "Invalid message format",
	"approval_closed":      "essa aprovação não está mais aberta",
	"question_closed":      "essa pergunta não está mais aberta",
	"unknown_command":      "/%s ainda não existe neste servidor",
	"images_unsupported":   "imagens ainda não funcionam neste servidor",
	"empty_message":        "mensagem vazia",
	"chat_not_found":       "conversa não encontrada",
	"chat_deleted":         "conversa apagada",
	"chat_busy":            "conversa ocupada em outra tela",
	"folder_not_found":     "Diretório não encontrado: %s",
	"message_not_saved":    "não foi possível gravar a mensagem; ela não foi enviada",
	"nothing_to_compact":   "ainda não há conversa para compactar",
	"engine_failed":        "o motor não abriu: %s",
	"tester_engine_failed": "o motor do Tester não abriu: %s",
	"no_model":             "nenhum modelo configurado no motor",
	"model_not_found":      "o modelo %s não existe ou o seu login não libera",
	"model_suggestion":     "o modelo %s não existe; você quis dizer %s?",
}

// coded é um erro que a tela pode traduzir. Sem código, só o texto vale (erro do provedor).
type coded struct {
	code, text string
	args       []string
}

func (c coded) Error() string { return c.text }

func failure(code string, args ...string) error {
	list := make([]any, len(args))
	for i, arg := range args {
		list[i] = arg
	}
	return coded{code: code, text: fmt.Sprintf(problems[code], list...), args: args}
}

func problemEvent(err error) object {
	v := object{"type": "error", "error": err.Error()}
	var c coded
	if errors.As(err, &c) && c.code != "" {
		v["code"] = c.code
		if len(c.args) > 0 {
			v["args"] = c.args
		}
	}
	return v
}

// denied diz quem recusou a ferramenta. Os textos são os de pi-sdk/core: entrada.mjs e ponte.ts.
func denied(output string) string {
	switch {
	case strings.HasPrefix(output, "Você negou esta ação"):
		return "user"
	case strings.HasPrefix(output, "Bloqueado pela política"), strings.HasPrefix(output, "Bloqueado pelo Ciel"):
		return "policy"
	}
	return ""
}
