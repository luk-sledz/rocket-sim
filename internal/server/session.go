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

const (
	defaultInitX     = -100.0
	defaultInitY     = 1000.0
	defaultInitVx    = 0.0
	defaultInitVy    = -100.0
	defaultInitAngle = 0.0
)

// InitialConditions trzyma warunki początkowe rakiety używane przy Reset.
type InitialConditions struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Vx    float64 `json:"vx"`
	Vy    float64 `json:"vy"`
	Angle float64 `json:"angle"`
}

// SessionConfig trzyma konfigurowalne parametry regulatorów i IC sesji.
// Zmiana tej struktury nie zmienia równań sterowania, tylko ich współczynniki.
type SessionConfig struct {
	Altitude control.AltitudeConfig `json:"altitude"`
	Lateral  control.LateralConfig  `json:"lateral"`
	Attitude control.AttitudeConfig `json:"attitude"`
	IC       InitialConditions      `json:"ic"`
	Wind     wind.Config            `json:"wind"`
}

// DefaultSessionConfig zwraca domyślną konfigurację sesji zgodną z obecnym CLI.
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
		},
		Wind: wind.DefaultConfig,
	}
}

// Session to jedna symulacja: rakieta, czas i flagi, chronione mutexem.
type Session struct {
	mu      sync.Mutex
	r       *rocket.Rocket
	cfg     SessionConfig
	t       float64
	running bool
	// catching: w oknie chwytu (ramiona się zamykają); fizyka i regulatory dalej działają.
	// hold = czas ciągle w oknie; po CatchHoldTime → caught i stop.
	catching bool
	hold     float64
	caught   bool
	crashed  bool
	// latInteg: całka błędu Vx regulatora bocznego (człon I); zerowana w resetUnlocked.
	latInteg float64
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

	// Altitude PD
	if !finite(s.Altitude.Kp) {
		s.Altitude.Kp = d.Altitude.Kp
		invalid = true
	}
	if !finite(s.Altitude.Kd) {
		s.Altitude.Kd = d.Altitude.Kd
		invalid = true
	}
	s.Altitude.Kp = clamp(s.Altitude.Kp, 0, 0.2)
	s.Altitude.Kd = clamp(s.Altitude.Kd, 0, 1.0)

	// Lateral
	if !finite(s.Lateral.PosKp) {
		s.Lateral.PosKp = d.Lateral.PosKp
		invalid = true
	}
	if !finite(s.Lateral.MaxLateralSpeed) {
		s.Lateral.MaxLateralSpeed = d.Lateral.MaxLateralSpeed
		invalid = true
	}
	if !finite(s.Lateral.VelKp) {
		s.Lateral.VelKp = d.Lateral.VelKp
		invalid = true
	}
	if !finite(s.Lateral.VelKi) {
		s.Lateral.VelKi = d.Lateral.VelKi
		invalid = true
	}
	if !finite(s.Lateral.MaxTilt) {
		s.Lateral.MaxTilt = d.Lateral.MaxTilt
		invalid = true
	}
	s.Lateral.PosKp = clamp(s.Lateral.PosKp, 0, 2.0)
	s.Lateral.MaxLateralSpeed = clamp(s.Lateral.MaxLateralSpeed, 0, 100.0)
	s.Lateral.VelKp = clamp(s.Lateral.VelKp, 0, 1.0)
	s.Lateral.VelKi = clamp(s.Lateral.VelKi, 0, 0.2)
	s.Lateral.MaxTilt = clamp(s.Lateral.MaxTilt, 0, 0.6)

	// Attitude
	if !finite(s.Attitude.Kp) {
		s.Attitude.Kp = d.Attitude.Kp
		invalid = true
	}
	if !finite(s.Attitude.Kd) {
		s.Attitude.Kd = d.Attitude.Kd
		invalid = true
	}
	if !finite(s.Attitude.MaxGimbalAngle) {
		s.Attitude.MaxGimbalAngle = d.Attitude.MaxGimbalAngle
		invalid = true
	}
	s.Attitude.Kp = clamp(s.Attitude.Kp, 0, 10.0)
	s.Attitude.Kd = clamp(s.Attitude.Kd, 0, 5.0)
	s.Attitude.MaxGimbalAngle = clamp(s.Attitude.MaxGimbalAngle, 0, rocket.DefaultMaxGimbalAngle)

	// Initial Conditions
	if !finite(s.IC.X) {
		s.IC.X = d.IC.X
		invalid = true
	}
	if !finite(s.IC.Y) {
		s.IC.Y = d.IC.Y
		invalid = true
	}
	if !finite(s.IC.Vx) {
		s.IC.Vx = d.IC.Vx
		invalid = true
	}
	if !finite(s.IC.Vy) {
		s.IC.Vy = d.IC.Vy
		invalid = true
	}
	if !finite(s.IC.Angle) {
		s.IC.Angle = d.IC.Angle
		invalid = true
	}
	s.IC.X = clamp(s.IC.X, -1000, 1000)
	s.IC.Y = clamp(s.IC.Y, 10, 5000)
	s.IC.Vx = clamp(s.IC.Vx, -500, 500)
	s.IC.Vy = clamp(s.IC.Vy, -500, 100)
	s.IC.Angle = clamp(s.IC.Angle, -0.6, 0.6)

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
	s.Wind.Speed = clamp(s.Wind.Speed, -30, 30)
	s.Wind.GustPeriod = clamp(s.Wind.GustPeriod, 2, 60)

	if invalid {
		return s, fmt.Errorf("set config: wykryto niefinitywne liczby (NaN/Inf)")
	}
	return s, nil
}

