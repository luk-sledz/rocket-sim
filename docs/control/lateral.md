# Regulator boczny (kaskada P → PI)

Kod: `internal/control/angle.go`. Regulator nie zna wiatru ani aerodynamiki — wiatr jest dla niego zakłóceniem.

## Struktura

\[
\text{pozycja } X \xrightarrow{\ \text{P}\ } \text{desiredVx} \xrightarrow{\ \text{PI}\ } \text{angleCmd} \xrightarrow{\ \text{PD}\ } \text{gimbalCmd}
\]

1. **Pętla pozycji** (`LateralDesiredVx`), tylko P:
   \[
   v_{x,\mathrm{des}} = \mathrm{clamp}(-K_{p,x}\,X,\ \pm V_{max}).
   \]
2. **Pętla prędkości** (`LateralAngleFromVx`), PI z anti-windup:
   \[
   e = V_x - v_{x,\mathrm{des}},\qquad
   I \leftarrow \mathrm{clamp}\bigl(I + e\,\Delta t,\ \pm\tfrac{\theta_{max}}{K_i}\bigr),
   \]
   \[
   \theta_{cmd} = \mathrm{clamp}\bigl(-(K_p\,e + K_i\,I),\ \pm\theta_{max}\bigr).
   \]
3. **Postawa** (`AttitudeGimbal`): PD zamienia `angleCmd` na wychylenie gimbala (osobny regulator).

| Symbol | Pole `LateralConfig` | Domyślnie |
|--------|----------------------|-----------|
| \(K_{p,x}\) | `PosKp` | 0.16 (m/s)/m |
| \(V_{max}\) | `MaxLateralSpeed` | 37 m/s |
| \(K_p\) | `VelKp` | 0.07 rad/(m/s) |
| \(K_i\) | `VelKi` | 0.014 rad/m |
| \(\theta_{max}\) | `MaxTilt` | 0.37 rad (≈ 21°) |

Nastawy dobrane symulacyjnie (patrz „Strojenie”). Gimbal w postawie: `AttKp = 3.0`, `AttKd = 1.9`, limit 0.26 rad (≈ 15°, jak Raptor).

## Dlaczego człon I

W zawisie stały wiatr wymaga stałego kąta \(\theta_{eq}\), który kompensuje siłę aerodynamiczną. Przy samym P wymusza on uchyb ustalony

\[
X_{ss} \approx \frac{\theta_{eq}}{K_p K_{p,x}},
\]

bo `angleCmd` musi być niezerowe przy \(V_x = 0\). Całka błędu prędkości „zapamiętuje” ten kąt, więc \(e \to 0\) i \(X_{ss} \to 0\). Człon I działa wolno: \(T_i = K_p/K_i = 5\) s, czyli wolniej niż pętla prędkości (rzędu 1 s), dlatego nie rozkołysuje jej.

## Anti-windup

Całka jest przycinana do \(\pm\theta_{max}/K_i\). Człon \(K_i I\) nigdy nie przekracza więc autorytetu kąta, a po zmianie znaku błędu całka od razu schodzi z nasycenia (nie trzeba jej „odwijać”). Dla \(K_i = 0\) całka jest zerowana i regulator działa jak sam P.

## Stan całki

Regulator to bezstanowa funkcja: całkę przyjmuje i zwraca (`integ` → `newInteg`). Przechowuje ją `Session.latInteg` (aktualizowana w `Tick`, zerowana w `resetUnlocked`); `cmd/simulator` trzyma własną zmienną.

## Granice

- Wymagany kąt zawisu rośnie z kwadratem wiatru (0.02 rad przy 10 m/s), więc `MaxTilt = 0.37` rad wystarcza z dużym zapasem dla zakresu wiatru z UI (±30 m/s). Powyżej `MaxTilt` całka nie zwiększy autorytetu.
- Sam limit kąta to nie wszystko: duży `MaxLateralSpeed` przy małym `MaxTilt` rozpędzał rakietę bokiem bez możliwości wyhamowania pod wiatr (poprzednie nastawy: 0.15 rad / 25 m/s).
- Okno chwytu kończy się po 3 s w oknie, więc w sesji \(X\) w chwili chwytu to jeszcze nie stan ustalony — uchyb ustalony pokazuje test `TestLateralAngleFromVx_RemovesOffset`.

## Strojenie

Nastawy (wysokość, pozycja boczna, postawa) wyznaczone przeszukiwaniem po 22 scenariuszach: wiatr stały ±10…25 m/s, shear, porywy, X od −500 do +80 m, Y 500…2000 m, Vy do −200 m/s, Vx = 20 m/s, kąt startowy 0.2 rad. Kryterium: chwyt jak najszybciej, ale przy ograniczeniach:

- cały pochylony kadłub poniżej szczytu wieży ma X ≤ 13 m (przednia ściana wózka ramion: 14.7 m),
- |θ| ≤ 15° w oknie chwytu,
- nie schodzimy poniżej 110 m i nie kończy się paliwo.

Wybrano zestaw odporny, a nie najszybszy: szybszy o ok. 10 s zestaw przestawał działać przy rozstrojeniu parametrów o 10%. Pojedynczy parametr toleruje ok. ×0.75…×1.3 bez porażki. Wynik: chwyt we wszystkich 22 scenariuszach, ok. 39 s, kadłub najwyżej na X ≈ 8 m. To wynik tego modelu (stałe ρ, bez momentu aero). Narzędzie: `internal/server/tune_test.go` (build tag `tune`).

## Mapowanie na kod i testy

| Wielkość | Symbol / API |
|----------|--------------|
| Pętla prędkości (PI) | `control.LateralAngleFromVx(velX, desiredVx, integ, dt, cfg)` |
| Stan całki | `Session.latInteg` |
| Walidacja `velKi` | `sanitizeSessionConfig`, zakres `[0, 0.2]` |
| Testy control | `TestLateralAngleFromVx`, `_KiZeroIsP`, `_AntiWindup`, `_RemovesOffset` |
| Testy server | `TestSanitizeVelKi`, `TestResetClearsLateralIntegral`, `TestSessionCatchesInWind`, `TestSessionKeepsClearOfTower` |
