package control

import (
	"math"
	"rocket-sim/internal/rocket"
	"rocket-sim/internal/vec"
	"testing"
)

// TestLateralSoftCatch testuje cały łańcuch regulatorów bocznych + wysokości.
func TestLateralSoftCatch(t *testing.T) {
	r := rocket.NewStarship(vec.Vec2{X: 30, Y: 200}, vec.Vec2{})
	dt := 0.01
	latInteg := 0.0
	for i := 0; i < 8000; i++ {
		r.Throttle = AltitudeThrottle(
			r.Pos.Y, r.Vel.Y, rocket.TowerHeight,
			r.Mass(), r.MaxThrust, r.Angle, dt,
			DefaultAltitudeConfig,
		)
		desiredVx := LateralDesiredVx(r.Pos.X, DefaultLateralConfig)
		r.AngleCmd, latInteg = LateralAngleFromVx(r.Vel.X, desiredVx, latInteg, dt, DefaultLateralConfig)
		r.GimbalCmd = AttitudeGimbal(r.Angle, r.AngleCmd, r.AngularVel, r.GimbalAuthority(), DefaultAttitudeConfig)
		r.Step(dt)
		if r.Caught(5, 5, 2) {
			return
		}
	}
	if !r.Caught(5, 5, 2) {
		t.Fatalf("X=%.2f Y=%.2f Vx=%.2f Vy=%.2f", r.Pos.X, r.Pos.Y, r.Vel.X, r.Vel.Y)
	}
}

// TestLateralDesiredVx sprawdza znak i saturację desiredVx względem X.
func TestLateralDesiredVx(t *testing.T) {
	cfg := DefaultLateralConfig
	if v := LateralDesiredVx(40, cfg); v >= 0 {
		t.Fatalf("X=40 → desiredVx powinno być < 0, jest %v", v)
	}
	cfg.BrakeAccel = 0
	far := 2 * cfg.MaxLateralSpeed / cfg.PosKp
	if v := LateralDesiredVx(far, cfg); v != -cfg.MaxLateralSpeed {
		t.Fatalf("X=%v → powinno saturować do %v, jest %v", far, -cfg.MaxLateralSpeed, v)
	}
	if v := LateralDesiredVx(-far, cfg); v != cfg.MaxLateralSpeed {
		t.Fatalf("X=%v → powinno saturować do %v, jest %v", -far, cfg.MaxLateralSpeed, v)
	}
}

// TestLateralDesiredVxBrakeProfile sprawdza limit √(2·a·|X|) profilu hamowania.
func TestLateralDesiredVxBrakeProfile(t *testing.T) {
	cfg := DefaultLateralConfig
	for _, x := range []float64{50, 200, 1000} {
		want := math.Min(math.Min(cfg.PosKp*x, cfg.MaxLateralSpeed), math.Sqrt(2*cfg.BrakeAccel*x))
		if v := LateralDesiredVx(x, cfg); math.Abs(v+want) > 1e-12 {
			t.Fatalf("X=%v → %v, oczekiwane %v", x, v, -want)
		}
	}
}

// TestLateralAngleFromVx sprawdza znak i saturację komendy kąta.
func TestLateralAngleFromVx(t *testing.T) {
	cfg := DefaultLateralConfig
	// gdy Vx > VxCmd → Angle < 0
	if a, _ := LateralAngleFromVx(10, 0, 0, 0.01, cfg); a >= 0 {
		t.Fatalf("velX=10, desired=0 → Angle < 0, jest %v", a)
	}
	// Czy saturowanie działa
	if a, _ := LateralAngleFromVx(100, 0, 0, 0.01, cfg); a != -DefaultMaxTilt {
		t.Fatalf("duży błąd → Angle=%v, oczekiwane %v", a, -DefaultMaxTilt)
	}
}

// TestAttitudeGimbal sprawdza znak (dysza za środkiem masy), saturację i człon D.
func TestAttitudeGimbal(t *testing.T) {
	cfg := DefaultAttitudeConfig
	const authority = 1.0
	if g := AttitudeGimbal(0, 0.1, 0, authority, cfg); g >= 0 {
		t.Fatalf("AngleCmd>Angle → Gimbal<0, jest %v", g)
	}
	if g := AttitudeGimbal(0, 1.0, 0, authority, cfg); g != -DefaultMaxGimbalAngle {
		t.Fatalf("duży błąd → %v, oczekiwane %v", g, -DefaultMaxGimbalAngle)
	}
	if g := AttitudeGimbal(0.1, 0.1, 0.5, authority, cfg); g <= 0 {
		t.Fatalf("ω>0 przy e=0 → Gimbal>0, jest %v", g)
	}
}

// TestAttitudeGimbalScheduling sprawdza, że mniejszy autorytet daje większe
// wychylenie przy tym samym błędzie (ε = A·sin δ jest stałe).
func TestAttitudeGimbalScheduling(t *testing.T) {
	cfg := DefaultAttitudeConfig
	lo := AttitudeGimbal(0, 0.01, 0, 2, cfg)
	hi := AttitudeGimbal(0, 0.01, 0, 4, cfg)
	if math.Abs(2*math.Sin(lo)-4*math.Sin(hi)) > 1e-12 {
		t.Fatalf("ε różne: A=2 → δ=%v, A=4 → δ=%v", lo, hi)
	}
}

