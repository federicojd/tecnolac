#!/bin/bash
cd "$(dirname "$0")" || exit 1
exec ./gestion/scripts/desarrollo.sh
