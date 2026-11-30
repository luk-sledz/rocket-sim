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
		r.GimbalCmd = AttitudeGimbal(r.Angle, r.AngleCmd, r.AngularVel, DefaultAttitudeConfig)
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
	// znak: X>0 → VxCmd < 0
	if v := LateralDesiredVx(40, cfg); v >= 0 {
		t.Fatalf("X=40 → desiredVx powinno być < 0, jest %v", v)
	}
	// saturacja: duży |X| → ±MaxLateralSpeed
	far := 2 * cfg.MaxLateralSpeed / cfg.PosKp // X dwa razy dalej niż punkt nasycenia
	if v := LateralDesiredVx(far, cfg); v != -DefaultMaxLateralSpeed {
		t.Fatalf("X=%v → powinno saturować do %v, jest %v", far, -DefaultMaxLateralSpeed, v)
	}
	if v := LateralDesiredVx(-far, cfg); v != DefaultMaxLateralSpeed {
		t.Fatalf("X=%v → powinno saturować do %v, jest %v", -far, DefaultMaxLateralSpeed, v)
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

// TestAttitudeGimbal sprawdza znak, saturację i człon D regulatora postawy.
func TestAttitudeGimbal(t *testing.T) {
	cfg := DefaultAttitudeConfig
	// chcę kąt większy niż mam → dodatni gimbal
	if g := AttitudeGimbal(0, 0.1, 0, cfg); g <= 0 {
		t.Fatalf("AngleCmd>Angle → Gimbal>0, jest %v", g)
	}
	// saturacja
	if g := AttitudeGimbal(0, 1.0, 0, cfg); g != DefaultMaxGimbalAngle {
		t.Fatalf("duży błąd → %v, oczekiwane %v", g, DefaultMaxGimbalAngle)
	}
	// człon D: przy celu, ale ω>0 → ujemny gimbal (gasi obrót)
	if g := AttitudeGimbal(0.1, 0.1, 0.5, cfg); g >= 0 {
		t.Fatalf("ω>0 przy err=0 → Gimbal<0, jest %v", g)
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

// TestLateralAngleFromVx_AntiWindup sprawdza, że przy stałym dużym błędzie
// całka zatrzymuje się na ±MaxTilt/VelKi zamiast rosnąć bez końca.
func TestLateralAngleFromVx_AntiWindup(t *testing.T) {
	cfg := DefaultLateralConfig
	limit := cfg.MaxTilt / cfg.VelKi
	integ := 0.0
	for i := 0; i < 100000; i++ { // 1000 s błędu 10 m/s → bez clampa całka = 10000
		_, integ = LateralAngleFromVx(10, 0, integ, 0.01, cfg)
	}
	if math.Abs(integ-limit) > 1e-9 {
		t.Fatalf("całka=%v, oczekiwane limit %v", integ, limit)
	}
	// po zmianie znaku błędu całka od razu wychodzi z nasycenia (brak windupu)
	_, integ = LateralAngleFromVx(-10, 0, integ, 0.01, cfg)
	if integ >= limit {
		t.Fatalf("całka powinna spaść poniżej limitu, jest %v", integ)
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
