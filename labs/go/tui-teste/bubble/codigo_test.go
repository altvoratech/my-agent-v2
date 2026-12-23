package main

import (
	"strings"
	"testing"

	"charm.land/glamour/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"
	"tui-teste/chat"
)

func TestPanelFidelity(t *testing.T) {
	if got := tabs("a\tb\t界\tx\n\tz"); got != "a   b   界  x\n    z" {
		t.Fatalf("tabs: %q", got)
	}
	out := renderPanel("go", "\n\tvar x = \"ab界🙌abcdefghij\"\n", 18, 1)
	plain := xansi.Strip(out)
	if lipgloss.Width(out) > 18 || !strings.Contains(plain, "↳") || !strings.Contains(plain, "2     var") || !strings.Contains(plain, "3 ") {
		t.Fatal(plain)
	}
	for _, lang := range []string{"go", "main.go", "sh", "json", "ts", "diff"} {
		code := "var x = 2"
		switch lang {
		case "sh":
			code = "echo \"$x\""
		case "json":
			code = `{"a":1}`
		case "diff":
			code = "+ abc"
		}
		_, s := highlight(lang, code)
		if s == code || xansi.Strip(s) != code {
			t.Errorf("highlight %s: %q", lang, s)
		}
	}
	m := model{}
	got := m.toolDetail(&chat.Tool{Name: "Read", Target: "x.go", Output: "  var x = 1\x1b[2J"}, 40, false)
	if strings.Contains(got, "\x1b[2J") || !strings.Contains(xansi.Strip(got), "  var x = 1␛[2J") {
		t.Fatal(got)
	}
	got = m.toolDetail(&chat.Tool{Output: "negada", Error: "negada"}, 40, false)
	if strings.Count(got, "negada") != 1 {
		t.Fatal(got)
	}
}

func TestPanelPadding(t *testing.T) {
	rows := strings.Split(xansi.Strip(renderPanel("go", "x := 1", 30, 1)), "\n")
	if len(rows) != 4 || strings.TrimSpace(rows[0]+rows[3]) != "" || strings.TrimSpace(rows[1]) != "go" || !strings.HasPrefix(rows[2], "  x := 1  ") {
		t.Errorf("%q", rows)
	}
	for _, row := range strings.Split(renderPanel("go", "x := 1", 30, 1), "\n") {
		if lipgloss.Width(row) != 30 || !strings.HasPrefix(row, codeBG) {
			t.Errorf("o fundo não cobre a linha: %q", row)
		}
	}
	// Um comando mostra $, sem o nome da linguagem.
	rows = strings.Split(xansi.Strip(renderPanel(command, "npm test\nls", 30, 1)), "\n")
	if len(rows) != 4 || !strings.HasPrefix(rows[1], "  $ npm test") || !strings.HasPrefix(rows[2], "    ls") {
		t.Errorf("%q", rows)
	}
}

// unwrap junta de volta o que o painel quebrou, para comparar com o original.
func unwrap(panel string, header bool) string {
	rows := strings.Split(xansi.Strip(panel), "\n")
	rows = rows[1 : len(rows)-1]
	if header {
		rows = rows[1:]
	}
	return strings.Join(strings.FieldsFunc(strings.Join(rows, ""), func(r rune) bool { return r == ' ' || r == '↳' }), "")
}

func TestPanelWide(t *testing.T) {
	for name, code := range map[string]string{
		"comprida": strings.Repeat("abcdefghij", 500),
		"cjk":      strings.Repeat("界面", 300),
		"emoji":    strings.Repeat("👍🏽👩‍💻", 100),
	} {
		for _, width := range []int{20, 40, 120} {
			for _, lang := range []string{"", command, "go"} {
				out := renderPanel(lang, code, width, 1)
				for _, row := range strings.Split(out, "\n") {
					if lipgloss.Width(row) != width {
						t.Fatalf("%s em %d (%s): linha de %d colunas: %q", name, width, lang, lipgloss.Width(row), xansi.Strip(row))
					}
				}
				if got := strings.TrimPrefix(unwrap(out, lang == "go"), "$"); got != code {
					t.Errorf("%s em %d (%s): o texto mudou\n%q", name, width, lang, got)
				}
			}
		}
	}
}

