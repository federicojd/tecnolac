#!/bin/sh
set -eu
umask 077
stamp=$(date -u +%Y%m%d-%H%M%S)
base=/srv/tecnolac
mkdir -p "$base/backups"
work=$(mktemp -d "$base/backups/.snapshot-XXXXXX")
trap 'rm -rf "$work"' EXIT
# PDFs are immutable and never deleted by the app. Snapshot DB first, then
# binaries: every referenced binary already exists. Concurrent uploads may
# add an extra unreferenced file, but cannot remove a referenced version.
python3 - "$base/data/tecnolac.db" "$work/tecnolac.db" <<'PY'
import sqlite3,sys
with sqlite3.connect('file:'+sys.argv[1]+'?mode=ro',uri=True) as src:
    with sqlite3.connect(sys.argv[2]) as dst:
        src.backup(dst)
        if dst.execute('PRAGMA integrity_check').fetchone()[0]!='ok':
            raise RuntimeError('Backup integrity check failed')
PY
cp -a "$base/data/documentos" "$work/documentos"
if [ -f "$base/data/productos-origen.png" ]; then cp "$base/data/productos-origen.png" "$work/"; fi
if [ -f "$base/data/.tecnolac-environment" ]; then cp "$base/data/.tecnolac-environment" "$work/"; fi
tar -C "$work" -czf "$base/backups/tecnolac-$stamp.tar.gz" .
# Keep 30 daily snapshots; all archives include the entire PDF history.
find "$base/backups" -maxdepth 1 -type f -name 'tecnolac-*.tar.gz' -mtime +30 -delete
