package rocket

import (
	"math"
	"rocket-sim/internal/vec"
	"testing"
)

// TestStepFreeFall testuje spadek swobodny rakiety
func TestStepFreeFall(t *testing.T) {
	r := New(vec.Vec2{Y: 100}, vec.Vec2{}, DefaultDryMass, DefaultFuel, DefaultMaxThrust, DefaultIsp)
	for i := 0; i < 100; i++ {
		r.Step(0.01) // łącznie 1 s
	}
	// po 1 s: Vel.Y ≈ -9.81, Pos.Y ≈ 100 - 0.5*9.81
	if r.Vel.Y >= 0 {
		t.Errorf("przy spadku Vel.Y powinno być < 0, jest %v", r.Vel.Y)
	}
}

// TestStepThrustUp testuje przyspieszanie rakiety w górę
func TestStepThrustUp(t *testing.T) {
	r := NewStarship(vec.Vec2{Y: 100}, vec.Vec2{})
	r.Throttle = 1
	for i := 0; i < 100; i++ {
		r.Step(0.01) // 1 s
	}
	if r.Vel.Y <= 0 {
		t.Errorf("przy pełnym ciągu Vel.Y powinno być > 0, jest %v", r.Vel.Y)
	}
}

// TestCaught testuje ciasne okno blokady (lock).
func TestCaught(t *testing.T) {
	// OK: przy ramionach, prawie stoi
	r := NewStarship(vec.Vec2{Y: TowerHeight}, vec.Vec2{})
	if !r.Caught(2, 2, 1) {
		t.Fatal("Y=TowerHeight, Vel=0 → powinno być Caught")
	}
	if !r.InLock() {
		t.Fatal("domyślny lock przy Y=TowerHeight, Vel=0")
	}
	// za nisko
	r.Pos.Y = 50
	r.Vel = vec.Vec2{}
	if r.Caught(2, 2, 1) {
		t.Fatal("Y=50 → nie powinno być Caught")
	}
	// dobra wysokość, za duża prędkość
	r.Pos.Y = TowerHeight
	r.Vel = vec.Vec2{Y: -5} // |−5| > maxSpeed=1
	if r.Caught(2, 2, 1) {
		t.Fatal("za szybki przelot → nie powinno być Caught")
	}
}

// TestInApproach: duże okno podejścia vs poza nim / za szybko.
func TestInApproach(t *testing.T) {
	r := NewStarship(vec.Vec2{X: 0, Y: TowerHeight + 20}, vec.Vec2{Y: -3})
	if !r.InApproach() {
		t.Fatal("Y=TowerHeight+20, wolno → InApproach")
	}
	if r.InLock() {
		t.Fatal("Y=TowerHeight+20 → nie InLock")
	}
	r.Pos.Y = ApproachYMax + 1
	if r.InApproach() {
		t.Fatal("powyżej ApproachYMax → brak Approach")
	}
	r.Pos.Y = TowerHeight + 20
	r.Vel.Y = -(ApproachMaxVy + 1)
	if r.InApproach() {
		t.Fatal("za duża |Vy| → brak Approach")
	}
}

func TestStepThrustAngled(t *testing.T) {
	r := NewStarship(vec.Vec2{Y: 100}, vec.Vec2{})
	r.Throttle = 1
	r.Angle = math.Pi / 2 //ciąg w +X
	r.GimbalAngle = 0
	r.AngularVel = 0
	for i := 0; i < 100; i++ {
		r.Step(0.01)
	}
	if r.Vel.X <= 0 {
		t.Errorf("przy Angle=π/2 Vel.X powinno być > 0, jest %v", r.Vel.X)
	}
}

// testuje znak momentu siły od wychylonego ciągu (dysza za środkiem masy: +δ → −ω)
func TestStepGimbalTorqueSign(t *testing.T) {
	r := NewStarship(vec.Vec2{Y: 100}, vec.Vec2{})
	r.Throttle = 1
	r.Angle = 0
	r.AngularVel = 0
	r.GimbalCmd = 0.1
	r.GimbalAngle = 0.1
	for i := 0; i < 50; i++ {
		r.Step(0.01)
	}
	if r.AngularVel >= 0 || r.Angle >= 0 {
		t.Fatalf("+gimbal powinno dać −ω i −Angle; ω=%v Angle=%v",
			r.AngularVel, r.Angle)
	}
}

