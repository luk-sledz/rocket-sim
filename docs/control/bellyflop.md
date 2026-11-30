# Belly flop i flip

Kod: `FlipAngleCmd`, `FlipDone` w `internal/control/flip.go`; `Session.controlFreeFall`, `Session.controlFlip` w `internal/server/session.go`.

## Przebieg

1. **Swobodny spadek.** Rakieta opada w pozycji poziomej z wyłączonymi silnikami. Opór boczny (\(C_{d90} S_{ref} \approx 450\) m²) ogranicza prędkość opadania do ok. 70–100 m/s.
2. **Zapłon i flip.** Na wysokości `IgnitionAltitude` silniki pracują ze stałą przepustnicą `Throttle`, a regulator postawy śledzi rampę kąta do pionu z poszerzonym limitem gimbala `MaxGimbal`.
3. **Przekazanie.** Gdy \(|\theta| \le\) `HandoffAngle`, sterowanie przejmuje kaskada fazy `catch`.

## Rampa kąta

\[
\theta_{cmd}(t) = \theta_{end} + (\theta_0 - \theta_{end})\cdot\tfrac12\left(1 + \cos\frac{\pi t}{T}\right),
\qquad
\theta_{end} = \operatorname{sign}(\theta_0)\cdot\theta_{handoff}.
\]

Prędkość zadana jest zerowa na początku i na końcu rampy, więc regulator postawy nie dostaje skoku wartości zadanej, a kaskada przejmuje rakietę bez rozpędzonego obrotu.

## Impuls boczny flipu

W czasie obrotu ciąg ma dużą składową poziomą skierowaną w stronę dziobu. Impuls boczny rośnie w przybliżeniu jak \(\sqrt{u}\): czas obrotu maleje jak \(1/\sqrt{u}\), a siła rośnie jak \(u\). Dlatego flip odbywa się przy przepustnicy bliskiej minimalnej (0.4).

W domyślnym scenariuszu rakieta startuje w \(X = +100\) m z dziobem skierowanym w \(-X\) (\(\theta_0 = -\pi/2\)). Impuls flipu przenosi ją nad osią wieży na wysokości ok. 300 m, czyli powyżej jej szczytu, a końcowe podejście do ramion odbywa się od strony \(-X\), wolnej od konstrukcji wieży.

## Parametry

| Pole `FlipConfig` | Domyślnie | Zakres |
|---|---|---|
| `IgnitionAltitude` | 600 m | 300–1000 |
| `Duration` | 1.5 s | 1.5–5 |
| `Throttle` | 0.45 | 0.4–0.8 |
| `MaxGimbal` | 0.58 rad | 0.4–0.6 |
| `HandoffAngle` | 0.07 rad | 0.05–0.5 |

Warunki początkowe domyślnego scenariusza: \(X_0 = 100\) m, \(Y_0 = 1000\) m, \(V_{x0} = 0\), \(V_{y0} = -100\) m/s, \(\theta_0 = -\pi/2\), paliwo 15 t.

## Uproszczenia

Model nie uwzględnia momentu aerodynamicznego ani klap. W fazie swobodnego spadku kąt pozostaje stały, a obrót w fazie flip zapewnia wyłącznie TVC z poszerzonym limitem gimbala. W rzeczywistym locie zapłon następuje na wysokości ok. 300–550 m, a obrót trwa kilka sekund i jest wspomagany aerodynamicznie.
