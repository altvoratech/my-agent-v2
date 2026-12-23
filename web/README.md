# Web

A tela web do Ciel, copiada de `~/projetos/ciel/web` (commit `f4dbe2a25a`). O [servidor](../server/README.md) entrega a
página e a [API](contract/routes.md) na mesma origem.

```sh
npm ci --prefix web --ignore-scripts
npm --prefix web run build
node testes/ts/prova.mjs tela 4819   # abre com modelo falso
```

Abra a URL `http://127.0.0.1:…` impressa. Trocar por `localhost` pode dar `403 origem inválida`.

Testes: `npm run check` (tipos) e `npm run verify` (componentes e replay das 17 capturas de `contract/fixtures`).
O `smoke.mjs` do Ciel ficou de fora, porque testa os binários dele; aqui quem faz isso é o
[`prova.mjs`](../testes/ts/prova.mjs).

Falta responder às perguntas do modelo ([TODO](../TODO.md)).
