package rocket

import "math"

// Geometria kadłuba i przeszkód do detekcji kolizji 2D (bez fizyki kontaktu).
// Wieża / podest: AABB zgodne z UI (web/app.js). Plac betonowy nie ma hitboxa —
// to tylko dekoracja; teren to półpłaszczyzna Y≤0.
const (
	// Więcej kadłuba pod COM (−Y przy Angle=0), bliżej wizualnego MODEL_Y_OFFSET.
	HullAft    = -35.0 // m — tył kadłuba względem COM (wzdłuż osi)
	HullNose   = 20.0  // m — dziób względem COM
	HullRadius = 4.5   // m — promień cylindra kadłuba

	TowerTop   = 140.0 // m — pełna wysokość kratownicy (ramiona = TowerHeight)
	TowerFaceX = 18.0  // m — ściana wieży od strony rakiety
	TowerWidth = 15.0  // m — szerokość trzonu w X

	// Podest startowy (pierścień): spód MOUNT_Y=18, wysokość 2.5, R=8.5.
	MountMinX = -8.5
	MountMaxX = 8.5
	MountMinY = 18.0
	MountMaxY = 20.5

	hullTopSlack = 2.0 // m — zapas przy próbkowaniu HullMaxX poniżej szczytu
)

// HullMaxX zwraca najbardziej wysunięty w +X punkt pochylonego kadłuba
// (oś HullAft…HullNose, dyski o promieniu HullRadius — jak HullHitsTower)
// spośród stacji poniżej szczytu wieży (TowerTop + zapas); −Inf gdy cały
// kadłub jest wyżej. Skrajny punkt dysku w +X to cx+HullRadius niezależnie od kąta.
func HullMaxX(x, y, angle float64) float64 {
	sin, cos := math.Sin(angle), math.Cos(angle)
	best := math.Inf(-1)
	top := TowerTop + hullTopSlack
	for s := HullAft; s <= HullNose; s++ {
		if y+s*cos < top {
			best = math.Max(best, x+s*sin+HullRadius)
		}
	}
	return best
}

// circleHitsAABB zwraca true, gdy koło (cx,cy,r) przecina prostokąt [x0,x1]×[y0,y1].
func circleHitsAABB(cx, cy, r, x0, x1, y0, y1 float64) bool {
	dx := cx - clamp(cx, x0, x1)
	dy := cy - clamp(cy, y0, y1)
	return dx*dx+dy*dy <= r*r
}

// HullHitsTower zwraca true, gdy kapsuła kadłuba przecina AABB trzonu wieży
// (X ∈ [TowerFaceX, TowerFaceX+TowerWidth], Y ∈ [0, TowerTop]).
func HullHitsTower(x, y, angle float64) bool {
	sin, cos := math.Sin(angle), math.Cos(angle)
	x0, x1 := TowerFaceX, TowerFaceX+TowerWidth
	for s := HullAft; s <= HullNose; s++ {
		cx := x + s*sin
		cy := y + s*cos
		if circleHitsAABB(cx, cy, HullRadius, x0, x1, 0, TowerTop) {
			return true
		}
	}
	return false
}

// HullHitsGround zwraca true, gdy kapsuła styka się z ziemią (Y≤0)
// lub podestem startowym.
func HullHitsGround(x, y, angle float64) bool {
	sin, cos := math.Sin(angle), math.Cos(angle)
	for s := HullAft; s <= HullNose; s++ {
		cx := x + s*sin
		cy := y + s*cos
		if cy-HullRadius <= 0 {
			return true
		}
		if circleHitsAABB(cx, cy, HullRadius, MountMinX, MountMaxX, MountMinY, MountMaxY) {
			return true
		}
	}
	return false
}

// HitsTower zwraca true, gdy rakieta w bieżącej pozycji i orientacji koliduje z trzonem wieży.
func (r *Rocket) HitsTower() bool {
	return HullHitsTower(r.Pos.X, r.Pos.Y, r.Angle)
}

// HitsGround zwraca true, gdy rakieta w bieżącej pozycji i orientacji koliduje z ziemią lub podestem.
func (r *Rocket) HitsGround() bool {
	return HullHitsGround(r.Pos.X, r.Pos.Y, r.Angle)
}
