// Program simulator odpala lot w terminalu bez UI: kaskada catch
// (wysokość → boczny → postawa) i log telemetrii co 0.5 s.
//
//	go run ./cmd/simulator
//
// Pełny przebieg z fazami freefall/flip: sesja w internal/server
// albo wizualizacja przez cmd/web.
package main

import (
	"fmt"
	"rocket-sim/internal/control"
	"rocket-sim/internal/rocket"
	"rocket-sim/internal/vec"
)

func main() {
	pos := vec.Vec2{X: -100, Y: 1000}
	vel := vec.Vec2{Y: -100}
	r := rocket.NewStarship(pos, vel)
	dt := 0.01
	t := 0.0
	maxT := 120.0   // limit czasu [s]
	latInteg := 0.0 // całka błędu Vx regulatora bocznego
	hold := 0.0     // czas ciągle w Approach
	for t < maxT {
		r.Throttle = control.AltitudeThrottle(
			r.Pos.Y, r.Vel.Y, rocket.TowerHeight,
			r.Mass(), r.MaxThrust, r.Angle, dt,
			control.DefaultAltitudeConfig,
		)
		desiredVx := control.LateralDesiredVx(r.Pos.X, control.DefaultLateralConfig)
		r.AngleCmd, latInteg = control.LateralAngleFromVx(r.Vel.X, desiredVx, latInteg, dt, control.DefaultLateralConfig)
		r.GimbalCmd = control.AttitudeGimbal(r.Angle, r.AngleCmd, r.AngularVel, r.GimbalAuthority(), control.DefaultAttitudeConfig)
		r.Step(dt)
		t += dt
		// log co 0.5 s
		step := int(t/dt + 0.5)
		if step%50 == 0 {
			fd := r.DragForce()
			fl := r.LiftForce()
			aero := fd.Add(fl).Len()

			fmt.Printf("t=%5.1fs  X=%7.1f  Y=%7.1f  Vx=%6.2f  Vy=%6.2f  thr=%.2f  fuel=%.0f  angle=%6.2f  gimbal=%.2f  aero=%.2f  Fd=(%8.0f,%8.0f)  Fl=(%8.0f,%8.0f)  Cd=%.2f  Cl=%.2f\n",
				t, r.Pos.X, r.Pos.Y, r.Vel.X, r.Vel.Y, r.Throttle, r.Fuel, r.Angle, r.GimbalAngle,
				aero, fd.X, fd.Y, fl.X, fl.Y, r.DragCoeff(), r.LiftCoeff())
		}
		if r.InApproach() {
			hold += dt
			if hold >= rocket.ArmCloseTime && r.InLock() {
				fmt.Printf("CAUGHT @ t=%.1fs  X=%.2f  Y=%.2f  Vx=%.2f  Vy=%.2f  angle=%.2f\n", t, r.Pos.X, r.Pos.Y, r.Vel.X, r.Vel.Y, r.Angle)
				return
			}
		} else {
			hold = 0
		}
		if !r.Alive() {
			fmt.Println("CRASH (Y=0)")
			return
		}
		if r.HitsTower() {
			fmt.Printf("CRASH (tower)  X=%.2f  Y=%.2f  angle=%.2f\n", r.Pos.X, r.Pos.Y, r.Angle)
			return
		}
		if r.HitsGround() {
			fmt.Printf("CRASH (ground)  X=%.2f  Y=%.2f  angle=%.2f\n", r.Pos.X, r.Pos.Y, r.Angle)
			return
		}
	}
	fmt.Printf("TIMEOUT  X=%.1f  Y=%.1f  Vx=%.2f  Vy=%.2f  angle=%.2f\n", r.Pos.X, r.Pos.Y, r.Vel.X, r.Vel.Y, r.Angle)
}
