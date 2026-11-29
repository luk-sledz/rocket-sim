// Package wind opisuje wiatr jako funkcję czasu i wysokości: (t, h) → wektor [m/s].
//
// Pakiet jest czystym modelem środowiska — nie zna rakiety ani regulatorów.
// Konwencja: Speed > 0 to wiatr wiejący w +X (w prawo, w stronę wieży).
package wind

import (
	"math"

	"rocket-sim/internal/vec"
)

// Typy wiatru (wartości pola Config.Type, także w JSON).
const (
	TypeConstant = "constant" // stały: W = S
	TypeGust     = "gust"     // porywy 1−cos, okresowe
	TypeShear    = "shear"    // profil z wysokością (prawo potęgowe)
)

const (
	ShearRefHeight = 10.0      // m — wysokość odniesienia, na której W = S
	ShearExponent  = 1.0 / 7.0 // wykładnik Hellmanna, teren otwarty
)

// Config opisuje wiatr wybrany w sesji.
type Config struct {
	Type       string  `json:"type"`       // jeden z Type*
	Speed      float64 `json:"speed"`      // S [m/s], znak = kierunek w osi X
	GustPeriod float64 `json:"gustPeriod"` // T [s], używane tylko dla TypeGust
}

// DefaultConfig to brak wiatru — symulacja zachowuje się jak przed dodaniem wiatru.
var DefaultConfig = Config{Type: TypeConstant, Speed: 0, GustPeriod: 10}

// ValidType zwraca true dla znanych typów wiatru.
func ValidType(t string) bool {
	switch t {
	case TypeConstant, TypeGust, TypeShear:
		return true
	}
	return false
}

// At zwraca wektor wiatru [m/s] w chwili t [s] na wysokości h [m].
// Składowa Y jest zawsze 0 (tylko wiatr boczny); nieznany typ daje wiatr zerowy.
func (c Config) At(t, h float64) vec.Vec2 {
	switch c.Type {
	case TypeConstant:
		return vec.Vec2{X: c.Speed}

	case TypeGust:
		// ½(1−cos(2πt/T)): 0 → 1 → 0 w jednym okresie; T ≤ 0 → brak porywu.
		if c.GustPeriod <= 0 {
			return vec.Vec2{}
		}
		k := 0.5 * (1 - math.Cos(2*math.Pi*t/c.GustPeriod))
		return vec.Vec2{X: c.Speed * k}

	case TypeShear:
		// Poniżej ziemi (h ≤ 0) pow z ujemną podstawą dałoby NaN, więc wiatr = 0.
		if h <= 0 {
			return vec.Vec2{}
		}
		k := math.Pow(h/ShearRefHeight, ShearExponent)
		return vec.Vec2{X: c.Speed * k}
	}
	return vec.Vec2{}
}