// TestAttitudeGimbalBrakeLimit sprawdza, że przy dużym błędzie i prędkości kątowej
// równej limitowi hamowania regulator nie przyspiesza już obrotu.
func TestAttitudeGimbalBrakeLimit(t *testing.T) {
	cfg := DefaultAttitudeConfig
	const authority, e = 1.0, 0.5
	epsMax := authority * math.Sin(cfg.MaxGimbalAngle)
	wLim := math.Sqrt(2 * attBrakeMargin * epsMax * e)
	if g := AttitudeGimbal(0, e, wLim, authority, cfg); math.Abs(g) > 1e-9 {
		t.Fatalf("ω = ω_lim → Gimbal≈0, jest %v", g)
	}
}

// TestLateralAngleFromVx_KiZeroIsP sprawdza, że VelKi=0 daje sam P:
// komenda to -VelKp·błąd, a całka jest zerowana (nawet gdy wejściowa ≠ 0).
func TestLateralAngleFromVx_KiZeroIsP(t *testing.T) {
	cfg := DefaultLateralConfig
	cfg.VelKi = 0
	a, integ := LateralAngleFromVx(1, 0, 5.0, 0.01, cfg) // błąd = 1 m/s, stara całka 5
	if want := -cfg.VelKp * 1; a != want {
		t.Fatalf("Ki=0 → angle=%v, oczekiwane %v", a, want)
	}
	if integ != 0 {
		t.Fatalf("Ki=0 → całka powinna być 0, jest %v", integ)
	}
}

// TestLateralAngleFromVx_IntegZone sprawdza, że poza strefą |e| ≤ IntegZone
// całka się nie zmienia.
func TestLateralAngleFromVx_IntegZone(t *testing.T) {
	cfg := DefaultLateralConfig
	_, integ := LateralAngleFromVx(cfg.IntegZone+1, 0, 0.3, 0.01, cfg)
	if integ != 0.3 {
		t.Fatalf("poza strefą całka=%v, oczekiwane 0.3", integ)
	}
	_, integ = LateralAngleFromVx(cfg.IntegZone/2, 0, 0.3, 0.01, cfg)
	if integ <= 0.3 {
		t.Fatalf("w strefie całka powinna rosnąć, jest %v", integ)
	}
}

// TestLateralAngleFromVx_AntiWindup sprawdza, że przy długotrwałym błędzie
// całka zatrzymuje się na granicy nasycenia wyjścia zamiast rosnąć bez końca.
func TestLateralAngleFromVx_AntiWindup(t *testing.T) {
	cfg := DefaultLateralConfig
	const e = 1.0
	integ := 0.0
	for i := 0; i < 100000; i++ {
		_, integ = LateralAngleFromVx(e, 0, integ, 0.01, cfg)
	}
	sat := (cfg.MaxTilt - cfg.VelKp*e) / cfg.VelKi
	if integ > sat+e*0.01 || integ < sat-e*0.01 {
		t.Fatalf("całka=%v, oczekiwane ≈ %v", integ, sat)
	}
	_, next := LateralAngleFromVx(-e, 0, integ, 0.01, cfg)
	if next >= integ {
		t.Fatalf("po zmianie znaku błędu całka powinna maleć: %v → %v", integ, next)
	}
}

// simulateLateral1D symuluje prosty model x” = g·angleCmd + aDist
// (kąt = komenda, stałe zakłócenie aDist [m/s²]) i zwraca końcowe X.
func simulateLateral1D(cfg LateralConfig, aDist float64) float64 {
	const g, dt = 9.81, 0.01
	x, vx, integ := 0.0, 0.0, 0.0
	for i := 0; i < 60000; i++ { // 600 s
		desiredVx := LateralDesiredVx(x, cfg)
		var angle float64
		angle, integ = LateralAngleFromVx(vx, desiredVx, integ, dt, cfg)
		vx += (g*angle + aDist) * dt
		x += vx * dt
	}
	return x
}

// TestLateralAngleFromVx_RemovesOffset pokazuje sens członu I: przy stałym
// zakłóceniu (≈ wiatr 10 m/s → θ_eq≈0.02 rad) sam P zostawia uchyb ≈1 m,
// a PI sprowadza X do zera.
func TestLateralAngleFromVx_RemovesOffset(t *testing.T) {
	aDist := 9.81 * 0.02

	pOnly := DefaultLateralConfig
	pOnly.VelKi = 0
	if x := simulateLateral1D(pOnly, aDist); math.Abs(x) < 0.5 {
		t.Fatalf("sam P powinien zostawić uchyb ≈1 m, jest X=%v", x)
	}
	if x := simulateLateral1D(DefaultLateralConfig, aDist); math.Abs(x) > 0.05 {
		t.Fatalf("PI powinien usunąć uchyb, jest X=%v", x)
	}
}
