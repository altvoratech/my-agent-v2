package chat

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

func three() *Client {
	return &Client{Model: "a/1", models: []Model{
		{Value: "a/1", Provider: "a", ID: "1", Label: "Um", Thinking: []string{"low", "high"}},
		{Value: "b/2", Provider: "b", ID: "2", Label: "Dois", Thinking: []string{"off"}},
		{Value: "c/3", Provider: "c", ID: "3", Label: "Três", Thinking: []string{"minimal", "xhigh", "ultra"}, Billing: "per_token", Context: 200000},
	}}
}

func labels(rows []Item) string {
	var out []string
	for _, it := range rows {
		out = append(out, it.Label)
	}
	return strings.Join(out, ",")
}

func TestThinkingPerModel(t *testing.T) {
	c := three()
	for model, want := range map[string]string{"a/1": "Default,Low,High", "c/3": "Default,Minimal,Extra High,Ultra"} {
		s := &State{}
		c.Model = model
		if c.Enter(s, "/thinking"); !s.Picking || labels(c.Menu(s, "", 20)) != want {
			t.Errorf("%s: %q, esperado %q", model, labels(c.Menu(s, "", 20)), want)
		}
	}
	s := &State{}
	c.Model = "b/2"
	if c.Enter(s, "/thinking"); s.Picking || len(s.Messages) != 1 || s.Messages[0].Text != "This model has no thinking levels" {
		t.Errorf("modelo sem níveis: %+v", s)
	}
	if c.Thinking() != "" {
		t.Errorf("rodapé de modelo sem níveis: %q", c.Thinking())
	}
	// O nome antigo continua valendo para quem já se acostumou com ele.
	for _, text := range []string{"/effort", "/effort "} {
		s, c.Model = &State{}, "a/1"
		if c.Enter(s, text); !s.Picking || s.Picker != "thinking" {
			t.Errorf("%q não abriu os níveis", text)
		}
	}
	if c.Choose(s, "high"); c.Effort != "high" || c.Thinking() != "Thinking: High" {
		t.Errorf("%q %q", c.Effort, c.Thinking())
	}
}

func TestSavedLevelUnsupported(t *testing.T) {
	c, s := three(), &State{}
	if warn := c.setEffort("high"); warn != "" || c.Effort != "high" {
		t.Fatalf("nível válido recusado: %q", warn)
	}
	s.Picking = true
	c.Choose(s, "c/3")
	if c.Effort != "" || len(s.Messages) != 1 || s.Messages[0].Text != "Três does not support High thinking; using Default" {
		t.Fatalf("troca de modelo: %q %+v", c.Effort, s.Messages)
	}
	// O nível salvo de outra vez também pode não servir: o aviso espera o histórico chegar.
	c.warn = c.setEffort("medium")
	c.Apply(s, []byte(`{"type":"history","messages":[]}`))
	if c.Effort != "" || len(s.Messages) != 1 || !strings.Contains(s.Messages[0].Text, "Medium") || c.warn != "" {
		t.Fatalf("nível salvo: %q %+v", c.Effort, s.Messages)
	}
}

func TestModelRows(t *testing.T) {
	c, s := three(), &State{Picking: true}
	rows := c.Menu(s, "", 20)
	if rows[0].Hint != "1" || rows[2].Hint != "3 · 200k" || rows[2].Header != "c · billed per token" {
		t.Errorf("%+v", rows)
	}
	if rows = c.Menu(s, "c/3", 20); len(rows) != 1 || rows[0].Value != "c/3" {
		t.Errorf("busca pelo id: %+v", rows)
	}
}

