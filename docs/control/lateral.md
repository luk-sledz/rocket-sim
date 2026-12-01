# Regulator boczny

Kod: `LateralDesiredVx`, `LateralAngleFromVx` w `internal/control/angle.go`.

Regulator ma strukturę kaskadową: pętla pozycji wyznacza zadaną prędkość boczną, a pętla prędkości — zadany kąt rakiety, który realizuje [regulator postawy](attitude.md).

## Pętla pozycji

\[
V_{x,des} = -\operatorname{sign}(X)\,\min\!\left(K_{p,x}\,|X|,\ V_{max},\ \sqrt{2 a_x\,|X|}\right).
\]

Człon pierwiastkowy ogranicza prędkość do takiej, z której rakieta wyhamuje do zera nad osią wieży przy opóźnieniu \(a_x\). Zapobiega to przestrzeleniu, które przy podejściu od strony \(+X\) oznaczałoby kolizję z wieżą.

## Pętla prędkości (PI)

\[
e = V_x - V_{x,des},
\qquad
\theta_{cmd} = \operatorname{clamp}\bigl(-(K_p\,e + K_i\,I),\ \pm\theta_{max}\bigr).
\]

Człon całkujący usuwa uchyb ustalony pozycji przy stałym wietrze: utrzymanie zawisu wymaga wtedy niezerowego kąta, którego sam człon P nie zapewni bez niezerowego błędu prędkości.

### Anti-windup

Całka \(I \leftarrow I + e\,\Delta t\) jest aktualizowana tylko wtedy, gdy spełnione są oba warunki:

1. \(|e| \le\) `IntegZone` — człon I kompensuje stałe zakłócenia, a nie duże błędy przejściowe podczas rozpędzania i hamowania;
2. wyjście nie jest w nasyceniu \(\pm\theta_{max}\) albo całkowanie zmniejsza \(|\theta_{cmd}|\) (clamping).

Dodatkowo \(|I| \le \theta_{max}/K_i\). Bez strefy całkowania całka nagromadzona podczas hamowania utrzymuje rakietę przechyloną przeciwnie do kierunku ruchu, co objawia się bardzo wolnym dojściem do osi wieży.

Stan całki przechowuje `Session.latInteg`; jest zerowany przy resecie i przy przejściu z fazy `flip` do `catch`.

## Parametry

| Symbol | Pole `LateralConfig` | Domyślnie | Zakres |
|---|---|---|---|
| \(K_{p,x}\) | `PosKp` | 0.3 1/s | 0–0.5 |
| \(V_{max}\) | `MaxLateralSpeed` | 99 m/s | 10–150 |
| \(a_x\) | `BrakeAccel` | 4.98 m/s² | 0–10 |
| \(K_p\) | `VelKp` | 0.0358 rad/(m/s) | 0–0.08 |
| \(K_i\) | `VelKi` | 0.0022 rad/m | 0–0.008 |
| — | `IntegZone` | 3.62 m/s | 0.1–6 |
| \(\theta_{max}\) | `MaxTilt` | 0.8 rad | 0.1–1.2 |

## Ograniczenia pasma

Przyspieszenie boczne wynika z pochylenia ciągu, więc pętla prędkości nie może być szybsza od pętli postawy. Przy ciągu zawisu (ok. 20% \(T_{max}\)) gimbal zapewnia przyspieszenie kątowe rzędu 0.3 rad/s², a zmiana pochylenia o 0.5 rad trwa kilka sekund. Dodatkowo obiekt jest nieminimalnofazowy: wychylenie dyszy w celu obrotu rakiety daje chwilową siłę boczną w przeciwnym kierunku. Zwiększanie \(K_p\) powyżej ok. 0.06 rad/(m/s) prowadzi do oscylacji o okresie rzędu 10 s.
