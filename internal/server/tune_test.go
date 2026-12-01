//go:build tune

// Narzędzie do strojenia regulatorów i parametrów flipu (build tag tune;
// nie wchodzi do zwykłego `go test ./...`). Metoda: docs/control/tuning.md.
//
//	go test -tags tune -run TestTuneReport ./internal/server -v  # wynik każdego scenariusza
//	go test -tags tune -run TestTuneTrace  ./internal/server -v  # przebieg domyślnego lotu
//	go test -tags tune -run TestTuneSearch ./internal/server -v  # przeszukiwanie nastaw (~1 min)
package server

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"sort"
	"sync"
	"testing"

	"rocket-sim/internal/rocket"
	"rocket-sim/internal/wind"
)

const (
	tuneDt        = 0.005
	tuneMaxT      = 150.0
	tuneMinY      = 110.0  // minimalna dopuszczalna wysokość [m]
	tuneFailScore = 1000.0 // kara za scenariusz bez poprawnego chwytu
)

// scenario to jeden przypadek: warunki początkowe i wiatr.
type scenario struct {
	name string
	ic   InitialConditions
	w    wind.Config
}

func constWind(s float64) wind.Config {
	return wind.Config{Type: wind.TypeConstant, Speed: s, GustPeriod: 10}
}

// modify zwraca kopię ic zmienioną przez f.
func modify(ic InitialConditions, f func(*InitialConditions)) InitialConditions {
	f(&ic)
	return ic
}

// verticalScenarios zwraca przypadki startu pionowego (bez flipu).
func verticalScenarios() []scenario {
	d := VerticalIC()
	return []scenario{
		{"v", d, constWind(0)},
		{"v w+10", d, constWind(10)}, {"v w-10", d, constWind(-10)},
		{"v w+15", d, constWind(15)}, {"v w-15", d, constWind(-15)},
		{"v shear10", d, wind.Config{Type: wind.TypeShear, Speed: 10, GustPeriod: 10}},
		{"v gust15", d, wind.Config{Type: wind.TypeGust, Speed: 15, GustPeriod: 10}},
		{"v x-200", modify(d, func(c *InitialConditions) { c.X = -200 }), constWind(0)},
		{"v x-30", modify(d, func(c *InitialConditions) { c.X = -30 }), constWind(0)},
		{"v x+80", modify(d, func(c *InitialConditions) { c.X = 80 }), constWind(0)},
		{"v vx+20", modify(d, func(c *InitialConditions) { c.Vx = 20 }), constWind(0)},
		{"v y500", modify(d, func(c *InitialConditions) { c.Y = 500 }), constWind(0)},
		{"v y2000", modify(d, func(c *InitialConditions) { c.Y = 2000 }), constWind(0)},
		{"v vy-50", modify(d, func(c *InitialConditions) { c.Vy = -50 }), constWind(0)},
		{"v ang0.2", modify(d, func(c *InitialConditions) { c.Angle = 0.2 }), constWind(5)},
	}
}

// bellyFlopScenarios zwraca przypadki belly flopu; pierwszy to scenariusz domyślny.
func bellyFlopScenarios() []scenario {
	d := BellyFlopIC()
	return []scenario{
		{"bf", d, constWind(0)},
		{"bf w+10", d, constWind(10)}, {"bf w-10", d, constWind(-10)},
		{"bf w+15", d, constWind(15)}, {"bf w-15", d, constWind(-15)},
		{"bf shear10", d, wind.Config{Type: wind.TypeShear, Speed: 10, GustPeriod: 10}},
		{"bf gust15", d, wind.Config{Type: wind.TypeGust, Speed: 15, GustPeriod: 10}},
		{"bf x0", modify(d, func(c *InitialConditions) { c.X = 0 }), constWind(0)},
		{"bf x+200", modify(d, func(c *InitialConditions) { c.X = 200 }), constWind(0)},
		{"bf y700", modify(d, func(c *InitialConditions) { c.Y = 700 }), constWind(0)},
		{"bf y2000", modify(d, func(c *InitialConditions) { c.Y = 2000 }), constWind(0)},
	}
}

func allScenarios() []scenario { return append(verticalScenarios(), bellyFlopScenarios()...) }

// result to wynik jednego lotu.
type result struct {
	caught    bool
	t         float64
	hullX     float64 // max X kadłuba poniżej szczytu wieży
	minY      float64
	catchTilt float64 // max |θ| w oknie chwytu
	fuelLeft  float64
}

