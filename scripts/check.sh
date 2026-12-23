#!/usr/bin/env bash
# Tudo o que decide se o repositório "está verde". Os hooks e a CI só chamam este arquivo.
#
#   check.sh commit          rápido, sobre o que vai no commit (pre-commit)
#   check.sh go [módulo]     gofmt, vet, staticcheck, go mod tidy, testes com -race e build
#   check.sh ts              tipos, Vitest, a web e testes de scripts/
#   check.sh commit-msg <arq> documento junto com o código (commit-msg)
#   check.sh security        govulncheck, npm audit, segredos e docguard em $CHECK_BASE..HEAD
#   check.sh push            os três acima ao mesmo tempo (pre-push, npm run check)
#   check.sh tools [nome]    só instala as ferramentas
#
# Nunca altera arquivo nem o índice. Em "commit", segredos e gofmt olham o índice;
# vet, testes e tipos olham a pasta de trabalho, inclusive o que ficou fora do commit.
set -uo pipefail

ROOT=$(git rev-parse --show-toplevel) && cd "$ROOT" || exit 1
TOOLS=${CHECK_TOOLS:-$ROOT/.tools}
declare -A TOOL=(
  [staticcheck]=honnef.co/go/tools/cmd/staticcheck@v0.8.2
  [govulncheck]=golang.org/x/vuln/cmd/govulncheck@v1.11.0
  [gitleaks]=github.com/zricethezav/gitleaks/v8@v8.30.1
)
failed=0

fail() { printf '✗ %s\n' "$1" >&2; [[ -z ${2-} ]] || printf '%s\n' "$2" >&2; failed=1; }

# run <pasta> <comando...>: calado se passar; se falhar, a saída e como repetir.
run() {
  local dir=$1 out; shift
  out=$(cd "$dir" && "$@" 2>&1) || fail "(cd $dir && ${*@Q})" "$out"
}

bin() { printf '%s/%s-%s/%s' "$TOOLS" "$1" "${TOOL[$1]##*@}" "$1"; }

