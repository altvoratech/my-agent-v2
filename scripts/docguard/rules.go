package main

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// Root bloqueia arquivo e pasta da raiz fora da lista.
func (c *Config) root(files []string) []Finding {
	var found []Finding
	seen := map[string]bool{}
	for _, name := range files {
		top, _, _ := strings.Cut(name, "/")
		if c.Root == nil || seen[top] || c.Root.Match(top) || top == configName {
			continue
		}
		seen[top] = true
		found = append(found, Finding{"raiz", top, "não está na lista da raiz; mova para outra pasta ou inclua em \"root\", no " + configName, true, top})
	}
	return found
}

// layout bloqueia arquivo de uma linguagem fora das pastas dela.
func (c *Config) layout(files []string) []Finding {
	var found []Finding
	for _, name := range files {
		if dirs, ok := c.Layout[path.Ext(name)]; ok && !dirs.Match(name) {
			found = append(found, Finding{"lugar", name, fmt.Sprintf("arquivo %s só pode ficar em: %s", path.Ext(name), strings.Join(dirs, ", ")), true, name})
		}
	}
	return found
}

// withFolders junta aos arquivos as pastas deles, porque um link pode levar a uma pasta.
func withFolders(files []string) map[string]bool {
	known := map[string]bool{".": true}
	for _, name := range files {
		for ; !known[name]; name = path.Dir(name) {
			known[name] = true
		}
	}
	return known
}

// links bloqueia link local sem destino em known. read devolve o conteúdo dos documentos.
func (c *Config) links(files []string, known map[string]bool, read func([]string) (map[string][]byte, error)) ([]Finding, error) {
	docs := slices.DeleteFunc(slices.Clone(files), func(name string) bool { return path.Ext(name) != ".md" || !c.Links.Match(name) })
	texts, err := read(docs)
	if err != nil {
		return nil, err
	}
	var found []Finding
	for _, doc := range docs {
		seen := map[string]bool{}
		for _, link := range markdownLinks(texts[doc]) {
			if target := linkTarget(doc, link); !known[target] && !seen[target] {
				seen[target] = true
				found = append(found, Finding{"links", doc, fmt.Sprintf("o destino %q não existe", link), true, target})
			}
		}
	}
	return found, nil
}

// living diz se o documento descreve o comportamento atual.
func (c *Config) living(name string) bool {
	return path.Ext(name) == ".md" && path.Base(name) != changelog && !c.History.Match(name) && (c.Docs == nil || c.Docs.Match(name))
}

// needsDoc escolhe, entre os alterados, o que exige documento. Arquivo só movido fica de fora: a regra de links cobre.
func (c *Config) needsDoc(changed []string, moved map[string]bool) []string {
	return slices.DeleteFunc(slices.Clone(changed), func(name string) bool {
		return moved[name] || !c.Code.Match(name) || c.Ignore.Match(name) || c.History.Match(name) || c.living(name) ||
			path.Base(name) == changelog || testPath.MatchString(name)
	})
}

// coverage bloqueia cada pasta de código cujo documento não mudou no mesmo commit.
func (c *Config) coverage(files, changed, code []string, docs map[string][]byte, message string) []Finding {
	if justified(message) {
		return nil
	}
	linked, exists := citations(docs), map[string]bool{}
	for _, name := range files {
		exists[name] = true
	}
	groups := map[string][]string{}
	for _, name := range code {
		groups[path.Dir(name)] = append(groups[path.Dir(name)], name)
	}
	var found []Finding
	for _, dir := range slices.Sorted(maps.Keys(groups)) {
		options := candidates(groups[dir], linked, exists)
		if len(options) == 0 { // ninguém cita a pasta: vale o README ou o changelog mais próximo
			for up := dir; up != "."; up = path.Dir(up) {
				for _, name := range []string{path.Join(up, "README.md"), path.Join(up, changelog)} {
					if exists[name] {
						options = append(options, name)
					}
				}
			}
			options = append(options, changelog)
		}
		if slices.ContainsFunc(options, func(doc string) bool { return slices.Contains(changed, doc) }) {
			continue
		}
		more := ""
		if len(options) > shownDocs {
			more = fmt.Sprintf(" (e mais %d)", len(options)-shownDocs)
			options = options[:shownDocs]
		}
		found = append(found, Finding{"documento", dir, fmt.Sprintf(
			"o código mudou sem o documento. Atualize um destes: %s%s. Se nada muda para quem lê, acrescente à mensagem do commit: Docs-Impact: none - <motivo com %d letras ou mais>",
			strings.Join(options, ", "), more, minReason), true, dir})
	}
	return found
}
