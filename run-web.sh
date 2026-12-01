#!/usr/bin/env bash
# Uruchamia serwer wizualizacji (cmd/web) i otwiera przeglądarkę.
# Użycie: ./run-web.sh
set -euo pipefail
cd "$(dirname "$0")"

URL="http://localhost:8080"
PORT=8080

# Zwolnij port, jeśli stary proces nadal nasłuchuje.
if command -v fuser >/dev/null 2>&1; then
  fuser -k "${PORT}/tcp" >/dev/null 2>&1 || true
elif command -v lsof >/dev/null 2>&1; then
  pid=$(lsof -t -iTCP:"$PORT" -sTCP:LISTEN 2>/dev/null || true)
  if [ -n "$pid" ]; then kill $pid 2>/dev/null || true; fi
fi
sleep 0.2

(sleep 1 && xdg-open "$URL") >/dev/null 2>&1 &

echo "Serwer: $URL  (Ctrl+C = stop)"
exec go run ./cmd/web
