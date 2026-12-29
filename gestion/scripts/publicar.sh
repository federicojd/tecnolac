#!/bin/bash
set -euo pipefail
BASE=$(cd "$(dirname "$0")/../.." && pwd)
cd "$BASE"
mode=${1:-publish}
if [ "$mode" != publish ] && [ "$mode" != --preparar ]; then echo 'Uso: publicar.sh [--preparar]' >&2; exit 2; fi
export GOCACHE="${GOCACHE:-$BASE/.build/go-cache}"
mkdir -p "$BASE/.build/releases"
# Prevent inherited development settings from affecting test expectations.
unset TECNOLAC_ENV TECNOLAC_PUBLIC_URL TECNOLAC_PASSWORD
version=$(python3 - <<'PY'
import datetime,uuid
print(datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%SZ')+'-'+uuid.uuid4().hex[:8])
PY
)
bundle="$BASE/.build/releases/$version"
mkdir -m 700 "$bundle"
echo 'Verificando pruebas y compilando para Linux...'
(cd gestion && go test ./... && go vet ./... && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-X main.buildVersion=$version" -o "$bundle/tecnolac-gestion" .)
cp gestion/deploy/backup.sh "$bundle/backup.sh"
python3 - "$bundle" "$version" <<'PY'
import hashlib,json,pathlib,sys,tarfile
p=pathlib.Path(sys.argv[1])
files=['tecnolac-gestion','backup.sh']
meta={'version':sys.argv[2],'storage_version':1,'sha256':{f:hashlib.sha256((p/f).read_bytes()).hexdigest() for f in files}}
(p/'release.json').write_text(json.dumps(meta,indent=2)+'\n')
# Explicit allow-list: neither data-dev, data, PDFs nor local configuration.
with tarfile.open(p/'release.tar.gz','w:gz') as archive:
    for f in files+['release.json']:archive.add(p/f,arcname=f,recursive=False)
PY
if [ "$mode" = --preparar ]; then echo "Paquete preparado sin publicar: $bundle/release.tar.gz"; exit 0; fi
# Fixed production target; development never supplies a database destination.
ssh_options=(-o BatchMode=yes -o ConnectTimeout=15)
remote=deploy@192.241.151.162
stage=$(ssh "${ssh_options[@]}" "$remote" 'mktemp -d /tmp/tecnolac-publish.XXXXXX')
[[ "$stage" =~ ^/tmp/tecnolac-publish\.[A-Za-z0-9]+$ ]] || { echo 'Carpeta remota inválida' >&2; exit 1; }
echo "Enviando sólo el programa: $version"
scp -o BatchMode=yes -o ConnectTimeout=15 "$bundle/release.tar.gz" gestion/deploy/activate-release.sh "$remote:$stage/"
ssh "${ssh_options[@]}" "$remote" "sudo -n bash '$stage/activate-release.sh' '$stage'"
echo 'Publicación verificada. Conservá esta ventana si necesitás revisar el resultado.'
