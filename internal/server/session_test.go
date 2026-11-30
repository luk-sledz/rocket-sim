package server

import (
	"math"
	"testing"

	"rocket-sim/internal/control"
	"rocket-sim/internal/rocket"
	"rocket-sim/internal/vec"
	"rocket-sim/internal/wind"
)

// TestSanitizeSessionConfigClamp sprawdza clamp zakresów i naprawę NaN.
func TestSanitizeSessionConfigClamp(t *testing.T) {
	cfg := DefaultSessionConfig()
	cfg.Altitude.Kp = 999
	cfg.Altitude.Kd = -1
	cfg.Lateral.MaxTilt = 10
	cfg.Attitude.MaxGimbalAngle = 5
	cfg.IC.Y = 1
	cfg.IC.Angle = math.NaN()

	got, err := sanitizeSessionConfig(cfg)
	if err == nil {
		t.Fatal("oczekiwany błąd przy NaN")
	}
	if got.Altitude.Kp != 0.2 {
		t.Fatalf("Altitude.Kp clamp: got %v want 0.2", got.Altitude.Kp)
	}
	if got.Altitude.Kd != 0 {
		t.Fatalf("Altitude.Kd clamp: got %v want 0", got.Altitude.Kd)
	}
	if got.Lateral.MaxTilt != 0.6 {
		t.Fatalf("MaxTilt clamp: got %v want 0.6", got.Lateral.MaxTilt)
	}
	if got.Attitude.MaxGimbalAngle != rocket.DefaultMaxGimbalAngle {
		t.Fatalf("MaxGimbalAngle clamp: got %v want %v", got.Attitude.MaxGimbalAngle, rocket.DefaultMaxGimbalAngle)
	}
	if got.IC.Y != 10 {
		t.Fatalf("IC.Y clamp: got %v want 10", got.IC.Y)
	}
	def := DefaultSessionConfig()
	if got.IC.Angle != def.IC.Angle {
		t.Fatalf("IC.Angle po NaN: got %v want %v", got.IC.Angle, def.IC.Angle)
	}
}

// TestSetConfigAffectsThrottle sprawdza, że zmienione Kp wpływa na Tick.
// Y poniżej TowerHeight → dodatni błąd wysokości → większe Kp → większy throttle.
func TestSetConfigAffectsThrottle(t *testing.T) {
	s := NewSession()
	place := func() {
		s.mu.Lock()
		s.r = rocket.NewStarship(vec.Vec2{X: 0, Y: 50}, vec.Vec2{})
		s.running = true
		s.caught = false
		s.crashed = false
		s.catching = false
		s.hold = 0
		s.mu.Unlock()
	}

	soft := DefaultSessionConfig()
	soft.Altitude.Kp = 0.001
	soft.Altitude.Kd = 0
	if err := s.SetConfig(soft); err != nil {
		t.Fatal(err)
	}
	place()
	s.Tick(0.01)
	thrSoft := s.State().Throttle

	hard := DefaultSessionConfig()
	hard.Altitude.Kp = 0.2
	hard.Altitude.Kd = 0
	if err := s.SetConfig(hard); err != nil {
		t.Fatal(err)
	}
	place()
	s.Tick(0.01)
	thrHard := s.State().Throttle

	if thrHard <= thrSoft {
		t.Fatalf("większe Kp → większy throttle przy Y=50: soft=%v hard=%v", thrSoft, thrHard)
	}
}

// TestStartAfterCaught sprawdza, że Start po końcu lotu robi auto-reset i wznawia.
func TestStartAfterCaught(t *testing.T) {
	s := NewSession()
	s.mu.Lock()
	s.caught = true
	s.running = false
	s.t = 12
	s.mu.Unlock()

	s.Start()
	st := s.State()
	if st.Caught {
		t.Fatal("po Start caught powinno być false")
	}
	if st.T != 0 {
		t.Fatalf("po auto-reset t powinno być 0, jest %v", st.T)
	}
	s.mu.Lock()
	running := s.running
	s.mu.Unlock()
	if !running {
		t.Fatal("po Start running powinno być true")
	}
}

