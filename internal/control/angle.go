package control

import "math"

const (
	DefaultPosKp           = 0.3    // 1/s — desiredVx na 1 m błędu X
	DefaultMaxLateralSpeed = 99.0   // m/s
	DefaultVelKp           = 0.0358 // rad/(m/s)
	DefaultVelKi           = 0.0022 // rad/m
	DefaultLatBrakeAccel   = 4.98   // m/s²
	DefaultIntegZone       = 3.62   // m/s
	DefaultMaxTilt         = 0.8    // rad
	DefaultAttKp           = 3.28   // 1/s²
	DefaultAttKd           = 2.96   // 1/s
	DefaultMaxGimbalAngle  = 0.4    // rad — równe rocket.DefaultMaxGimbalAngle

	attBrakeMargin = 0.7 // część ε_max dostępna przy hamowaniu obrotu (zapas na dynamikę gimbala)
)

// LateralConfig trzyma parametry kaskady bocznej: pozycja X → desiredVx → angleCmd.
type LateralConfig struct {
	PosKp           float64 `json:"posKp"`           // wzmocnienie pętli pozycji [1/s]
	MaxLateralSpeed float64 `json:"maxLateralSpeed"` // limit |desiredVx| [m/s]
	BrakeAccel      float64 `json:"brakeAccel"`      // opóźnienie profilu hamowania [m/s²]; 0 = wyłączony
	VelKp           float64 `json:"velKp"`           // człon P pętli prędkości [rad/(m/s)]
	VelKi           float64 `json:"velKi"`           // człon I pętli prędkości [rad/m]; 0 = sam P
	IntegZone       float64 `json:"integZone"`       // całkowanie tylko przy |e| ≤ IntegZone [m/s]
	MaxTilt         float64 `json:"maxTilt"`         // limit |angleCmd| [rad]
}

// AttitudeConfig trzyma parametry regulatora postawy.
type AttitudeConfig struct {
	Kp             float64 `json:"kp"`             // [1/s²]
	Kd             float64 `json:"kd"`             // [1/s]
	MaxGimbalAngle float64 `json:"maxGimbalAngle"` // limit |gimbalCmd| [rad]
}

// DefaultLateralConfig to domyślna konfiguracja regulatora bocznego.
var DefaultLateralConfig = LateralConfig{
	PosKp:           DefaultPosKp,
	MaxLateralSpeed: DefaultMaxLateralSpeed,
	BrakeAccel:      DefaultLatBrakeAccel,
	VelKp:           DefaultVelKp,
	VelKi:           DefaultVelKi,
	IntegZone:       DefaultIntegZone,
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

// LateralDesiredVx zwraca zadaną prędkość boczną:
// |desiredVx| = min(PosKp·|X|, MaxLateralSpeed, √(2·BrakeAccel·|X|)), skierowaną do X = 0.
func LateralDesiredVx(posX float64, cfg LateralConfig) float64 {
	v := clamp(-cfg.PosKp*posX, -cfg.MaxLateralSpeed, cfg.MaxLateralSpeed)
	if cfg.BrakeAccel > 0 {
		lim := math.Sqrt(2 * cfg.BrakeAccel * math.Abs(posX))
		v = clamp(v, -lim, lim)
	}
	return v
}

// LateralAngleFromVx zwraca zadany kąt rakiety z regulatora PI błędu prędkości
// bocznej oraz zaktualizowaną całkę (stan przechowuje wywołujący).
// Anti-windup: całka zmienia się tylko przy |e| ≤ IntegZone i gdy wyjście nie jest
// w nasyceniu ±MaxTilt (albo całkowanie je zmniejsza); |całka| ≤ MaxTilt/VelKi.
func LateralAngleFromVx(velX, desiredVx, integ, dt float64, cfg LateralConfig) (angleCmd, newInteg float64) {
	e := velX - desiredVx
	if cfg.VelKi <= 0 {
		return clamp(-cfg.VelKp*e, -cfg.MaxTilt, cfg.MaxTilt), 0
	}
	limit := cfg.MaxTilt / cfg.VelKi
	cand := clamp(integ+e*dt, -limit, limit)
	uOld := -(cfg.VelKp*e + cfg.VelKi*integ)
	uNew := -(cfg.VelKp*e + cfg.VelKi*cand)
	newInteg = integ
	inZone := math.Abs(e) <= cfg.IntegZone
	if inZone && (math.Abs(uNew) <= cfg.MaxTilt || math.Abs(uNew) < math.Abs(uOld)) {
		newInteg = cand
	}
	u := -(cfg.VelKp*e + cfg.VelKi*newInteg)
	return clamp(u, -cfg.MaxTilt, cfg.MaxTilt), newInteg
}

// AttitudeGimbal zwraca komendę gimbala z regulatora PD postawy.
// PD wyznacza żądane przyspieszenie kątowe ε = Kd·(ω_des − ω), ω_des = (Kp/Kd)·e,
// z |ω_des| ≤ √(2·attBrakeMargin·ε_max·|e|); gimbal δ = asin(ε/authority),
// gdzie authority = T·L/I. Dysza leży za środkiem masy, więc zwracane jest −δ.
func AttitudeGimbal(angle, angleCmd, angularVel, authority float64, cfg AttitudeConfig) float64 {
	authority = math.Max(authority, 1e-6)
	e := angleCmd - angle
	kd := math.Max(cfg.Kd, 1e-6)
	wDes := cfg.Kp / kd * e
	epsMax := authority * math.Sin(math.Min(cfg.MaxGimbalAngle, math.Pi/2))
	if lim := math.Sqrt(2 * attBrakeMargin * epsMax * math.Abs(e)); math.Abs(wDes) > lim {
		wDes = math.Copysign(lim, e)
	}
	eps := kd * (wDes - angularVel)
	s := clamp(eps/authority, -1, 1)
	return -clamp(math.Asin(s), -cfg.MaxGimbalAngle, cfg.MaxGimbalAngle)
}
