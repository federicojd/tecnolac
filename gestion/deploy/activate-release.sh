#!/bin/bash
# Runs as root through deploy's existing sudo. Never copies data into /srv.
set -euo pipefail
stage=${1:?Falta la carpeta temporal}
[[ "$stage" =~ ^/tmp/tecnolac-publish\.[A-Za-z0-9]+$ ]] || { echo 'Carpeta temporal inválida' >&2; exit 1; }
exec 9>/run/lock/tecnolac-deploy.lock
flock -n 9 || { echo 'Ya hay otra publicación en curso.' >&2; exit 1; }
old=$(readlink -f /opt/tecnolac/current)
[[ "$old" == /opt/tecnolac/releases/* && -x "$old/tecnolac-gestion" ]] || { echo 'Release previa inválida'; exit 1; }
[[ "$(cat /srv/tecnolac/data/.tecnolac-environment)" == production ]] || { echo 'Los datos no están marcados como producción'; exit 1; }
switched=0
success=0
cleanup() {
  code=$?
  trap - EXIT
  if [ "$switched" = 1 ] && [ "$success" != 1 ]; then
    echo 'La nueva versión no respondió. Restableciendo el programa anterior; los datos no se restauran ni se reemplazan.' >&2
    ln -s "$old" /opt/tecnolac/.restore-current-$$
    mv -Tf /opt/tecnolac/.restore-current-$$ /opt/tecnolac/current
    if ! systemctl restart tecnolac.service; then echo 'Revisar tecnolac.service: falló también el reinicio anterior.' >&2; fi
  fi
  rm -rf -- "$stage"
  exit "$code"
}
trap cleanup EXIT
mkdir "$stage/unpacked"
version=$(python3 - "$stage" <<'PY'
import hashlib,json,pathlib,re,sqlite3,sys,tarfile
stage=pathlib.Path(sys.argv[1])
expected={'tecnolac-gestion','backup.sh','release.json'}
with tarfile.open(stage/'release.tar.gz') as archive:
    members=archive.getmembers()
    if len(members)!=3 or {m.name for m in members}!=expected or any(not m.isfile() for m in members):
        raise SystemExit('El paquete contiene archivos no permitidos. No se admiten bases ni PDFs.')
    archive.extractall(stage/'unpacked',filter='data')
manifest=json.loads((stage/'unpacked/release.json').read_text())
version=manifest['version']
if not re.fullmatch(r'\d{8}T\d{6}Z-[a-f0-9]{8}',version):raise SystemExit('Versión inválida')
if manifest['storage_version']!=1:raise SystemExit('Cambio de esquema: requiere una migración explícita, no publicación normal')
if set(manifest['sha256'])!={'tecnolac-gestion','backup.sh'}:raise SystemExit('Manifest inválido')
for name,want in manifest['sha256'].items():
    if hashlib.sha256((stage/'unpacked'/name).read_bytes()).hexdigest()!=want:raise SystemExit('Checksum incorrecto: '+name)
with sqlite3.connect('file:/srv/tecnolac/data/tecnolac.db?mode=ro',uri=True) as db:
    if db.execute('pragma integrity_check').fetchone()[0]!='ok':raise SystemExit('Revisar integridad de producción antes de publicar')
    if db.execute("select json_extract(payload,'$.version') from metadata where id=1").fetchone()[0]!=1:raise SystemExit('Formato de datos incompatible')
print(version)
PY
)
release=/opt/tecnolac/releases/$version
[ ! -e "$release" ] || { echo 'La release ya existe; no se sobrescribe.' >&2; exit 1; }
echo 'Creando respaldo de producción antes de cambiar el programa...'
systemctl start tecnolac-backup.service
[ "$(systemctl show tecnolac-backup.service -p Result --value)" = success ]
install -d -m 755 "$release"
install -m 755 "$stage/unpacked/tecnolac-gestion" "$release/tecnolac-gestion"
install -m 755 "$stage/unpacked/backup.sh" "$release/backup.sh"
install -m 644 "$stage/unpacked/release.json" "$release/release.json"
# No data files, service settings or Nginx configuration are deployed here.
ln -s "$release" /opt/tecnolac/.next-current-$$
mv -Tf /opt/tecnolac/.next-current-$$ /opt/tecnolac/current
switched=1
systemctl restart tecnolac.service
ready=0
for attempt in {1..30}; do
  headers=$(curl -sS --max-time 2 -D - -o /dev/null http://127.0.0.1:8092/login 2>/dev/null || true)
  if printf '%s' "$headers" | tr -d '\r' | grep -Fxiq "X-Tecnolac-Version: $version" && printf '%s' "$headers" | tr -d '\r' | grep -qi '^X-Tecnolac-Environment: production$'; then ready=1; break; fi
  sleep 0.5
done
[ "$ready" = 1 ] || { echo 'Falló la verificación local de la release.' >&2; exit 1; }
headers=$(curl -fsS --max-time 15 -D - -o /dev/null https://tecnolac.neoapps.com.br/login)
printf '%s' "$headers" | tr -d '\r' | grep -Fxiq "X-Tecnolac-Version: $version" || { echo 'No se verificó la release por HTTPS.' >&2; exit 1; }
ln -s "$old" /opt/tecnolac/.next-previous-$$
mv -Tf /opt/tecnolac/.next-previous-$$ /opt/tecnolac/previous
success=1
echo "Publicada: $version"
echo 'https://tecnolac.neoapps.com.br — base y PDFs conservados en /srv/tecnolac/data'
