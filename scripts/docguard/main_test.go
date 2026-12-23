package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const rules = `{"root": ["README.md", "CHANGELOG.md", "docs", "src"], "links": ["*.md", "docs"], "code": ["src"], "layout": {".go": ["src"]}}`

type repository struct {
	*testing.T
	dir string
}

func newRepository(t *testing.T) repository {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "Test")
		t.Setenv("GIT_"+who+"_EMAIL", "test@example.com")
	}
	r := repository{t, t.TempDir()}
	r.git("init", "--quiet", "--initial-branch=main")
	r.put("README.md", "[guide](docs/a%20b%20ç.md)\n")
	r.put("docs/a b ç.md", "text\n")
	r.put(configName, rules)
	r.git("add", "--", ".")
	r.git("commit", "--quiet", "-m", "base")
	return r
}

func (r repository) git(args ...string) string {
	r.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r repository) put(name, body string) {
	r.Helper()
	file := filepath.Join(r.dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		r.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), 0600); err != nil {
		r.Fatal(err)
	}
}

func (r repository) guard(stdin string, args ...string) (int, string) {
	var out bytes.Buffer
	code := run(r.Context(), r.dir, args, strings.NewReader(stdin), &out)
	return code, out.String()
}

func (r repository) expect(code int, text, stdin string, args ...string) {
	r.Helper()
	got, out := r.guard(stdin, args...)
	if got != code || !strings.Contains(out, text) {
		r.Fatalf("exit %d, want %d with %q:\n%s", got, code, text, out)
	}
}

func (r repository) message(text string) string {
	r.Helper()
	r.put(".git/COMMIT_EDITMSG", text)
	return ".git/COMMIT_EDITMSG"
}

func (r repository) commit(message string) string {
	r.Helper()
	r.git("add", "--", ".")
	r.git("commit", "--quiet", "-m", message)
	return r.git("rev-parse", "HEAD")
}

// both confere os mesmos commits como a CI e como um push para um branch que já existe.
func (r repository) both(code int, text, base string) {
	r.Helper()
	head := r.git("rev-parse", "HEAD")
	r.expect(code, text, "", "range", base+"..HEAD")
	r.expect(code, text, "refs/heads/main "+head+" refs/heads/main "+base+"\n", "pre-push")
}

const zero = "0000000000000000000000000000000000000000"

// pushed cria um remoto que já tem o commit base.
func pushed(t *testing.T) (repository, string) {
	r := newRepository(t)
	r.git("init", "--quiet", "--bare", ".git/remote")
	r.git("remote", "add", "origin", ".git/remote")
	r.git("push", "--quiet", "origin", "main")
	return r, r.git("rev-parse", "origin/main")
}

func (r repository) remove(name string) {
	r.Helper()
	if err := os.RemoveAll(filepath.Join(r.dir, name)); err != nil {
		r.Fatal(err)
	}
}

func TestPreCommitReadsTheIndex(t *testing.T) {
	r := newRepository(t)
	r.expect(0, "", "", "pre-commit")
	r.put("docs/a b ç.md", "[x](gone.md)") // de outra sessão, só no disco
	r.expect(0, "", "", "pre-commit")
	r.git("add", "--", "docs/a b ç.md")
	r.expect(1, `"gone.md" não existe`, "", "pre-commit")
	r.git("restore", "--staged", "--", ".")
	r.put("notes.md", "x")
	r.git("add", "--", "notes.md")
	r.expect(1, "(raiz) notes.md", "", "pre-commit")
	r.git("restore", "--staged", "--", ".")
	r.put("docs/a.go", "package a\n")
	r.git("add", "--", "docs/a.go")
	r.expect(1, "(lugar) docs/a.go", "", "pre-commit")
}

// O caso que mordeu no Ciel: pastas já movidas no disco e nada preparado no Git.
func TestMovedOnDiskOnly(t *testing.T) {
	r := newRepository(t)
	r.put("src/a.go", "package a\n")
	r.commit("a")
	r.git("mv", "src", "go")
	r.git("reset", "--quiet")
	r.put(configName, strings.ReplaceAll(rules, `"src"`, `"go"`))
	// A regra nova ainda não vai no commit, então não acusa o desenho antigo.
	r.expect(0, "", "", "pre-commit")
	r.expect(0, "", "", "check")
	r.git("add", "--", configName)
	r.expect(1, "git add -u", "", "pre-commit")
	r.git("add", "--all")
	r.expect(0, "", "", "pre-commit")
	r.expect(0, "", "", "commit-msg", r.message("refactor: go\n"))
	// Movido e alterado conta como mudança.
	r.put("go/a.go", "package a\n\nconst A = 1\n")
	r.git("add", "--all")
	r.expect(1, "CHANGELOG.md", "", "commit-msg", r.message("refactor: go\n"))
}

