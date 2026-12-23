package chat

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// verbs dá nome de gente às ferramentas.
var verbs = map[string]string{
	"Bash": "$", "MultiEdit": "Edit", "Grep": "Search", "Glob": "Find", "LS": "List", "WebFetch": "Fetch", "WebSearch": "Search web",
}

// kinds diz como contar cada ferramenta no resumo: singular e plural.
var kinds = map[string][2]string{
	"Bash": {"command", "commands"}, "Read": {"read", "reads"},
	"Write": {"file written", "files written"}, "Edit": {"edit", "edits"}, "MultiEdit": {"edit", "edits"},
	"Grep": {"search", "searches"}, "Glob": {"search", "searches"}, "LS": {"search", "searches"},
}

// tool monta a ferramenta com o nome curto: verbo, alvo e detalhe.
func (c *Client) tool(name string, in map[string]any) *Tool {
	name = Visible(name)
	t := &Tool{Name: name, Verb: name, Target: target(in), Command: command(in), Running: true}
	t.Command, t.Target = Visible(t.Command), Visible(t.Target)
	if name == "Edit" || name == "Write" {
		v := (Action{Tool: name, Input: in}).Show()
		t.Preview, t.Lang = v.Code, v.Lang
	}
	if v := verbs[name]; v != "" {
		t.Verb = v
	}
	if name == "Bash" { // a pasta do projeto já aparece no alto da tela
		t.Target = strings.TrimPrefix(t.Target, "cd "+c.Dir+" && ")
	}
	t.Target = strings.TrimPrefix(t.Target, c.Dir+"/")
	size := func(k string) int {
		v, _ := in[k].(string)
		if v = strings.TrimSuffix(v, "\n"); v == "" {
			return 0
		}
		return strings.Count(v, "\n") + 1
	}
	switch name {
	case "Read":
		from, _ := in["offset"].(float64)
		limit, _ := in["limit"].(float64)
		from = max(from, 1)
		if t.From = int(from); limit > 0 {
			t.Meta = fmt.Sprintf("lines %.0f–%.0f", from, from+limit-1)
		} else if from > 1 {
			t.Meta = fmt.Sprintf("from line %.0f", from)
		}
	case "Write":
		t.Meta = count(size("content"), "line", "lines")
	case "Edit":
		t.Meta = fmt.Sprintf("+%d −%d", size("new_string"), size("old_string"))
	}
	return t
}

// Trouble diz em uma palavra por que a ferramenta não deu certo; vazio se deu.
func (t *Tool) Trouble() string {
	switch {
	case t.OK || t.Running:
		return ""
	case t.Stopped:
		return "stopped"
	case t.Denied == "user":
		return "denied"
	case t.Denied == "policy":
		return "blocked"
	}
	return "failed"
}

// Info é o que vem depois do alvo: detalhe, tempo e problema.
func (t *Tool) Info() string {
	parts := []string{}
	meta := t.Meta
	if t.OK && t.Lines > 0 {
		switch t.Name {
		case "Read":
			meta = count(t.Lines, "line", "lines")
			if last := t.From + t.Lines - 1; t.From > 1 || t.More > 0 {
				meta = fmt.Sprintf("lines %d–%d of %d", t.From, last, last+t.More)
			}
		case "Grep", "Glob", "LS":
			meta = count(t.Lines, "line", "lines")
		}
	}
	if meta != "" {
		parts = append(parts, meta)
	}
	if t.Ms >= 1000 {
		parts = append(parts, Duration(time.Duration(t.Ms)*time.Millisecond))
	}
	if w := t.Trouble(); w != "" {
		parts = append(parts, w)
	}
	return strings.Join(parts, " · ")
}

// Line resume a ferramenta em uma linha: + Read README.md · 3.7s
func (t *Tool) Line() string {
	mark := "+"
	if t.Running {
		mark = "~"
	} else if t.Stopped {
		mark = "■"
	} else if !t.OK {
		mark = "✗"
	} else if t.Open {
		mark = "−"
	}
	line := mark + " " + t.Verb + " " + t.Target
	if info := t.Info(); info != "" {
		line += " · " + info
	}
	return line
}