func TestDeniedField(t *testing.T) {
	for _, x := range []struct{ raw, want string }{
		{`"ok":false,"denied":"user","error":"qualquer texto"`, "denied"},
		{`"ok":false,"denied":"policy","error":"x"`, "blocked"},
		{`"ok":false,"error":"Você negou esta ação."`, "failed"}, // quem decide é o campo, não o texto
		{`"ok":true`, ""},
	} {
		c, s := three(), &State{}
		c.Apply(s, []byte(`{"type":"tool_use","toolId":"t","toolName":"Bash","toolInput":{"command":"ls"}}`))
		c.Apply(s, []byte(`{"type":"tool_result","toolId":"t",`+x.raw+`}`))
		if got := s.Messages[0].Tool.Trouble(); got != x.want {
			t.Errorf("%s: %q", x.raw, got)
		}
		c.Apply(s, []byte(`{"type":"history","messages":[{"id":"t","role":"tool"}],"tools":{"t":{"name":"Bash",`+x.raw+`}}}`))
		if got := s.Messages[0].Tool.Trouble(); got != x.want {
			t.Errorf("histórico, %s: %q", x.raw, got)
		}
	}
}

func TestTextCodes(t *testing.T) {
	for _, x := range []struct {
		code, raw string
		args      []string
		want      string
	}{
		{"chat_busy", "conversa ocupada", nil, "This conversation is busy in another window"},
		{"model_not_found", "o modelo x…", []string{"x"}, "Model x does not exist or your login does not include it"},
		{"model_not_found", "o modelo x…", nil, "o modelo x…"}, // faltou o dado: melhor o texto do servidor
		{"codigo_novo", "texto do servidor", nil, "texto do servidor"},
		{"", "erro do provedor", nil, "erro do provedor"},
	} {
		if got := Text(x.code, x.raw, x.args...); got != x.want {
			t.Errorf("%s: %q, esperado %q", x.code, got, x.want)
		}
	}
	c, s := three(), &State{}
	for _, raw := range []string{
		`{"type":"notice","code":"provider_retry","attempt":2,"max":3,"text":"O provedor falhou"}`,
		`{"type":"error","code":"unknown_command","args":["x"],"error":"/x ainda não existe"}`,
	} {
		c.Apply(s, []byte(raw))
	}
	if s.Messages[0].Text != "The provider failed; attempt 2 of 3" || s.Messages[1].Text != "/x does not exist on this server yet" {
		t.Errorf("%+v", s.Messages)
	}
}

// sources devolve os arquivos de produção das duas pastas.
func sources(t *testing.T, mode parser.Mode) map[string]*ast.File {
	t.Helper()
	out := map[string]*ast.File{}
	for _, dir := range []string{".", "../bubble"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range files {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), name, nil, mode)
			if err != nil {
				t.Fatal(err)
			}
			out[filepath.ToSlash(name)] = f
		}
	}
	if len(out) < 6 {
		t.Fatalf("só %d arquivos lidos", len(out))
	}
	return out
}

func TestInterfaceIsEnglish(t *testing.T) {
	banned := strings.Fields(`raciocinio permitir negar negada parar comando comandos arquivo arquivos pasta conversa saida erro
		modelo nome plano tarefa tarefas pergunta resposta linha linhas leitura busca mensagem lista detalhes voltar enviar
		escrever editar ler abrir fechar escolher filtrar marcar aguarde espere nada sem para com uma janela provedor padrao`)
	allowed := []string{"pare", "parar"} // a pessoa digita para interromper; não aparecem na tela
	for name, f := range sources(t, 0) {
		ast.Inspect(f, func(n ast.Node) bool {
			if spec, ok := n.(*ast.ImportSpec); ok && spec != nil {
				return false
			}
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			text, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatal(err)
			}
			if slices.Contains(allowed, text) {
				return true
			}
			for _, r := range text {
				if r > 127 && unicode.Is(unicode.Latin, r) {
					t.Errorf("%s: texto com acento: %q", name, text)
					break
				}
			}
			for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
				if slices.Contains(banned, w) {
					t.Errorf("%s: %q em %q", name, w, text)
				}
			}
			return true
		})
	}
}

// A regra que o project-map mostra: a tela depende da conversa, nunca o contrário.
func TestLayers(t *testing.T) {
	for name, f := range sources(t, parser.ImportsOnly) {
		if strings.HasPrefix(name, "../") {
			continue
		}
		for _, spec := range f.Imports {
			path := strings.Trim(spec.Path.Value, `"`)
			if strings.HasPrefix(path, "tui-teste/") || strings.HasPrefix(path, "charm.land/") || strings.Contains(path, "charmbracelet") {
				t.Errorf("%s importa %s", name, path)
			}
		}
	}
}
