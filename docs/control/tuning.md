# Strojenie i wyniki

Kod: `internal/server/tune_test.go` (build tag `tune`).

## Metoda

Nastawy wszystkich regulatorów i parametry flipu dobrano przeszukiwaniem losowym z malejącym rozrzutem wokół najlepszych kandydatów. Wysokość zapłonu nie jest strojona (600 m), ponieważ przy wysokim zapłonie optymalizator usuwa fazę swobodnego spadku. Każdy kandydat jest oceniany na zestawie scenariuszy mieszczących się w zakresach konfiguracji:

- 15 scenariuszy startu pionowego (`VerticalIC`): wiatr stały ±10 i ±15 m/s, ścinany 10 m/s, porywisty 15 m/s, różne położenia, prędkości i wysokości początkowe;
- 11 scenariuszy belly flopu (`BellyFlopIC`): te same rodzaje wiatru, położenie i wysokość początkowa.

Wynikiem scenariusza jest czas do chwytu. Scenariusz uznaje się za nieudany, jeśli:

- rakieta nie zostanie złapana w ciągu 150 s albo skończy się paliwo,
- kadłub poniżej szczytu wieży przekroczy \(X = 13\) m (przednia ściana wózka ramion: 14.7 m),
- wysokość spadnie poniżej 110 m,
- \(|\theta|\) w oknie chwytu przekroczy 0.26 rad.

Funkcja celu to średni wynik powiększony o połowę najgorszego, z dodatkową wagą dla idealnego scenariusza belly flopu i jego odporności na rozstrojenie parametrów.

## Uruchamianie

```bash
go test -tags tune -run TestTuneReport ./internal/server -v  # wynik każdego scenariusza
go test -tags tune -run TestTuneTrace  ./internal/server -v  # przebieg domyślnego lotu
go test -tags tune -run TestTuneSearch ./internal/server -v  # przeszukiwanie (~1 min)
```

## Wyniki dla wartości domyślnych

Domyślny scenariusz belly flopu (15 t paliwa) kończy się chwytem po ok. 21 s. Zapłon następuje po 4.7 s, flip trwa ok. 3.4 s, a wysokość ramion jest osiągana po ok. 17 s; domknięcie ramion to ok. 2.5 s w oknie Approach (nie osobny 3 s hover w Lock). Zużycie paliwa wynosi ok. 11 t. Wszystkie 26 scenariuszy kończy się chwytem, scenariusze startu pionowego po ok. 15–31 s.

## Znane ograniczenia

- Start pionowy z wiatrem w stronę wieży (\(W_x \ge 10\) m/s, także ścinany 10 m/s) narusza obrys wieży o 2–8 m: rakieta zbliża się z wiatrem od strony \(-X\), a człon całkujący nie zdąży skompensować zakłócenia przed wejściem poniżej szczytu wieży. W belly flopie te same warunki mieszczą się w limicie z niewielkim zapasem.
- Belly flop z \(X_0 = 0\) wymaga dłuższego dojścia w osi \(X\) po flipie i kończy się z niewielkim zapasem paliwa (ok. 0.2 t).
- Szybkość dojścia w osi \(X\) jest ograniczona autorytetem gimbala przy ciągu zawisu (zob. [regulator boczny](lateral.md#ograniczenia-pasma)).
