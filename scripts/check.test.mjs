// Prova os hooks com commits de verdade, em repositórios temporários e sem rede.
// Rodar: node --test scripts/check.test.mjs
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, dirname, join } from "node:path";
import { after, before, test } from "node:test";

const ROOT = join(import.meta.dirname, "..");
const TOOLS = process.env.CHECK_TOOLS ?? join(ROOT, ".tools");
const base = mkdtempSync(join(tmpdir(), "check-test-"));
after(() => rmSync(base, { recursive: true, force: true }));

// Só o que interessa: um GIT_DIR herdado faria os testes mexerem no repositório de verdade.
const clean = Object.fromEntries(Object.entries(process.env).filter(([k]) => !k.startsWith("GIT_")));
const env = {
  ...clean, CHECK_TOOLS: TOOLS, GOPROXY: "off", GIT_CONFIG_GLOBAL: "/dev/null", GIT_CONFIG_NOSYSTEM: "1",
  GIT_AUTHOR_NAME: "t", GIT_AUTHOR_EMAIL: "t@example.com", GIT_COMMITTER_NAME: "t", GIT_COMMITTER_EMAIL: "t@example.com",
};

const GOOD = "package m\n\nfunc F() int { return 1 }\n", BAD = "package m\n\nfunc F()   int { return 1 }\n";

before(() => { // a primeira vez baixa o gitleaks; depois disso nada usa a rede
  const r = spawnSync("bash", [join(ROOT, "scripts/check.sh"), "tools", "gitleaks"], { cwd: ROOT, env: { ...clean, CHECK_TOOLS: TOOLS }, encoding: "utf8" });
  assert.equal(r.status, 0, r.stdout + r.stderr);
});

function repo() {
  const dir = mkdtempSync(join(base, "r-"));
  const run = (cmd, args, more = {}) => {
    const r = spawnSync(cmd, args, { cwd: dir, env: { ...env, ...more.env }, input: more.input, encoding: "utf8" });
    return { code: r.status, out: r.stdout + r.stderr };
  };
  const git = (...args) => { const r = run("git", args); assert.equal(r.code, 0, `git ${args.join(" ")}\n${r.out}`); return r.out; };
  const write = (name, text) => { mkdirSync(dirname(join(dir, name)), { recursive: true }); writeFileSync(join(dir, name), text); };
  git("init", "-q");
  cpSync(join(ROOT, "scripts/check.sh"), join(dir, "scripts/check.sh"));
  cpSync(join(ROOT, ".githooks"), join(dir, ".githooks"), { recursive: true });
  write("m/go.mod", "module m\n\ngo 1.27\n");
  write("m/a.go", GOOD);
  git("add", ".");
  git("commit", "-q", "-m", "base");
  git("config", "core.hooksPath", ".githooks");
  return { dir, run, git, write, commit: (more) => run("git", ["commit", "-q", "-m", "x"], more), read: (n) => readFileSync(join(dir, n), "utf8") };
}

test("formatted on disk, not in the index", () => {
  const r = repo();
  r.write("m/a.go", BAD); r.git("add", "m/a.go"); r.write("m/a.go", GOOD);
  const c = r.commit();
  assert.notEqual(c.code, 0);
  assert.match(c.out, /m\/a\.go/);
  assert.equal(r.read("m/a.go"), GOOD);
  assert.equal(r.git("show", ":m/a.go"), BAD);
});

test("formatted in the index, not on disk", () => {
  const r = repo(), next = GOOD.replace("1", "2");
  r.write("m/a.go", next); r.git("add", "m/a.go"); r.write("m/a.go", BAD);
  const c = r.commit();
  assert.equal(c.code, 0, c.out);
  assert.equal(c.out, "", "o que passa não imprime nada");
  assert.equal(r.read("m/a.go"), BAD);
  assert.equal(r.git("show", "HEAD:m/a.go"), next);
});

test("a test that runs git keeps the index", () => {
  const r = repo();
  r.write("m/a_test.go", `package m

import (
	"os"
	"os/exec"
	"testing"
)

func TestGit(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/intruso", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "intruso"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s", out)
		}
	}
	if _, err := os.Stat(dir + "/.git/index"); err != nil {
		t.Fatal(err)
	}
}
`);
  r.write("m/fora.txt", "não escolhido\n");
  r.git("add", "m/a_test.go");
  // "commit <arquivo>" usa um índice temporário, que o Git entrega ao hook em GIT_INDEX_FILE.
  const c = r.run("git", ["commit", "-q", "-m", "x", "--", "m/a_test.go"]);
  assert.equal(c.code, 0, c.out);
  assert.equal(r.git("show", "--name-only", "--format=").trim(), "m/a_test.go");
  assert.equal(r.git("status", "--short").trim(), "?? m/fora.txt");
});

