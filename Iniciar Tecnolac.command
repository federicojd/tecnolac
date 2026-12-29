#!/bin/zsh
cd "${0:A:h}"
if /usr/bin/curl -fsS http://127.0.0.1:8090/ >/dev/null 2>&1; then
  /usr/bin/open http://127.0.0.1:8090/
  exit 0
fi
if [[ ! -x ./tecnolac ]]; then
  echo 'Compilando Tecnolac...'
  (cd app && GOCACHE=/private/tmp/tecnolac-go-cache go build -o ../tecnolac .) || exit 1
fi
./tecnolac &
server_pid=$!
trap 'kill "$server_pid" 2>/dev/null' EXIT INT TERM
for attempt in {1..30}; do
  if /usr/bin/curl -fsS http://127.0.0.1:8090/ >/dev/null 2>&1; then
    /usr/bin/open http://127.0.0.1:8090/
    break
  fi
  sleep 0.2
done
echo 'Tecnolac está funcionando. Para detenerlo, presioná Control+C o cerrá esta ventana.'
wait "$server_pid"
