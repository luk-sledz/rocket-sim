package control

import (
	"math"
	"testing"
)

// TestFlipAngleCmdEndpoints sprawdza brzegi rampy, środek i symetrię znaku.
func TestFlipAngleCmdEndpoints(t *testing.T) {
	cfg := DefaultFlipConfig
	a0 := math.Pi / 2
	end := cfg.HandoffAngle
	if got := FlipAngleCmd(a0, 0, cfg); got != a0 {
		t.Fatalf("t=0: %v", got)
	}
	if got := FlipAngleCmd(a0, cfg.Duration/2, cfg); math.Abs(got-(a0+end)/2) > 1e-12 {
		t.Fatalf("t=T/2: %v", got)
	}
	if got := FlipAngleCmd(a0, cfg.Duration+1, cfg); got != end {
		t.Fatalf("t>T: %v", got)
	}
	if FlipAngleCmd(-a0, 1, cfg) != -FlipAngleCmd(a0, 1, cfg) {
		t.Fatal("brak symetrii znaku")
	}
}

// TestFlipAngleCmdMonotonic sprawdza, że rampa maleje do kąta przekazania bez przestrzału.
func TestFlipAngleCmdMonotonic(t *testing.T) {
	cfg := DefaultFlipConfig
	prev := math.Inf(1)
	for e := 0.0; e <= cfg.Duration+0.5; e += 0.01 {
		v := FlipAngleCmd(math.Pi/2, e, cfg)
		if v > prev || v < cfg.HandoffAngle {
			t.Fatalf("e=%.2f: %v (prev %v)", e, v, prev)
		}
		prev = v
	}
}

// TestFlipDone sprawdza warunek przekazania sterowania.
func TestFlipDone(t *testing.T) {
	cfg := DefaultFlipConfig
	h := cfg.HandoffAngle
	cases := []struct {
		a    float64
		want bool
	}{
		{0, true},
		{h, true},
		{-h, true},
		{h + 0.01, false},
		{-math.Pi / 2, false},
	}
	for _, c := range cases {
		if got := FlipDone(c.a, cfg); got != c.want {
			t.Fatalf("θ=%v: got %v", c.a, got)
		}
	}
}
