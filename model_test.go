package main

import (
	"math"
	"testing"
)

func TestEnergy(t *testing.T) {
	var w Window
	for i := 0; i <= 400; i += 5 {
		p := w.add(Sample{int64(i), 6000000 - 200*float64(i), 4})
		if i < 300 && p != 0 || i >= 300 && math.Abs(p-2.88) > .00001 {
			t.Fatal(i, p)
		}
	}
	if w.add(Sample{405, 7000000, 4}) != 0 || len(w) != 1 {
		t.Fatal("charging")
	}
	w.add(Sample{510, 6990000, 4})
	if len(w) != 1 {
		t.Fatal("gap")
	}
}
func TestSettings(t *testing.T) {
	c := defaults()
	for _, a := range [][]string{{"limit", "save", "1.23"}, {"limit", "save", "NaN"}, {"mode", "stock"}, {"app", "x.y;id", "save"}, {"limit", "balanced", "21"}} {
		if c.change(a) == nil {
			t.Fatal(a)
		}
	}
	for _, a := range [][]string{{"limit", "balanced", "2.45"}, {"mode", "performance"}, {"app", "com.test", "save"}, {"limit", "performance", "0"}} {
		if c.change(a) != nil {
			t.Fatal(a)
		}
	}
	if c.Limits["balanced"] != 2.45 || c.Limits["save"] != -1 || c.Apps["com.test"] != "save" {
		t.Fatal(c)
	}
}
func TestPolicy(t *testing.T) {
	auto := targets("popsicle", 7146, identify("SM8850"), Learn{})
	if auto["save"] != 2.41 || auto["balanced"] != 2.65 || auto["performance"] != 0 {
		t.Fatal(auto)
	}
	c := Control{1, 0}
	if c.step(10, "balanced", 4, 2) != 1 || c.step(60, "balanced", 4, 2) != 2 || c.step(120, "balanced", 1, 2) != 1 {
		t.Fatal(c)
	}
	if scene("com.android.camera") != "protected" || scene("com.unknown.app") != "unknown" {
		t.Fail()
	}
}
