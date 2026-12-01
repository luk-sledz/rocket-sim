# Regulator wysokości

Kod: `AltitudeDesiredVy`, `AltitudeThrottle` w `internal/control/altitude.go`.

## Prawo sterowania

Zadana prędkość pionowa wynika z odległości od wysokości docelowej \(e = Y - Y_{target}\):

\[
v_{des} = -\operatorname{sign}(e)\,\min\!\left(\sqrt{2 a\,|e|},\ \frac{|e|}{\tau}\right).
\]

Daleko od celu obowiązuje gałąź pierwiastkowa — profil hamowania ze stałym opóźnieniem \(a\), odpowiadający fazie landing burn. Blisko celu obowiązuje gałąź liniowa, dająca wykładnicze dojście ze stałą czasową \(\tau\). Obie gałęzie przecinają się dla \(|e| = 2 a \tau^2\).

Żądane przyspieszenie i przepustnica:

\[
a_{cmd} = g + K_v\,(v_{des} - V_y),
\qquad
u = \operatorname{clamp}\!\left(\frac{m\,a_{cmd}}{T_{max}\,\max(\cos\theta,\ 0.5)},\ 0,\ 1\right).
\]

Człon \(g\) kompensuje ciężar, a dzielenie przez \(\cos\theta\) kompensuje utratę pionowej składowej ciągu przy pochyleniu. Ograniczenie \(\cos\theta \ge 0.5\) zapobiega nieograniczonemu wzrostowi wzmocnienia przy dużych kątach.

## Parametry

| Symbol | Pole `AltitudeConfig` | Domyślnie | Zakres |
|---|---|---|---|
| \(a\) | `BrakeAccel` | 4.8 m/s² | 1–12 |
| \(\tau\) | `Tau` | 0.92 s | 0.3–3 |
| \(K_v\) | `VelKp` | 5.19 1/s | 0.5–10 |

\(a\) musi pozostawać wyraźnie poniżej możliwości silników (\(T_{max}/m - g \approx 40\) m/s²), aby regulator miał zapas na kompensację zakłóceń i pochylenia.
