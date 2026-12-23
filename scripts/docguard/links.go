package main

import (
	"net/url"
	"path"
	"regexp"
	"strings"
)

var (
	inlineCode  = regexp.MustCompile("``[^\n]*?``|`[^`\n]*`")
	htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	listItem    = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s`)
	indented    = regexp.MustCompile(`^(?: {4}| {0,3}\t)`)
	// <...>, ou destino sem espaço, com até um nível de parênteses; depois, título opcional.
	markdownLink = regexp.MustCompile(`\[[^\]]*\]\(\s*(<[^>]+>|(?:[^()\s]|\([^()\s]*\))+)(?:\s+(?:"[^"]*"|'[^']*'))?\s*\)`)
	htmlLink     = regexp.MustCompile(`(?:href|src)="([^"]+)"`)
	lineSuffix   = regexp.MustCompile(`:\d+(?:-\d+)?$`)
	externalLink = regexp.MustCompile(`(?i)^(?:[a-z][a-z0-9+.-]*:|//)`)
)

// markdownLinks devolve os destinos locais dos links, decodificados e sem âncora. Pula código, comentário e endereço externo.
func markdownLinks(b []byte) []string {
	var text strings.Builder
	fence := ""
	// Quatro espaços só abrem código depois de linha vazia; dentro de lista, continuam o item.
	blank, code, list := true, false, false
	for line := range strings.Lines(string(b)) {
		start := strings.TrimSpace(line)
		if marker := start[:min(3, len(start))]; marker == "```" || marker == "~~~" {
			if fence == "" {
				fence = marker
			} else if fence == marker {
				fence = ""
			}
			blank, code = false, false
			continue
		}
		if fence != "" {
			continue
		}
		if start == "" {
			blank = true
			text.WriteString(line)
			continue
		}
		if listItem.MatchString(line) && (list || !indented.MatchString(line)) {
			list = true
		} else if blank && strings.TrimLeft(line, " \t") == line {
			list = false
		}
		code = indented.MatchString(line) && !list && (blank || code)
		blank = false
		if !code {
			text.WriteString(inlineCode.ReplaceAllString(line, ""))
		}
	}
	visible := htmlComment.ReplaceAllString(text.String(), "")
	var links []string
	for _, pattern := range []*regexp.Regexp{markdownLink, htmlLink} {
		for _, match := range pattern.FindAllStringSubmatch(visible, -1) {
			target, _, _ := strings.Cut(strings.Trim(match[1], "<>"), "#")
			target, _, _ = strings.Cut(target, "?")
			target = lineSuffix.ReplaceAllString(target, "")
			if target == "" || externalLink.MatchString(target) {
				continue
			}
			if decoded, err := url.PathUnescape(target); err == nil {
				target = decoded
			}
			links = append(links, target)
		}
	}
	return links
}

// linkTarget é o caminho, no repositório, de um link escrito em doc. Se começa com "..", sai do repositório.
func linkTarget(doc, link string) string {
	if strings.HasPrefix(link, "/") {
		return path.Clean(strings.TrimLeft(link, "/"))
	}
	return path.Join(path.Dir(doc), link)
}
