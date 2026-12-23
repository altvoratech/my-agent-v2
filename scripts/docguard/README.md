# docguard

Confere documentação e segredos em qualquer repositório Git. As regras ficam em `.docguard.json`, na raiz de cada
projeto; o programa é o mesmo. Só precisa do Git, e do Go para compilar.

Nasceu do `ciel-docguard` (Ciel, commit `f4dbe2a25a`). Por que é uma versão à parte: [ADR 0006](../../docs/adr/0006-docguard-portatil.md).

## Usar em outro projeto

```sh
go -C scripts/docguard build -o ~/.local/bin/docguard .   # uma vez, na raiz deste repositório
```

No outro projeto, crie o `.docguard.json` e chame nos hooks:

| Hook | Comando |
|---|---|
| `pre-commit` | `docguard pre-commit` |
| `commit-msg` | `docguard commit-msg "$1"` |
| `pre-push` | `docguard pre-push`, com a entrada que o Git manda |
| CI | `docguard range <base>..<commit>` |
| à mão | `docguard check` |

`check` lê o disco. Os outros leem **o que o Git vai gravar**, inclusive o `.docguard.json`. Se o disco está na frente,
a mensagem diz o que falta incluir com `git add`.

## Regras

```json
{
  "root": ["README.md", "CHANGELOG.md", ".docguard.json", "docs", "src"],
  "links": ["*.md", "docs"],
  "code": ["src", "packages/*/src"],
  "ignore": ["src/gerado.ts"],
  "docs": ["README.md", "docs"],
  "history": ["docs/adr"],
  "layout": { ".go": ["src"] }
}
```

| Campo | O que faz |
|---|---|
| `root` | só estes nomes podem estar na raiz |
| `links` | onde os links locais dos `.md` são conferidos |
| `code` | o que exige documento no mesmo commit; `ignore` abre exceções |
| `docs` | documentos que valem para `code`; sem o campo, todos os `.md` |
| `history` | registro do passado: não conta como documento |
| `layout` | pastas permitidas para cada extensão |

Campo ausente desliga a regra. Cada caminho vale para o arquivo ou para tudo dentro da pasta; `*` vale dentro de um nome.
Campo com nome errado é erro, para uma regra não ser desligada sem ninguém notar.

**Segredos** não dependem do arquivo: nome sensível (`.env`, `*.pem`), chave privada, `AIza…` e `sk-…` bloqueiam; URL de
banco com senha só avisa. O valor nunca é mostrado. `gitleaks:allow` na linha libera um exemplo.

**Documento junto com o código:** serve o documento que tem link para o arquivo, para um vizinho ou para a pasta. Sem
nenhum, serve o `README.md` ou o `CHANGELOG.md` mais próximo, ou o `CHANGELOG.md` da raiz. Teste e arquivo só movido não
pedem nada. Se nada muda para quem lê, escreva na mensagem do commit:

```text
Docs-Impact: none - refatoração sem efeito externo
```

O guard confirma que o documento mudou, não que o texto está certo.