// TestSnapshotExtendedFields sprawdza, że telemetria ma pola pod wykresy.
func TestSnapshotExtendedFields(t *testing.T) {
	r := rocket.NewStarship(vec.Vec2{X: -50, Y: 800}, vec.Vec2{X: 10, Y: -80})
	r.AngularVel = 0.05
	msg := Snapshot(r, 1.5, false, false, false)

	if msg.Speed <= 0 {
		t.Fatalf("speed powinno być > 0, jest %v", msg.Speed)
	}
	wantSpeed := r.Vel.Len()
	if msg.Speed != wantSpeed {
		t.Fatalf("speed: got %v want %v", msg.Speed, wantSpeed)
	}
	if msg.AngularVel != 0.05 {
		t.Fatalf("angularVel: got %v want 0.05", msg.AngularVel)
	}
	// Przy Vel≠0 drag powinien być niezerowy; lift zależy od α.
	if msg.Fd <= 0 {
		t.Fatalf("fd powinno być > 0 przy Vel≠0, jest %v", msg.Fd)
	}
	if msg.Aero < msg.Fd && msg.Aero < msg.Fl {
		t.Fatalf("aero=%v nie wygląda na |Fd+Fl| (fd=%v fl=%v)", msg.Aero, msg.Fd, msg.Fl)
	}
	if msg.Cd <= 0 {
		t.Fatalf("cd powinno być > 0, jest %v", msg.Cd)
	}
}

// TestResetConfig przywraca gains i IC do DefaultSessionConfig.
func TestResetConfig(t *testing.T) {
	s := NewSession()
	changed := DefaultSessionConfig()
	changed.Altitude.Kp = 0.1
	changed.IC.Y = 500
	if err := s.SetConfig(changed); err != nil {
		t.Fatalf("SetConfig: %v", err)
	}
	got := s.Config()
	if got.Altitude.Kp != 0.1 || got.IC.Y != 500 {
		t.Fatalf("config nie został ustawiony: kp=%v y=%v", got.Altitude.Kp, got.IC.Y)
	}

	s.ResetConfig()
	def := DefaultSessionConfig()
	got = s.Config()
	if got.Altitude.Kp != def.Altitude.Kp {
		t.Fatalf("Altitude.Kp: got %v want %v", got.Altitude.Kp, def.Altitude.Kp)
	}
	if got.IC.Y != def.IC.Y {
		t.Fatalf("IC.Y: got %v want %v", got.IC.Y, def.IC.Y)
	}
	if got.Lateral.PosKp != control.DefaultPosKp {
		t.Fatalf("Lateral.PosKp: got %v want %v", got.Lateral.PosKp, control.DefaultPosKp)
	}
}

func TestTelemetryMovesDuringCatching(t *testing.T) {
	s := NewSession()
	// Ustaw rakietę już w oknie chwytu, wolną.
	s.r = rocket.NewStarship(vec.Vec2{X: 0, Y: rocket.TowerHeight}, vec.Vec2{})
	s.running = true

	s0 := s.State()
	dt := 0.005
	for i := 0; i < 100; i++ { // 0.5 s
		s.Tick(dt)
	}
	s1 := s.State()

	if s1.Caught {
		t.Fatal("po 0.5 s nie powinno być jeszcze caught (hold=3s)")
	}
	if !s1.Catching {
		t.Fatal("powinno być catching")
	}
	if s1.T <= s0.T {
		t.Fatalf("czas stoi: t0=%v t1=%v", s0.T, s1.T)
	}
	// paliwo albo throttle powinny żyć (hover zużywa paliwo)
	if s1.Fuel >= s0.Fuel && s1.Throttle == 0 {
		t.Fatalf("brak oznak działania regulatora: fuel %v→%v thr=%v", s0.Fuel, s1.Fuel, s1.Throttle)
	}
}

// TestSanitizeWind sprawdza clamp zakresów wiatru i naprawę złego typu / NaN.
func TestSanitizeWind(t *testing.T) {
	cfg := DefaultSessionConfig()
	cfg.Wind.Speed = 999
	cfg.Wind.GustPeriod = 0.1
	got, err := sanitizeSessionConfig(cfg)
	if err != nil {
		t.Fatalf("clamp nie powinien dawać błędu: %v", err)
	}
	if got.Wind.Speed != 30 || got.Wind.GustPeriod != 2 {
		t.Fatalf("clamp: speed=%v period=%v", got.Wind.Speed, got.Wind.GustPeriod)
	}

	cfg = DefaultSessionConfig()
	cfg.Wind.Type = "tornado"
	cfg.Wind.Speed = math.NaN()
	got, err = sanitizeSessionConfig(cfg)
	if err == nil {
		t.Fatal("oczekiwany błąd przy złym typie / NaN")
	}
	if got.Wind.Type != wind.TypeConstant || got.Wind.Speed != 0 {
		t.Fatalf("po naprawie: %+v", got.Wind)
	}
}

