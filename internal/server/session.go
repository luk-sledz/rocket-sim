// Package server łączy model rakiety (rocket), wiatr i regulatory w jedną sesję
// symulacji: fazy freefall → flip → catch, walidację konfiguracji,
// telemetrię, natychmiastowe przeliczenie lotu (SimulateBatch) oraz
// serwer HTTP/WebSocket dla UI.
//
// Źródło prawdy parametrów domyślnych: DefaultSessionConfig.
// Przegląd faz: docs/control/README.md.
package server

import (
	"fmt"
	"math"
	"sync"
	"time"

	"rocket-sim/internal/control"
	"rocket-sim/internal/rocket"
	"rocket-sim/internal/vec"
	"rocket-sim/internal/wind"
)

// Domyślne IC: belly flop — rakieta pozioma, dziób w −X (w stronę osi wieży).
const (
	defaultInitX     = 100.0
	defaultInitY     = 1000.0
	defaultInitFuel  = 15000.0 // kg — paliwo na flip i lądowanie
	defaultInitVx    = 0.0
	defaultInitVy    = -100.0
	defaultInitAngle = -math.Pi / 2
)

// InitialConditions trzyma warunki początkowe rakiety używane przy Reset.
type InitialConditions struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Vx    float64 `json:"vx"`
	Vy    float64 `json:"vy"`
	Angle float64 `json:"angle"`
	Fuel  float64 `json:"fuel"` // masa paliwa [kg]
}

// SessionConfig trzyma konfigurowalne parametry regulatorów, IC, wiatru i flipu.
type SessionConfig struct {
	Altitude control.AltitudeConfig `json:"altitude"`
	Lateral  control.LateralConfig  `json:"lateral"`
	Attitude control.AttitudeConfig `json:"attitude"`
	IC       InitialConditions      `json:"ic"`
	Wind     wind.Config            `json:"wind"`
	Flip     control.FlipConfig     `json:"flip"`
}

// Phase to faza lotu: freefall → flip → catch.
type Phase string

const (
	PhaseFreeFall Phase = "freefall" // silniki wyłączone
	PhaseFlip     Phase = "flip"     // zapłon i obrót do pionu
	PhaseCatch    Phase = "catch"    // regulatory wysokości, boczny i postawy
)

// bellyFlopMinAngle to |θ₀| [rad], powyżej którego lot zaczyna się w fazie freefall.
const bellyFlopMinAngle = 0.6

// initialPhase zwraca fazę startową: freefall dla startu poziomego,
// catch dla startu bliskiego pionowi.
func initialPhase(ic InitialConditions) Phase {
	if math.Abs(ic.Angle) > bellyFlopMinAngle {
		return PhaseFreeFall
	}
	return PhaseCatch
}

// BellyFlopIC zwraca domyślne warunki początkowe belly flopu.
func BellyFlopIC() InitialConditions {
	return InitialConditions{X: defaultInitX, Y: defaultInitY, Vx: defaultInitVx, Vy: defaultInitVy, Angle: defaultInitAngle, Fuel: defaultInitFuel}
}

// VerticalIC zwraca warunki początkowe startu pionowego (bez flipu),
// używane jako bazowy przypadek scenariuszy strojenia.
func VerticalIC() InitialConditions {
	return InitialConditions{X: -100, Y: 1000, Vx: 0, Vy: -100, Angle: 0, Fuel: defaultInitFuel}
}

// DefaultSessionConfig zwraca domyślną konfigurację sesji.
func DefaultSessionConfig() SessionConfig {
	return SessionConfig{
		Altitude: control.DefaultAltitudeConfig,
		Lateral:  control.DefaultLateralConfig,
		Attitude: control.DefaultAttitudeConfig,
		IC: InitialConditions{
			X:     defaultInitX,
			Y:     defaultInitY,
			Vx:    defaultInitVx,
			Vy:    defaultInitVy,
			Angle: defaultInitAngle,
			Fuel:  defaultInitFuel,
		},
		Wind: wind.DefaultConfig,
		Flip: control.DefaultFlipConfig,
	}
}

// Session to jedna symulacja: rakieta, czas i flagi, chronione mutexem.
type Session struct {
	mu      sync.Mutex
	r       *rocket.Rocket
	cfg     SessionConfig
	t       float64
	running bool
	// catching: w oknie Approach (ramiona się zamykają); fizyka i regulatory dalej działają.
	// hold = czas ciągle w Approach; catchProgress = hold/ArmCloseTime;
	// caught gdy progress≥1 i InLock.
	catching bool
	hold     float64
	caught   bool
	crashed  bool
	// latInteg: całka błędu Vx regulatora bocznego (człon I); zerowana w resetUnlocked.
	latInteg float64
	// phase: bieżąca faza lotu; flipT: czas od zapłonu; flipAngle0: kąt przy zapłonie.
	phase      Phase
	flipT      float64
	flipAngle0 float64
}

