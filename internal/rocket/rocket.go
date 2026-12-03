// Package rocket modeluje rakietę 2D w skali Starship: dynamikę z TVC,
// zużycie paliwa, aerodynamikę w osiach wiatru oraz kryteria soft catch.
//
// Pakiet nie zna regulatorów ani sesji — to wyłącznie model obiektu sterowania.
// Kolizje: collide.go. Równania aero: docs/physics/aero.md.
package rocket

import (
	"math"
	"rocket-sim/internal/vec"
)

// Domyślne parametry (Starship przy lądowaniu, ~3 Raptory).
const (
	// Stałe środowiskowe
	G                  = 9.81  // m/s² — przyspieszenie ziemskie
	AirDensitySeaLevel = 1.225 // kg/m³ — ρ₀ przy Y = 0
	AirDensityScaleH   = 8500  // m — H w ρ = ρ₀·e^(−h/H) (~troposfera ISA)

	// Rakieta — masa, napęd i sterowanie
	DefaultDryMass        = 1.2e5     // kg (~120 t)
	DefaultFuel           = 3.0e4     // kg — zapas paliwa na hamowanie, nie pełny zbiornik
	DefaultMaxThrust      = 3 * 2.3e6 // N — ~3 × Raptor
	DefaultIsp            = 330.0     // s — impuls właściwy (Raptor, atmosfera)
	DefaultInertia        = 2.5e7     // kg·m² ≈ m·L²/12; m ~ 120 t, L ~ 50 m (przybliżenie)
	DefaultLeverArm       = 15.0      // m — odległość od środka masy do dyszy
	DefaultMaxGimbalAngle = 0.4       // rad (≈ 23°) — limit gimbala; powyżej Raptora (±15°), kompensuje brak RCS i klap
	DefaultMaxGimbalRate  = 1.5       // rad/s — maksymalna prędkość kątowa gimbala

	// Rakieta — aerodynamika
	DefaultDragCd   = 1.0  // Cd przy α = 0 (opór osiowy przy napływie od spodu rakiety)
	DefaultDragCd90 = 7.08 // Cd przy α = π/2 ≈ Cd0·(450/63.6) (opór boczny cylindra)
	DefaultDragArea = 63.6 // m² — pole przekroju poprzecznego ≈ π·(4.5 m)²

	// Wieża chwytająca (Mechazilla) — geometria i kryteria przechwytu
	TowerHeight = 125.0 // m — wysokość ramion wieży chwytającej (wieża 140 m)

	// Approach: szerokie okno podejścia — wejście w nie rozpoczyna zamykanie ramion.
	ApproachTolX  = 10.0             // m — |X|
	ApproachYMin  = TowerHeight - 5  // m — dolna krawędź podejścia
	ApproachYMax  = TowerHeight + 40 // m — górna krawędź (schodzenie z góry)
	ApproachMaxVx = 4.0              // m/s
	ApproachMaxVy = 8.0              // m/s
	ArmCloseTime  = 2.5              // s — czas w Approach do pełnego domknięcia

	// Lock: ciasne okno — warunek sukcesu razem z catchProgress≥1.
	DefaultCatchTolX     = 5   // m — |X| w oknie blokady
	DefaultCatchTolY     = 1.5 // m — |Y − TowerHeight|
	DefaultCatchMaxSpeed = 1.0 // m/s — |Vx| i |Vy|
)

