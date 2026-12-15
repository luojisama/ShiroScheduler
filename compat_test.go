package main

import (
	"math"
	"testing"
)

func TestPauseAndResume(t *testing.T) {
	var w Window
	for i := 0; i <= 200; i += 5 {
		w.add(Sample{int64(i), 5000000 - 100*float64(i), 4})
	}
	w.resume(Sample{260, 4900000, 4})
	for i := 5; i <= 100; i += 5 {
		got := w.add(Sample{260 + int64(i), 4900000 - 100*float64(i), 4})
		if i == 100 && math.Abs(got-1.44) > 0.001 {
			t.Fatal(got)
		}
	}
	w.resume(Sample{500, 4700000, 4})
	if len(w) != 1 {
		t.Fatal("long gap")
	}
	if scene("com.tencent.tim") != "daily" || scene("com.max.xiaoheihe") != "daily" {
		t.Fatal("TIM")
	}
}
func TestWindows(t *testing.T) {
	var w Window
	for sec := 0; sec <= 360; sec += 7 {
		got := w.add(Sample{int64(sec), 6000000 - float64(sec)*100, 4.05})
		if sec >= 300 && math.Abs(got-1.458) > 1e-6 {
			t.Fatal(sec, got)
		}
	}
	w.add(Sample{361, 0, 4})
	if len(w) != 0 {
		t.Fatal("invalid meter")
	}
}
func TestPresets(t *testing.T) {
	for id, chip := range chips {
		if identify(id) != chip {
			t.Fatal(id)
		}
		if chip.Best < chip.Low || chip.Best > chip.High {
			t.Fatal(id, chip)
		}
		a := targets("other", 5000, chip, Learn{})
		if !(a["save"] < a["balanced"] && a["performance"] == 0) {
			t.Fatal(a)
		}
	}
	if identify("SM8950").Best != 0 || identify("SM8975").Best == 0 || identify("SM8450").Best == identify("SM8475").Best {
		t.Fatal("curve mapping")
	}
	a := targets("other", 5000, Chip{}, Learn{Seconds: 21600, Wh: 18.9})
	if a["balanced"] != 3 {
		t.Fatal(a)
	}
	c := defaults()
	for _, m := range modes {
		for _, v := range []string{"0.50", "20", "0", "-1"} {
			if c.change([]string{"limit", m, v}) != nil {
				t.Fatal(m, v)
			}
		}
	}
	if c.change([]string{"app", "com.example", "performance"}) != nil || c.change([]string{"app", "com.example", "remove"}) != nil || len(c.Apps) != 0 {
		t.Fatal(c)
	}
}
func TestFeedback(t *testing.T) {
	var c Control
	for i := int64(1); i <= 5; i++ {
		if got := c.step(i*60, "performance", 5, 2); got != min(3, int(i)) {
			t.Fatal(got)
		}
	}
	if c.step(360, "performance", 2, 2) != 3 {
		t.Fatal("deadband")
	}
	if c.step(420, "performance", 5, 0) != 0 {
		t.Fatal("uncapped")
	}
}
