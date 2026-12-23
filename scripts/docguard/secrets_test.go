package main

import (
	"slices"
	"strings"
	"testing"
)

func paths(findings []Finding, block bool) []string {
	var names []string
	for _, f := range findings {
		if f.Block == block {
			names = append(names, f.Path)
		}
	}
	return names
}

// Credenciais falsas montadas aqui, para nenhum buscador achá-las neste arquivo.
var (
	fakeGoogle  = "AI" + "za" + strings.Repeat("x", 35)
	fakeSK      = "s" + "k-" + strings.Repeat("a", 24)
	fakePrivate = "-----BEGIN RSA " + "PRIVATE KEY-----"
	fakeURL     = "postgres" + "://user:secret@host/db"
)

func fileDiff(name string, lines ...string) string {
	return "diff --git a/" + name + " b/" + name + "\nindex 1..2 100644\n--- a/" + name + "\n+++ b/" + name + "\n@@ -3 +3," +
		string(rune('0'+len(lines))) + " @@ func x()\n-" + fakeSK + "\n+" + strings.Join(lines, "\n+") + "\n"
}

func TestSecretsInAddedLines(t *testing.T) {
	for name, tc := range map[string]struct {
		diff  string
		block []string
		warn  []string
	}{
		"only removed":  {fileDiff("a.go", "clean"), nil, nil},
		"google":        {fileDiff("a b ç.go", "x", fakeGoogle), []string{"a b ç.go"}, nil},
		"sk":            {fileDiff("a.go", fakeSK), []string{"a.go"}, nil},
		"private key":   {fileDiff("a.go", fakePrivate), []string{"a.go"}, nil},
		"database url":  {fileDiff("a.md", fakeURL), nil, []string{"a.md"}},
		"allowed line":  {fileDiff("a.go", fakeSK+" // gitleaks:allow"), nil, nil},
		"lockfile":      {fileDiff("package-lock.json", fakeSK), nil, nil},
		"fake header":   {fileDiff("a.go", "++ b/package-lock.json", fakeSK), []string{"a.go"}, nil},
		"second file":   {fileDiff("a.go", "clean") + fileDiff("b.go", fakeSK), []string{"b.go"}, nil},
		"empty .env":    {"diff --git a/.env b/.env\nnew file mode 100644\nindex 0..1\n", []string{".env"}, nil},
		"example env":   {fileDiff(".env.example", "KEY="), nil, nil},
		"env variant":   {fileDiff("web/.env.local", "KEY="), []string{"web/.env.local"}, nil},
		"service":       {fileDiff("service-account-prod.json", "{}"), []string{"service-account-prod.json"}, nil},
		"renamed":       {"diff --git a/x.txt b/server.pem\nsimilarity index 100%\nrename from x.txt\nrename to server.pem\n", []string{"server.pem"}, nil},
		"removed .env":  {"diff --git a/.env b/.env\ndeleted file mode 100644\nindex 1..0\n--- a/.env\n+++ /dev/null\n@@ -1 +0,0 @@\n-KEY=1\n", nil, nil},
		"quoted name":   {"diff --git \"a/x\\ty.pem\" \"b/x\\ty.pem\"\nnew file mode 100644\n", []string{"x\ty.pem"}, nil},
		"no final line": {fileDiff("a.go", "clean") + "\\ No newline at end of file\n" + fileDiff("b.go", fakeSK), []string{"b.go"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := Secrets([]byte(tc.diff))
			if !slices.Equal(paths(got, true), tc.block) || !slices.Equal(paths(got, false), tc.warn) {
				t.Fatalf("%+v", got)
			}
			for _, f := range got {
				for _, secret := range []string{fakeGoogle, fakeSK, fakePrivate, fakeURL} {
					if strings.Contains(f.Message, secret) {
						t.Fatal("the message shows the secret")
					}
				}
			}
		})
	}
}