// testuje czy rakieta nie obraca się gdy gimbal jest 0
func TestStepZeroGimbalNoTorque(t *testing.T) {
	r := NewStarship(vec.Vec2{Y: 100}, vec.Vec2{})
	r.Throttle = 1
	r.Angle = 0.05
	r.AngularVel = 0
	angle0 := r.Angle
	r.GimbalCmd = 0
	r.GimbalAngle = 0
	r.Step(0.01)
	if math.Abs(r.Angle-angle0) > 1e-12 || math.Abs(r.AngularVel) > 1e-12 {
		t.Fatalf("gimbal=0, ω=0 → brak obrotu; Angle=%v ω=%v", r.Angle, r.AngularVel)
	}
}

// testuje czy przesunięcie gimbala jest ograniczone
func TestStepGimbalRateLimit(t *testing.T) {
	r := NewStarship(vec.Vec2{Y: 100}, vec.Vec2{})
	r.GimbalAngle = 0
	r.GimbalCmd = 0.20 // skok na max
	dt := 0.01
	r.Step(dt)
	maxDelta := DefaultMaxGimbalRate * dt         // 0.01
	if math.Abs(r.GimbalAngle-maxDelta) > 1e-12 { //
		t.Fatalf("oczekiwane GimbalAngle=%v, jest %v", maxDelta, r.GimbalAngle)
	}
}

// testuje czy przy Vel=0 siła aero jest dokładnie zerowa
func TestAeroForceZeroVel(t *testing.T) {
	r := NewStarship(vec.Vec2{Y: 100}, vec.Vec2{}) //zerowy wektor prędkości
	f := r.AeroForce()
	if f.X != 0 || f.Y != 0 {
		t.Fatalf("Vel=0 → AeroForce powinno być {0,0}, jest %v", f)
	}
}

// testuje znak AeroForce przy Vel≠0 (Cl=0 → przeciwny do Vel)
func TestAeroForceOpposesVel(t *testing.T) {
	r := NewStarship(vec.Vec2{Y: 1000}, vec.Vec2{X: 30, Y: -100})
	f := r.AeroForce()
	if f.X >= 0 || f.Y <= 0 {
		t.Fatalf("aero powinno być przeciwne do Vel; F=%v Vel=%v", f, r.Vel)
	}
}

// TestDragCoeffVsAttack: przy tym samym |Vel| bok (α≈π/2) → większy |AeroForce| niż lot osiowy.
func TestDragCoeffVsAttack(t *testing.T) {
	const speed = 80.0

	// osiowo: Angle=0, Vel w dół → α=π → Cd≈Cd0
	axial := NewStarship(vec.Vec2{Y: 1000}, vec.Vec2{Y: -speed})
	axial.Angle = 0

	// bok: Angle=0, Vel w +X → α=π/2 → Cd≈Cd90
	side := NewStarship(vec.Vec2{Y: 1000}, vec.Vec2{X: speed})
	side.Angle = 0

	cdAxial := axial.DragCoeff()
	cdSide := side.DragCoeff()
	if math.Abs(cdAxial-DefaultDragCd) > 1e-9 {
		t.Fatalf("osiowo Cd=%v, oczekiwane %v", cdAxial, DefaultDragCd)
	}
	if math.Abs(cdSide-DefaultDragCd90) > 1e-9 {
		t.Fatalf("bok Cd=%v, oczekiwane %v", cdSide, DefaultDragCd90)
	}

	fAxial := axial.AeroForce().Len()
	fSide := side.AeroForce().Len()
	if fSide <= fAxial {
		t.Fatalf("bok powinien dawać większą |F|; osiowo=%v bok=%v", fAxial, fSide)
	}
}