func FuzzRenderPanel(f *testing.F) {
	for _, code := range []string{"", "a\tb", "\x1b[2J", "界🙌👍🏽", "a\r\nb", strings.Repeat("x", 200), "\u202eabc", "e\u0301"} {
		f.Add("go", code, 20, true)
		f.Add("$", code, 7, false)
	}
	f.Fuzz(func(t *testing.T, lang, code string, width int, numbers bool) {
		if len(code) > 4000 || len(lang) > 100 {
			return
		}
		width = 4 + max(width, -width-1)%200
		first := 0
		if numbers {
			first = 1
		}
		out := renderPanel(lang, code, width, first)
		for _, row := range strings.Split(out, "\n") {
			if lipgloss.Width(row) > width {
				t.Fatalf("linha de %d colunas em %d: %q", lipgloss.Width(row), width, row)
			}
		}
		if rest := sgr.ReplaceAllString(out, ""); strings.ContainsAny(rest, "\x1b\r\x07") {
			t.Fatalf("código de terminal no painel: %q", rest)
		}
		// Texto simples sai inteiro, na mesma ordem.
		if width >= 12 && !numbers && strings.IndexFunc(code, func(r rune) bool { return r < ' ' || r > '~' }) < 0 {
			if got, want := unwrap(renderPanel("", code, width, 0), false), strings.ReplaceAll(code, " ", ""); got != want {
				t.Fatalf("%q virou %q", want, got)
			}
		}
	})
}

func BenchmarkStreaming(b *testing.B) {
	md, err := glamour.NewTermRenderer(glamour.WithStandardStyle("tokyo-night"), glamour.WithWordWrap(80))
	if err != nil {
		b.Fatal(err)
	}
	text := strings.Repeat("```go\n"+strings.Repeat("fmt.Println(\"olá\")\n", 25)+"```\n\n", 5)
	for _, mode := range []string{"cold", "cached"} {
		b.Run(mode, func(b *testing.B) {
			m := model{md: md}
			for i := 0; i < b.N; i++ {
				if mode == "cold" {
					m.panels = nil
				}
				m.markdown(text+strings.Repeat("a", i%40), 80)
			}
		})
	}
}

func TestMarkdownCode(t *testing.T) {
	md, err := glamour.NewTermRenderer(glamour.WithStandardStyle("tokyo-night"), glamour.WithWordWrap(40))
	if err != nil {
		t.Fatal(err)
	}
	m := &model{md: md}
	long := "echo " + strings.Repeat("abcdefghi ", 9) + "FIM"
	for name, x := range map[string]struct {
		text string
		want []string
	}{
		"em lista":            {"1. rode:\n   ```sh\n   ls -la\n   ```\n2. depois", []string{"1. rode:", "ls -la", "2. depois"}},
		"parágrafos em lista": {"- um\n\n  dois\n\n  ```sh\n  ls\n  ```\n\n  três\n- quatro", []string{"um\n", "dois\n", "ls\n", "três\n", "• quatro"}},
		"comprida":            {"```bash\n" + long + "\n```", []string{"FIM"}},
		"chegando":            {"veja:\n```go\nfunc main() {", []string{"veja:", "func main() {"}},
		"dois":                {"```\num\n```\nmeio\n~~~py\nx = 1\n~~~", []string{"um", "meio", "python", "x = 1"}},
		"cerca por dentro":    {"````md\n```go\nx\n```\n````\nfora", []string{"```go", "fora"}},
		"vazio":               {"```\n```\nfim", []string{"fim"}},
		"citação":             {"> ```go\n> func main() {}\n> ```\n\nfora", []string{"go", "func main() {}", "fora"}},
		"lista aninhada":      {"- primeiro\n  - segundo\n\n    ```go\n    fmt.Println(42)\n    ```\n\nfim", []string{"primeiro", "segundo", "go", "fmt.Println(42)", "fim"}},
		"tabela e código":     {"| a | b |\n|---|---|\n| 1 | 2 |\n\n```sh\necho ok\n```", []string{"a", "b", "1", "2", "echo ok"}},
	} {
		out := xansi.Strip(m.markdown(x.text, 42)) + "\n"
		for strings.Contains(out, " \n") && name == "parágrafos em lista" {
			out = strings.ReplaceAll(out, " \n", "\n")
		}
		at := 0
		for _, w := range x.want {
			i := strings.Index(out[at:], w)
			if i < 0 {
				t.Errorf("%s: faltou %q em\n%s", name, w, out)
				break
			}
			at += i
		}
		if w := lipgloss.Width(out); w > 42 {
			t.Errorf("%s: %d colunas", name, w)
		}
		if strings.ContainsRune(out, 0x100000) {
			t.Errorf("%s: sobrou uma marca", name)
		}
	}
}
