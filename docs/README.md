# Dokumentacja rocket-sim

- Wizualizacja webowa: `./run-web.sh` (serwer + przeglądarka) albo `go run ./cmd/web` → http://localhost:8080. Start / Pauza / Reset w przeglądarce; fizyka i sterowanie w Go, frontend w `web/`.
- Regulator boczny (P → PI, anti-windup): [`control/lateral.md`](control/lateral.md).
- Wiatr: [`physics/wind.md`](physics/wind.md); aerodynamika: [`physics/aero.md`](physics/aero.md).
