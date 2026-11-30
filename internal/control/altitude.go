package control

import "math"

const (
	DefaultKp = 0.021 // ile „dokręcić” Throttle na 1 m błędu
	DefaultKd = 0.12  // ile „dokręcić” Throttle na 1 m/s prędkości
	g         = 9.81  // przyspieszenie ziemskie
)

// AltitudeConfig trzyma wzmocnienia regulatora wysokości (PD).
// Kp odpowiada za reakcję na błąd wysokości, a Kd za tłumienie prędkości pionowej.
type AltitudeConfig struct {
	Kp float64 `json:"kp"` // człon proporcjonalny od błędu wysokości [1/m]
	Kd float64 `json:"kd"` // człon różniczkujący od prędkości pionowej [s/m]
}

// DefaultAltitudeConfig to domyślna konfiguracja regulatora wysokości.
var DefaultAltitudeConfig = AltitudeConfig{
	Kp: DefaultKp,
	Kd: DefaultKd,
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

// AltitudeThrottle liczy zadanie przepustnicy dla pętli wysokości.
//
// posY, velY to stan rakiety; target to wysokość docelowa; mass i maxThrust
// są potrzebne do wyznaczenia "hover throttle"; angle kompensuje spadek
// składowej pionowej ciągu przy pochyleniu; cfg to wzmocnienia PD.
//
// Równanie: u = hover + Kp*err - Kd*velY, wynik ograniczony do [0, 1].
func AltitudeThrottle(
	posY, velY, target, mass, maxThrust, angle, dt float64,
	cfg AltitudeConfig,
) float64 {
	_ = dt
	hover := mass * g / (maxThrust * math.Cos(angle))
	err := target - posY
	u := hover + cfg.Kp*err - cfg.Kd*velY
	return clamp01(u)
}
