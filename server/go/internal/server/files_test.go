package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestListFiles(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		".gitignore": "ignorado.txt\n", "ignorado.txt": "", "ação.md": "", "meu doc.md": "",
		"src/a.go": "", "node_modules/x/b.js": "", ".oculta/c": "",
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(when string, want ...string) {
		t.Helper()
		got := listFiles(t.Context(), dir)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, esperava %q", when, got, want)
		}
	}
	check("fora do git", ".gitignore", "ignorado.txt", "ação.md", "meu doc.md", "src/a.go")
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git: %s", out)
	}
	check("no git, com arquivos novos", ".gitignore", "ação.md", "meu doc.md", "src/a.go", "node_modules/x/b.js", ".oculta/c")
}
