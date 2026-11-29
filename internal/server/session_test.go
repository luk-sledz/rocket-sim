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
