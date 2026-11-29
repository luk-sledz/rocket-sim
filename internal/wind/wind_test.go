package wind

import (
	"math"
	"testing"
)

// near porównuje liczby z tolerancją na błędy float.
func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// TestConstantIndependent: stały wiatr nie zależy od t ani h.
func TestConstantIndependent(t *testing.T) {
	c := Config{Type: TypeConstant, Speed: 7}
	if w := c.At(0, 0); w.X != 7 || w.Y != 0 {
		t.Fatalf("got %+v", w)
	}
	if w := c.At(123, 900); w.X != 7 {
		t.Fatalf("zależy od t/h: %+v", w)
	}
}

// TestGustShape: 0 w t=0, S w t=T/2, wracamy do 0 w t=T, zawsze w [0,S].
func TestGustShape(t *testing.T) {
	c := Config{Type: TypeGust, Speed: 10, GustPeriod: 8}
	if !near(c.At(0, 50).X, 0) || !near(c.At(4, 50).X, 10) || !near(c.At(8, 50).X, 0) {
		t.Fatalf("kształt 1−cos: %v %v %v", c.At(0, 50).X, c.At(4, 50).X, c.At(8, 50).X)
	}
	for i := 0; i <= 80; i++ {
		x := c.At(float64(i)*0.1, 50).X
		if x < -1e-9 || x > 10+1e-9 {
			t.Fatalf("poza [0,S]: %v", x)
		}
	}
}

// TestShearProfile: 0 przy h=0, S przy h=10 m, rośnie z wysokością.
func TestShearProfile(t *testing.T) {
	c := Config{Type: TypeShear, Speed: 5}
	if c.At(0, 0).X != 0 {
		t.Fatal("h=0 → 0")
	}
	if !near(c.At(0, ShearRefHeight).X, 5) {
		t.Fatalf("h=10 → S, jest %v", c.At(0, ShearRefHeight).X)
	}
	if c.At(0, 1000).X <= c.At(0, 100).X {
		t.Fatal("wiatr powinien rosnąć z wysokością")
	}
}

// TestUnknownTypeZero: nieznany typ → wiatr zerowy; ValidType odrzuca go.
func TestUnknownTypeZero(t *testing.T) {
	c := Config{Type: "tornado", Speed: 99}
	if w := c.At(1, 1); w.X != 0 || w.Y != 0 {
		t.Fatalf("got %+v", w)
	}
	if ValidType("tornado") || !ValidType(TypeGust) {
		t.Fatal("ValidType")
	}
}
