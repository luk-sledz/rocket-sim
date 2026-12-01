# Kolizje 2D (hitboxy)

Dokument opisuje detekcję zderzenia kadłuba z trzonem wieży, ziemią i podestem startowym. **Bez fizyki kontaktu** — przecięcie kształtów kończy lot (`crashed`), symulacja się zatrzymuje.

**Implementacja:** [`internal/rocket/collide.go`](../../internal/rocket/collide.go); warunek w [`Session.Tick`](../../internal/server/session.go) oraz CLI [`cmd/simulator`](../../cmd/simulator/main.go).

## Zakres

| Uwzględnione | Poza zakresem |
|--------------|---------------|
| Kapsuła kadłuba vs AABB trzonu wieży | Ramiona / wózek Mechazilli |
| Ziemia `Y ≤ 0` (najniższy punkt kapsuły) | Odbicia, tarcie, deformacje |
| Podest startowy (AABB pierścienia) | Plac betonowy (tylko dekoracja UI) |
| Pose przy uderzeniu bez clampu pozycji (oprócz COM w `Step` przy `Y < 0`) | Fundament wieży jako osobny kształt |

## Geometria

### Kadłub

Oś ciała względem COM: \(s \in [\mathtt{HullAft},\ \mathtt{HullNose}] = [-35,\ +20]\) m, promień \(\mathtt{HullRadius} = 4.5\) m. Kąt `Angle = 0` → dziób w \(+Y\) (więcej kadłuba pod COM, bliżej wizualnego offsetu modelu).

Próbkowanie dysków wzdłuż osi (co 1 m) — przybliżenie kapsuły 2D.

### Wieża

AABB trzonu (zgodne z UI: `FACE_X`, `TOWER_W`, `TOWER_HEIGHT`):

| Stała | Wartość | Znaczenie |
|-------|---------|-----------|
| `TowerFaceX` | 18 m | ściana od strony rakiety |
| `TowerWidth` | 15 m | szerokość w \(X\) → AABB do \(X = 33\) |
| `TowerTop` | 140 m | szczyt kratownicy |
| `TowerHeight` | 125 m | wysokość ramion / okno chwytu (osobna stała) |

\(X \in [18,\ 33]\), \(Y \in [0,\ 140]\).

### Ziemia i podest

| Przeszkoda | Kształt | Stałe (jak UI) |
|------------|---------|----------------|
| Ziemia | półpłaszczyzna \(Y \le 0\) | dół dysku: `cy - HullRadius ≤ 0` |
| Podest startowy | AABB pierścienia | `X ∈ [-8.5,\ 8.5]`, `Y ∈ [18,\ 20.5]` |

`Alive()` nadal oznacza `Pos.Y > 0` (COM); crash przy kontakcie kadłuba z terenem robi `HullHitsGround`, więc wybuch następuje zanim COM dojdzie do zera.

## Detekcja

- **`HullHitsTower` / `HitsTower`:** koło vs AABB wieży.
- **`HullHitsGround` / `HitsGround`:** ziemia / podest.
- **`HullMaxX`:** envelope w \(+X\) poniżej szczytu wieży — testy prześwitu / tuner (`hullClearX = 13`), nie warunek crashu.
- Po `Step` w `Tick`: `!Alive() || HitsTower() || HitsGround()` → `crashed`, `running = false`.

Legalny Lock (`|X| \le 5` m przy niemal pionie) nie przecina AABB wieży przy `TowerFaceX = 18`. Model Approach/Lock: [docs/control/README.md](../control/README.md#soft-catch-approach--lock).
