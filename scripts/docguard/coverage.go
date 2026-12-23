package main

import (
	"cmp"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	testPath   = regexp.MustCompile(`(?:^|/)(?:test|tests|testdata)/|_test\.go$|\.(?:test|spec)\.[^/]+$`)
	docsImpact = regexp.MustCompile(`^Docs-Impact: none - (.+)$`)
)

const (
	changelog = "CHANGELOG.md"
	// scissors abre o diff que `git commit --verbose` mostra e depois descarta.
	scissors = "# ------------------------ >8 ------------------------"
	// minReason recusa desculpa vazia, como "n/a".
	minReason = 10
	// shownDocs mantém a mensagem curta.
	shownDocs = 5
)

// citations diz quais documentos citam cada arquivo ou pasta. Link entre documentos não fala de código, e link para a
// raiz cobriria tudo.
func citations(docs map[string][]byte) map[string][]string {
	linked := map[string][]string{}
	for _, doc := range slices.Sorted(maps.Keys(docs)) {
		for _, link := range markdownLinks(docs[doc]) {
			target := linkTarget(doc, link)
			if path.Ext(target) == ".md" || target == "." || strings.HasPrefix(target, "..") || slices.Contains(linked[target], doc) {
				continue
			}
			linked[target] = append(linked[target], doc)
		}
	}
	return linked
}

// covering acha quem cobre um caminho, que pode já não existir. direct: o documento cita o próprio arquivo. Senão, vale
// quem cita a pasta, um vizinho ou a pasta citada mais próxima acima.
func covering(name string, linked map[string][]string, exists map[string]bool) (docs []string, direct bool) {
	if docs := linked[name]; docs != nil {
		return docs, true
	}
	dir := path.Dir(name)
	docs = slices.Clone(linked[dir])
	for target, citing := range linked {
		if path.Dir(target) == dir && exists[target] {
			docs = append(docs, citing...)
		}
	}
	for ; docs == nil && dir != "."; dir = path.Dir(dir) {
		docs = slices.Clone(linked[dir])
	}
	return docs, false
}

// candidates lista os documentos de uma pasta; primeiro, os que citam um arquivo alterado.
func candidates(names []string, linked map[string][]string, exists map[string]bool) []string {
	cited := map[string]bool{}
	for _, name := range names {
		docs, direct := covering(name, linked, exists)
		for _, doc := range docs {
			cited[doc] = cited[doc] || direct
		}
	}
	return slices.SortedFunc(maps.Keys(cited), func(a, b string) int {
		if cited[a] != cited[b] {
			if cited[a] {
				return -1
			}
			return 1
		}
		return cmp.Compare(a, b)
	})
}

func justified(message string) bool {
	for line := range strings.Lines(message) {
		line = strings.TrimSpace(line)
		if line == scissors {
			return false
		}
		// Motivo que começa com "<" é o modelo da própria mensagem de bloqueio.
		if match := docsImpact.FindStringSubmatch(line); match != nil && !strings.HasPrefix(match[1], "<") &&
			utf8.RuneCountInString(strings.TrimSpace(match[1])) >= minReason {
			return true
		}
	}
	return false
}
