#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
command -v docker >/dev/null || { echo "Install Docker Desktop for Mac and open it first." >&2; exit 1; }
docker compose version >/dev/null
docker info >/dev/null 2>&1 || { echo "Start Docker Desktop and retry." >&2; exit 1; }
host="${DOCKER_HOST:-$(docker context inspect --format '{{.Endpoints.docker.Host}}')}"
case "$host" in unix://*) ;; *) echo "Select a local Docker socket first." >&2; exit 1 ;; esac
export OPS_BIND_IP=127.0.0.1
stack() { docker compose -f docker-compose.yml "$@"; }
if [[ "${1:-}" == stop ]]; then
  stack stop
  exit 0
fi
stack config --quiet
stack up --build -d
for ((i=0; i<90; i++)); do
  if curl -fsS --max-time 3 http://127.0.0.1:8080/healthz >/dev/null 2>&1 &&
     curl -fsS --max-time 3 http://127.0.0.1:3000/ >/dev/null 2>&1 &&
     stack ps --status running --services | grep -qx worker; then
    echo "OPS AGENT http://127.0.0.1:3000"
    if [[ "$(uname -s)" == Darwin ]]; then open http://127.0.0.1:3000; fi
    exit 0
  fi
  sleep 2
done
stack ps
echo "Startup incomplete. Inspect docker compose logs --tail=80" >&2
exit 1
