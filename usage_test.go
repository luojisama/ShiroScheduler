package main

import "testing"

func TestUsage(t *testing.T) {
	u := Usage{}
	a := Observation{"2026-12-14", "com.example.reader", "balanced", Sample{100, 5000000, 4}, true, 90}
	b := a
	b.T += 5
	b.Q -= 1000
	if !u.add(a, b) {
		t.Fatal("sample")
	}
	v := u[a.Day][a.App][a.Mode]
	if v.MWh != 4 || v.MeterSeconds != 5 || v.HzSeconds[90] != 5 {
		t.Fatal(v)
	}
	u.refine(a, b, []int{120, 120, 90, 60, 90})
	if v.HzSeconds[120] != 2 || v.HzSeconds[60] != 1 || v.HzSeconds[90] != 2 {
		t.Fatal(v)
	}
	b.Discharging = false
	u.add(a, b)
	if v.Seconds != 10 || v.MeterSeconds != 5 || v.MWh != 4 {
		t.Fatal(v)
	}
	b.App = "com.another.app"
	if u.add(a, b) {
		t.Fatal("switch")
	}
	b = a
	b.T += 60
	if u.add(a, b) {
		t.Fatal("sleep")
	}
	cfg := defaults()
	if allowed("com.example.bank", cfg) || !allowed(a.App, cfg) {
		t.Fatal("privacy")
	}
	cfg.change([]string{"exclude", a.App})
	cfg.change([]string{"reset"})
	u.prune(a.Day, cfg)
	if len(u) != 0 || allowed(a.App, cfg) {
		t.Fatal("exclusion")
	}
	u.add(a, Observation{a.Day, a.App, a.Mode, Sample{105, 4999000, 4}, true, 120})
	u.prune("2026-12-28", defaults())
	if len(u) != 0 {
		t.Fatal("expiry")
	}
	for _, m := range modes {
		for _, busy := range []float64{1, 50} {
			h := chooseRate(m, busy, 10, "daily")
			if h < 60 || h > 120 || m == "balanced" && h < 90 || m == "performance" && h != 120 {
				t.Fatal(m, h)
			}
		}
	}
}