// TestLiftCoeffVsAttack: Cl=0 na krańcach; max przy α=π/4; Fl w +X przy tym setupie.
func TestLiftCoeffVsAttack(t *testing.T) {
	const speed = 80.0
	wantMax := 0.5 * (DefaultDragCd90 - DefaultDragCd)

	// α=π (dziób +Y, Vel w dół) → Cl=0
	axial := NewStarship(vec.Vec2{Y: 1000}, vec.Vec2{Y: -speed})
	axial.Angle = 0
	if cl := axial.LiftCoeff(); math.Abs(cl) > 1e-9 {
		t.Fatalf("α=π → Cl≈0, jest %v", cl)
	}

	// α=π/2 (dziób +Y, Vel w +X) → Cl=0
	side := NewStarship(vec.Vec2{Y: 1000}, vec.Vec2{X: speed})
	side.Angle = 0
	if cl := side.LiftCoeff(); math.Abs(cl) > 1e-9 {
		t.Fatalf("α=π/2 → Cl≈0, jest %v", cl)
	}

	// α=π/4 (Angle=π/4, Vel w −Y) → Cl = +½(Cd90−Cd0)
	lift := NewStarship(vec.Vec2{Y: 1000}, vec.Vec2{Y: -speed})
	lift.Angle = math.Pi / 4
	if cl := lift.LiftCoeff(); math.Abs(cl-(-wantMax)) > 1e-9 {
		t.Fatalf("α=π/4 → Cl=%v, oczekiwane %v", cl, wantMax)
	}

	// znak Fl: û_vel≈(0,-1), û_perp≈(+1,0), Cl>0 → wkład liftu w +X
	f := lift.AeroForce()
	if f.X >= 0 {
		t.Fatalf("oczekiwane Fx<0; F=%v", f)
	}
}

// TestAeroWindMatchesVel: gdy rakieta płynie z wiatrem (Vel == Wind), V_rel = 0 → brak aero.
func TestAeroWindMatchesVel(t *testing.T) {
	r := NewStarship(vec.Vec2{Y: 500}, vec.Vec2{X: 10, Y: 0})
	r.Wind = vec.Vec2{X: 10, Y: 0}
	if f := r.AeroForce(); f.Len() != 0 {
		t.Fatalf("Vel==Wind → AeroForce powinno być 0, jest %+v", f)
	}
}

// TestAeroWindPushesSideways: stojąca rakieta w wietrze +X dostaje siłę w +X.
func TestAeroWindPushesSideways(t *testing.T) {
	r := NewStarship(vec.Vec2{Y: 500}, vec.Vec2{})
	r.Wind = vec.Vec2{X: 10, Y: 0}
	if f := r.AeroForce(); f.X <= 0 {
		t.Fatalf("wiatr +X powinien pchać w +X, AeroForce.X=%v", f.X)
	}
}

// TestAirDensityAtProfile: ρ(0)=ρ₀, ρ(H)=ρ₀/e, h≤0 → ρ₀.
func TestAirDensityAtProfile(t *testing.T) {
	if got := AirDensityAt(0); math.Abs(got-AirDensitySeaLevel) > 1e-12 {
		t.Fatalf("ρ(0)=%v, oczekiwane %v", got, AirDensitySeaLevel)
	}
	wantH := AirDensitySeaLevel / math.E
	if got := AirDensityAt(AirDensityScaleH); math.Abs(got-wantH) > 1e-9 {
		t.Fatalf("ρ(H)=%v, oczekiwane %v", got, wantH)
	}
	if got := AirDensityAt(-10); got != AirDensitySeaLevel {
		t.Fatalf("ρ(h<0)=%v, oczekiwane ρ₀=%v", got, AirDensitySeaLevel)
	}
}

// TestAeroForceScalesWithDensity: ta sama |v_rel|, |F| ~ ρ(h).
func TestAeroForceScalesWithDensity(t *testing.T) {
	const speed = 80.0
	low := NewStarship(vec.Vec2{Y: 0}, vec.Vec2{Y: -speed})
	high := NewStarship(vec.Vec2{Y: AirDensityScaleH}, vec.Vec2{Y: -speed})
	fLow := low.AeroForce().Len()
	fHigh := high.AeroForce().Len()
	if fLow <= 0 || fHigh <= 0 {
		t.Fatalf("oczekiwane |F|>0; low=%v high=%v", fLow, fHigh)
	}
	ratio := fHigh / fLow
	want := 1 / math.E
	if math.Abs(ratio-want) > 1e-9 {
		t.Fatalf("|F|(H)/|F|(0)=%v, oczekiwane 1/e=%v", ratio, want)
	}
}