// TestTickAppliesWind sprawdza, że Tick przepisuje wiatr z konfiguracji do rakiety i telemetrii.
func TestTickAppliesWind(t *testing.T) {
	s := NewSession()
	cfg := DefaultSessionConfig()
	cfg.Wind = wind.Config{Type: wind.TypeConstant, Speed: 12, GustPeriod: 10}
	if err := s.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()
	s.Tick(0.005)
	if got := s.State().WindX; got != 12 {
		t.Fatalf("WindX: got %v want 12", got)
	}
}

// TestResetConfigWind sprawdza, że ResetConfig przywraca wiatr domyślny.
func TestResetConfigWind(t *testing.T) {
	s := NewSession()
	cfg := DefaultSessionConfig()
	cfg.Wind.Speed = 5
	if err := s.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	s.ResetConfig()
	if got := s.Config().Wind; got != wind.DefaultConfig {
		t.Fatalf("Wind po ResetConfig: %+v", got)
	}
}

// TestSanitizeVelKi sprawdza clamp [0, 0.2] i naprawę NaN dla VelKi.
func TestSanitizeVelKi(t *testing.T) {
	cfg := DefaultSessionConfig()
	cfg.Lateral.VelKi = 5
	got, err := sanitizeSessionConfig(cfg)
	if err != nil || got.Lateral.VelKi != 0.2 {
		t.Fatalf("górny clamp: VelKi=%v err=%v", got.Lateral.VelKi, err)
	}

	cfg.Lateral.VelKi = -1
	got, _ = sanitizeSessionConfig(cfg)
	if got.Lateral.VelKi != 0 {
		t.Fatalf("dolny clamp: VelKi=%v want 0", got.Lateral.VelKi)
	}

	cfg.Lateral.VelKi = math.NaN()
	got, err = sanitizeSessionConfig(cfg)
	if err == nil {
		t.Fatal("oczekiwany błąd przy NaN")
	}
	if got.Lateral.VelKi != control.DefaultVelKi {
		t.Fatalf("po NaN: VelKi=%v want %v", got.Lateral.VelKi, control.DefaultVelKi)
	}
}

// TestResetClearsLateralIntegral sprawdza, że Reset zeruje całkę regulatora bocznego.
func TestResetClearsLateralIntegral(t *testing.T) {
	s := NewSession()
	cfg := DefaultSessionConfig()
	cfg.Wind = wind.Config{Type: wind.TypeConstant, Speed: 15, GustPeriod: 10}
	if err := s.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	s.Start()
	for i := 0; i < 400; i++ { // 2 s lotu z wiatrem
		s.Tick(0.005)
	}
	s.mu.Lock()
	integ := s.latInteg
	s.mu.Unlock()
	if integ == 0 {
		t.Fatal("po 2 s lotu całka powinna być ≠ 0")
	}

	s.Reset()
	s.mu.Lock()
	integ = s.latInteg
	s.mu.Unlock()
	if integ != 0 {
		t.Fatalf("po Reset całka=%v, oczekiwane 0", integ)
	}
}

// runSession uruchamia sesję z wiatrem w pętli Tick (dt=0.005) aż do caught/crashed
// albo limitu 400 s. Zwraca końcowy stan telemetrii.
func runSession(t *testing.T, w wind.Config) StateMsg {
	t.Helper()
	s := NewSession()
	cfg := DefaultSessionConfig()
	cfg.Wind = w
	if err := s.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	s.Start()
	for i := 0; i < 80000; i++ {
		s.Tick(0.005)
		if st := s.State(); st.Caught || st.Crashed {
			break
		}
	}
	return s.State()
}

