# Sterowanie — przegląd

## Fazy lotu

Fazą lotu zarządza `Session.Tick` (`internal/server/session.go`); bieżąca faza jest publikowana w telemetrii jako `phase`.

| Faza | Sterowanie | Warunek przejścia |
|---|---|---|
| `freefall` | Silniki wyłączone, gimbal w zerze | \(Y \le\) `Flip.IgnitionAltitude` |
| `flip` | Stała przepustnica, rampa kąta, regulator postawy z poszerzonym limitem gimbala | \(\lvert\theta\rvert \le\) `Flip.HandoffAngle` |
| `catch` | Kaskada: wysokość, ruch boczny, postawa | Chwyt albo rozbicie |

Lot zaczyna się w fazie `freefall`, gdy \(\lvert\theta_0\rvert > 0.6\) rad; w przeciwnym razie od razu w `catch`. Przy przejściu do `catch` całka regulatora bocznego jest zerowana, a limit gimbala wraca do wartości nominalnej.

### Soft catch (Approach → Lock)

Chwyt jest dwuetapowy (nie pojedyncze okno z wymuszonym hoverem):

1. **Approach** (`InApproach`) — duże okno wokół wysokości ramion; `catching=true`, rośnie `hold` / `catchProgress` (0…1 w `ArmCloseTime` ≈ 2.5 s). UI zamyka ramiona według `catchProgress`.
2. **Lock** (`InLock` / `Caught`) — ciasne okno pozycji i prędkości; samo nie zamyka ramion.
3. **`caught`** — `catchProgress ≥ 1` **oraz** `InLock`. Wypadnięcie z Approach zeruje postęp (abort, ramiona się otwierają). Przelot przez okolice Lock bez spełnienia Approach nie jest crashem — crash następuje tylko przy kolizji.

## Struktura w fazie `catch`

```
            ┌──────────────────┐  throttle
 Y, Vy ───▶ │ AltitudeThrottle │ ─────────────────────────────────────┐
            └──────────────────┘                                      ▼
            ┌──────────────────┐ Vx_des ┌────────────────────┐ θ_cmd ┌────────────────┐ δ
 X, Vx ───▶ │ LateralDesiredVx │ ─────▶ │ LateralAngleFromVx │ ────▶ │ AttitudeGimbal │ ──▶ obiekt
            └──────────────────┘        └────────────────────┘       └────────────────┘
```

| Regulator | Funkcja | Typ | Wyjście |
|---|---|---|---|
| Wysokość | `AltitudeThrottle` | Profil prędkości + P z feedforwardem grawitacji | Przepustnica \([0, 1]\) |
| Pozycja boczna | `LateralDesiredVx` | P z limitem i profilem hamowania | \(V_{x,des}\) |
| Prędkość boczna | `LateralAngleFromVx` | PI z anti-windupem | \(\theta_{cmd}\) |
| Postawa | `AttitudeGimbal` | PD w przestrzeni przyspieszenia kątowego | Kąt gimbala \(\delta\) |

Wszystkie funkcje są bezstanowe. Jedyny stan — całkę regulatora bocznego — przechowuje `Session.latInteg`.

## Konwencje

- \(\theta = 0\): rakieta pionowo, dziób w \(+Y\); \(\theta > 0\) pochyla dziób w stronę \(+X\).
- Wieża stoi w \(X = 0\); konstrukcja wieży i wózek ramion znajdują się po stronie \(+X\).
- Wszystkie kąty w Go są w radianach; interfejs webowy wyświetla stopnie.
