package control

import (
	"rocket-sim/internal/rocket"
	"rocket-sim/internal/vec"
	"testing"
)

// TestLateralSoftCatch testuje cały łańcuch regulatorów bocznych + wysokości.
func TestLateralSoftCatch(t *testing.T) {
	r := rocket.NewStarship(vec.Vec2{X: 30, Y: 200}, vec.Vec2{})
	dt := 0.01
	for i := 0; i < 8000; i++ {
		r.Throttle = AltitudeThrottle(
			r.Pos.Y, r.Vel.Y, rocket.TowerHeight,
			r.Mass(), r.MaxThrust, r.Angle, dt,
			DefaultAltitudeConfig,
		)
		desiredVx := LateralDesiredVx(r.Pos.X, DefaultLateralConfig)
		r.AngleCmd = LateralAngleFromVx(r.Vel.X, desiredVx, DefaultLateralConfig)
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
	if v := LateralDesiredVx(200, cfg); v != -DefaultMaxLateralSpeed {
		t.Fatalf("X=200 → powinno saturować do %v, jest %v", -DefaultMaxLateralSpeed, v)
	}
	if v := LateralDesiredVx(-200, cfg); v != DefaultMaxLateralSpeed {
		t.Fatalf("X=-200 → powinno saturować do %v, jest %v", DefaultMaxLateralSpeed, v)
	}
}

// TestLateralAngleFromVx sprawdza znak i saturację komendy kąta.
func TestLateralAngleFromVx(t *testing.T) {
	cfg := DefaultLateralConfig
	// gdy Vx > VxCmd → Angle < 0
	if a := LateralAngleFromVx(10, 0, cfg); a >= 0 {
		t.Fatalf("velX=10, desired=0 → Angle < 0, jest %v", a)
	}
	// Czy saturowanie działa
	if a := LateralAngleFromVx(100, 0, cfg); a != -DefaultMaxTilt {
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
