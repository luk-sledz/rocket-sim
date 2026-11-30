package control

const (
	DefaultPosKp           = 0.16  // (m/s) na 1 m błędu X → desiredVx
	DefaultMaxLateralSpeed = 37.0  // m/s  max prędkość w X
	DefaultVelKp           = 0.07  // rad na 1 m/s błędu prędkości → Angle
	DefaultVelKi           = 0.014 // rad na 1 m (całka błędu Vx [m/s·s] → Angle); Ti = VelKp/VelKi = 5 s
	DefaultMaxTilt         = 0.37  // rad ≈ 21°
	DefaultAttKp           = 3.0   // rad gimbala na 1 rad błędu Angle
	DefaultAttKd           = 1.9   // rad gimbala na 1 rad/s ω (tłumienie)
	DefaultMaxGimbalAngle  = 0.26  // rad — ten sam limit co w rocket
)

// LateralConfig trzyma parametry regulatora ruchu bocznego.
// Pierwszy etap wyznacza desiredVx z błędu pozycji X, drugi etap
// mapuje błąd prędkości bocznej na komendę kąta rakiety.
type LateralConfig struct {
	PosKp           float64 `json:"posKp"`           // zysk mapowania błędu X na desiredVx
	MaxLateralSpeed float64 `json:"maxLateralSpeed"` // ograniczenie |desiredVx| [m/s]
	VelKp           float64 `json:"velKp"`           // zysk mapowania błędu prędkości na kąt [rad/(m/s)]
	VelKi           float64 `json:"velKi"`           // zysk całki błędu prędkości na kąt [rad/m]; 0 = sam P
	MaxTilt         float64 `json:"maxTilt"`         // ograniczenie |angleCmd| [rad]
}

// AttitudeConfig trzyma parametry regulatora PD postawy rakiety.
type AttitudeConfig struct {
	Kp             float64 `json:"kp"`             // człon proporcjonalny od błędu kąta [rad/rad]
	Kd             float64 `json:"kd"`             // tłumienie od prędkości kątowej [rad/(rad/s)]
	MaxGimbalAngle float64 `json:"maxGimbalAngle"` // ograniczenie |gimbalCmd| [rad]
}

// DefaultLateralConfig to domyślna konfiguracja regulatora bocznego.
var DefaultLateralConfig = LateralConfig{
	PosKp:           DefaultPosKp,
	MaxLateralSpeed: DefaultMaxLateralSpeed,
	VelKp:           DefaultVelKp,
	VelKi:           DefaultVelKi,
	MaxTilt:         DefaultMaxTilt,
}

// DefaultAttitudeConfig to domyślna konfiguracja regulatora postawy.
var DefaultAttitudeConfig = AttitudeConfig{
	Kp:             DefaultAttKp,
	Kd:             DefaultAttKd,
	MaxGimbalAngle: DefaultMaxGimbalAngle,
}

// clamp ogranicza wartość x do przedziału [lo, hi].
func clamp(x, lo, hi float64) float64 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

// LateralDesiredVx wylicza zadaną prędkość boczną desiredVx
// na podstawie odległości od osi wieży i konfiguracji regulatora bocznego.
func LateralDesiredVx(posX float64, cfg LateralConfig) float64 {
	return clamp(-cfg.PosKp*posX, -cfg.MaxLateralSpeed, cfg.MaxLateralSpeed)
}

// LateralAngleFromVx wylicza komendę kąta rakiety angleCmd regulatorem PI
// z błędu prędkości bocznej i zwraca nową wartość całki błędu. Stan (integ)
// przechowuje wywołujący (Session), więc funkcja pozostaje bezstanowa.
// Anti-windup: całka jest ograniczona do ±MaxTilt/VelKi, czyli człon I sam
// nigdy nie przekroczy autorytetu kąta. Gdy VelKi == 0, całka jest zerowana
// i regulator działa jak sam P.
func LateralAngleFromVx(velX, desiredVx, integ, dt float64, cfg LateralConfig) (angleCmd, newInteg float64) {
	e := velX - desiredVx
	if cfg.VelKi <= 0 {
		return clamp(-cfg.VelKp*e, -cfg.MaxTilt, cfg.MaxTilt), 0
	}
	limit := cfg.MaxTilt / cfg.VelKi
	newInteg = clamp(integ+e*dt, -limit, limit)
	u := -(cfg.VelKp*e + cfg.VelKi*newInteg)
	return clamp(u, -cfg.MaxTilt, cfg.MaxTilt), newInteg
}

// AttitudeGimbal liczy komendę gimbala z regulatora PD postawy
// na podstawie błędu kąta, prędkości kątowej i konfiguracji postawy.
func AttitudeGimbal(angle, angleCmd, angularVel float64, cfg AttitudeConfig) float64 {
	u := cfg.Kp*(angleCmd-angle) - cfg.Kd*angularVel
	return clamp(u, -cfg.MaxGimbalAngle, cfg.MaxGimbalAngle)
}