func TestLinkToAFileOutsideGit(t *testing.T) {
	r := newRepository(t)
	r.put("docs/a b ç.md", "[novo](novo.txt) [pasta](mais/)")
	r.put("docs/novo.txt", "x")
	r.put("docs/mais/a.txt", "x")
	r.expect(0, "inclua no mesmo commit", "", "check")
	r.git("add", "--", "docs/a b ç.md")
	r.expect(1, "inclua no mesmo commit", "", "pre-commit")
	r.git("add", "--", "docs")
	r.expect(0, "", "", "pre-commit")
	if _, out := r.guard("", "check"); out != "" {
		t.Fatal(out)
	}
	r.put(".git/info/exclude", "docs/novo.txt\n")
	r.git("rm", "--quiet", "--cached", "docs/novo.txt")
	r.expect(1, "novo.txt", "", "check") // ignorado: não existe para quem clona
}

func TestCheckReadsTheDisk(t *testing.T) {
	r := newRepository(t)
	r.put("notes.md", "[x](gone.md)")
	r.put("tools/a.go", "package a\n")
	r.git("init", "--quiet", "outro")
	r.put("outro/a.txt", "x")
	code, out := r.guard("", "check")
	if code != 1 || !strings.Contains(out, "aviso (raiz) notes.md") || !strings.Contains(out, "aviso (raiz) tools") ||
		!strings.Contains(out, "aviso (lugar) tools/a.go") || !strings.Contains(out, `BLOQUEADO (links) notes.md`) {
		t.Fatalf("%d\n%s", code, out)
	}
	r.remove("notes.md")
	r.expect(0, "aviso (raiz) tools", "", "check")
	r.remove("docs/a b ç.md")
	r.expect(1, "BLOQUEADO (links) README.md", "", "check")
	r.remove("docs")
	r.put("docs", "era uma pasta")
	r.expect(1, "BLOQUEADO (links) README.md", "", "check")
	r.put(configName, "{")
	r.expect(1, configName, "", "check")
}

func TestWithoutConfigOnlySecrets(t *testing.T) {
	r := newRepository(t)
	r.git("rm", "--quiet", configName)
	r.put("notes.md", "[x](gone.md)")
	r.put("src/a.go", "package a\n")
	r.git("add", "--all")
	if code, out := r.guard("", "pre-commit"); code != 0 || out != "" {
		t.Fatalf("%d\n%s", code, out)
	}
	r.expect(0, "", "", "commit-msg", r.message("feat: a\n"))
	r.expect(0, "não existe", "", "check")
	r.put(configName, rules)
	r.expect(0, "fora do commit", "", "pre-commit")
	r.put("notes.md", "s"+"k-"+strings.Repeat("a", 30)+"\n")
	r.git("add", "--", "notes.md")
	r.expect(1, "segredos", "", "pre-commit")
}

func TestPreCommitFindsStagedSecrets(t *testing.T) {
	r := newRepository(t)
	// A configuração local do diff não pode mudar o que o guard lê.
	r.git("config", "diff.noprefix", "true")
	r.git("config", "color.ui", "always")
	r.put("docs/a b ç.md", "s"+"k-"+strings.Repeat("a", 30)+"\n")
	r.expect(0, "", "", "pre-commit")
	r.git("add", "--", ".")
	r.expect(1, "docs/a b ç.md", "", "pre-commit")
	// Configuração quebrada também bloqueia e não esconde o segredo.
	r.put(configName, "{")
	r.git("add", "--", ".")
	r.expect(1, "segredos", "", "pre-commit")
	r.expect(1, configName, "", "pre-commit")
}

func TestFailuresBlock(t *testing.T) {
	r := newRepository(t)
	r.expect(1, "uso:", "", "unknown")
	r.expect(1, "uso:", "")
	outside := repository{t, t.TempDir()}
	outside.expect(1, "git", "", "pre-commit")
	t.Setenv("PATH", t.TempDir())
	r.expect(1, "git", "", "pre-commit")
}

