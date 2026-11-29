package control

const (
	DefaultPosKp           = 0.25 // (m/s) na 1 m błędu X → desiredVx
	DefaultMaxLateralSpeed = 25.0 // m/s  max prędkość w X
	DefaultVelKp           = 0.08 // rad na 1 m/s błędu prędkości → Angle
	DefaultMaxTilt         = 0.15 // rad ≈ 8.6°
	DefaultAttKp           = 1.5  // rad gimbala na 1 rad błędu Angle
	DefaultAttKd           = 0.4  // rad gimbala na 1 rad/s ω (tłumienie)
	DefaultMaxGimbalAngle  = 0.20 // rad — ten sam limit co w rocket
)

// LateralConfig trzyma parametry regulatora ruchu bocznego.
// Pierwszy etap wyznacza desiredVx z błędu pozycji X, drugi etap
// mapuje błąd prędkości bocznej na komendę kąta rakiety.
type LateralConfig struct {
	PosKp           float64 `json:"posKp"`           // zysk mapowania błędu X na desiredVx
	MaxLateralSpeed float64 `json:"maxLateralSpeed"` // ograniczenie |desiredVx| [m/s]
	VelKp           float64 `json:"velKp"`           // zysk mapowania błędu prędkości na kąt [rad/(m/s)]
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

// LateralAngleFromVx wylicza komendę kąta rakiety angleCmd
// z błędu prędkości bocznej i konfiguracji regulatora bocznego.
func LateralAngleFromVx(velX, desiredVx float64, cfg LateralConfig) float64 {
	u := -cfg.VelKp * (velX - desiredVx)
	return clamp(u, -cfg.MaxTilt, cfg.MaxTilt)
}

// AttitudeGimbal liczy komendę gimbala z regulatora PD postawy
// na podstawie błędu kąta, prędkości kątowej i konfiguracji postawy.
func AttitudeGimbal(angle, angleCmd, angularVel float64, cfg AttitudeConfig) float64 {
	u := cfg.Kp*(angleCmd-angle) - cfg.Kd*angularVel
	return clamp(u, -cfg.MaxGimbalAngle, cfg.MaxGimbalAngle)
}
