package server

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"my-agent-server/internal/rpc"
	"my-agent-server/internal/tasklist"
)

func TestModelsExposeThinking(t *testing.T) {
	levels := []string{"minimal", "low", "ultra"}
	for _, tc := range []struct {
		name    string
		in      rpc.Model
		value   string
		group   string
		billing any
	}{
		{"chave", rpc.Model{Provider: "openai", ID: "gpt/x", Name: "GPT X", Context: 128000, Thinking: levels}, "openai/gpt/x", "openai", nil},
		{"claude", rpc.Model{Provider: "anthropic", ID: "opus", Name: "Opus", Thinking: levels}, "anthropic/opus", "anthropic · cobrado por token", "per_token"},
	} {
		got := modelItem(tc.in)
		if got["value"] != tc.value || got["provider"] != tc.in.Provider || got["id"] != tc.in.ID || got["group"] != tc.group || got["billing"] != tc.billing {
			t.Errorf("%s: %v", tc.name, got)
		}
		if !reflect.DeepEqual(got["thinking"], levels) {
			t.Errorf("%s: níveis %v", tc.name, got["thinking"])
		}
	}
	// O motor pode não informar os níveis; a tela precisa receber uma lista mesmo assim.
	if raw := string(packet(modelItem(rpc.Model{Provider: "a", ID: "b"}))); !strings.Contains(raw, `"thinking":[]`) {
		t.Error(raw)
	}
}

func TestDenied(t *testing.T) {
	for output, want := range map[string]string{
		"Você negou esta ação.":                                 "user",
		"Bloqueado pela política: arquivo com possível segredo": "policy",
		"Bloqueado pelo Ciel: sem resposta.":                    "policy",
		"exit status 1":                                         "",
		"o teste diz: Você negou esta ação":                     "",
		"":                                                      "",
	} {
		if got := denied(output); got != want {
			t.Errorf("%q: %q, esperado %q", output, got, want)
		}
	}
}

func TestBlockedTask(t *testing.T) {
	for _, tc := range []struct {
		in   tasklist.Task
		want string
	}{
		{tasklist.Task{Item: tasklist.Item{ID: 3, Content: "Rodar", Status: tasklist.Pending}}, `{"content":"Rodar","id":3,"status":"pending","task":"Rodar"}`},
		{tasklist.Task{Item: tasklist.Item{ID: 3, Content: "Rodar", Status: tasklist.Blocked, BlockedBy: []int{1, 2}}},
			`{"blocked":true,"blockedBy":[1,2],"content":"Rodar (bloqueada: espera 1, 2)","id":3,"status":"pending","task":"Rodar"}`},
		{tasklist.Task{Item: tasklist.Item{ID: 3, Content: "Rodar", Status: tasklist.Blocked, BlockReason: "sem rede"}},
			`{"blockReason":"sem rede","blocked":true,"content":"Rodar (bloqueada: sem rede)","id":3,"status":"pending","task":"Rodar"}`},
	} {
		if got := string(packet(todo(tc.in))); got != tc.want {
			t.Errorf("%s\nesperado %s", got, tc.want)
		}
	}
}

func TestCodes(t *testing.T) {
	// O texto é o de sempre: a TUI atual e a web mostram o que vem em "error".
	for _, tc := range []struct {
		err  error
		text string
		args []string
	}{
		{failure("approval_closed"), "essa aprovação não está mais aberta", nil},
		{failure("unknown_command", "x"), "/x ainda não existe neste servidor", []string{"x"}},
		{failure("model_suggestion", "flaso/a", "falso/a"), "o modelo flaso/a não existe; você quis dizer falso/a?", []string{"flaso/a", "falso/a"}},
		{failure("folder_not_found", "/50%"), "Diretório não encontrado: /50%", []string{"/50%"}},
	} {
		var c coded
		if !errors.As(tc.err, &c) || tc.err.Error() != tc.text || !reflect.DeepEqual(c.args, tc.args) {
			t.Errorf("%#v: %s", tc.err, tc.err)
		}
		var got map[string]any
		if err := json.Unmarshal(packet(problemEvent(tc.err)), &got); err != nil {
			t.Fatal(err)
		}
		if got["type"] != "error" || got["error"] != tc.text || got["code"] != c.code {
			t.Error(got)
		}
	}
	if _, ok := problemEvent(errors.New("do provedor"))["code"]; ok {
		t.Error("erro sem código ganhou um")
	}
	// Erro novo sem código apareceria em português na tela em inglês.
	for _, file := range []string{"ws.go", "tester.go"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if strings.Contains(line, "errors.New(") || strings.Contains(line, "fmt.Errorf(") {
				t.Errorf("%s:%d: use failure(código): %s", file, i+1, strings.TrimSpace(line))
			}
		}
	}
}
