package server

import (
	"fmt"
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
	cfg.Altitude.VelKp = 999
	cfg.Altitude.Tau = -1
	cfg.Lateral.MaxTilt = 10
	cfg.Attitude.MaxGimbalAngle = 5
	cfg.IC.Y = 1
	cfg.IC.Angle = math.NaN()

	got, err := sanitizeSessionConfig(cfg)
	if err == nil {
		t.Fatal("oczekiwany błąd przy NaN")
	}
	if got.Altitude.VelKp != 10 {
		t.Fatalf("Altitude.VelKp clamp: got %v want 10", got.Altitude.VelKp)
	}
	if got.Altitude.Tau != 0.3 {
		t.Fatalf("Altitude.Tau clamp: got %v want 0.3", got.Altitude.Tau)
	}
	if got.Lateral.MaxTilt != 1.2 {
		t.Fatalf("MaxTilt clamp: got %v want 1.2", got.Lateral.MaxTilt)
	}
	if got.Attitude.MaxGimbalAngle != rocket.DefaultMaxGimbalAngle {
		t.Fatalf("MaxGimbalAngle clamp: got %v want %v", got.Attitude.MaxGimbalAngle, rocket.DefaultMaxGimbalAngle)
	}
	if got.IC.Y != 200 {
		t.Fatalf("IC.Y clamp: got %v want 200", got.IC.Y)
	}
	def := DefaultSessionConfig()
	if got.IC.Angle != def.IC.Angle {
		t.Fatalf("IC.Angle po NaN: got %v want %v", got.IC.Angle, def.IC.Angle)
	}
}

// TestSetConfigAffectsThrottle sprawdza, że zmienione VelKp wpływa na Tick.
// Y poniżej TowerHeight → dodatni błąd wysokości → większe VelKp → większy throttle.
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
		s.phase = PhaseCatch
		s.mu.Unlock()
	}

	soft := DefaultSessionConfig()
	soft.Altitude.VelKp = 0.5
	if err := s.SetConfig(soft); err != nil {
		t.Fatal(err)
	}
	place()
	s.Tick(0.01)
	thrSoft := s.State().Throttle

	hard := DefaultSessionConfig()
	hard.Altitude.VelKp = 6
	if err := s.SetConfig(hard); err != nil {
		t.Fatal(err)
	}
	place()
	s.Tick(0.01)
	thrHard := s.State().Throttle

	if thrHard <= thrSoft {
		t.Fatalf("większe VelKp → większy throttle przy Y=50: soft=%v hard=%v", thrSoft, thrHard)
	}
}

// TestSessionCatchNeedsProgressAndLock: Approach bez lock nie daje caught;
// wyjście z Approach zeruje progress; lock + ArmCloseTime → caught.
func TestSessionCatchNeedsProgressAndLock(t *testing.T) {
	s := NewSession()
	dt := 0.005

	// Approach powyżej lock: domknięcie (hold≈ArmCloseTime) bez InLock → brak caught.
	s.mu.Lock()
	s.r = rocket.NewStarship(vec.Vec2{X: 0, Y: rocket.TowerHeight + 20}, vec.Vec2{})
	s.r.Fuel = 0 // bez ciągu — jeden Tick nie wyciągnie z Approach
	s.running = true
	s.caught = false
	s.crashed = false
	s.catching = true
	s.hold = rocket.ArmCloseTime - dt
	s.phase = PhaseCatch
	s.mu.Unlock()
	s.Tick(dt)
	st := s.State()
	if st.Caught {
		t.Fatal("Approach bez lock nie powinno dać caught")
	}
	if !st.Catching || st.CatchProgress < 0.99 {
		t.Fatalf("oczekiwane catching i progress≈1; catching=%v p=%v", st.Catching, st.CatchProgress)
	}

	// Abort: poza Approach.
	s.mu.Lock()
	s.r.Pos.Y = rocket.ApproachYMax + 10
	s.r.Vel = vec.Vec2{}
	s.mu.Unlock()
	s.Tick(dt)
	st = s.State()
	if st.Catching || st.CatchProgress != 0 {
		t.Fatalf("po abort: catching=%v progress=%v", st.Catching, st.CatchProgress)
	}

	// Lock od startu: po ArmCloseTime → caught.
	s.mu.Lock()
	s.r = rocket.NewStarship(vec.Vec2{X: 0, Y: rocket.TowerHeight}, vec.Vec2{})
	s.running = true
	s.caught = false
	s.crashed = false
	s.catching = false
	s.hold = 0
	s.phase = PhaseCatch
	s.mu.Unlock()
	steps := int(rocket.ArmCloseTime/dt) + 10
	for i := 0; i < steps; i++ {
		s.Tick(dt)
	}
	st = s.State()
	if !st.Caught || st.CatchProgress != 1 {
		t.Fatalf("lock + domknięcie → caught; caught=%v p=%v t=%.2f", st.Caught, st.CatchProgress, st.T)
	}
}