// finite zwraca true tylko dla liczb skończonych (bez NaN i Inf).
func finite(x float64) bool {
	return !math.IsNaN(x) && !math.IsInf(x, 0)
}

// clamp ogranicza wartość x do zakresu [lo, hi].
func clamp(x, lo, hi float64) float64 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

// sanitizeSessionConfig waliduje i ogranicza parametry konfiguracji do bezpiecznych zakresów.
func sanitizeSessionConfig(cfg SessionConfig) (SessionConfig, error) {
	d := DefaultSessionConfig()
	s := cfg
	var invalid bool

	// fix zamienia NaN/Inf na wartość domyślną (i zaznacza błąd), potem przycina do [lo, hi].
	fix := func(v *float64, def, lo, hi float64) {
		if !finite(*v) {
			*v = def
			invalid = true
		}
		*v = clamp(*v, lo, hi)
	}

	// Zakresy muszą odpowiadać suwakom w web/app.js.
	fix(&s.Altitude.BrakeAccel, d.Altitude.BrakeAccel, 1, 12)
	fix(&s.Altitude.Tau, d.Altitude.Tau, 0.3, 3)
	fix(&s.Altitude.VelKp, d.Altitude.VelKp, 0.5, 10)

	fix(&s.Lateral.PosKp, d.Lateral.PosKp, 0, 0.5)
	fix(&s.Lateral.MaxLateralSpeed, d.Lateral.MaxLateralSpeed, 10, 150)
	fix(&s.Lateral.BrakeAccel, d.Lateral.BrakeAccel, 0, 10)
	fix(&s.Lateral.VelKp, d.Lateral.VelKp, 0, 0.08)
	fix(&s.Lateral.VelKi, d.Lateral.VelKi, 0, 0.008)
	fix(&s.Lateral.IntegZone, d.Lateral.IntegZone, 0.1, 6)
	fix(&s.Lateral.MaxTilt, d.Lateral.MaxTilt, 0.1, 1.2)

	fix(&s.Attitude.Kp, d.Attitude.Kp, 0, 7)
	fix(&s.Attitude.Kd, d.Attitude.Kd, 0, 6)
	fix(&s.Attitude.MaxGimbalAngle, d.Attitude.MaxGimbalAngle, 0.1, rocket.DefaultMaxGimbalAngle)

	fix(&s.IC.X, d.IC.X, -200, 200)
	fix(&s.IC.Y, d.IC.Y, 200, 2000)
	fix(&s.IC.Vx, d.IC.Vx, -50, 50)
	fix(&s.IC.Vy, d.IC.Vy, -200, 0)
	fix(&s.IC.Angle, d.IC.Angle, -math.Pi/2, math.Pi/2)
	fix(&s.IC.Fuel, d.IC.Fuel, 5000, 40000)

	fix(&s.Flip.IgnitionAltitude, d.Flip.IgnitionAltitude, 300, 1000)
	fix(&s.Flip.Duration, d.Flip.Duration, 1.5, 5)
	fix(&s.Flip.Throttle, d.Flip.Throttle, 0.4, 0.8)
	fix(&s.Flip.MaxGimbal, d.Flip.MaxGimbal, rocket.DefaultMaxGimbalAngle, 0.6)
	fix(&s.Flip.HandoffAngle, d.Flip.HandoffAngle, 0.05, 0.5)

	// Wind
	if !wind.ValidType(s.Wind.Type) {
		s.Wind.Type = d.Wind.Type
		invalid = true
	}
	if !finite(s.Wind.Speed) {
		s.Wind.Speed = d.Wind.Speed
		invalid = true
	}
	if !finite(s.Wind.GustPeriod) {
		s.Wind.GustPeriod = d.Wind.GustPeriod
		invalid = true
	}
	s.Wind.Speed = clamp(s.Wind.Speed, -15, 15)
	s.Wind.GustPeriod = clamp(s.Wind.GustPeriod, 2, 60)

	if invalid {
		return s, fmt.Errorf("set config: wartości NaN/Inf zastąpiono domyślnymi")
	}
	return s, nil
}

// newRocket tworzy rakietę z przekazanymi warunkami początkowymi.
func newRocket(ic InitialConditions) *rocket.Rocket {
	pos := vec.Vec2{X: ic.X, Y: ic.Y}
	vel := vec.Vec2{X: ic.Vx, Y: ic.Vy}
	r := rocket.NewStarship(pos, vel)
	r.Angle = ic.Angle
	r.Fuel = ic.Fuel
	return r
}