// TestSessionCatchesInWind sprawdza, że z domyślnym VelKi rakieta łapie się w oknie
// chwytu przy stałym wietrze 15 i 20 m/s oraz przy shear S=10 (bez członu I
// stały 15 m/s i shear S=10 kończą się rozbiciem).
func TestSessionCatchesInWind(t *testing.T) {
	cases := []struct {
		name string
		w    wind.Config
	}{
		{"constant15", wind.Config{Type: wind.TypeConstant, Speed: 15, GustPeriod: 10}},
		{"constant20", wind.Config{Type: wind.TypeConstant, Speed: 20, GustPeriod: 10}},
		{"shear10", wind.Config{Type: wind.TypeShear, Speed: 10, GustPeriod: 10}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := runSession(t, c.w)
			if !st.Caught {
				t.Fatalf("brak chwytu: crashed=%v X=%.2f Y=%.2f t=%.1f", st.Crashed, st.X, st.Y, st.T)
			}
			if math.Abs(st.X) > rocket.DefaultCatchTolX {
				t.Fatalf("X=%.2f poza oknem ±%v", st.X, rocket.DefaultCatchTolX)
			}
		})
	}
}

const (
	// hullClearX: max X kadłuba poniżej szczytu wieży; przednia ściana wózka ramion jest na X ≈ 14.7 m.
	hullClearX = 13.0
	// hullMaxCatchTilt: max |θ| w oknie chwytu (tolerancja ramion ≈ 15° = 0.26 rad).
	hullMaxCatchTilt = 0.26
)

// hullMaxX zwraca najbardziej wysunięty w +X punkt pochylonego kadłuba
// (oś od −25 m do +35 m względem COM, promień 4.5 m) spośród punktów poniżej
// szczytu wieży (140 m + zapas); −Inf gdy cały kadłub jest wyżej.
func hullMaxX(x, y, angle float64) float64 {
	sin, cos := math.Sin(angle), math.Cos(angle)
	best := math.Inf(-1)
	for s := -25.0; s <= 35; s++ {
		if y+s*cos < 142 {
			best = math.Max(best, x+s*sin+4.5*math.Abs(cos))
		}
	}
	return best
}

// TestSessionKeepsClearOfTower sprawdza dla domyślnych nastaw, że pochylony kadłub
// nigdy nie wchodzi w wieżę (X > hullClearX poniżej jej szczytu), a w oknie chwytu
// pochylenie mieści się w tolerancji ramion. Scenariusze: wiatr w stronę wieży,
// z dużą odległością startową i z prędkością początkową.
func TestSessionKeepsClearOfTower(t *testing.T) {
	ic := func(f func(*InitialConditions)) InitialConditions {
		c := DefaultSessionConfig().IC
		f(&c)
		return c
	}
	constW := func(s float64) wind.Config { return wind.Config{Type: wind.TypeConstant, Speed: s, GustPeriod: 10} }
	cases := []struct {
		name string
		ic   InitialConditions
		w    wind.Config
	}{
		{"calm", DefaultSessionConfig().IC, constW(0)},
		{"wind+20", DefaultSessionConfig().IC, constW(20)},
		{"wind+25", DefaultSessionConfig().IC, constW(25)},
		{"shear15", DefaultSessionConfig().IC, wind.Config{Type: wind.TypeShear, Speed: 15, GustPeriod: 10}},
		{"x+80", ic(func(c *InitialConditions) { c.X = 80 }), constW(0)},
		{"x-500", ic(func(c *InitialConditions) { c.X = -500 }), constW(0)},
		{"vx+20", ic(func(c *InitialConditions) { c.Vx = 20 }), constW(10)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg := DefaultSessionConfig()
			cfg.IC, cfg.Wind = c.ic, c.w
			s := NewSession()
			if err := s.SetConfig(cfg); err != nil {
				t.Fatal(err)
			}
			s.Reset() // IC działają dopiero po Reset
			s.Start()
			maxX, catchTilt := math.Inf(-1), 0.0
			for s.t < 150 && !s.caught && !s.crashed {
				s.Tick(0.005)
				maxX = math.Max(maxX, hullMaxX(s.r.Pos.X, s.r.Pos.Y, s.r.Angle))
				if s.catching {
					catchTilt = math.Max(catchTilt, math.Abs(s.r.Angle))
				}
			}
			if !s.caught {
				t.Fatalf("brak chwytu: crashed=%v t=%.1f X=%.2f Y=%.2f", s.crashed, s.t, s.r.Pos.X, s.r.Pos.Y)
			}
			if maxX > hullClearX {
				t.Fatalf("kadłub wszedł w wieżę: max X = %.2f m (limit %v)", maxX, hullClearX)
			}
			if catchTilt > hullMaxCatchTilt {
				t.Fatalf("pochylenie przy chwycie %.3f rad > %v", catchTilt, hullMaxCatchTilt)
			}
		})
	}
}