// simulate odtwarza lot w Session i zbiera metryki.
func simulate(cfg SessionConfig, sc scenario) result {
	cfg.IC, cfg.Wind = sc.ic, sc.w
	s := NewSession()
	if err := s.SetConfig(cfg); err != nil {
		panic(err)
	}
	s.Reset()
	s.Start()
	res := result{hullX: math.Inf(-1), minY: math.Inf(1)}
	for s.t < tuneMaxT && !s.caught && !s.crashed {
		s.Tick(tuneDt)
		res.hullX = math.Max(res.hullX, rocket.HullMaxX(s.r.Pos.X, s.r.Pos.Y, s.r.Angle))
		res.minY = math.Min(res.minY, s.r.Pos.Y)
		if s.catching {
			res.catchTilt = math.Max(res.catchTilt, math.Abs(s.r.Angle))
		}
	}
	res.caught, res.t, res.fuelLeft = s.caught, s.t, s.r.Fuel
	return res
}

// scoreOne zwraca czas chwytu [s] albo karę ≥ tuneFailScore/2 przy naruszeniu ograniczeń.
func scoreOne(r result) float64 {
	switch {
	case !r.caught:
		return tuneFailScore
	case r.hullX > hullClearX:
		return tuneFailScore/2 + r.hullX
	case r.minY < tuneMinY:
		return tuneFailScore/2 + (tuneMinY - r.minY)
	case r.catchTilt > hullMaxCatchTilt:
		return tuneFailScore/2 + r.catchTilt
	}
	return r.t
}

// score zwraca średni wynik + 0.5·najgorszy po scenariuszach.
func score(cfg SessionConfig, scs []scenario) float64 {
	sum, worst := 0.0, 0.0
	for _, sc := range scs {
		v := scoreOne(simulate(cfg, sc))
		sum += v
		worst = math.Max(worst, v)
	}
	return sum/float64(len(scs)) + 0.5*worst
}

// param opisuje strojony parametr: zakres (jak w sanitizeSessionConfig) i dostęp do pola.
// Wysokość zapłonu nie jest strojona: przy wysokim zapłonie optymalizator usuwa fazę spadku.
type param struct {
	name   string
	lo, hi float64
	log    bool // zaburzenia multiplikatywne
	get    func(*SessionConfig) *float64
}

var params = []param{
	{"alt.a", 1, 12, true, func(c *SessionConfig) *float64 { return &c.Altitude.BrakeAccel }},
	{"alt.tau", 0.3, 3, true, func(c *SessionConfig) *float64 { return &c.Altitude.Tau }},
	{"alt.kv", 0.5, 10, true, func(c *SessionConfig) *float64 { return &c.Altitude.VelKp }},
	{"lat.posKp", 0.02, 0.5, true, func(c *SessionConfig) *float64 { return &c.Lateral.PosKp }},
	{"lat.maxVx", 10, 150, false, func(c *SessionConfig) *float64 { return &c.Lateral.MaxLateralSpeed }},
	{"lat.brake", 0.3, 10, true, func(c *SessionConfig) *float64 { return &c.Lateral.BrakeAccel }},
	{"lat.velKp", 0.005, 0.08, true, func(c *SessionConfig) *float64 { return &c.Lateral.VelKp }},
	{"lat.velKi", 0.0005, 0.008, true, func(c *SessionConfig) *float64 { return &c.Lateral.VelKi }},
	{"lat.izone", 0.2, 6, true, func(c *SessionConfig) *float64 { return &c.Lateral.IntegZone }},
	{"lat.maxTilt", 0.1, 1.2, false, func(c *SessionConfig) *float64 { return &c.Lateral.MaxTilt }},
	{"att.kp", 0.5, 7, true, func(c *SessionConfig) *float64 { return &c.Attitude.Kp }},
	{"att.kd", 0.5, 6, true, func(c *SessionConfig) *float64 { return &c.Attitude.Kd }},
	{"flip.dur", 1.5, 5, false, func(c *SessionConfig) *float64 { return &c.Flip.Duration }},
	{"flip.thr", 0.4, 0.8, false, func(c *SessionConfig) *float64 { return &c.Flip.Throttle }},
	{"flip.gimbal", 0.4, 0.6, false, func(c *SessionConfig) *float64 { return &c.Flip.MaxGimbal }},
	{"flip.handoff", 0.05, 0.5, false, func(c *SessionConfig) *float64 { return &c.Flip.HandoffAngle }},
}

// perturb zwraca kopię base z losowo zaburzonymi parametrami.
func perturb(rng *rand.Rand, base SessionConfig, sigma float64) SessionConfig {
	c := base
	for _, p := range params {
		v := p.get(&c)
		if p.log {
			*v *= math.Exp(rng.NormFloat64() * sigma)
		} else {
			*v += rng.NormFloat64() * sigma * (p.hi - p.lo)
		}
		*v = math.Max(p.lo, math.Min(p.hi, *v))
	}
	return c
}

