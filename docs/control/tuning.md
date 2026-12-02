# Strojenie i wyniki

Kod: `internal/server/tune_test.go` (build tag `tune`).

## Metoda

Nastawy wszystkich regulatorów i parametry flipu dobrano przeszukiwaniem losowym z malejącym rozrzutem wokół najlepszych kandydatów. Wysokość zapłonu nie jest strojona (600 m), ponieważ przy wysokim zapłonie optymalizator usuwa fazę swobodnego spadku. Każdy kandydat jest oceniany na zestawie scenariuszy mieszczących się w zakresach konfiguracji:

- 15 scenariuszy startu pionowego (`VerticalIC`): wiatr stały ±10 i ±15 m/s, ścinany 10 m/s, porywisty 15 m/s, różne położenia, prędkości i wysokości początkowe;
- 11 scenariuszy belly flopu (`BellyFlopIC`): te same rodzaje wiatru, położenie i wysokość początkowa.

Wynikiem scenariusza jest czas do chwytu. Scenariusz uznaje się za nieudany, jeśli:

- rakieta nie zostanie złapana w ciągu 150 s albo skończy się paliwo,
- kadłub poniżej szczytu wieży przekroczy $X = 13$ m (przednia ściana wózka ramion: 14.7 m),
- wysokość spadnie poniżej 110 m,
- $|\theta|$ w oknie chwytu przekroczy 0.26 rad.

Funkcja celu to średni wynik powiększony o połowę najgorszego, z dodatkową wagą dla idealnego scenariusza belly flopu i jego odporności na rozstrojenie parametrów.

## Uruchamianie

```bash
go test -tags tune -run TestTuneReport ./internal/server -v  # wynik każdego scenariusza
go test -tags tune -run TestTuneTrace  ./internal/server -v  # przebieg domyślnego lotu
go test -tags tune -run TestTuneSearch ./internal/server -v  # przeszukiwanie (~1 min)
```

## Wyniki dla wartości domyślnych

Domyślny scenariusz belly flopu (15 t paliwa) kończy się chwytem po ok. 18.7 s. Zapłon następuje po 4.7 s, flip trwa ok. 3.4 s, okno Approach jest osiągane po ok. 16 s, a domknięcie ramion zajmuje 2.5 s. Zużycie paliwa wynosi ok. 10 t.

Chwytem kończą się 24 z 26 scenariuszy: wszystkie 11 scenariuszy belly flopu (po ok. 14–34 s) i 13 z 15 scenariuszy startu pionowego (po ok. 13–29 s).

## Znane ograniczenia

- Start pionowy z silnym wiatrem w stronę wieży (stały $W_x = 15$ m/s oraz ścinany 10 m/s) kończy się zderzeniem rufy ze szczytem wieży na wysokości ok. 180 m: rakieta zbliża się z wiatrem od strony $-X$, a człon całkujący nie zdąży skompensować zakłócenia przed zejściem poniżej szczytu wieży. Przy stałym $W_x = 10$ m/s chwyt się udaje, ale kadłub przekracza limit prześwitu ($X \approx 17$ m przy limicie 13 m).
- Belly flop z wiatrem ścinanym 10 m/s kończy się chwytem z przekroczonym limitem prześwitu ($X \approx 14.7$ m).
- Belly flop z $X_0 = 0$ wymaga dłuższego dojścia w osi $X$ po flipie: chwyt następuje po ok. 23 s, z pochyleniem w oknie chwytu bliskim tolerancji ramion (0.22 rad) i zapasem paliwa ok. 2.8 t.
- Szybkość dojścia w osi $X$ jest ograniczona autorytetem gimbala przy ciągu zawisu (zob. [regulator boczny](lateral.md#ograniczenia-pasma)).
