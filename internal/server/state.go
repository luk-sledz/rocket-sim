package server

import "rocket-sim/internal/rocket"

// StateMsg to telemetria wysyłana do przeglądarki (~60 Hz).
// Zawiera stan kinematyki, sterowania, aero i flagi misji —
// bez zmiany dynamiki, tylko ekspozycja danych do UI/wykresów.
type StateMsg struct {
	T             float64 `json:"t"`             // czas symulacji [s]
	X             float64 `json:"x"`             // pozycja pozioma [m]
	Y             float64 `json:"y"`             // wysokość [m]
	Vx            float64 `json:"vx"`            // prędkość pozioma [m/s]
	Vy            float64 `json:"vy"`            // prędkość pionowa [m/s]
	Speed         float64 `json:"speed"`         // |Vel| [m/s]
	Angle         float64 `json:"angle"`         // nachylenie [rad], 0 = pionowo (+Y)
	AngularVel    float64 `json:"angularVel"`    // prędkość kątowa ω [rad/s]
	Gimbal        float64 `json:"gimbal"`        // kąt gimbala [rad]
	Throttle      float64 `json:"throttle"`      // zadanie ciągu 0..1
	Fuel          float64 `json:"fuel"`          // paliwo [kg]
	Aero          float64 `json:"aero"`          // |Fd+Fl| [N]
	Fd            float64 `json:"fd"`            // |siła oporu| [N]
	Fl            float64 `json:"fl"`            // |siła nośna| [N]
	Cd            float64 `json:"cd"`            // współczynnik oporu Cd(α)
	Cl            float64 `json:"cl"`            // współczynnik nośnej Cl(α)
	WindX         float64 `json:"windX"`         // wiatr boczny Wx [m/s], + = w prawo (+X)
	Phase         string  `json:"phase"`         // faza lotu: freefall | flip | catch
	Catching      bool    `json:"catching"`      // w oknie Approach, ramiona się zamykają
	CatchProgress float64 `json:"catchProgress"` // 0…1 postęp zamykania ramion
	Caught        bool    `json:"caught"`
	Crashed       bool    `json:"crashed"`
}

// Snapshot buduje StateMsg z aktualnego stanu rakiety i flag sesji.
// Siły aerodynamiczne liczy metodami rocket.Rocket, bez wpływu na stan symulacji.
func Snapshot(r *rocket.Rocket, t float64, phase Phase, catching, caught, crashed bool, catchProgress float64) StateMsg {
	fd := r.DragForce()
	fl := r.LiftForce()
	return StateMsg{
		T:             t,
		X:             r.Pos.X,
		Y:             r.Pos.Y,
		Vx:            r.Vel.X,
		Vy:            r.Vel.Y,
		Speed:         r.Vel.Len(),
		Angle:         r.Angle,
		AngularVel:    r.AngularVel,
		Gimbal:        r.GimbalAngle,
		Throttle:      r.Throttle,
		Fuel:          r.Fuel,
		Aero:          fd.Add(fl).Len(),
		Fd:            fd.Len(),
		Fl:            fl.Len(),
		Cd:            r.DragCoeff(),
		Cl:            r.LiftCoeff(),
		WindX:         r.Wind.X,
		Phase:         string(phase),
		Catching:      catching,
		CatchProgress: catchProgress,
		Caught:        caught,
		Crashed:       crashed,
	}
}