func TestCommitMsgAsksForTheDocument(t *testing.T) {
	r := newRepository(t)
	r.put("src/x/gate.go", "package x\n")
	r.put("docs/gate.md", "[gate](../src/x/gate.go)\n")
	r.commit("gate")

	r.put("src/x/gate.go", "package x\n\nconst A = 1\n")
	r.git("add", "--", "src")
	plain := r.message("fix: gate\n")
	r.expect(1, "docs/gate.md", "", "commit-msg", plain)
	r.expect(0, "", "", "commit-msg", r.message("fix: gate\n\nDocs-Impact: none - constante interna sem uso\n"))
	// O documento só conta se estiver no commit.
	r.put("docs/gate.md", "[gate](../src/x/gate.go) with A\n")
	r.expect(1, "docs/gate.md", "", "commit-msg", r.message("fix: gate\n"))
	r.git("add", "--", "docs")
	r.expect(0, "", "", "commit-msg", plain)
	r.commit("gate A")

	r.git("rm", "--quiet", "--", "src/x/gate.go")
	r.expect(1, "src/x", "", "commit-msg", plain)
	r.git("reset", "--quiet", "--hard")
	// Só mover não pede documento, mas o link que ficou para trás bloqueia.
	r.git("mv", "src/x/gate.go", "src/x/door.go")
	r.expect(0, "", "", "commit-msg", plain)
	r.expect(1, "docs/gate.md", "", "pre-commit")

	r.put("src/x/door.go", "package y\n")
	r.git("add", "--", "src")
	r.expect(1, "docs/gate.md", "", "commit-msg", plain)
	r.put(".git/MERGE_HEAD", r.git("rev-parse", "HEAD")+"\n")
	r.expect(0, "", "", "commit-msg", plain)
	r.remove(".git/MERGE_HEAD")
	r.expect(1, "missing", "", "commit-msg", "missing")
}

func TestRangeChecksEachCommit(t *testing.T) {
	r, base := pushed(t)
	r.put("src/x/a.go", "package x\n")
	bad := r.commit("feat: a")
	r.put("CHANGELOG.md", "a\n")
	r.commit("docs: a")
	// O documento precisa estar no commit que muda o código.
	r.both(1, bad[:10], base)
}

func TestRangeUsesTheRulesOfEachCommit(t *testing.T) {
	r, base := pushed(t)
	r.put("src/x/a.go", "package x\n")
	r.put("CHANGELOG.md", "a\n")
	r.commit("feat: a sem documento, então basta o changelog")
	r.put("docs/a b ç.md", "[a](../src/x/a.go)\n")
	r.commit("docs: a")
	r.put("src/x/a.go", "package x\n\nconst A = 1\n")
	r.commit("feat: b\n\nDocs-Impact: none - constante interna sem uso")
	r.git("mv", "src/x/a.go", "src/x/b.go")
	r.put("docs/a b ç.md", "[a](../src/x/b.go)\n")
	r.commit("refactor: b")
	r.both(0, "", base)
	r.git("mv", "src", "lib")
	r.put("docs/a b ç.md", "text\n")
	r.put(configName, strings.ReplaceAll(rules, `"src"`, `"lib"`))
	r.commit("refactor: lib")
	r.both(0, "", base)
}

func TestRangeFindsARemovedSecret(t *testing.T) {
	r, base := pushed(t)
	r.put("docs/a b ç.md", "s"+"k-"+strings.Repeat("a", 30)+"\n")
	leak := r.commit("docs: leak")
	r.put("docs/a b ç.md", "text\n")
	r.commit("docs: remove")
	r.both(1, leak[:10], base)
}

func TestRangeChecksTheLastTree(t *testing.T) {
	r, base := pushed(t)
	r.put("docs/a b ç.md", "[x](gone.md)\n")
	r.commit("docs: broken")
	r.both(1, "gone.md", base)
	r.put("docs/a b ç.md", "text\n")
	r.commit("docs: fixed")
	r.both(0, "", base)
}

func TestPrePushRefs(t *testing.T) {
	r, base := pushed(t)
	r.put("src/x/a.go", "package x\n")
	bad := r.commit("feat: a")
	r.expect(1, bad[:10], "refs/heads/new "+bad+" refs/heads/new "+zero+"\n", "pre-push")
	// O remoto pode ter commits que ninguém buscou.
	r.expect(1, bad[:10], "refs/heads/main "+bad+" refs/heads/main "+strings.Repeat("1", 40)+"\n", "pre-push")
	r.expect(0, "", "(delete) "+zero+" refs/heads/old "+base+"\n", "pre-push")
	r.expect(0, "", "", "pre-push")
	r.expect(1, "pre-push", "garbage\n", "pre-push")
	r.expect(1, "uso:", "", "range", "HEAD")
	r.expect(1, "git", "", "range", "missing..HEAD")
	// O que um remoto já tem foi conferido antes.
	r.git("push", "--quiet", "origin", "HEAD:refs/heads/other")
	r.expect(0, "", "refs/heads/main "+bad+" refs/heads/main "+base+"\n", "pre-push")
}
