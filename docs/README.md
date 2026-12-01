# rocket-sim — dokumentacja

Symulacja 2D lądowania drugiego stopnia Starship z przechwyceniem przez ramiona wieży (soft catch). Lot zaczyna się w pozycji poziomej (belly flop), po zapłonie silników rakieta obraca się do pionu, a następnie kaskada regulatorów doprowadza ją do okna chwytu na wysokości ramion.

## Uruchomienie

```bash
./run-web.sh          # serwer + przeglądarka
go run ./cmd/web      # sam serwer, http://localhost:8080
go run ./cmd/simulator  # przebieg w terminalu (bez UI)
```

## Architektura

| Warstwa | Pakiet | Odpowiedzialność |
|---|---|---|
| Model obiektu | `internal/rocket` | Dynamika 2D: ciąg z TVC, aerodynamika, zużycie paliwa, kryteria chwytu |
| Wiatr | `internal/wind` | Deterministyczny model wiatru bocznego \(W_x(t, h)\) |
| Sterowanie | `internal/control` | Bezstanowe funkcje regulatorów; parametry przekazywane w strukturach konfiguracji |
| Sesja | `internal/server` | Maszyna stanów faz lotu, stan regulatorów, walidacja konfiguracji, WebSocket |
| Wizualizacja | `cmd/web`, `web/` | Three.js, wykresy i panel parametrów (bez narzędzi budowania) |

Regulatory nie mają dostępu do modelu wiatru ani aerodynamiki — obie wielkości są dla nich zakłóceniami. Jedyną informacją o obiekcie, z której korzystają, są masa, maksymalny ciąg i autorytet gimbala \(T L / I\).

Wartości domyślne są zdefiniowane w Go (`server.DefaultSessionConfig`); `DEFAULT_PARAMS` w `web/app.js` musi im odpowiadać, a zakresy suwaków — zakresom w `sanitizeSessionConfig`.

## Parametry modelu

| Wielkość | Wartość |
|---|---|
| Masa sucha | 120 t |
| Paliwo (domyślnie) | 15 t |
| Ciąg maksymalny | 3 × 2.3 MN |
| Isp | 330 s |
| Moment bezwładności | 2.5·10⁷ kg·m² |
| Ramię dyszy względem środka masy | 15 m |
| Limit gimbala / prędkość gimbala | 0.4 rad / 1.5 rad/s |
| Wysokość ramion wieży | 125 m |

Chwyt dwuokienny: **Approach** (\(|X| \le 10\) m, \(Y \in [120, 165]\), luźniejsze prędkości) uruchamia zamykanie ramion (~2.5 s, `catchProgress`); **Lock** (\(|X| \le 5\) m, \(|Y - 125| \le 1.5\) m, \(|V| \le 1\) m/s) + domknięte ramiona → `caught`.

## Spis treści

- Sterowanie
  - [Przegląd i fazy lotu](control/README.md)
  - [Regulator wysokości](control/altitude.md)
  - [Regulator boczny](control/lateral.md)
  - [Regulator postawy](control/attitude.md)
  - [Belly flop i flip](control/bellyflop.md)
  - [Strojenie i wyniki](control/tuning.md)
- Fizyka
  - [Aerodynamika](physics/aero.md)
  - [Wiatr](physics/wind.md)
  - [Kolizje 2D](physics/collision.md)
- [Bibliografia](refs/README.md)
