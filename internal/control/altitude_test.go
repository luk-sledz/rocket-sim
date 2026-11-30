package control

import (
	"math"
	"rocket-sim/internal/rocket"
	"rocket-sim/internal/vec"
	"testing"
)

func TestAltitudeSoftCatch(t *testing.T) {
	r := rocket.NewStarship(vec.Vec2{Y: 200}, vec.Vec2{})
	dt := 0.01
	for i := 0; i < 4000; i++ { // 40 s
		r.Throttle = AltitudeThrottle(
			r.Pos.Y, r.Vel.Y, rocket.TowerHeight,
			r.Mass(), r.MaxThrust, r.Angle, dt,
			DefaultAltitudeConfig,
		)
		r.Step(dt)
	}
	if !r.Caught(5, 5, 2) {
		t.Fatalf("Y=%.1f Vel.Y=%.2f", r.Pos.Y, r.Vel.Y)
	}
}

// TestAltitudeThrottleLargeAngle sprawdza, że przy dużych kątach (belly flop)
// hover nie wybucha do Inf/NaN, a wynik zostaje w [0, 1].
func TestAltitudeThrottleLargeAngle(t *testing.T) {
	for _, a := range []float64{math.Pi / 2, -math.Pi / 2, 2.0} {
		u := AltitudeThrottle(500, -50, rocket.TowerHeight, 1.5e5, rocket.DefaultMaxThrust, a, 0.005, DefaultAltitudeConfig)
		if math.IsNaN(u) || math.IsInf(u, 0) || u < 0 || u > 1 {
			t.Fatalf("θ=%.3f: u=%v", a, u)
		}
	}
}