// newRocket tworzy rakietę z przekazanymi warunkami początkowymi.
func newRocket(ic InitialConditions) *rocket.Rocket {
	pos := vec.Vec2{X: ic.X, Y: ic.Y}
	vel := vec.Vec2{X: ic.Vx, Y: ic.Vy}
	r := rocket.NewStarship(pos, vel)
	r.Angle = ic.Angle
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
		r:   newRocket(cfg.IC),
		cfg: cfg,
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

// State zwraca kopię stanu do wysłania do przeglądarki.
func (s *Session) State() StateMsg {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Snapshot(s.r, s.t, s.catching, s.caught, s.crashed)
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

	if !s.running || s.caught {
		return
	}

	r := s.r
	cfg := s.cfg
	// Regulatory i Step działają aż do caught — także podczas zamykania ramion.
	r.Throttle = control.AltitudeThrottle(
		r.Pos.Y, r.Vel.Y, rocket.TowerHeight,
		r.Mass(), r.MaxThrust, r.Angle, dt, cfg.Altitude,
	)
	desiredVx := control.LateralDesiredVx(r.Pos.X, cfg.Lateral)
	r.AngleCmd, s.latInteg = control.LateralAngleFromVx(r.Vel.X, desiredVx, s.latInteg, dt, cfg.Lateral)
	r.GimbalCmd = control.AttitudeGimbal(r.Angle, r.AngleCmd, r.AngularVel, cfg.Attitude)
	s.applyWindUnlocked() // wiatr dla aktualnych t i Pos.Y, przed całkowaniem
	r.Step(dt)
	s.t += dt

	if !r.Alive() {
		s.crashed = true
		s.running = false
		s.catching = false
		s.hold = 0
		return
	}

	// 3 s ciągle w oknie → caught (stop). Wypadnięcie z okna zeruje licznik.
	if r.Caught(rocket.DefaultCatchTolX, rocket.DefaultCatchTolY, rocket.DefaultCatchMaxSpeed) {
		s.catching = true
		s.hold += dt
		if s.hold >= rocket.CatchHoldTime {
			s.caught = true
			s.running = false
		}
	} else {
		s.catching = false
		s.hold = 0
	}
}

// Run wywołuje Tick co dt
func (s *Session) Run(dt float64) {
	ticker := time.NewTicker(time.Duration(dt * float64(time.Second)))
	defer ticker.Stop()
	for range ticker.C {
		s.Tick(dt)
	}
}
