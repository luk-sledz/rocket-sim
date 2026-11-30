package control

import "math"

const (
	DefaultBrakeAccel = 4.8  // m/s²
	DefaultAltTau     = 0.92 // s
	DefaultAltVelKp   = 5.19 // 1/s
	g                 = 9.81 // m/s²
	minHoverCos       = 0.5  // dolny limit cos θ w kompensacji pochylenia
)

// AltitudeConfig trzyma parametry regulatora wysokości.
type AltitudeConfig struct {
	BrakeAccel float64 `json:"brakeAccel"` // opóźnienie profilu hamowania [m/s²]
	Tau        float64 `json:"tau"`        // stała czasowa dojścia do celu [s]
	VelKp      float64 `json:"velKp"`      // wzmocnienie błędu prędkości pionowej [1/s]
}

// DefaultAltitudeConfig to domyślna konfiguracja regulatora wysokości.
var DefaultAltitudeConfig = AltitudeConfig{
	BrakeAccel: DefaultBrakeAccel,
	Tau:        DefaultAltTau,
	VelKp:      DefaultAltVelKp,
}

// clamp01 ogranicza zadanie przepustnicy do fizycznego zakresu [0, 1].
func clamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

// AltitudeDesiredVy zwraca zadaną prędkość pionową:
// v_des = −sign(e)·min(√(2·a·|e|), |e|/τ), e = posY − target.
func AltitudeDesiredVy(posY, target float64, cfg AltitudeConfig) float64 {
	e := posY - target
	d := math.Abs(e)
	v := d / math.Max(cfg.Tau, 1e-3)
	if cfg.BrakeAccel > 0 {
		v = math.Min(v, math.Sqrt(2*cfg.BrakeAccel*d))
	}
	return -math.Copysign(v, e)
}

// AltitudeThrottle zwraca przepustnicę w [0, 1]:
// a_cmd = g + VelKp·(v_des − velY), u = m·a_cmd / (T·max(cos θ, minHoverCos)).
// Parametr dt jest nieużywany (regulator bezstanowy).
func AltitudeThrottle(
	posY, velY, target, mass, maxThrust, angle, dt float64,
	cfg AltitudeConfig,
) float64 {
	_ = dt
	vDes := AltitudeDesiredVy(posY, target, cfg)
	acc := g + cfg.VelKp*(vDes-velY)
	return clamp01(mass * acc / (maxThrust * math.Max(math.Cos(angle), minHoverCos)))
}