// applyWindUnlocked ustawia r.Wind z cfg.Wind dla bieżącego czasu s.t i wysokości rakiety.
// Wywołujący musi trzymać s.mu.
func (s *Session) applyWindUnlocked() {
	s.r.Wind = s.cfg.Wind.At(s.t, s.r.Pos.Y)
}

// NewSession tworzy zapauzowaną sesję.
func NewSession() *Session {
	cfg := DefaultSessionConfig()
	s := &Session{
		r:     newRocket(cfg.IC),
		cfg:   cfg,
		phase: initialPhase(cfg.IC),
	}
	s.applyWindUnlocked() // telemetria przed startem zgodna z konfiguracją
	return s
}

// resetUnlocked wraca do IC i czyści flagi końca lotu.
// Wywołujący musi trzymać s.mu.
func (s *Session) resetUnlocked() {
	s.r = newRocket(s.cfg.IC)
	s.t = 0
	s.running = false
	s.catching = false
	s.hold = 0
	s.caught = false
	s.crashed = false
	s.latInteg = 0
	s.phase = initialPhase(s.cfg.IC)
	s.flipT = 0
	s.flipAngle0 = 0
	s.applyWindUnlocked() // t=0 i nowa rakieta → świeży wiatr
}

// Start wznawia symulację.
// Po caught/crashed najpierw robi reset do IC, potem start —
// żeby nie trzeba było klikać Reset + Start.
func (s *Session) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.caught || s.crashed {
		s.resetUnlocked()
	}
	s.running = true
}

// Pause zatrzymuje symulację bez zmiany stanu rakiety.
func (s *Session) Pause() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running = false
}

// Reset wraca do warunków początkowych i pauzy.
func (s *Session) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetUnlocked()
}

// catchProgressUnlocked zwraca postęp zamykania ramion w [0, 1].
// Wywołujący musi trzymać s.mu.
func (s *Session) catchProgressUnlocked() float64 {
	if s.caught {
		return 1
	}
	if rocket.ArmCloseTime <= 0 {
		return 0
	}
	p := s.hold / rocket.ArmCloseTime
	if p > 1 {
		return 1
	}
	if p < 0 {
		return 0
	}
	return p
}

// State zwraca kopię stanu do wysłania do przeglądarki.
func (s *Session) State() StateMsg {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Snapshot(s.r, s.t, s.phase, s.catching, s.caught, s.crashed, s.catchProgressUnlocked())
}

// Config zwraca aktualną konfigurację sesji.
func (s *Session) Config() SessionConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// SetConfig ustawia konfigurację sesji po walidacji i ograniczeniu zakresów.
// Konfiguracja regulatorów działa od kolejnego Tick; IC działają od następnego Reset.
func (s *Session) SetConfig(cfg SessionConfig) error {
	safe, err := sanitizeSessionConfig(cfg)

	s.mu.Lock()
	s.cfg = safe
	s.mu.Unlock()

	return err
}

// ResetConfig przywraca parametry regulatorów i IC do wartości z DefaultSessionConfig.
// Nie resetuje stanu lotu — do tego służy Reset() (albo resetSim przy WS).
func (s *Session) ResetConfig() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg = DefaultSessionConfig()
}

// Tick wykonuje jeden krok symulacji o długości dt [s] i aktualizuje stan.
func (s *Session) Tick(dt float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickUnlocked(dt)
}

// tickUnlocked wykonuje jeden krok jak Tick, ale bez własnego Lock.
// Używane przez Tick oraz SimulateBatch (ten drugi trzyma mutex przez cały lot).
// Wywołujący musi trzymać s.mu.
func (s *Session) tickUnlocked(dt float64) {
	if !s.running || s.caught {
		return
	}

	r := s.r
	// Regulatory i Step działają aż do caught — także podczas zamykania ramion.
	switch s.phase {
	case PhaseFreeFall:
		s.controlFreeFall()
	case PhaseFlip:
		s.controlFlip(dt)
	default:
		s.controlCatch(dt)
	}
	s.applyWindUnlocked() // wiatr dla aktualnych t i Pos.Y, przed całkowaniem
	r.Step(dt)
	s.t += dt

	if !r.Alive() || r.HitsTower() || r.HitsGround() {
		s.crashed = true
		s.running = false
		s.catching = false
		s.hold = 0
		return
	}

	// Approach → zamykanie ramion; caught gdy domknięte i InLock. Abort poza Approach.
	if r.InApproach() {
		s.catching = true
		s.hold += dt
		if s.hold >= rocket.ArmCloseTime && r.InLock() {
			s.caught = true
			s.running = false
		}
	} else {
		s.catching = false
		s.hold = 0
	}
}

