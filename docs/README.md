# Dokumentacja techniczna

Ten katalog opisuje równania, fazy lotu i założenia modelu. Szybki start, stack i mapa repozytorium: [README w rootcie](../README.md).

Symulacja 2D lądowania drugiego stopnia Starship z przechwyceniem przez ramiona wieży (soft catch). Lot zaczyna się w pozycji poziomej (belly flop); po zapłonie silników rakieta obraca się do pionu, a kaskada regulatorów prowadzi ją do okna chwytu na wysokości ramion.

## Architektura

| Warstwa | Pakiet | Odpowiedzialność |
|---|---|---|
| Model obiektu | `internal/rocket` | Dynamika 2D: ciąg z TVC, aerodynamika, zużycie paliwa, kryteria chwytu, kolizje |
| Wiatr | `internal/wind` | Deterministyczny model wiatru bocznego \(W_x(t, h)\) |
| Sterowanie | `internal/control` | Bezstanowe funkcje regulatorów; parametry w strukturach konfiguracji |
| Sesja | `internal/server` | Fazy lotu, stan regulatorów, walidacja konfiguracji, WebSocket, telemetria |
| Wizualizacja | `cmd/web`, `web/` | Three.js, wykresy i panel parametrów (bez toolchaina frontendowego) |

Regulatory nie mają dostępu do modelu wiatru ani aerodynamiki — obie wielkości są dla nich zakłóceniami. Jedyną informacją o obiekcie, z której korzystają, są masa, maksymalny ciąg i autorytet gimbala \(T L / I\).

Wartości domyślne są zdefiniowane w Go (`server.DefaultSessionConfig`). `DEFAULT_PARAMS` w `web/app.js` musi im odpowiadać, a zakresy suwaków — zakresom w `sanitizeSessionConfig`.

## Parametry modelu

| Wielkość | Wartość |
|---|---|
| Masa sucha | 120 t |
| Paliwo (sesja domyślna) | 15 t |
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

## Konwencja utrzymania

Przy zmianie równań, zakresów konfiguracji lub kryteriów chwytu w kodzie aktualizuj odpowiadający dokument w tej samej zmianie. Pakiety Go mają komentarze na poziomie `package`; szczegóły algorytmów trzymamy tutaj, nie w długich blokach w źródłach.