test("docs only, without Go", () => {
  const r = repo(), bin = mkdtempSync(join(base, "bin-"));
  for (const dir of process.env.PATH.split(delimiter)) {
    if (!existsSync(dir)) continue;
    for (const name of readdirSync(dir)) if (name !== "go" && name !== "gofmt" && !existsSync(join(bin, name))) try { symlinkSync(join(dir, name), join(bin, name)); } catch { /* link quebrado de mesmo nome */ }
  }
  r.write("LEIA.md", "oi\n"); r.git("add", "LEIA.md");
  const c = r.commit({ env: { PATH: bin } });
  assert.equal(c.code, 0, c.out);
  assert.match(c.out, /Go não encontrado/);
});

test("odd names and deletions", () => {
  const r = repo();
  r.write("m/minha ação.go", "package m\n"); r.git("add", ".");
  let c = r.commit();
  assert.equal(c.code, 0, c.out);
  r.git("rm", "-q", "m/minha ação.go");
  c = r.commit();
  assert.equal(c.code, 0, c.out);
  r.write("m/minha ação.go", "package   m\n"); r.git("add", ".");
  c = r.commit();
  assert.notEqual(c.code, 0);
  assert.match(c.out, /minha ação\.go/);
});

test("failing test", () => {
  const r = repo();
  r.write("m/a_test.go", 'package m\n\nimport "testing"\n\nfunc TestF(t *testing.T) { t.Fatal("motivo da falha") }\n'); r.git("add", ".");
  const c = r.commit();
  assert.notEqual(c.code, 0);
  assert.match(c.out, /motivo da falha/);
});

test("secret", () => {
  const r = repo();
  const key = "ghp_" + "x7Kq2mVb9RtLw4ZnPc8sYd3HfGj6TaUe1Xo5"; // montada aqui, para este arquivo passar na busca
  r.write("nota.txt", `token = "${key}"\n`); r.git("add", ".");
  const c = r.commit();
  assert.notEqual(c.code, 0);
  assert.match(c.out, /nota\.txt/);
  assert.ok(!c.out.includes(key), "o valor apareceu na saída");
});

test("types without the pi installed", () => {
  const r = repo();
  r.write("pi-sdk/package.json", "{}\n"); r.write("a.ts", "export {};\n"); r.git("add", ".");
  const c = r.commit();
  assert.notEqual(c.code, 0);
  assert.match(c.out, /npm ci --prefix pi-sdk/);
  assert.doesNotMatch(c.out, /typecheck/, "sem o pi, os erros de tipo só confundem");
});

test("web without its packages", () => {
  const r = repo();
  r.write("web/package.json", "{}\n"); r.write("web/a.css", "a{}\n"); r.git("add", ".");
  const c = r.commit();
  assert.notEqual(c.code, 0);
  assert.match(c.out, /npm ci --prefix web/);
});

test("docguard in the hooks", () => {
  const r = repo();
  for (const f of readdirSync(join(ROOT, "scripts/docguard")).filter((n) => n === "go.mod" || (n.endsWith(".go") && !n.endsWith("_test.go")))) cpSync(join(ROOT, "scripts/docguard", f), join(r.dir, "scripts/docguard", f));
  r.write(".docguard.json", '{"links": ["*.md"], "code": ["m"]}'); r.write("README.md", "[x](gone.md)\n"); r.git("add", ".");
  const link = r.commit();
  assert.notEqual(link.code, 0);
  assert.match(link.out, /BLOQUEADO \(links\) README\.md/);
  r.write("README.md", "ok\n"); r.write("CHANGELOG.md", "x\n"); r.git("add", ".");
  assert.equal(r.commit().code, 0);
  r.write("m/a.go", GOOD.replace("1", "2")); r.git("add", ".");
  const doc = r.commit();
  assert.notEqual(doc.code, 0);
  assert.match(doc.out, /BLOQUEADO \(documento\) m: .*CHANGELOG\.md/);
  assert.equal(r.run("git", ["commit", "-q", "-m", "x", "-m", "Docs-Impact: none - valor interno sem efeito"]).code, 0);
});

test("push that deletes a branch", () => {
  const r = repo(), zero = "0".repeat(40);
  r.write("scripts/check.sh", "echo rodou; exit 1\n");
  const push = (line) => r.run("sh", [".githooks/pre-push"], { input: line });
  assert.deepEqual(push(`(delete) ${zero} refs/heads/x ${zero}\n`), { code: 0, out: "" });
  assert.deepEqual(push(`refs/heads/x ${zero} refs/heads/x ${zero}\n`), { code: 1, out: "rodou\n" });
});
