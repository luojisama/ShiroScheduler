package main

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTrafficAndLight(t *testing.T) {
	a := trafficAt(" wlan0: 1 0 0 0 0 0 0 0 2\nrmnet_data0: 2 0 0 0 0 0 0 0 3\ntun0: 999 0 0 0 0 0 0 0 0")
	if a.wifi != 3 || a.cell != 5 || a.since(a) != "idle" || a.since(traffic{}) != "unknown" || a.since(traffic{1, 1, true}) != "mixed" || a.since(traffic{3, 1, true}) != "cell" || a.since(traffic{2, 5, true}) != "wifi" {
		t.Fatal(a)
	}
	if lightBand(0, 0) != "unknown" || lightBand(20, 100) != "low" || lightBand(55, 100) != "mid" || lightBand(66, 100) != "high" {
		t.Fatal("light")
	}
}
func TestDiary(t *testing.T) {
	d := Diary{}
	a := Frame{Observation: Observation{"2026-12-15", "org.example.reader", "save", Sample{1, 4000000, 4}, true, 90}, Network: "cell", Light: "low", Level: 2, Applied: 1, Requested: 90, Target: 2.4}
	b := a
	b.T += 5
	b.Q -= 1000
	b.CPU = 20
	b.GPU = -1
	if !d.add(a, b) {
		t.Fatal()
	}
	r := d.Rows[0]
	if r.MWh != 4 || r.AppliedSeconds != 5 || r.RequestedSeconds != 5 || r.Levels[2] != 5 || r.CPUAvg != 20 || r.GPUSeconds != 0 {
		t.Fatal(r)
	}
	b.Q += 2000
	d.add(a, b)
	b.App = "org.example.other"
	d.add(a, b)
	if d.Rejected[a.Day] != 2 || d.Rows[0].Seconds != 5 {
		t.Fatal(d)
	}
	c := defaults()
	c.Excluded[a.App] = true
	if !d.prune(a.Day, c) || len(d.Rows) != 0 {
		t.Fatal(d)
	}
	if !d.prune("2026-12-29", c) || len(d.Rejected) > 0 {
		t.Fatal(d)
	}
	s := Standby{}
	b.T = 2200
	if s.record(a.Observation, b.Observation) || s[a.Day].LongGapSeconds != 2199 || s[a.Day].Seconds != 0 {
		t.Fatal(s)
	}
}
func TestChronological(t *testing.T) {
	cell := func(day, app, mode string, w float64) Cell {
		return Cell{ContextKey: ContextKey{day, app, mode, "wifi", "low"}, Seconds: 1800, MWh: 500 * w}
	}
	a := cell("2026-12-15", "app.a", "save", 2)
	b := cell("2026-12-15", "app.b", "save", 6)
	x := cell("2026-12-16", "app.a", "save", 2)
	y := cell("2026-12-16", "app.a", "balanced", 3)
	r := evaluate([]Cell{y, b, x, a}, "context")
	if r.TestDays != 1 || r.TestSeconds != 3600 || r.Pairs != 1 || r.MatchedSaveW != 2 || r.MatchedBalancedW != 3 || math.Abs(r.BaseMAE-1.5) > 1e-8 || r.OnlineMAE != r.BaseMAE || r.MAE >= r.BaseMAE {
		t.Fatal(r)
	}
	y.Light = "unknown"
	if evaluate([]Cell{x, y}, "context").Pairs != 0 {
		t.Fatal("unknown match")
	}
}
func TestRecorderExport(t *testing.T) {
	old := home
	home = t.TempDir()
	defer func() { home = old }()
	cfg := defaults()
	r := newRecorder()
	s := State{}
	day := time.Now().Format("2006-01-02")
	a := Observation{day, "org.example.reader", "balanced", Sample{1000, 2000000, 4}, true, 60}
	r.step(a, s, cfg, false)
	a.T += 5
	a.Q -= 900
	r.step(a, s, cfg, false)
	if len(r.diary.Rows) != 1 {
		t.Fatal(r)
	}
	path, e := exportReport(cfg)
	if e != nil || !strings.Contains(read(path), a.App) {
		t.Fatal(e)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal("permissions")
	}
	cfg.Excluded[a.App] = true
	if _, e = exportReport(cfg); e != nil || strings.Contains(read(path), a.App) {
		t.Fatal("export exclusions")
	}
	r.step(a, s, cfg, false)
	if len(r.diary.Rows) != 0 {
		t.Fatal("prune")
	}
	cfg = defaults()
	cfg.NoStats = true
	r.step(a, s, cfg, true)
	if r.last.App != "" || len(filteredDiary(cfg).Rows) != 0 {
		t.Fatal("clear")
	}
}

func TestModelGate(t *testing.T) {
	var rows []Cell
	for i := 0; i < 5; i++ {
		day := time.Date(2026, 1, i+1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		for app, mwh := range map[string]float64{"org.example.a": 1000, "org.example.b": 3000} {
			rows = append(rows, Cell{ContextKey: ContextKey{day, app, "save", "wifi", "low"}, Seconds: 1800, MWh: mwh})
		}
	}
	r := evaluate(rows, "context")
	if r.TestDays != 4 || r.ModelTests != 1 || r.OnlineMAE >= r.BaseMAE {
		t.Fatal(r)
	}
}
