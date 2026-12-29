#!/usr/bin/env python3
"""Initialize only the isolated Mac development directory, without real records."""
import json
import os
from pathlib import Path

root = Path(__file__).resolve().parents[2]
data = root / 'gestion' / 'data-dev'
if data.is_symlink():
    raise SystemExit('La carpeta de desarrollo no puede ser un enlace simbólico.')
data.mkdir(mode=0o700, exist_ok=True)
marker = data / '.tecnolac-environment'
if marker.exists():
    if marker.read_text().strip() != 'development':
        raise SystemExit('La carpeta pertenece a otro entorno; no se modifica.')
elif any(data.iterdir()):
    raise SystemExit('La carpeta ya contiene archivos sin marca de desarrollo; no se modifica.')
else:
    marker.write_text('development\n')
    marker.chmod(0o600)
seed = data / 'import-inicial.json'
if not seed.exists() and not (data / 'tecnolac.db').exists():
    accounts = []
    for kind, name in [('cliente', 'Cliente DEMO'), ('proveedor', 'Proveedor DEMO')]:
        accounts.append(dict(id='demo-'+kind, name=name, kind=kind, currency='ARS',
                             currency_confirmed=True, reviewed=True, sign=1,
                             sign_confirmed=True, debt_sign=1, revision=1,
                             source_balance_cents=0, notes='Datos ficticios de desarrollo'))
    payload = dict(version=1, accounts=accounts, movements=[], sources=[], sheets=[],
                   notes=['Entorno de desarrollo: registros ficticios, independiente del VPS.'])
    with seed.open('x') as f:
        json.dump(payload, f, ensure_ascii=False)
    seed.chmod(0o600)
(data / 'documentos').mkdir(mode=0o700, exist_ok=True)
print('Desarrollo:', data)
