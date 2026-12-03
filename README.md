# rocket-sim

[![CI](https://github.com/luk-sledz/rocket-sim/actions/workflows/ci.yml/badge.svg)](https://github.com/luk-sledz/rocket-sim/actions/workflows/ci.yml)

Dwuwymiarowa symulacja **soft catch** drugiego stopnia Starship — od belly flopu, przez flip i landing burn, aż do przechwycenia przez ramiona wieży (Mechazilla).

Backend w Go liczy dynamikę, aerodynamikę i kaskadę regulatorów; przeglądarka (Three.js + WebSocket) pokazuje lot na żywo, telemetrię i panel strojenia parametrów.

## Co pokazuje projekt

- **Fizyka 2D** — ciąg z TVC (gimbal), zużycie paliwa, opór i siła nośna zależne od kąta ataku, deterministyczny wiatr boczny
- **Sterowanie** — fazy `freefall → flip → catch`, kaskada wysokości / ruchu bocznego / postawy (P, PI z anti-windupem, PD z gain schedulingiem)
- **Soft catch** — okna Approach → Lock, zamykanie ramion w czasie, kryteria chwytu i detekcja kolizji z wieżą / ziemią
- **Interaktywne UI** — wizualizacja 3D, wykresy, suwaki nastaw; tryb na żywo albo natychmiastowe przeliczenie lotu ze scrubberem i odtwarzaniem (0.5–4×)
- **Testy i strojenie** — regresja unit/integracyjna oraz przeszukiwanie nastaw (`-tags tune`) na zestawie scenariuszy z wiatrem

## Wymagania

- Go (wersja zgodna z `go.mod`)
- nowoczesna przeglądarka (ES modules, WebSocket)

## Uruchomienie

```bash
./run-web.sh              # serwer + otwarcie http://localhost:8080
go run ./cmd/web          # sam serwer HTTP/WebSocket
go run ./cmd/simulator    # przebieg w terminalu (bez UI)
```

Po starcie UI: **Start** uruchamia lot z domyślnego belly flopu; suwaki zmieniają na żywo nastawy regulatorów, warunki początkowe, wiatr i parametry flipu.

## Testy

```bash
go test ./...

# Raport / ślad / przeszukiwanie nastaw (nie wchodzi do zwykłego go test):
go test -tags tune -run TestTuneReport ./internal/server -v
go test -tags tune -run TestTuneTrace  ./internal/server -v
go test -tags tune -run TestTuneSearch ./internal/server -v
```

## Architektura

```
cmd/web, cmd/simulator     punkty wejścia (HTTP+WS / CLI)
internal/server            sesja, fazy lotu, telemetria, WebSocket
internal/control           bezstanowe regulatory (wysokość, boczny, postawa, flip)
internal/rocket            dynamika 2D, aero, kryteria chwytu, kolizje
internal/wind              model wiatru W(t, h)
internal/vec               wektory 2D (SI)
web/                       Three.js, wykresy, panel parametrów
docs/                      dokumentacja równań i strojenia
```

Regulatory nie znają modelu wiatru ani aerodynamiki — traktują je jako zakłócenia. Jedyna informacja o obiekcie wykorzystywana w sterowaniu to masa, maksymalny ciąg i autorytet gimbala $T L / I$.

Źródłem prawdy dla wartości domyślnych jest `server.DefaultSessionConfig`; `DEFAULT_PARAMS` w `web/app.js` musi im odpowiadać, a zakresy suwaków — `sanitizeSessionConfig`.

## Parametry modelu (skala Starship)

| Wielkość | Wartość |
|---|---|
| Masa sucha | 120 t |
| Paliwo (sesja domyślna) | 15 t |
| Ciąg maksymalny | 3 × 2.3 MN |
| Isp | 330 s |
| Moment bezwładności | 2.5×10⁷ kg·m² |
| Ramię dyszy / limit gimbala | 15 m / 0.4 rad (1.5 rad/s) |
| Wysokość ramion wieży | 125 m |

**Chwyt:** Approach ($|X| \le 10$ m, $Y \in [120, 165]$) uruchamia zamykanie ramion (~2.5 s); Lock ($|X| \le 5$ m, $|Y-125| \le 1.5$ m, $|V| \le 1$ m/s) + domknięte ramiona → `caught`.

## Dokumentacja

Szczegółowe równania, fazy lotu, strojenie i bibliografia NASA (crossflow / smukłe ciała):

- [Spis treści docs/](docs/README.md)
- [Sterowanie](docs/control/README.md) · [Aerodynamika](docs/physics/aero.md) · [Wiatr](docs/physics/wind.md) · [Kolizje](docs/physics/collision.md)
- [Referencje](docs/refs/README.md)

## Licencja

Kod źródłowy: [MIT](LICENSE).

Model 3D `web/models/starship.glb` nie jest objęty licencją MIT: to uproszczona i wyeksportowana do formatu glTF wersja modelu [„SpaceX Starship Block 3”](https://sketchfab.com/3d-models/spacex-starship-block-3-6f6c6f88a3eb4b4d822fdca66733fbb2) autorstwa [Clarence365](https://sketchfab.com/clarence365), udostępnionego na licencji [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
