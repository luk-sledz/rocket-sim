//go:build tune

// Narzędzie do strojenia regulatorów (nie wchodzi do zwykłego `go test ./...`).
//
// Uruchomienie:
//
//	go test -tags tune -run TestTuneReport      ./internal/server -v   # wynik dla DefaultSessionConfig
//	go test -tags tune -run TestTuneSensitivity ./internal/server -v   # czułość na pojedynczy parametr
//	go test -tags tune -run TestTuneSearch      ./internal/server -v   # szukanie odpornych nastaw (~1 min)
//
// Kryterium: jak najszybszy chwyt, ale przy ograniczeniach z funkcji scoreOne.
package server

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"sort"
	"sync"
	"testing"

	"rocket-sim/internal/wind"
)

const (
	tuneDt        = 0.005
	tuneMaxT      = 150.0
	tuneMinY      = 110.0  // poniżej tej wysokości lot uznajemy za nieudany
	tuneFailScore = 1000.0 // kara za scenariusz bez poprawnego chwytu
)

// scenario to jeden przypadek testowy: warunki początkowe i wiatr.
type scenario struct {
	name string
	ic   InitialConditions
	w    wind.Config
}

// scenarios zwraca zestaw przypadków: wiatr stały/shear/porywy, różne X, Y, Vy, Vx i kąt startowy.
func scenarios() []scenario {
	d := DefaultSessionConfig().IC
	ic := func(f func(*InitialConditions)) InitialConditions { c := d; f(&c); return c }
	c := func(s float64) wind.Config { return wind.Config{Type: wind.TypeConstant, Speed: s, GustPeriod: 10} }
	shear := func(s float64) wind.Config { return wind.Config{Type: wind.TypeShear, Speed: s, GustPeriod: 10} }
	gust := func(s, T float64) wind.Config { return wind.Config{Type: wind.TypeGust, Speed: s, GustPeriod: T} }
	return []scenario{
		{"default", d, c(0)},
		{"w+10", d, c(10)}, {"w+15", d, c(15)}, {"w+20", d, c(20)}, {"w+25", d, c(25)},
		{"w-15", d, c(-15)}, {"w-20", d, c(-20)},
		{"shear10", d, shear(10)}, {"shear15", d, shear(15)},
		{"gust15", d, gust(15, 10)}, {"gust20T5", d, gust(20, 5)},
		{"x-500", ic(func(c *InitialConditions) { c.X = -500 }), c(0)},
		{"x-250", ic(func(c *InitialConditions) { c.X = -250 }), c(0)},
		{"x-30", ic(func(c *InitialConditions) { c.X = -30 }), c(0)},
		{"x+80", ic(func(c *InitialConditions) { c.X = 80 }), c(0)},
		{"x-150w+15", ic(func(c *InitialConditions) { c.X = -150 }), c(15)},
		{"vx+20", ic(func(c *InitialConditions) { c.Vx = 20 }), c(10)},
		{"y500", ic(func(c *InitialConditions) { c.Y = 500 }), c(0)},
		{"y2000", ic(func(c *InitialConditions) { c.Y = 2000 }), c(0)},
		{"vy-200", ic(func(c *InitialConditions) { c.Vy = -200 }), c(0)},
		{"vy-30", ic(func(c *InitialConditions) { c.Vy = -30 }), c(0)},
		{"ang0.2", ic(func(c *InitialConditions) { c.Angle = 0.2 }), c(5)},
	}
}

// result to wynik jednego lotu.
type result struct {
	caught    bool
	t         float64
	hullX     float64 // max X kadłuba poniżej szczytu wieży
	minY      float64
	catchTilt float64 // max |θ| w oknie chwytu
	fuelLeft  float64
}

