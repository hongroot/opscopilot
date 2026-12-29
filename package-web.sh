#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
git rev-parse --verify HEAD >/dev/null
if [[ -n "$(git status --porcelain --untracked-files=normal)" ]]; then
  echo '请先提交源码变更，打包只使用 HEAD。' >&2
  exit 1
fi
name="opscopilot-$(git rev-parse --short=12 HEAD)"
out="$PWD/releases"
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
git archive HEAD | tar -x -C "$tmp"
(
  cd "$tmp"
  npm ci --no-audit --no-fund
  npm run build
  test -s dist/index.html
  npm test
  tar -czf "$out/$name.tar.gz" dist public examples *.py *.json requirements.txt *.md .env.example
)
cd "$out"
sha256sum "$name.tar.gz" | tee "$name.tar.gz.sha256"
