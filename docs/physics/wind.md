# Wiatr boczny (2D)

Dokument opisuje model wiatru z pakietu [`internal/wind`](../../internal/wind/wind.go) i sposób, w jaki trafia on do aerodynamiki ([`aero.md`](aero.md)).

**Implementacja:** `wind.Config`, `Config.At(t, h)`, `ValidType` w [`wind.go`](../../internal/wind/wind.go); `Rocket.Wind`, `AirVel` w [`rocket.go`](../../internal/rocket/rocket.go); `Session.applyWindUnlocked` w [`session.go`](../../internal/server/session.go).

## Przepływ

Co krok `Tick` sesja liczy \(\mathbf{W}=\texttt{cfg.Wind.At}(t,\,h)\) z czasem symulacji \(t\) i wysokością środka masy \(h=\) `Pos.Y`, wpisuje do `Rocket.Wind`, a plant liczy aero z

\[
\mathbf{v}_{\mathrm{rel}}=\mathbf{v}-\mathbf{W}.
\]

Regulatory (`internal/control`) nie znają wiatru — dla nich jest to zakłócenie. Kinematyka i kryteria chwytu (`Caught`) używają inercjalnego \(\mathbf{v}\).

## Konwencje

- \(\mathbf{W}=(W_x,\,0)\): tylko wiatr boczny.
- `Speed` \(=S>0\) oznacza wiatr wiejący w \(+X\) (w prawo, w stronę wieży).
- Zakresy po `sanitizeSessionConfig`: \(S\in[-30,\,30]\) m/s, `GustPeriod` \(\in[2,\,60]\) s.
- Domyślnie: `constant`, \(S=0\) (brak wiatru, zachowanie identyczne jak przed dodaniem wiatru).

## Typy wiatru

### `constant` — stały

\[
W_x = S.
\]

### `gust` — porywy (1−cos)

\[
W_x(t) = S\cdot\tfrac12\Bigl(1-\cos\frac{2\pi t}{T}\Bigr),
\]

gdzie \(T\) = `GustPeriod`. Wiatr narasta od 0 do \(S\) (w \(t=T/2\)) i wraca do 0 w \(t=T\); powtarza się okresowo. Kształt „1−cos” to standardowy profil pojedynczego porywu (np. MIL-F-8785C). Model jest deterministyczny, bez losowości — przebiegi są powtarzalne i testowalne. Dla \(T\le 0\) wiatr wynosi 0.

### `shear` — profil z wysokością

Prawo potęgowe Hellmanna:

\[
W_x(h) = S\cdot\Bigl(\frac{h}{h_{ref}}\Bigr)^{1/7},\qquad h_{ref}=10\ \mathrm{m}.
\]

Dla \(h\le 0\) wiatr wynosi 0 (unika NaN z potęgi ujemnej liczby). Przykład dla \(S=10\) m/s: 10 m → 10 m/s, 125 m (ramiona wieży) → ≈14.3 m/s, 1000 m → ≈19.3 m/s. Wykładnik \(1/7\) to wartość typowa dla terenu otwartego.

## Uproszczenia

- Jeden wektor \(\mathbf{W}\) dla całej rakiety, liczony na wysokości COM. Wiatr na dziobie i rufie różni się (w `shear` przy wieży o ok. 7% między końcami kadłuba, ok. 1% przy 1000 m), ale uwzględnienie tego wymaga momentu aerodynamicznego (COP ≠ COM), który jest poza zakresem — patrz [`aero.md`](aero.md).
- Stałe \(\rho\); bez składowej pionowej wiatru i bez turbulencji losowej.
- Uchyb ustalony \(X\) przy stałym wietrze (\(X_{ss}\approx\theta_{eq}/(K_p K_{p,x})\), przy samym P) został usunięty członem całkującym w pętli prędkości bocznej — patrz [`../control/lateral.md`](../control/lateral.md). Granicą jest teraz `MaxTilt` (domyślnie 0.37 rad): gdy wymagany \(\theta_{eq}\) go przekracza, całka nie da więcej autorytetu. Z domyślnymi nastawami chwyt udaje się w całym zakresie wiatru z UI, sprawdzone do 25 m/s (`TestSessionKeepsClearOfTower`).

## Mapowanie na kod

| Wielkość | Symbol / API |
|----------|--------------|
| \(\mathbf{W}(t,h)\) | `wind.Config.At(t, h)` |
| \(\mathbf{v}_{\mathrm{rel}}\) | `Rocket.AirVel()` |
| Ustawienie wiatru w kroku | `Session.applyWindUnlocked()` (w `Tick`, `resetUnlocked`, `NewSession`) |
| Telemetria | `StateMsg.WindX` (JSON `windX`) |
| Testy | `TestConstantIndependent`, `TestGustShape`, `TestShearProfile`, `TestUnknownTypeZero`, `TestSanitizeWind`, `TestTickAppliesWind`, `TestResetConfigWind` |

Przy każdej zmianie modelu wiatru w kodzie należy zaktualizować ten dokument w tej samej zmianie.
