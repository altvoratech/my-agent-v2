package main

import (
	"strings"
	"testing"

	"charm.land/glamour/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"
)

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
