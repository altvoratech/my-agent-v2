package main

import (
	"slices"
	"testing"
)

func TestMarkdownLinks(t *testing.T) {
	text := "[a](../x/gate.go#L3) [b](<with space.go>) [c](p%C3%A9.go \"title\") [d](run(1).go) [e](main.go:12-14)\n" +
		"[site](https://example.com/x.go) [mail](mailto:a@b.c) [anchor](#top) [cdn](//example.com/x.go) `[code](no.go)`\n" +
		"```go\n[fenced](no.go)\n~~~\n[still fenced](no.go)\n```\n<a href=\"guide.md\">g</a> ![i](logo.png)\n"
	want := []string{"../x/gate.go", "with space.go", "pé.go", "run(1).go", "main.go", "logo.png", "guide.md"}
	if got := markdownLinks([]byte(text)); !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
}

func TestMarkdownLinksSkipExamples(t *testing.T) {
	for name, tc := range map[string]struct {
		text string
		want []string
	}{
		"indented code":         {"text\n\n    [x](no.md)\n\n\t[y](no.md)\n\n[ok](a.md)\n", []string{"a.md"}},
		"wrapped paragraph":     {"text\n    [ok](a.md)\n", []string{"a.md"}},
		"list continuation":     {"- item\n\n    [ok](a.md)\n\n1. item\n\n    - [ok](b.md)\n", []string{"a.md", "b.md"}},
		"code after a list":     {"- item\n\ntext\n\n    [x](no.md)\n", nil},
		"double backticks":      {"`` [x](no.md) ` `` [ok](a.md)\n", []string{"a.md"}},
		"label with code":       {"[`a` and ``b``](a.md)\n", []string{"a.md"}},
		"comment":               {"<!-- [x](no.md)\n[y](no.md) --> [ok](a.md)\n", []string{"a.md"}},
		"comment mark in code":  {"`<!--` [ok](a.md)\n\n[ok](b.md) `-->`\n", []string{"a.md", "b.md"}},
		"comment mark in fence": {"```\n<!--\n```\n[ok](a.md)\n", []string{"a.md"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := markdownLinks([]byte(tc.text)); !slices.Equal(got, tc.want) {
				t.Fatalf("%q", got)
			}
		})
	}
}
