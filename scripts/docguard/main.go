// docguard confere documentação e segredos em qualquer repositório Git, com as regras de .docguard.json.
//
// Nasceu do ciel-docguard (Ciel, commit f4dbe2a25a). Os hooks e a CI leem o que o Git registra; só "check" lê o disco.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

const usage = "uso: docguard check | pre-commit | commit-msg <arquivo> | pre-push < refs | range <base>..<commit>"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, ".", os.Args[1:], os.Stdin, os.Stderr))
}

// run devolve o código de saída. Não conseguir conferir também bloqueia.
func run(ctx context.Context, dir string, args []string, stdin io.Reader, out io.Writer) int {
	findings, err := check(ctx, dir, args, stdin)
	blocked := false
	for _, f := range findings {
		level := "aviso"
		if f.Block {
			level, blocked = "BLOQUEADO", true
		}
		fmt.Fprintf(out, "[docguard] %s (%s) %s: %s\n", level, f.Rule, f.Path, f.Message)
	}
	if err != nil {
		fmt.Fprintf(out, "[docguard] %v\n", err)
	}
	if err != nil || blocked {
		return 1
	}
	return 0
}

func check(ctx context.Context, dir string, args []string, stdin io.Reader) ([]Finding, error) {
	command := strings.Join(args[:min(1, len(args))], "")
	if want := map[string]int{"check": 1, "pre-commit": 1, "commit-msg": 2, "pre-push": 1, "range": 2}[command]; want == 0 || len(args) != want {
		return nil, errors.New(usage)
	}
	top, err := Git{Dir: dir}.Run(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	git := Git{Dir: strings.TrimSuffix(string(top), "\n")}
	switch command {
	case "check":
		return onDisk(ctx, git)
	case "pre-commit":
		return preCommit(ctx, git)
	case "commit-msg":
		return commitMsg(ctx, git, inside(dir, args[1]))
	case "pre-push":
		return prePush(ctx, git, stdin)
	}
	_, tip, ok := strings.Cut(args[1], "..")
	if !ok || tip == "" || strings.HasPrefix(tip, ".") {
		return nil, errors.New(usage)
	}
	return commits(ctx, git, tip, args[1])
}

// inside resolve um caminho que o Git dá em relação à pasta onde rodou.
func inside(dir, name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(dir, name)
}

// present diz se o caminho existe no disco, sem seguir link simbólico.
func present(dir, name string) (fs.FileInfo, error) {
	info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(name)))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil, nil
	}
	return info, err
}