// Rocket to stan rakiety w symulacji 2D (jednostki SI).
type Rocket struct {
	Pos         vec.Vec2 // pozycja [m]; Y = wysokość nad ziemią
	Vel         vec.Vec2 // prędkość [m/s]
	DryMass     float64  // masa bez paliwa [kg]
	Fuel        float64  // masa paliwa [kg]
	MaxThrust   float64  // maksymalny ciąg [N], w górę (+Y)
	Isp         float64  // impuls właściwy [s]
	Throttle    float64  // zadanie ciągu w [0, 1]
	Angle       float64  // kąt nachylenia rakiety [rad]
	AngleCmd    float64  // kąt nachylenia rakiety żądany [rad]
	AngularVel  float64  // prędkość kątowa rakiety [rad/s]
	GimbalAngle float64  // kąt gimbala względem kadłuba [rad]
	Inertia     float64  // moment bezwładności I [kg·m²]
	LeverArm    float64  // L — dźwignia od środka masy do dyszy [m]
	GimbalCmd   float64  // żądany kąt gimbala [rad]
	MaxGimbal   float64  // limit |GimbalAngle| [rad]
	DragCd      float64  // współczynnik oporu Cd
	DragCd90    float64  // Cd przy napływie z boku (α = π/2)
	DragArea    float64  // powierzchnia odniesienia A [m²]
	Wind        vec.Vec2 // wiatr w miejscu rakiety [m/s]; ustawiany z zewnątrz przed Step
}

func clamp(x, lo, hi float64) float64 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

// New tworzy rakietę z podanymi warunkami początkowymi i parametrami napędu.
// Panic, gdy dryMass ≤ 0, fuel < 0, maxThrust < 0 albo isp ≤ 0.
func New(pos, vel vec.Vec2, dryMass, fuel, maxThrust, isp float64) *Rocket {
	if dryMass <= 0 {
		panic("rocket: dryMass musi być > 0")
	}
	if fuel < 0 {
		panic("rocket: fuel nie może być ujemne")
	}
	if maxThrust < 0 {
		panic("rocket: maxThrust nie może być ujemne")
	}
	if isp <= 0 {
		panic("rocket: isp musi być > 0")
	}

	return &Rocket{
		Pos:       pos,
		Vel:       vel,
		DryMass:   dryMass,
		Fuel:      fuel,
		MaxThrust: maxThrust,
		Isp:       isp,
		Throttle:  0, // start z wyłączonym silnikiem
		Angle:     0, // start rakieta pionowo
		Inertia:   DefaultInertia,
		LeverArm:  DefaultLeverArm,
		MaxGimbal: DefaultMaxGimbalAngle,
		DragCd:    DefaultDragCd,
		DragCd90:  DefaultDragCd90,
		DragArea:  DefaultDragArea,
	}
}

// NewStarship tworzy rakietę z parametrami w skali Starshipa.
func NewStarship(pos, vel vec.Vec2) *Rocket {
	return New(pos, vel, DefaultDryMass, DefaultFuel, DefaultMaxThrust, DefaultIsp)
}

// Mass zwraca aktualną masę [kg]: sucha + paliwo.
func (r *Rocket) Mass() float64 {
	return r.DryMass + r.Fuel
}

// GimbalAuthority zwraca T·L/I [rad/s²] — przyspieszenie kątowe przy sin δ = 1
// dla bieżącej przepustnicy (0 bez paliwa).
func (r *Rocket) GimbalAuthority() float64 {
	if r.Fuel <= 0 {
		return 0
	}
	return clamp(r.Throttle, 0, 1) * r.MaxThrust * r.LeverArm / r.Inertia
}

// Alive zwraca true, gdy rakieta nad ziemią.
func (r *Rocket) Alive() bool {
	return r.Pos.Y > 0
}

// AirVel zwraca prędkość rakiety względem powietrza [m/s]: V_rel = Vel − Wind.
// Bez wiatru (Wind = 0) to po prostu Vel.
func (r *Rocket) AirVel() vec.Vec2 {
	return r.Vel.Sub(r.Wind)
}

// AttackAngle zwraca nieznakowany kąt ataku α_d ∈ [0, π] między osią kadłuba
// a kierunkiem prędkości względem powietrza (AirVel). Przy |v_rel| = 0 zwraca 0.
func (r *Rocket) AttackAngle() float64 {
	v := r.AirVel()
	speed := v.Len()
	if speed == 0 {
		return 0
	}
	// oś kadłuba: Angle=0 → dziób w +Y
	bx := math.Sin(r.Angle)
	by := math.Cos(r.Angle)
	// kierunek ruchu względem powietrza
	ux := v.X / speed
	uy := v.Y / speed
	dot := bx*ux + by*uy    // iloczyn skalarny wektorów b i u (a·b = cosα)
	dot = clamp(dot, -1, 1) // ochrona przed acos NaN z błędów float
	return math.Acos(dot)   // rad — kąt między dziobem kadłuba a kierunkiem Vel
}