// Summary conta o que o modelo fez em uma linha: 2 commands · 1 read · 1 failed
func Summary(list []Message) string {
	order, n, names := []string{}, map[string]int{}, map[string][2]string{}
	add := func(name [2]string) {
		if n[name[0]] == 0 {
			order = append(order, name[0])
			names[name[0]] = name
		}
		n[name[0]]++
	}
	bad := map[string]int{}
	for _, m := range list {
		if m.Tool == nil {
			add([2]string{"thought", "thoughts"})
			continue
		}
		name, ok := kinds[m.Tool.Name]
		if !ok {
			name = [2]string{"use of " + m.Tool.Name, "uses of " + m.Tool.Name}
		}
		add(name)
		if w := m.Tool.Trouble(); w != "" {
			bad[w]++
		}
	}
	parts := []string{}
	for _, k := range order {
		parts = append(parts, count(n[k], names[k][0], names[k][1]))
	}
	for _, w := range []string{"failed", "blocked", "denied", "stopped"} {
		if bad[w] > 0 {
			parts = append(parts, count(bad[w], w, w))
		}
	}
	return strings.Join(parts, " · ")
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func Duration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm %ds", int(d.Minutes()), int(d.Seconds())%60)
}

// Show separa um pedido para a janela de aprovação: o que é, onde, o código e o resto.
// Nada é cortado: quem aprova precisa poder ler tudo.
type Show struct {
	Kind                    Kind
	Title, Head, Lang, Code string
	Params                  []Param
}

type Param struct{ Name, Value string }

// Kind diz o tipo da ação; a tela escolhe cor e ícone por ele, e não pelo título.
type Kind int

const (
	Other Kind = iota
	Run
	Read
	Write
	Edit
)

func (a Action) Show() Show {
	out := Show{Title: "Use " + a.Tool, Head: target(a.Input)}
	used := []string{"file_path", "path"}
	text := func(k string) string { v, _ := a.Input[k].(string); return v }
	switch a.Tool {
	case "Bash":
		out.Kind, out.Title, out.Head, out.Lang, out.Code = Run, "Run command", "", "bash", text("command")
		used = []string{"command"}
	case "Write":
		out.Kind, out.Title, out.Lang, out.Code = Write, "Write file", Visible(out.Head), text("content")
		used = append(used, "content")
	case "Edit":
		out.Kind, out.Title, out.Lang = Edit, "Edit file", "diff"
		out.Code = "- " + strings.ReplaceAll(text("old_string"), "\n", "\n- ") + "\n+ " + strings.ReplaceAll(text("new_string"), "\n", "\n+ ")
		used = append(used, "old_string", "new_string")
	case "Read":
		out.Kind, out.Title = Read, "Read file"
	default:
		used = nil
		out.Head = ""
	}
	keys := []string{}
	for k := range a.Input {
		if k != "" && !slices.Contains(used, k) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		v, ok := a.Input[k].(string)
		if !ok {
			raw, err := json.Marshal(a.Input[k])
			if err != nil {
				raw = []byte(err.Error())
			}
			v = string(raw)
		}
		name := k
		if out.Kind != Other { // de ferramenta desconhecida, o argumento aparece como veio
			name = strings.ToUpper(k[:1]) + strings.ReplaceAll(k[1:], "_", " ")
		}
		if out.Kind == Run && k == "timeout" && !ok {
			v += "s" // o pi conta em segundos
		}
		out.Params = append(out.Params, Param{Visible(name), Visible(v)})
	}
	out.Head, out.Code = Visible(out.Head), Visible(out.Code)
	return out
}

// Visible troca códigos de terminal por símbolos antes da aplicação dos estilos.
func Visible(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return r
		case r < 0x20:
			return 0x2400 + r // ␛ no lugar de ESC
		case r == 0x7f || r >= 0x80 && r < 0xa0 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069:
			return '�'
		}
		return r
	}, s)
}