// TestStepNoFuelZerosThrottle: bez paliwa Step zeruje Throttle (UI nie pokazuje płomienia).
func TestStepNoFuelZerosThrottle(t *testing.T) {
	r := NewStarship(vec.Vec2{Y: 100}, vec.Vec2{})
	r.Fuel = 0
	r.Throttle = 1
	r.Step(0.01)
	if r.Throttle != 0 {
		t.Fatalf("Fuel=0 → Throttle powinno być 0, jest %v", r.Throttle)
	}
}

// TestHullHitsTowerMiss: pionowy kadłub w oknie chwytu nie przecina AABB wieży.
func TestHullHitsTowerMiss(t *testing.T) {
	if HullHitsTower(0, TowerHeight, 0) {
		t.Fatal("X=0, Y=TowerHeight, θ=0 → brak kolizji z wieżą")
	}
	if HullHitsTower(-40, 80, 0) {
		t.Fatal("po lewej stronie wieży → brak kolizji")
	}
}

// TestHullHitsTowerHit: kadłub nachylony / blisko ściany przecina AABB.
func TestHullHitsTowerHit(t *testing.T) {
	// COM tuż przed ścianą, pion — promień 4.5 wchodzi w X≥18.
	if !HullHitsTower(TowerFaceX-2, 80, 0) {
		t.Fatal("COM przy ścianie wieży → kolizja")
	}
	// Belly flop w stronę wieży: długi kadłub sięga AABB.
	if !HullHitsTower(0, 80, -math.Pi/2) {
		t.Fatal("poziomy kadłub od X=0 w +X → kolizja z wieżą")
	}
}

// TestHullMaxXEnvelope: envelope = max(cx) + HullRadius (pełny dysk, jak HullHitsTower).
func TestHullMaxXEnvelope(t *testing.T) {
	got := HullMaxX(0, 80, 0)
	want := HullRadius
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("θ=0: HullMaxX=%v, oczekiwane %v", got, want)
	}
	// θ=−π/2: oś w −X; max cx = x + HullAft·sin = −HullAft (s=HullAft), + r.
	got = HullMaxX(0, 80, -math.Pi/2)
	want = -HullAft + HullRadius // 35 + 4.5
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("θ=-π/2: HullMaxX=%v, oczekiwane %v", got, want)
	}
	// Stary wzór r|cos θ| dawałby tu −HullAft (bez promienia).
	if math.Abs(got-(-HullAft)) < 1e-9 {
		t.Fatal("θ=-π/2: envelope bez promienia — regresja prostokątnego wzoru")
	}
}

// TestHullHitsGroundMiss: kadłub wysoko nad ziemią / poza podestem.
func TestHullHitsGroundMiss(t *testing.T) {
	if HullHitsGround(0, TowerHeight, 0) {
		t.Fatal("w oknie chwytu → brak kolizji z terenem")
	}
	// Nad podestem (aft wyraźnie powyżej MountMaxY + HullRadius).
	if HullHitsGround(0, 80, 0) {
		t.Fatal("COM Y=80 pionowo → brak kontaktu z ziemią/podestem")
	}
}

// TestHullHitsGroundHit: kontakt z ziemią (Y≤0) i podestem.
func TestHullHitsGroundHit(t *testing.T) {
	// Pion: dół kapsuły = Y + HullAft − HullRadius na Y=0.
	yGnd := -HullAft + HullRadius // 39.5
	if !HullHitsGround(0, yGnd, 0) {
		t.Fatal("dół na Y=0 → kolizja z ziemią")
	}
	// Aft na wysokości pierścienia podestu.
	if !HullHitsGround(0, MountMinY-HullAft, 0) {
		t.Fatal("aft w AABB podestu → kolizja")
	}
}