// DragCoeff zwraca Cd(α): Cd0 + (Cd90−Cd0)·sin²(α).
// α=0 lub π → Cd0; α=π/2 → Cd90.
func (r *Rocket) DragCoeff() float64 {
	s := math.Sin(r.AttackAngle())
	return r.DragCd + (r.DragCd90-r.DragCd)*s*s
}

// LiftCoeff zwraca Cl(α) = ½·(Cd90−Cd0)·sin(2α),
// α znakowane: atan2(û_vel×û_body, û_body·û_vel) ∈ (−π, π].
func (r *Rocket) LiftCoeff() float64 {
	v := r.AirVel()
	speed := v.Len()
	if speed == 0 {
		return 0
	}
	bx := math.Sin(r.Angle)
	by := math.Cos(r.Angle)
	ux := v.X / speed
	uy := v.Y / speed
	dot := bx*ux + by*uy
	cross := ux*by - uy*bx
	alpha := math.Atan2(cross, dot)
	return 0.5 * (r.DragCd90 - r.DragCd) * math.Sin(2*alpha)
}

// AirDensityAt zwraca ρ(h) [kg/m³]; h ≤ 0 → ρ₀. Model: docs/physics/aero.md.
func AirDensityAt(h float64) float64 {
	if h <= 0 {
		return AirDensitySeaLevel
	}
	return AirDensitySeaLevel * math.Exp(-h/AirDensityScaleH)
}

// AirDensity zwraca ρ w Pos.Y.
func (r *Rocket) AirDensity() float64 {
	return AirDensityAt(r.Pos.Y)
}

// DragForce zwraca siłę oporu [N]: Fd = −q·Cd·S·û_vel (q = ½·ρ(h)·|v_rel|²).
func (r *Rocket) DragForce() vec.Vec2 {
	v := r.AirVel()
	speed := v.Len()
	if speed == 0 {
		return vec.Vec2{}
	}
	q := 0.5 * r.AirDensity() * speed * speed
	ux := v.X / speed
	uy := v.Y / speed
	fd := -q * r.DragCoeff() * r.DragArea
	return vec.Vec2{X: fd * ux, Y: fd * uy}
}

// LiftForce zwraca siłę nośną [N]: Fl = q·Cl·S·û_perp, û_perp = (−uy, ux).
func (r *Rocket) LiftForce() vec.Vec2 {
	v := r.AirVel()
	speed := v.Len()
	if speed == 0 {
		return vec.Vec2{}
	}
	q := 0.5 * r.AirDensity() * speed * speed
	ux := v.X / speed
	uy := v.Y / speed
	fl := q * r.LiftCoeff() * r.DragArea
	return vec.Vec2{X: fl * (-uy), Y: fl * ux}
}

// AeroForce zwraca sumę oporu i siły nośnej [N] w osiach świata.
// Model i źródła: docs/physics/aero.md.
func (r *Rocket) AeroForce() vec.Vec2 {
	return r.DragForce().Add(r.LiftForce())
}