// simulate odtwarza lot w Session (te same regulatory co w serwerze) i zbiera metryki.
func simulate(cfg SessionConfig, sc scenario) result {
	cfg.IC, cfg.Wind = sc.ic, sc.w
	s := NewSession()
	if err := s.SetConfig(cfg); err != nil {
		panic(err)
	}
	s.Reset() // IC działają dopiero po Reset
	s.Start()
	res := result{hullX: math.Inf(-1), minY: math.Inf(1)}
	for s.t < tuneMaxT && !s.caught && !s.crashed {
		s.Tick(tuneDt)
		res.hullX = math.Max(res.hullX, hullMaxX(s.r.Pos.X, s.r.Pos.Y, s.r.Angle))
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

// failed zwraca true, gdy scoreOne wskazuje naruszenie ograniczeń.
func failed(r result) bool { return scoreOne(r) >= tuneFailScore/2 }

// score: średni wynik + 0.5·najgorszy po wszystkich scenariuszach (nagradza odporność).
func score(cfg SessionConfig, scs []scenario) float64 {
	sum, worst := 0.0, 0.0
	for _, sc := range scs {
		v := scoreOne(simulate(cfg, sc))
		sum += v
		worst = math.Max(worst, v)
	}
	return sum/float64(len(scs)) + 0.5*worst
}

// param opisuje jeden strojony parametr: zakres losowania i dostęp do pola.
type param struct {
	name   string
	lo, hi float64
	log    bool // losowanie logarytmiczne
	get    func(*SessionConfig) *float64
}

var params = []param{
	{"alt.kp", 0.0005, 0.1, true, func(c *SessionConfig) *float64 { return &c.Altitude.Kp }},
	{"alt.kd", 0.002, 0.6, true, func(c *SessionConfig) *float64 { return &c.Altitude.Kd }},
	{"lat.posKp", 0.05, 1.0, true, func(c *SessionConfig) *float64 { return &c.Lateral.PosKp }},
	{"lat.maxVx", 5, 40, false, func(c *SessionConfig) *float64 { return &c.Lateral.MaxLateralSpeed }},
	{"lat.velKp", 0.02, 0.4, true, func(c *SessionConfig) *float64 { return &c.Lateral.VelKp }},
	{"lat.velKi", 0.001, 0.05, true, func(c *SessionConfig) *float64 { return &c.Lateral.VelKi }},
	{"lat.maxTilt", 0.10, 0.40, false, func(c *SessionConfig) *float64 { return &c.Lateral.MaxTilt }},
	{"att.kp", 0.5, 6, true, func(c *SessionConfig) *float64 { return &c.Attitude.Kp }},
	{"att.kd", 0.1, 3, true, func(c *SessionConfig) *float64 { return &c.Attitude.Kd }},
}

// sample losuje wartość parametru z jego zakresu.
func sample(rng *rand.Rand, p param) float64 {
	u := rng.Float64()
	if p.log {
		return math.Exp(math.Log(p.lo) + u*(math.Log(p.hi)-math.Log(p.lo)))
	}
	return p.lo + u*(p.hi-p.lo)
}

// perturb zwraca kopię base z losowo zaburzonymi parametrami (σ względne / względem zakresu).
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
		fmt.Printf("   %-10s caught=%-5v t=%6.1f hullX=%7.2f minY=%6.1f θcatch=%.3f fuel=%5.0f\n",
			sc.name, r.caught, r.t, r.hullX, r.minY, r.catchTilt, r.fuelLeft)
	}
}

// TestTuneReport pokazuje wyniki dla DefaultSessionConfig.
func TestTuneReport(t *testing.T) {
	report("domyślne", DefaultSessionConfig(), scenarios())
}

// TestTuneSensitivity zmienia po jednym parametrze (×0.6…×1.6) i drukuje
// "liczba porażek/średni czas" — pokazuje margines wokół domyślnych nastaw.
func TestTuneSensitivity(t *testing.T) {
	scs := scenarios()
	for _, p := range params {
		line := fmt.Sprintf("%-12s", p.name)
		for _, m := range []float64{0.6, 0.75, 0.9, 1.0, 1.15, 1.3, 1.6} {
			c := DefaultSessionConfig()
			*p.get(&c) *= m
			fails, sum := 0, 0.0
			for _, sc := range scs {
				if r := simulate(c, sc); failed(r) {
					fails++
				} else {
					sum += r.t
				}
			}
			line += fmt.Sprintf(" ×%.2f:%d/%.0fs", m, fails, sum/math.Max(1, float64(len(scs)-fails)))
		}
		fmt.Println(line)
	}
}

// robustMults: stałe mnożniki rozstrojenia (σ=10%), te same dla każdego kandydata.
var robustMults = func() [][]float64 {
	rng := rand.New(rand.NewSource(99))
	out := make([][]float64, 8)
	for k := range out {
		out[k] = make([]float64, len(params))
		for i := range out[k] {
			out[k][i] = math.Exp(rng.NormFloat64() * 0.1)
		}
	}
	return out
}()

// robustScore: średni score z wersji nominalnej i 8 rozstrojonych (preferuje zestawy odporne).
func robustScore(cfg SessionConfig, scs []scenario) float64 {
	sum := score(cfg, scs)
	for _, m := range robustMults {
		c := cfg
		for i, p := range params {
			*p.get(&c) *= m[i]
		}
		sum += score(c, scs)
	}
	return sum / float64(len(robustMults)+1)
}

// TestTuneSearch: losowanie + zawężanie wokół najlepszych, z kryterium robustScore.
func TestTuneSearch(t *testing.T) {
	scs := scenarios()
	f := func(c SessionConfig) float64 { return robustScore(c, scs) }
	rng := rand.New(rand.NewSource(5))

	seeds := []SessionConfig{DefaultSessionConfig()}
	for i := 0; i < 400; i++ {
		c := DefaultSessionConfig()
		for _, p := range params {
			*p.get(&c) = sample(rng, p)
		}
		seeds = append(seeds, c)
	}
	top := evalParallel(seeds, f)
	sort.Slice(top, func(i, j int) bool { return top[i].score < top[j].score })
	top = top[:8]
	fmt.Printf("start: best=%.2f (domyślne=%.2f)\n", top[0].score, f(DefaultSessionConfig()))

	for _, sigma := range []float64{0.2, 0.1, 0.05} {
		var next []SessionConfig
		for _, c := range top {
			for k := 0; k < 40; k++ {
				next = append(next, perturb(rng, c.cfg, sigma))
			}
		}
		res := append(evalParallel(next, f), top...)
		sort.Slice(res, func(i, j int) bool { return res[i].score < res[j].score })
		top = res[:8]
		fmt.Printf("sigma=%.2f best=%.2f\n", sigma, top[0].score)
	}
	for i := 0; i < 3; i++ {
		fmt.Printf("top%d=%.2f %s\n", i+1, top[i].score, describe(top[i].cfg))
	}
}