// robustMults to stałe mnożniki rozstrojenia parametrów (σ = 10%).
var robustMults = func() [][]float64 {
	rng := rand.New(rand.NewSource(99))
	out := make([][]float64, 4)
	for k := range out {
		out[k] = make([]float64, len(params))
		for i := range out[k] {
			out[k][i] = math.Exp(rng.NormFloat64() * 0.1)
		}
	}
	return out
}()

// objective: score po wszystkich scenariuszach + waga czasu domyślnego belly flopu
// i jego odporności na rozstrojenie parametrów.
func objective(cfg SessionConfig) float64 {
	ideal := bellyFlopScenarios()[0]
	v := score(cfg, allScenarios()) + 3*scoreOne(simulate(cfg, ideal))
	for _, m := range robustMults {
		c := cfg
		for i, p := range params {
			*p.get(&c) *= m[i]
		}
		v += scoreOne(simulate(c, ideal)) / float64(len(robustMults))
	}
	return v
}

// cand to kandydat (nastawy + wynik).
type cand struct {
	cfg   SessionConfig
	score float64
}

// evalParallel liczy wynik kandydatów na wszystkich rdzeniach.
func evalParallel(cfgs []SessionConfig, f func(SessionConfig) float64) []cand {
	out := make([]cand, len(cfgs))
	var wg sync.WaitGroup
	ch := make(chan int)
	for w := 0; w < runtime.NumCPU(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range ch {
				out[i] = cand{cfgs[i], f(cfgs[i])}
			}
		}()
	}
	for i := range cfgs {
		ch <- i
	}
	close(ch)
	wg.Wait()
	return out
}

// search zaburza najlepszych kandydatów z malejącym σ i zwraca ranking.
func search(seeds []SessionConfig, f func(SessionConfig) float64, rng *rand.Rand, perSigma int) []cand {
	top := evalParallel(seeds, f)
	for _, sigma := range []float64{0.3, 0.2, 0.1, 0.05, 0.03} {
		sort.Slice(top, func(i, j int) bool { return top[i].score < top[j].score })
		if len(top) > 8 {
			top = top[:8]
		}
		var next []SessionConfig
		for _, c := range top {
			for k := 0; k < perSigma/len(top); k++ {
				next = append(next, perturb(rng, c.cfg, sigma))
			}
		}
		top = append(evalParallel(next, f), top...)
		fmt.Printf("sigma=%.2f\n", sigma)
	}
	sort.Slice(top, func(i, j int) bool { return top[i].score < top[j].score })
	return top
}

// describe zwraca nastawy w jednej linii.
func describe(c SessionConfig) string {
	s := ""
	for _, p := range params {
		s += fmt.Sprintf("%s=%.4g ", p.name, *p.get(&c))
	}
	return s
}

// report drukuje wynik każdego scenariusza dla danych nastaw.
func report(label string, cfg SessionConfig, scs []scenario) {
	fmt.Printf("== %s: score=%.2f\n   %s\n", label, score(cfg, scs), describe(cfg))
	for _, sc := range scs {
		r := simulate(cfg, sc)
		fmt.Printf("   %-11s caught=%-5v t=%6.1f hullX=%7.2f minY=%6.1f θcatch=%.3f fuel=%5.0f\n",
			sc.name, r.caught, r.t, r.hullX, r.minY, r.catchTilt, r.fuelLeft)
	}
}

// TestTuneReport drukuje wynik każdego scenariusza dla DefaultSessionConfig.
func TestTuneReport(t *testing.T) {
	report("domyślne", DefaultSessionConfig(), allScenarios())
}

// TestTuneTrace drukuje przebieg domyślnego lotu co 1 s i przy zmianie fazy.
func TestTuneTrace(t *testing.T) {
	s := NewSession()
	s.Start()
	last, next := Phase(""), 0.0
	for s.t < tuneMaxT && !s.caught && !s.crashed {
		if s.phase != last || s.t >= next {
			r := s.r
			fmt.Printf("t=%5.1f %-8s X=%7.1f Y=%7.1f Vx=%6.1f Vy=%6.1f θ=%6.3f thr=%.2f fuel=%5.0f\n",
				s.t, s.phase, r.Pos.X, r.Pos.Y, r.Vel.X, r.Vel.Y, r.Angle, r.Throttle, r.Fuel)
			last, next = s.phase, s.t+1
		}
		s.Tick(tuneDt)
	}
	fmt.Printf("koniec t=%.1f caught=%v crashed=%v fuel=%.0f\n", s.t, s.caught, s.crashed, s.r.Fuel)
}

// TestTuneSearch szuka nastaw minimalizujących objective, startując od domyślnych.
func TestTuneSearch(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	top := search([]SessionConfig{DefaultSessionConfig()}, objective, rng, 2000)
	for i := 0; i < 3; i++ {
		fmt.Printf("top%d=%.2f %s\n", i+1, top[i].score, describe(top[i].cfg))
	}
	report("najlepszy", top[0].cfg, allScenarios())
}
