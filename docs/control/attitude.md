# Regulator postawy

Kod: `AttitudeGimbal` w `internal/control/angle.go`, `Rocket.GimbalAuthority` w `internal/rocket/rocket.go`.

## Model obiektu

Moment od wychylonego ciągu:

\[
\ddot\theta = -\frac{T\,L}{I}\sin\delta = -A\,\sin\delta,
\qquad
A = \frac{T\,L}{I},
\]

gdzie \(A\) to autorytet gimbala dla bieżącego ciągu. Znak minus wynika z położenia dyszy za środkiem masy: wychylenie \(+\delta\) obraca rakietę w stronę \(-\theta\). Przy domyślnych parametrach \(A \approx 4.1\) rad/s² przy pełnym ciągu i ok. 0.8 rad/s² przy ciągu zawisu.

## Prawo sterowania

Regulator PD wyznacza żądane przyspieszenie kątowe, a nie bezpośrednio kąt gimbala:

\[
e = \theta_{cmd} - \theta,
\qquad
\omega_{des} = \frac{K_p}{K_d}\,e,
\qquad
\varepsilon = K_d\,(\omega_{des} - \omega).
\]

W zakresie liniowym jest to klasyczne \(\varepsilon = K_p e - K_d \omega\). Kąt gimbala:

\[
\delta = -\operatorname{clamp}\!\left(\arcsin\frac{\varepsilon}{A},\ \pm\delta_{max}\right).
\]

Dzielenie przez \(A\) (gain scheduling) sprawia, że dynamika pętli zamkniętej nie zależy od ciągu: \(\omega_n = \sqrt{K_p}\), \(\zeta = K_d / (2\sqrt{K_p})\). Dla wartości domyślnych \(\omega_n \approx 1.9\) rad/s i \(\zeta \approx 0.8\).

### Ograniczenie prędkości obrotu

Przy małym ciągu dostępne przyspieszenie kątowe \(\varepsilon_{max} = A \sin\delta_{max}\) jest małe i regulator PD w nasyceniu rozpędza obrót bardziej, niż jest w stanie wyhamować. Dlatego zadana prędkość kątowa jest ograniczana do prędkości, z której obrót da się zatrzymać na pozostałym kącie:

\[
|\omega_{des}| \le \sqrt{2\,\eta\,\varepsilon_{max}\,|e|},
\qquad \eta = 0.7,
\]

gdzie \(\eta\) to zapas na opóźnienie wynikające z ograniczonej prędkości gimbala.

## Parametry

| Symbol | Pole `AttitudeConfig` | Domyślnie | Zakres |
|---|---|---|---|
| \(K_p\) | `Kp` | 3.28 1/s² | 0–7 |
| \(K_d\) | `Kd` | 2.96 1/s | 0–6 |
| \(\delta_{max}\) | `MaxGimbalAngle` | 0.4 rad | 0.1–0.4 |

Limit 0.4 rad (ok. 23°) przekracza zakres gimbala silnika Raptor (ok. 15°). Zwiększony limit zastępuje w modelu pominięte źródła momentu: klapy aerodynamiczne i układ RCS.
