package chat

import (
	"fmt"
	"strings"
	"unicode"
)

// texts traduz os códigos do servidor (internal/server/problemas.go e os avisos de ws.go).
// O servidor continua mandando o texto em português, que vale quando o código é desconhecido.
var texts = map[string]string{
	"compacted":            "Context compacted",
	"approval_expired":     "The approval expired and the action was denied",
	"provider_retry":       "The provider failed; attempt %s of %s",
	"bad_message":          "Invalid message format",
	"approval_closed":      "This approval is no longer open",
	"question_closed":      "This question is no longer open",
	"unknown_command":      "/%s does not exist on this server yet",
	"images_unsupported":   "Images do not work on this server yet",
	"empty_message":        "Empty message",
	"chat_not_found":       "Conversation not found",
	"chat_deleted":         "This conversation was deleted",
	"chat_busy":            "This conversation is busy in another window",
	"folder_not_found":     "Folder not found: %s",
	"message_not_saved":    "The message could not be saved and was not sent",
	"nothing_to_compact":   "There is nothing to compact yet",
	"engine_failed":        "The engine did not start: %s",
	"tester_engine_failed": "The Tester engine did not start: %s",
	"no_model":             "No model is configured in the engine",
	"model_not_found":      "Model %s does not exist or your login does not include it",
	"model_suggestion":     "Model %s does not exist; did you mean %s?",
}

// Text escreve em inglês o que o servidor mandou; sem tradução certa, mostra o texto dele.
func Text(code, raw string, args ...string) string {
	text, ok := texts[code]
	if !ok || strings.Count(text, "%s") != len(args) {
		return raw
	}
	list := make([]any, len(args))
	for i, arg := range args {
		list[i] = arg
	}
	return fmt.Sprintf(text, list...)
}

// ThinkingLabel dá nome ao nível que o servidor informou; um nível novo aparece com o próprio nome.
func ThinkingLabel(level string) string {
	switch level {
	case "":
		return "Default"
	case "xhigh":
		return "Extra High"
	}
	r := []rune(level)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}