# Instala fora do lugar e move pronto: outro processo nunca vê o binário pela metade.
# Não usa "go run pacote@versão", que consulta a rede toda vez e falha sem internet.
install() {
  local path dir tmp; path=$(bin "$1"); dir=${path%/*}
  [[ -x $path ]] && return
  mkdir -p "$TOOLS" && tmp=$(mktemp -d "$TOOLS/tmp.XXXXXX") || return 1
  if (cd "$tmp" && GOFLAGS= GOBIN=$tmp go install "${TOOL[$1]}") >"$tmp/log" 2>&1; then
    mkdir -p "$dir" && mv -f "$tmp/$1" "$path"
  else
    cat "$tmp/log" >&2; false
  fi
  local rc=$?; rm -rf "$tmp"; return $rc
}

need() { install "$1" || { fail "instalar $1"; return 1; }; }

# Módulos vêm do Git: módulo novo ou renomeado entra sem mexer aqui.
modules() { mapfile -d '' -t MODS < <(git ls-files -z -- go.mod '*/go.mod'); MODS=("${MODS[@]/%go.mod/}"); MODS=("${MODS[@]/#/./}"); }

# Num hook o Git exporta GIT_DIR e GIT_INDEX_FILE. Um teste que chame git mexeria no índice da pessoa.
leave_git() { unset $(git rev-parse --local-env-vars); }

types() {
  [[ ! -f pi-sdk/package.json || -d pi-sdk/node_modules ]] || { fail "faltam os tipos do pi: npm ci --prefix pi-sdk"; return; }
  run . npm run --silent typecheck
}

web() {
  [[ -f web/package.json ]] || return 0
  [[ -d web/node_modules ]] || { fail "faltam os pacotes da web: npm ci --prefix web"; return; }
  run web npm run --silent check
  run web npm run --silent verify
}

# Segredos, links, raiz e documento junto com o código: as regras estão em .docguard.json.
docguard() {
  [[ -f scripts/docguard/main.go ]] || return 0
  go -C scripts/docguard run . "$@" || failed=1
}

check_commit() {
  local files touched f m bad='' out has_go=1 ts='' mjs=()
  mapfile -d '' -t touched < <(git diff --cached --name-only --no-renames -z)
  mapfile -d '' -t files < <(git diff --cached --name-only --no-renames --diff-filter=d -z)
  modules
  command -v go >/dev/null && command -v gofmt >/dev/null || { has_go=''; echo "aviso: Go não encontrado; o que depende dele foi pulado" >&2; }

  if [[ -x $(bin gitleaks) ]] || { [[ $has_go ]] && install gitleaks 2>/dev/null; }; then
    run . "$(bin gitleaks)" git --pre-commit --staged --redact --verbose --no-banner --no-color --log-level error
  else
    echo "aviso: gitleaks não instalado; a busca de segredos ficou para o push" >&2
  fi

  [[ -z $has_go ]] || docguard pre-commit
  for f in "${files[@]}"; do
    case $f in
      *.go) [[ -z $has_go ]] || { out=$(git show ":$f" | gofmt -l 2>&1) && [[ -z $out ]]; } || bad+="  $f"$'\n' ;;
      *.mjs) [[ -f $f ]] && mjs+=("$f") ;;
    esac
  done
  [[ -z $bad ]] || fail "gofmt: formate e adicione de novo" "${bad%$'\n'}"
  leave_git

  for f in "${mjs[@]}"; do run . node --check "./$f"; done
  for m in "${MODS[@]}"; do
    [[ $has_go ]] || break
    for f in "${touched[@]}"; do
      [[ ./$f == "$m"* && $f != *.md ]] || continue
      run "$m" go vet ./...
      run "$m" go test ./...
      break
    done
  done
  for f in "${touched[@]}"; do [[ $f =~ \.tsx?$|(^|/)(package(-lock)?|tsconfig[^/]*)\.json$ ]] && ts=1; done
  [[ -z $ts ]] || { types; run . npm test --silent; }
  for f in "${touched[@]}"; do [[ $f != web/* || $f == *.md ]] || { web; break; }; done
}

check_go() {
  local m out go_files
  if [[ -n ${1-} ]]; then MODS=("${1%/}/"); else modules; fi
  need staticcheck || return
  for m in "${MODS[@]}"; do
    mapfile -d '' -t go_files < <(git ls-files -z -- "$m*.go")
    out=$(gofmt -l "${go_files[@]}" 2>&1 </dev/null) && [[ -z $out ]] || fail "gofmt" "$out"
    run "$m" go vet ./...
    run "$m" "$(bin staticcheck)" ./...
    run "$m" go mod tidy -diff
    run "$m" go build -o /dev/null ./...
    run "$m" go test -race ./...
  done
}

check_ts() {
  types
  web
  run . npm test --silent
  run . node --test scripts/*.test.mjs
}

check_security() {
  local m base=${CHECK_BASE:-origin/main} range=HEAD
  # Base ausente (clone raso, branch novo): verifica o histórico inteiro.
  git rev-parse --quiet --verify "$base^{commit}" >/dev/null && range="$base..HEAD"
  need gitleaks && run . "$(bin gitleaks)" git --log-opts="$range" --redact --verbose --no-banner --no-color --log-level error
  [[ $range == HEAD ]] || docguard range "$range"
  run . node scripts/npm-audit.mjs
  [[ ! -f web/package.json ]] || run web node ../scripts/npm-audit.mjs
  modules
  need govulncheck && for m in "${MODS[@]}"; do run "$m" "$(bin govulncheck)" ./...; done
}

check_push() {
  local part
  for part in "${!TOOL[@]}"; do need "$part"; done
  ((failed)) && return
  local pids=()
  for part in go ts security; do bash scripts/check.sh "$part" & pids+=($!); done
  for part in "${pids[@]}"; do wait "$part" || failed=1; done
}

case ${1-} in
  commit) check_commit ;;
  commit-msg) if command -v go >/dev/null; then docguard commit-msg "$(realpath -- "${2-}")"; fi ;;
  go) leave_git; check_go "${2-}" ;;
  ts) leave_git; check_ts ;;
  security) leave_git; check_security ;;
  push) leave_git; check_push ;;
  tools) for t in ${2:-"${!TOOL[@]}"}; do need "$t"; done ;;
  *) sed -n '4,10s/^# *//p' "$0" >&2; exit 2 ;;
esac
exit $failed