// onDisk confere os arquivos como estão no disco, versionados ou novos. Arquivo novo só gera aviso: pode ser rascunho.
func onDisk(ctx context.Context, git Git) ([]Finding, error) {
	versioned, err := git.Paths(ctx, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	untracked, err := git.Paths(ctx, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	regular := map[string]bool{}
	for _, list := range []*[]string{&versioned, &untracked} {
		var kept []string
		for _, name := range *list {
			info, err := present(git.Dir, name)
			if err != nil {
				return nil, err
			}
			if info != nil && !strings.HasSuffix(name, "/") { // com barra no fim, é outro repositório dentro deste
				kept, regular[name] = append(kept, name), info.Mode().IsRegular()
			}
		}
		*list = kept
	}
	if _, ok := regular[configName]; !ok {
		return []Finding{{Rule: "configuração", Path: configName, Message: "não existe; sem ele, só a regra de segredos vale, e só nos hooks"}}, nil
	}
	read := func(names []string) (map[string][]byte, error) {
		texts := map[string][]byte{}
		for _, name := range names {
			if regular[name] {
				b, err := os.ReadFile(filepath.Join(git.Dir, filepath.FromSlash(name)))
				if err != nil {
					return nil, err
				}
				texts[name] = b
			}
		}
		return texts, nil
	}
	texts, err := read([]string{configName})
	if err != nil {
		return nil, err
	}
	config, err := parseConfig(texts[configName])
	if err != nil {
		return nil, err
	}
	findings := append(config.root(versioned), config.layout(versioned)...)
	for _, f := range append(config.root(untracked), config.layout(untracked)...) {
		if !slices.ContainsFunc(findings, func(other Finding) bool { return other.Rule == f.Rule && other.Path == f.Path }) {
			f.Block, f.Message = false, f.Message+" (fora do Git)"
			findings = append(findings, f)
		}
	}
	all := append(slices.Clone(versioned), untracked...)
	links, err := config.links(all, withFolders(versioned), read)
	known := withFolders(all)
	for _, f := range links {
		if known[f.Target] {
			f.Block, f.Message = false, f.Message+notStaged
		}
		findings = append(findings, f)
	}
	return findings, err
}

const (
	notStaged = " no Git, só no disco: inclua no mesmo commit com git add"
	gone      = " (já saiu do disco; falta preparar a mudança com git add -u)"
)

func preCommit(ctx context.Context, git Git) ([]Finding, error) {
	diff, err := git.Run(ctx, append([]string{"diff", "--cached"}, DiffOptions...)...)
	if err != nil {
		return nil, err
	}
	findings := Secrets(diff)
	index := Tree{Git: git}
	files, err := index.Files(ctx)
	if err != nil {
		return nil, err
	}
	found, err := tree(ctx, index, files)
	if err != nil {
		return findings, err
	}
	// O que o Git vai gravar pode estar atrás do disco. A regra continua valendo; a mensagem diz o que falta.
	for _, f := range found {
		info, err := present(git.Dir, f.Target)
		if err != nil {
			return findings, err
		}
		if f.Rule == "links" && info != nil && !strings.HasPrefix(f.Target, "..") {
			f.Message += notStaged
		} else if f.Rule != "links" && info == nil {
			f.Message += gone
		}
		findings = append(findings, f)
	}
	if !slices.Contains(files, configName) {
		if info, err := present(git.Dir, configName); err != nil {
			return findings, err
		} else if info != nil {
			findings = append(findings, Finding{Rule: "configuração", Path: configName, Message: "está no disco, mas fora do commit; só a regra de segredos valeu"})
		}
	}
	return findings, nil
}

// tree aplica as regras sobre o conteúdo inteiro de uma árvore.
func tree(ctx context.Context, t Tree, files []string) ([]Finding, error) {
	config, err := t.Config(ctx, files)
	if err != nil || config == nil {
		return nil, err
	}
	links, err := config.links(files, withFolders(files), func(names []string) (map[string][]byte, error) { return t.Read(ctx, names) })
	return append(append(config.root(files), config.layout(files)...), links...), err
}

func commitMsg(ctx context.Context, git Git, file string) ([]Finding, error) {
	message, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	// Merge junta commits que já foram conferidos.
	head, err := git.Run(ctx, "rev-parse", "--git-path", "MERGE_HEAD")
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(inside(git.Dir, strings.TrimSuffix(string(head), "\n"))); err == nil {
		return nil, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	index := Tree{Git: git}
	files, err := index.Files(ctx)
	if err != nil {
		return nil, err
	}
	return coverage(ctx, index, files, string(message), "diff", "--cached")
}

// coverage confere os documentos da mesma árvore. show é o comando do Git que mostra a mudança.
func coverage(ctx context.Context, t Tree, files []string, message string, show ...string) ([]Finding, error) {
	config, err := t.Config(ctx, files)
	if err != nil || config == nil || config.Code == nil {
		return nil, err
	}
	with := func(more ...string) []string { return append(slices.Clone(show), append(more, revs(t)...)...) }
	changed, err := t.Paths(ctx, with("--name-only", "--no-renames", "-z")...)
	if err != nil {
		return nil, err
	}
	// Com -M100%, só o arquivo movido sem mudar nada: "R100", o nome antigo e o novo.
	out, err := t.Run(ctx, with("--name-status", "-M100%", "--diff-filter=R", "-z")...)
	if err != nil {
		return nil, err
	}
	moved := map[string]bool{}
	for i, field := range strings.Split(string(out), "\x00") {
		if i%3 != 0 {
			moved[field] = true
		}
	}
	code := config.needsDoc(changed, moved)
	if len(code) == 0 {
		return nil, nil
	}
	docs, err := t.Read(ctx, slices.DeleteFunc(slices.Clone(files), func(name string) bool { return !config.living(name) }))
	if err != nil {
		return nil, err
	}
	return config.coverage(files, changed, code, docs, message), nil
}

func revs(t Tree) []string {
	if t.Rev == "" {
		return nil
	}
	return []string{t.Rev}
}

// prePush lê linhas "<ref local> <id local> <ref remota> <id remoto>"; só zeros quer dizer que a ref não existe.
func prePush(ctx context.Context, git Git, stdin io.Reader) ([]Finding, error) {
	refs, err := io.ReadAll(stdin)
	if err != nil {
		return nil, err
	}
	var findings []Finding
	for line := range strings.Lines(string(refs)) {
		fields := strings.Fields(line)
		if len(fields) != 4 {
			return nil, fmt.Errorf("pre-push: linha inesperada do Git: %q", line)
		}
		local, remote := fields[1], fields[3]
		if strings.Trim(local, "0") == "" {
			continue
		}
		revs := []string{local, "--not", "--remotes"}
		// Sem fetch, o id remoto é desconhecido aqui; nesse caso o Git recusa o push, a não ser forçado.
		if _, err := git.Run(ctx, "cat-file", "-e", remote+"^{commit}"); err == nil {
			revs = append(revs, remote)
		}
		found, err := commits(ctx, git, local, revs...)
		if err != nil {
			return nil, err
		}
		findings = append(findings, found...)
	}
	return findings, nil
}

// commits confere cada commit, porque segredo removido depois continua publicado, e então a última árvore.
func commits(ctx context.Context, git Git, tip string, revs ...string) ([]Finding, error) {
	list, err := git.Run(ctx, append([]string{"rev-list", "--reverse", "--no-merges"}, revs...)...)
	if err != nil {
		return nil, err
	}
	var findings []Finding
	for _, id := range strings.Fields(string(list)) {
		found, err := commit(ctx, Tree{Git: git, Rev: id})
		if err != nil {
			return nil, err
		}
		for _, f := range found {
			f.Message += " (commit " + id[:10] + ")"
			findings = append(findings, f)
		}
	}
	last := Tree{Git: git, Rev: tip}
	files, err := last.Files(ctx)
	if err != nil {
		return findings, err
	}
	found, err := tree(ctx, last, files)
	return append(findings, found...), err
}

func commit(ctx context.Context, t Tree) ([]Finding, error) {
	show := []string{"diff-tree", "--root", "--no-commit-id", "-r"}
	diff, err := t.Run(ctx, append(append(slices.Clone(show), DiffOptions...), "-p", t.Rev)...)
	if err != nil {
		return nil, err
	}
	findings := Secrets(diff)
	files, err := t.Files(ctx)
	if err != nil {
		return findings, err
	}
	message, err := t.Run(ctx, "log", "-1", "--no-show-signature", "--format=%B", t.Rev)
	if err != nil {
		return nil, err
	}
	found, err := coverage(ctx, t, files, string(message), show...)
	return append(findings, found...), err
}
