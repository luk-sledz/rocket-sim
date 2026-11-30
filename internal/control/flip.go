package control

import "math"

const (
	DefaultIgnitionAltitude = 600.0 // m
	DefaultFlipDuration     = 1.5   // s
	DefaultFlipThrottle     = 0.45
	DefaultFlipMaxGimbal    = 0.58 // rad
	DefaultFlipHandoffAngle = 0.07 // rad
)

// FlipConfig trzyma parametry manewru flip (pozycja pozioma → pion).
type FlipConfig struct {
	IgnitionAltitude float64 `json:"ignitionAltitude"` // wysokość zapłonu nad ziemią [m]
	Duration         float64 `json:"duration"`         // czas rampy kąta [s]
	Throttle         float64 `json:"throttle"`         // stała przepustnica w czasie flipu [0..1]
	MaxGimbal        float64 `json:"maxGimbal"`        // limit |gimbala| w czasie flipu [rad]
	HandoffAngle     float64 `json:"handoffAngle"`     // |θ| przekazania sterowania kaskadzie [rad]
}

// DefaultFlipConfig to domyślna konfiguracja flipu.
var DefaultFlipConfig = FlipConfig{
	IgnitionAltitude: DefaultIgnitionAltitude,
	Duration:         DefaultFlipDuration,
	Throttle:         DefaultFlipThrottle,
	MaxGimbal:        DefaultFlipMaxGimbal,
	HandoffAngle:     DefaultFlipHandoffAngle,
}

// FlipAngleCmd zwraca zadany kąt flipu jako rampę cosinusową od angle0
// do end = sign(angle0)·HandoffAngle:
// θ_cmd = end + (angle0 − end)·½(1 + cos(π·elapsed/Duration)).
func FlipAngleCmd(angle0, elapsed float64, cfg FlipConfig) float64 {
	end := math.Copysign(math.Min(cfg.HandoffAngle, math.Abs(angle0)), angle0)
	if cfg.Duration <= 0 || elapsed >= cfg.Duration {
		return end
	}
	if elapsed <= 0 {
		return angle0
	}
	return end + (angle0-end)*0.5*(1+math.Cos(math.Pi*elapsed/cfg.Duration))
}

// FlipDone zwraca true, gdy |θ| spadł do kąta przekazania.
func FlipDone(angle float64, cfg FlipConfig) bool {
	return math.Abs(angle) <= cfg.HandoffAngle
}
