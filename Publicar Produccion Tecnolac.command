#!/bin/bash
cd "$(dirname "$0")" || exit 1
./gestion/scripts/publicar.sh
result=$?
if [ "$result" != 0 ]; then echo 'No se completó la publicación. Revisá el mensaje anterior.'; fi
read -r -p 'Presioná Enter para cerrar.'
exit "$result"
