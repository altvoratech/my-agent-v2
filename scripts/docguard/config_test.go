package main

import (
	"slices"
	"strings"
	"testing"
)

func TestPatterns(t *testing.T) {
	p := Patterns{"docs", "*.md", "packages/*/src", "bin/tool"}
	for name, want := range map[string]bool{
		"docs/a/b.md": true, "docs": true, "docs2/a.md": false, "README.md": true, "server/README.md": false,
		"packages/ai/src/a.ts": true, "packages/ai/test/a.ts": false, "packages/src/a.ts": false,
		"bin/tool": true, "bin/tool2": false, "bin": false,
	} {
		if p.Match(name) != want {
			t.Errorf("%s: %v", name, !want)
		}
	}
}

func TestParseConfigRefusesMistakes(t *testing.T) {
	for _, text := range []string{
		``, `[]`, `{"roots": []}`, `{} {}`, `{"root": "docs"}`, `{"code": ["a["]}`, `{"code": ["/a"]}`, `{"code": ["../a"]}`,
		`{"code": ["a/"]}`, `{"docs": [""]}`, `{"layout": {"go": ["server"]}}`, `{"layout": {".go": ["./server"]}}`,
	} {
		if c, err := parseConfig([]byte(text)); err == nil || !strings.Contains(err.Error(), configName) {
			t.Errorf("%s: %+v, %v", text, c, err)
		}
	}
	if _, err := parseConfig([]byte(`{"root": ["docs"], "layout": {".go": ["server"]}}`)); err != nil {
		t.Fatal(err)
	}
}

func TestNeedsDoc(t *testing.T) {
	c := Config{Code: Patterns{"server", "packages/*/prompts", "Makefile"}, Ignore: Patterns{"server/models.go"}, Docs: Patterns{"README.md", "docs", "server"}, History: Patterns{"docs/adr"}}
	code := []string{"Makefile", "packages/ai/prompts/base.md", "server/a.go"}
	other := []string{"docs/uso.md", "server/README.md", "server/CHANGELOG.md", "server/a_test.go", "server/testdata/a.json", "server/a.test.ts", "server/a.spec.ts", "server/models.go", "web/a.ts", "server/moved.go"}
	if got := c.needsDoc(append(slices.Clone(code), other...), map[string]bool{"server/moved.go": true}); !slices.Equal(got, code) {
		t.Fatalf("%q", got)
	}
	for doc, want := range map[string]bool{"README.md": true, "docs/uso.md": true, "server/README.md": true, "docs/adr/1.md": false, "AGENTS.md": false, "CHANGELOG.md": false, "docs/CHANGELOG.md": false, "docs/a.png": false} {
		if c.living(doc) != want {
			t.Errorf("%s: %v", doc, !want)
		}
	}
	if all := (&Config{}); !all.living("AGENTS.md") || all.living("CHANGELOG.md") {
		t.Fatal("sem docs, todo .md vale, menos o changelog")
	}
}

func TestCoverage(t *testing.T) {
	files := []string{"docs/a.md", "docs/folder.md", "x/gate.go", "x/other.go", "y/sub/y.go", "z/z.go", "p/ai/src/a.ts", "p/ai/README.md", "CHANGELOG.md"}
	docs := map[string][]byte{
		"docs/a.md":      []byte("[g](../x/gate.go) [raiz](../) [fora](../../other.go)"),
		"docs/folder.md": []byte("[y](../y) [doc](a.md)"),
	}
	long := map[string][]byte{}
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		long["docs/"+n+".md"] = []byte("[z](../z)")
	}
	const reason = "fix: x\n\nDocs-Impact: none - refatoração sem efeito externo\n"
	for name, tc := range map[string]struct {
		code, also []string
		message    string
		docs       map[string][]byte
		want, text []string
	}{
		"sozinho":              {[]string{"x/gate.go"}, nil, "", docs, []string{"x"}, []string{"docs/a.md"}},
		"com o documento":      {[]string{"x/gate.go"}, []string{"docs/a.md"}, "", docs, nil, nil},
		"documento do vizinho": {[]string{"x/other.go"}, nil, "", docs, []string{"x"}, []string{"docs/a.md"}},
		"arquivo apagado":      {[]string{"x/deleted.go"}, nil, "", docs, []string{"x"}, []string{"docs/a.md"}},
		"pasta citada acima":   {[]string{"y/sub/y.go"}, nil, "", docs, []string{"y/sub"}, []string{"docs/folder.md"}},
		"só o changelog":       {[]string{"x/gate.go"}, []string{"CHANGELOG.md"}, "", docs, []string{"x"}, nil},
		"outro documento":      {[]string{"x/gate.go"}, []string{"docs/folder.md"}, "", docs, []string{"x"}, nil},
		"sem documento":        {[]string{"z/z.go"}, nil, "", docs, []string{"z"}, []string{"CHANGELOG.md"}},
		"sem, com changelog":   {[]string{"z/z.go"}, []string{"CHANGELOG.md"}, "", docs, nil, nil},
		"README mais próximo":  {[]string{"p/ai/src/a.ts"}, []string{"p/ai/README.md"}, "", docs, nil, nil},
		"duas pastas":          {[]string{"z/z.go", "x/gate.go"}, nil, "", docs, []string{"x", "z"}, nil},
		"cinco documentos":     {[]string{"z/z.go"}, nil, "", long, []string{"z"}, []string{"docs/e.md (e mais 1)"}},
		"motivo":               {[]string{"x/gate.go", "z/z.go"}, nil, reason, docs, nil, nil},
		"sem motivo":           {[]string{"x/gate.go"}, nil, "Docs-Impact: none", docs, []string{"x"}, nil},
		"motivo curto":         {[]string{"x/gate.go"}, nil, "Docs-Impact: none - não          ", docs, []string{"x"}, nil},
		"modelo da mensagem":   {[]string{"x/gate.go"}, nil, "Docs-Impact: none - <motivo com 10 letras ou mais>", docs, []string{"x"}, nil},
		"motivo comentado":     {[]string{"x/gate.go"}, nil, "# Docs-Impact: none - refatoração sem efeito", docs, []string{"x"}, nil},
		"motivo no diff":       {[]string{"x/gate.go"}, nil, scissors + "\n" + reason, docs, []string{"x"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := (&Config{}).coverage(files, append(slices.Clone(tc.code), tc.also...), tc.code, tc.docs, tc.message)
			if !slices.Equal(paths(got, true), tc.want) || len(paths(got, false)) != 0 {
				t.Fatalf("%+v", got)
			}
			for _, text := range tc.text {
				if !strings.Contains(got[0].Message, text) {
					t.Fatalf("falta %q em %s", text, got[0].Message)
				}
			}
		})
	}
}