// stateUnlocked buduje StateMsg bez własnego Lock. Wywołujący musi trzymać s.mu.
func (s *Session) stateUnlocked() StateMsg {
	return Snapshot(s.r, s.t, s.phase, s.catching, s.caught, s.crashed, s.catchProgressUnlocked())
}

const (
	defaultBatchSimDt    = 0.005 // jak Session.Run — krok fizyki
	defaultBatchSampleDt = 1.0 / 60
	defaultBatchMaxT     = 120.0 // s; chroni WS przed nieskończonym lotem
)

// SimulateBatch resetuje sesję i liczy cały lot poza czasem rzeczywistym.
// Zwraca próbki telemetrii co sampleDt aż do caught/crashed albo maxT.
// Mutex jest trzymany przez cały przebieg, więc równoległa pętla Run nie wstawia Ticków.
func (s *Session) SimulateBatch(simDt, sampleDt, maxT float64) []StateMsg {
	if simDt <= 0 {
		simDt = defaultBatchSimDt
	}
	if sampleDt <= 0 {
		sampleDt = defaultBatchSampleDt
	}
	if maxT <= 0 {
		maxT = defaultBatchMaxT
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.resetUnlocked()
	s.running = true

	capHint := int(maxT/sampleDt) + 8
	out := make([]StateMsg, 0, capHint)
	out = append(out, s.stateUnlocked())
	nextSample := sampleDt

	for s.running && s.t < maxT {
		s.tickUnlocked(simDt)
		if s.t+1e-12 >= nextSample || !s.running || s.t >= maxT {
			out = append(out, s.stateUnlocked())
			nextSample = s.t + sampleDt
		}
	}
	s.running = false
	return out
}

// controlFreeFall wyłącza silniki i przełącza na flip po zejściu
// do Flip.IgnitionAltitude. Wywołujący musi trzymać s.mu.
func (s *Session) controlFreeFall() {
	r := s.r
	r.Throttle = 0
	r.GimbalCmd = 0
	r.AngleCmd = r.Angle
	if r.Pos.Y <= s.cfg.Flip.IgnitionAltitude {
		s.phase = PhaseFlip
		s.flipT = 0
		s.flipAngle0 = r.Angle
	}
}

// controlFlip prowadzi rampę kąta przy stałej przepustnicy i limicie gimbala
// Flip.MaxGimbal; po FlipDone przełącza na catch. Wywołujący musi trzymać s.mu.
func (s *Session) controlFlip(dt float64) {
	r := s.r
	fc := s.cfg.Flip
	att := s.cfg.Attitude
	att.MaxGimbalAngle = fc.MaxGimbal
	r.MaxGimbal = fc.MaxGimbal
	r.Throttle = fc.Throttle
	r.AngleCmd = control.FlipAngleCmd(s.flipAngle0, s.flipT, fc)
	r.GimbalCmd = control.AttitudeGimbal(r.Angle, r.AngleCmd, r.AngularVel, r.GimbalAuthority(), att)
	s.flipT += dt
	if control.FlipDone(r.Angle, fc) {
		s.phase = PhaseCatch
		s.latInteg = 0
		r.MaxGimbal = rocket.DefaultMaxGimbalAngle
	}
}

// controlCatch łączy regulatory wysokości (przepustnica), boczny (kąt zadany)
// i postawy (gimbal). Wywołujący musi trzymać s.mu.
func (s *Session) controlCatch(dt float64) {
	r := s.r
	cfg := s.cfg
	r.Throttle = control.AltitudeThrottle(
		r.Pos.Y, r.Vel.Y, rocket.TowerHeight,
		r.Mass(), r.MaxThrust, r.Angle, cfg.Altitude,
	)
	desiredVx := control.LateralDesiredVx(r.Pos.X, cfg.Lateral)
	r.AngleCmd, s.latInteg = control.LateralAngleFromVx(r.Vel.X, desiredVx, s.latInteg, dt, cfg.Lateral)
	r.GimbalCmd = control.AttitudeGimbal(r.Angle, r.AngleCmd, r.AngularVel, r.GimbalAuthority(), cfg.Attitude)
}

// Run wywołuje Tick(dt) co dt sekund czasu rzeczywistego; nie kończy się.
func (s *Session) Run(dt float64) {
	ticker := time.NewTicker(time.Duration(dt * float64(time.Second)))
	defer ticker.Stop()
	for range ticker.C {
		s.Tick(dt)
	}
}