// Step całkuje dynamikę o dt [s]: gimbal z limitem rate, TVC, aero, paliwo.
// Przy Pos.Y < 0 przycina pozycję do ziemi i zeruje prędkość.
func (r *Rocket) Step(dt float64) {
	if !r.Alive() || dt <= 0 {
		return
	}

	th := r.Throttle
	if th < 0 {
		th = 0
	}
	if th > 1 {
		th = 1
	}
	thrust := th * r.MaxThrust
	if r.Fuel <= 0 {
		thrust = 0
		r.Throttle = 0 // telemetria/UI: bez paliwa nie ma „zadania” ciągu
	}

	// 1a) GimbalAngle dogania GimbalCmd z limitem rate
	gimbalCmd := clamp(r.GimbalCmd, -r.MaxGimbal, r.MaxGimbal) // ograniczenie żądanego kąta gimbala do ±MaxGimbal
	maxDelta := DefaultMaxGimbalRate * dt                      // maksymalny przyrost kąta gimbala w jednym kroku
	delta := gimbalCmd - r.GimbalAngle                         // błąd kąta gimbala
	if delta > maxDelta {
		delta = maxDelta
	} else if delta < -maxDelta {
		delta = -maxDelta
	}
	r.GimbalAngle += delta
	r.GimbalAngle = clamp(r.GimbalAngle, -r.MaxGimbal, r.MaxGimbal)
	gimbalAngle := r.GimbalAngle

	// 1b) TVC: moment od wychylonego ciągu → obrót (α = τ/I).
	// Dysza leży za środkiem masy, więc wychylenie +δ obraca rakietę w stronę −θ.
	tau := -thrust * r.LeverArm * math.Sin(gimbalAngle)
	alpha := tau / r.Inertia // rad/s² przyspieszenie kątowe w zależności od momentu siły a=τ/I
	r.AngularVel += alpha * dt
	r.Angle += r.AngularVel * dt

	// 2) ruch liniowy: siła od ciągu → przyspieszenie → prędkość → pozycja
	m := r.Mass()
	fx := thrust * math.Sin(r.Angle+gimbalAngle)
	fy := thrust * math.Cos(r.Angle+gimbalAngle)
	force := vec.Vec2{X: fx, Y: fy - m*G} // rozkład sił w zależności od kąta nachylenia
	force = force.Add(r.AeroForce())      // + aero (środek masy, bez momentu) wektorowo
	a := force.Scale(1 / m)               // a = F/m
	r.Vel = r.Vel.Add(a.Scale(dt))
	r.Pos = r.Pos.Add(r.Vel.Scale(dt))

	// zużycie paliwa: ṁ = F / (Isp * g0)
	if thrust > 0 {
		r.Fuel -= thrust / (r.Isp * G) * dt
		if r.Fuel <= 0 {
			r.Fuel = 0
			r.Throttle = 0
		}
	}

	// 3) ziemia
	if r.Pos.Y < 0 {
		r.Pos.Y = 0
		r.Vel = vec.Vec2{}
	}
}

// InApproach zwraca true, gdy rakieta jest w dużym oknie podejścia
// (start zamykania ramion).
func (r *Rocket) InApproach() bool {
	if !r.Alive() {
		return false
	}
	nearX := math.Abs(r.Pos.X) <= ApproachTolX
	inY := r.Pos.Y >= ApproachYMin && r.Pos.Y <= ApproachYMax
	slowX := math.Abs(r.Vel.X) <= ApproachMaxVx
	slowY := math.Abs(r.Vel.Y) <= ApproachMaxVy
	return nearX && inY && slowX && slowY
}

// Caught zwraca true, gdy rakieta jest w ciasnym oknie blokady (lock).
// Samo w sobie nie zamyka ramion — sukces wymaga też domknięcia (sesja).
func (r *Rocket) Caught(tolX, tolY, maxSpeed float64) bool {
	if !r.Alive() {
		return false
	}
	nearX := math.Abs(r.Pos.X) <= tolX
	nearY := math.Abs(r.Pos.Y-TowerHeight) <= tolY
	slowX := math.Abs(r.Vel.X) <= maxSpeed
	slowY := math.Abs(r.Vel.Y) <= maxSpeed
	return nearX && nearY && slowX && slowY
}

// InLock zwraca true dla domyślnego ciasnego okna blokady.
func (r *Rocket) InLock() bool {
	return r.Caught(DefaultCatchTolX, DefaultCatchTolY, DefaultCatchMaxSpeed)
}