// TestSessionCrashesOnGroundHit: kontakt kapsuły z ziemią → crashed (COM jeszcze wysoko).
func TestSessionCrashesOnGroundHit(t *testing.T) {
	s := NewSession()
	yGnd := -rocket.HullAft + rocket.HullRadius // dół kapsuły na Y=0
	s.mu.Lock()
	s.r = rocket.NewStarship(vec.Vec2{X: 0, Y: yGnd}, vec.Vec2{})
	s.running = true
	s.caught = false
	s.crashed = false
	s.catching = false
	s.hold = 0
	s.phase = PhaseCatch
	s.mu.Unlock()

	s.Tick(0.01)
	st := s.State()
	if !st.Crashed {
		t.Fatalf("oczekiwane crashed po HitsGround; X=%.1f Y=%.1f", st.X, st.Y)
	}
	if st.Y <= 0 {
		t.Fatal("crash o ziemię nie powinien wymagać COM na Y=0")
	}
}

// TestSessionCrashesOnTowerHit: kolizja kadłuba z AABB wieży → crashed, bez caught.
func TestSessionCrashesOnTowerHit(t *testing.T) {
	s := NewSession()
	s.mu.Lock()
	// Pion przy ścianie: promień 4.5 m wchodzi w TowerFaceX=18.
	s.r = rocket.NewStarship(vec.Vec2{X: rocket.TowerFaceX - 2, Y: 80}, vec.Vec2{})
	s.running = true
	s.caught = false
	s.crashed = false
	s.catching = false
	s.hold = 0
	s.phase = PhaseCatch
	s.mu.Unlock()

	s.Tick(0.01)
	st := s.State()
	if !st.Crashed {
		t.Fatalf("oczekiwane crashed po HitsTower; X=%.1f Y=%.1f", st.X, st.Y)
	}
	if st.Caught {
		t.Fatal("uderzenie w wieżę nie powinno dać caught")
	}
	if st.Y <= 0 {
		t.Fatal("crash w wieżę nie powinien clampować do ziemi")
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
	msg := Snapshot(r, 1.5, PhaseFlip, false, false, false, 0)
	if msg.Phase != "flip" {
		t.Fatalf("phase: got %q want flip", msg.Phase)
	}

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
	changed.Altitude.VelKp = 2
	changed.IC.Y = 500
	if err := s.SetConfig(changed); err != nil {
		t.Fatalf("SetConfig: %v", err)
	}
	got := s.Config()
	if got.Altitude.VelKp != 2 || got.IC.Y != 500 {
		t.Fatalf("config nie został ustawiony: kp=%v y=%v", got.Altitude.VelKp, got.IC.Y)
	}

	s.ResetConfig()
	def := DefaultSessionConfig()
	got = s.Config()
	if got.Altitude.VelKp != def.Altitude.VelKp {
		t.Fatalf("Altitude.VelKp: got %v want %v", got.Altitude.VelKp, def.Altitude.VelKp)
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
	s.phase = PhaseCatch
	s.running = true

	s0 := s.State()
	dt := 0.005
	for i := 0; i < 100; i++ { // 0.5 s
		s.Tick(dt)
	}
	s1 := s.State()

	if s1.Caught {
		t.Fatal("po 0.5 s nie powinno być jeszcze caught (ArmCloseTime)")
	}
	if s1.CatchProgress <= 0 || s1.CatchProgress >= 1 {
		t.Fatalf("catchProgress po 0.5 s powinno być w (0,1), jest %v", s1.CatchProgress)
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
	if got.Wind.Speed != 15 || got.Wind.GustPeriod != 2 {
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

// TestSanitizeVelKi sprawdza clamp [0, 0.008] i naprawę NaN dla VelKi.
func TestSanitizeVelKi(t *testing.T) {
	cfg := DefaultSessionConfig()
	cfg.Lateral.VelKi = 5
	got, err := sanitizeSessionConfig(cfg)
	if err != nil || got.Lateral.VelKi != 0.008 {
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
	s.mu.Lock()
	s.r = rocket.NewStarship(vec.Vec2{X: 0, Y: rocket.TowerHeight}, vec.Vec2{})
	s.phase = PhaseCatch
	s.running = true
	s.mu.Unlock()
	for i := 0; i < 400; i++ { // 2 s zawisu przy ramionach z wiatrem
		s.Tick(0.005)
	}
	s.mu.Lock()
	integ := s.latInteg
	s.mu.Unlock()
	if integ == 0 {
		t.Fatal("po 2 s zawisu w wietrze całka powinna być ≠ 0")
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

// TestSessionCatchesInWind sprawdza, że z domyślnymi nastawami rakieta łapie się
// w oknie chwytu przy skrajnym wietrze z zakresu ±15 m/s.
func TestSessionCatchesInWind(t *testing.T) {
	cases := []struct {
		name string
		w    wind.Config
	}{
		{"constant+15", wind.Config{Type: wind.TypeConstant, Speed: 15, GustPeriod: 10}},
		{"constant-15", wind.Config{Type: wind.TypeConstant, Speed: -15, GustPeriod: 10}},
		{"shear10", wind.Config{Type: wind.TypeShear, Speed: 10, GustPeriod: 10}},
		{"gust15", wind.Config{Type: wind.TypeGust, Speed: 15, GustPeriod: 10}},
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

// TestSessionKeepsClearOfTower sprawdza dla domyślnych nastaw, że pochylony kadłub
// nigdy nie wchodzi w wieżę (X > hullClearX poniżej jej szczytu), a w oknie chwytu
// pochylenie mieści się w tolerancji ramion. Scenariusze: belly flop z wiatrem
// i z dużej wysokości oraz start pionowy z odsunięcia i z prędkością boczną.
// Start pionowy z wiatrem ≥ 10 m/s w stronę wieży nie mieści się w limicie
// (docs/control/tuning.md).
func TestSessionKeepsClearOfTower(t *testing.T) {
	bf := func(f func(*InitialConditions)) InitialConditions {
		c := BellyFlopIC()
		f(&c)
		return c
	}
	v := func(f func(*InitialConditions)) InitialConditions {
		c := VerticalIC()
		f(&c)
		return c
	}
	same := func(*InitialConditions) {}
	constW := func(s float64) wind.Config { return wind.Config{Type: wind.TypeConstant, Speed: s, GustPeriod: 10} }
	cases := []struct {
		name string
		ic   InitialConditions
		w    wind.Config
	}{
		{"bf calm", bf(same), constW(0)},
		{"bf wind+10", bf(same), constW(10)},
		{"bf wind+15", bf(same), constW(15)},
		{"bf wind-15", bf(same), constW(-15)},
		{"bf gust15", bf(same), wind.Config{Type: wind.TypeGust, Speed: 15, GustPeriod: 10}},
		{"bf y2000", bf(func(c *InitialConditions) { c.Y = 2000 }), constW(0)},
		{"v calm", v(same), constW(0)},
		{"v wind-15", v(same), constW(-15)},
		{"v x-200", v(func(c *InitialConditions) { c.X = -200 }), constW(0)},
		{"v x+80", v(func(c *InitialConditions) { c.X = 80 }), constW(0)},
		{"v vx+20", v(func(c *InitialConditions) { c.Vx = 20 }), constW(0)},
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
				maxX = math.Max(maxX, rocket.HullMaxX(s.r.Pos.X, s.r.Pos.Y, s.r.Angle))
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

// TestSanitizeBellyFlopAngle sprawdza nowy zakres IC.Angle ±π/2.
func TestSanitizeBellyFlopAngle(t *testing.T) {
	for _, c := range []struct{ in, want float64 }{{2.0, math.Pi / 2}, {-2.0, -math.Pi / 2}, {1.2, 1.2}} {
		cfg := DefaultSessionConfig()
		cfg.IC.Angle = c.in
		got, err := sanitizeSessionConfig(cfg)
		if err != nil || got.IC.Angle != c.want {
			t.Fatalf("in=%v: got %v err=%v", c.in, got.IC.Angle, err)
		}
	}
}

// TestSanitizeFlip sprawdza clamp i naprawę NaN parametrów flipu.
func TestSanitizeFlip(t *testing.T) {
	cfg := DefaultSessionConfig()
	cfg.Flip.IgnitionAltitude = 10
	cfg.Flip.Duration = 100
	cfg.Flip.Throttle = 0.1
	got, err := sanitizeSessionConfig(cfg)
	if err != nil || got.Flip.IgnitionAltitude != 300 || got.Flip.Duration != 5 || got.Flip.Throttle != 0.4 {
		t.Fatalf("clamp: %+v err=%v", got.Flip, err)
	}
	cfg.Flip.Duration = math.NaN()
	got, err = sanitizeSessionConfig(cfg)
	if err == nil || got.Flip.Duration != control.DefaultFlipDuration {
		t.Fatalf("NaN: %+v err=%v", got.Flip, err)
	}
}

// newBellyFlopSession tworzy uruchomioną sesję z presetem BellyFlopIC i danym wiatrem.
func newBellyFlopSession(t *testing.T, w wind.Config) *Session {
	t.Helper()
	cfg := DefaultSessionConfig()
	cfg.IC, cfg.Wind = BellyFlopIC(), w
	s := NewSession()
	if err := s.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	s.Reset()
	s.Start()
	return s
}

// TestBellyFlopFreeFall sprawdza fazę spadku do wysokości zapłonu: silniki wyłączone,
// kąt stoi na θ₀, a opór boczny (Cd90·A ≈ 450 m²) hamuje opadanie ze 100 m/s
// w stronę prędkości granicznej ≈ 73 m/s.
func TestBellyFlopFreeFall(t *testing.T) {
	s := newBellyFlopSession(t, wind.DefaultConfig)
	a0 := s.r.Angle
	for s.r.Pos.Y > s.cfg.Flip.IgnitionAltitude+10 {
		s.Tick(0.005)
		if s.phase != PhaseFreeFall || s.r.Throttle != 0 {
			t.Fatalf("t=%.2f: phase=%s throttle=%v", s.t, s.phase, s.r.Throttle)
		}
	}
	if s.r.Angle != a0 {
		t.Fatalf("kąt zmienił się w spadku: %v → %v", a0, s.r.Angle)
	}
	if vy := -s.r.Vel.Y; vy < 70 || vy > 95 {
		t.Fatalf("|Vy| = %.1f, oczekiwane między 73 a 100 m/s", vy)
	}
}

// TestBellyFlopPhaseOrder sprawdza kolejność faz freefall → flip → catch,
// zapłon na wysokości IgnitionAltitude i minimalny czas flipu = Duration.
func TestBellyFlopPhaseOrder(t *testing.T) {
	s := newBellyFlopSession(t, wind.DefaultConfig)
	fc := s.cfg.Flip
	var order []Phase
	var tFlip, tCatch float64
	for s.t < 150 && !s.caught && !s.crashed {
		if len(order) == 0 || order[len(order)-1] != s.phase {
			order = append(order, s.phase)
			switch s.phase {
			case PhaseFlip:
				tFlip = s.t
				if s.r.Pos.Y > fc.IgnitionAltitude+1 || s.r.Pos.Y < fc.IgnitionAltitude-5 {
					t.Fatalf("zapłon na Y=%.1f, oczekiwane ≈ %v", s.r.Pos.Y, fc.IgnitionAltitude)
				}
			case PhaseCatch:
				tCatch = s.t
			}
		}
		s.Tick(0.005)
	}
	if len(order) != 3 || order[0] != PhaseFreeFall || order[1] != PhaseFlip || order[2] != PhaseCatch {
		t.Fatalf("kolejność faz: %v", order)
	}
	if tCatch-tFlip < fc.Duration {
		t.Fatalf("flip trwał %.2f s < %v s", tCatch-tFlip, fc.Duration)
	}
}

// TestBellyFlopCatches sprawdza pełny lot z presetu: chwyt, zapas paliwa,
// kadłub z dala od wieży i pochylenie w tolerancji ramion.
func TestBellyFlopCatches(t *testing.T) {
	for _, sp := range []float64{0, 15, -15} {
		t.Run(fmt.Sprintf("wind%+.0f", sp), func(t *testing.T) {
			s := newBellyFlopSession(t, wind.Config{Type: wind.TypeConstant, Speed: sp, GustPeriod: 10})
			maxX, catchTilt := math.Inf(-1), 0.0
			for s.t < 120 && !s.caught && !s.crashed {
				s.Tick(0.005)
				maxX = math.Max(maxX, rocket.HullMaxX(s.r.Pos.X, s.r.Pos.Y, s.r.Angle))
				if s.catching {
					catchTilt = math.Max(catchTilt, math.Abs(s.r.Angle))
				}
			}
			if !s.caught {
				t.Fatalf("brak chwytu: crashed=%v phase=%s t=%.1f X=%.1f Y=%.1f fuel=%.0f",
					s.crashed, s.phase, s.t, s.r.Pos.X, s.r.Pos.Y, s.r.Fuel)
			}
			if s.r.Fuel <= 0 {
				t.Fatal("skończyło się paliwo")
			}
			if maxX > hullClearX {
				t.Fatalf("kadłub wszedł w wieżę: max X = %.2f", maxX)
			}
			if catchTilt > hullMaxCatchTilt {
				t.Fatalf("pochylenie przy chwycie %.3f", catchTilt)
			}
		})
	}
}

// TestResetRestoresPhase sprawdza, że Reset przywraca fazę startową z IC.
func TestResetRestoresPhase(t *testing.T) {
	s := newBellyFlopSession(t, wind.DefaultConfig)
	for s.phase == PhaseFreeFall && s.t < 100 {
		s.Tick(0.005)
	}
	s.Reset()
	if s.phase != PhaseFreeFall || s.flipT != 0 {
		t.Fatalf("po Reset: phase=%s flipT=%v", s.phase, s.flipT)
	}
	cfg := s.Config()
	cfg.IC.Angle = 0.2
	if err := s.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	s.Reset()
	if s.phase != PhaseCatch {
		t.Fatalf("IC.Angle=0.2: phase=%s, oczekiwane catch", s.phase)
	}
}

// TestSimulateBatchEndsWithCatch sprawdza, że batch zwraca rosnący czas i kończy się chwytem.
func TestSimulateBatchEndsWithCatch(t *testing.T) {
	s := newBellyFlopSession(t, wind.DefaultConfig)
	samples := s.SimulateBatch(0.005, 1.0/60, 120)
	if len(samples) < 10 {
		t.Fatalf("za mało próbek: %d", len(samples))
	}
	if samples[0].T != 0 {
		t.Fatalf("pierwsza próbka t=%v", samples[0].T)
	}
	for i := 1; i < len(samples); i++ {
		if samples[i].T+1e-9 < samples[i-1].T {
			t.Fatalf("czas maleje przy i=%d: %v → %v", i, samples[i-1].T, samples[i].T)
		}
	}
	last := samples[len(samples)-1]
	if !last.Caught {
		t.Fatalf("oczekiwany caught na końcu: crashed=%v t=%.2f", last.Crashed, last.T)
	}
	s.mu.Lock()
	running := s.running
	s.mu.Unlock()
	if running {
		t.Fatal("po SimulateBatch sesja powinna być zapauzowana")
	}
}
