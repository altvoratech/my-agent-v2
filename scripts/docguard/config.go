package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
)

// configName fica na raiz de cada projeto. Commit sem ele só passa pela regra de segredos.
const configName = ".docguard.json"

// Config tem as regras do projeto. Campo ausente desliga a regra; os campos são listas de Patterns.
type Config struct {
	Root    Patterns            `json:"root"`    // nomes aceitos na raiz
	Links   Patterns            `json:"links"`   // onde os links dos .md são conferidos
	Code    Patterns            `json:"code"`    // o que exige documento quando muda
	Ignore  Patterns            `json:"ignore"`  // exceções de Code, como arquivo gerado
	Docs    Patterns            `json:"docs"`    // documentos que valem; ausente, todos os .md
	History Patterns            `json:"history"` // registros do passado, que não contam como documento
	Layout  map[string]Patterns `json:"layout"`  // extensão e as pastas onde ela pode ficar
}

// Patterns são caminhos a partir da raiz. Cada um vale para o arquivo ou para tudo dentro da pasta, e "*" vale
// dentro de um nome só: "packages/*/src".
type Patterns []string

func (p Patterns) Match(name string) bool {
	parts := strings.Split(name, "/")
	return slices.ContainsFunc(p, func(pattern string) bool {
		want := strings.Split(pattern, "/")
		if len(want) > len(parts) {
			return false
		}
		for i, segment := range want {
			if ok, _ := path.Match(segment, parts[i]); !ok { // o erro de padrão já saiu em parseConfig
				return false
			}
		}
		return true
	})
}

func (p Patterns) check() error {
	for _, pattern := range p {
		if _, err := path.Match(pattern, ""); err != nil || pattern == "" || path.Clean(pattern) != pattern || path.IsAbs(pattern) || strings.HasPrefix(pattern, "..") {
			return fmt.Errorf("caminho inválido: %q", pattern)
		}
	}
	return nil
}

func parseConfig(b []byte) (*Config, error) {
	var c Config
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields() // nome errado desligaria a regra sem ninguém notar
	if err := d.Decode(&c); err != nil {
		return nil, fmt.Errorf("%s: %w", configName, err)
	}
	if d.More() {
		return nil, fmt.Errorf("%s: sobra conteúdo depois do objeto", configName)
	}
	lists := []Patterns{c.Root, c.Links, c.Code, c.Ignore, c.Docs, c.History}
	for ext, dirs := range c.Layout {
		if !strings.HasPrefix(ext, ".") {
			return nil, fmt.Errorf("%s: layout: %q não é uma extensão", configName, ext)
		}
		lists = append(lists, dirs)
	}
	for _, list := range lists {
		if err := list.check(); err != nil {
			return nil, fmt.Errorf("%s: %w", configName, err)
		}
	}
	return &c, nil
}

// Config lê as regras da mesma árvore que será conferida. Regra nova sobre arquivo antigo acusaria o que já foi resolvido.
func (t Tree) Config(ctx context.Context, files []string) (*Config, error) {
	if !slices.Contains(files, configName) {
		return nil, nil
	}
	texts, err := t.Read(ctx, []string{configName})
	if err != nil {
		return nil, err
	}
	return parseConfig(texts[configName])
}
