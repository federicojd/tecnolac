#!/bin/bash
set -euo pipefail
BASE=$(cd "$(dirname "$0")/../.." && pwd)
cd "$BASE"
export TECNOLAC_ENV=development
unset TECNOLAC_PUBLIC_URL TECNOLAC_PASSWORD
export TZ=America/Argentina/Buenos_Aires
export GOCACHE="${GOCACHE:-$BASE/.build/go-cache}"
mkdir -p "$BASE/.build"
headers=$(curl -sS --max-time 2 -D - -o /dev/null http://127.0.0.1:8092/login 2>/dev/null || true)
if printf '%s' "$headers" | tr -d '\r' | grep -qi '^X-Tecnolac-Environment: development$'; then
  echo 'Desarrollo ya está iniciado. Para recompilar, detenelo con Control+C y volvé a abrir.'
  if [ "${TECNOLAC_NO_BROWSER:-0}" != 1 ]; then open http://127.0.0.1:8092/; fi
  exit 0
fi
if [ -n "$headers" ]; then
  echo 'El puerto 8092 está ocupado por otro proceso; no se modifica ni se detiene.' >&2
  exit 1
fi
python3 gestion/scripts/init-dev.py
dev_version=$(python3 - <<'PYVERSION'
import datetime,uuid
print('dev-'+datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%SZ')+'-'+uuid.uuid4().hex[:8])
PYVERSION
)
(cd gestion && go build -ldflags "-X main.buildVersion=$dev_version" -o "$BASE/.build/tecnolac-dev" .)
"$BASE/.build/tecnolac-dev" -data "$BASE/gestion/data-dev" -port 8092 &
app_pid=$!
trap 'kill "$app_pid" 2>/dev/null || true' EXIT
trap 'exit 130' INT TERM
ready=0
for attempt in {1..60}; do
  if curl -fsS --max-time 2 http://127.0.0.1:8092/login >/dev/null 2>&1; then ready=1; break; fi
  if ! kill -0 "$app_pid" 2>/dev/null; then echo 'No se pudo iniciar desarrollo.' >&2; exit 1; fi
  sleep 0.2
done
if [ "$ready" != 1 ]; then echo 'Desarrollo no respondió a tiempo.' >&2; exit 1; fi
if [ "${TECNOLAC_NO_BROWSER:-0}" != 1 ]; then open http://127.0.0.1:8092/; fi
echo 'DESARROLLO: http://127.0.0.1:8092 — Control+C para detener. Base independiente: gestion/data-dev.'
wait "$app_pid"
