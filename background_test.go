package main

import "testing"

func TestRestEnergy(t *testing.T) {
	s := Standby{}
	a := Observation{Day: "2026-12-15", Sample: Sample{10, 6000000, 4}, Discharging: true}
	b := a
	b.T += 600
	b.Q -= 10000
	b.V = 3.8
	if !s.record(a, b) || s[a.Day].MWh != 39 || s[a.Day].Seconds != 600 {
		t.Fatal(s)
	}
	for _, change := range []func(*Observation){
		func(v *Observation) { v.T = a.T }, func(v *Observation) { v.T += 1801 }, func(v *Observation) { v.Day = "2026-12-16" }, func(v *Observation) { v.Q = a.Q + 5 }, func(v *Observation) { v.V = 0 }, func(v *Observation) { v.Discharging = false }, func(v *Observation) { v.Mode = "save" },
	} {
		bad := b
		change(&bad)
		if s.record(a, bad) {
			t.Fatal(bad)
		}
	}
	s["2026-12-01"] = Rest{}
	s["2026-12-02"] = Rest{}
	if !s.prune(a.Day) || len(s) != 2 {
		t.Fatal(s)
	}
}
func TestProcessStates(t *testing.T) {
	pkgs := `package:org.example.one uid:10023
package:org.example.two uid:10024
package:org.example.shared uid:10025
package:org.example.shared2 uid:10025
package:org.example.bank uid:10026
package:org.example.hidden uid:10027
package:org.example.other uid:10028`
	dump := `Estimated power use (mAh):
 UID u0a23: 12.4 fg: 3 (1m) bg: 1.25 (2m) fgs: 4.125 (20m)
 UID 10024: 4 fgs: 0.3 ( cpu:bg: 99 )
 UID u0a25: 10 bg: 3
 UID u0a26: 10 bg: 3
 UID u0a27: 10 bg: 3
 UID u0a28: 10 ( cpu:bg: 3 )
 UID u1a23: 1 bg: 1`
	c := defaults()
	c.Excluded["org.example.hidden"] = true
	r := breakdown(pkgs, dump, c)
	if len(r) != 2 || r[0].Package != "org.example.one" || *r[0].BG != 1.25 || *r[0].FGS != 4.125 || r[1].BG != nil || *r[1].FGS != 0.3 {
		t.Fatal(r)
	}
	c.NoStats = true
	if len(breakdown(pkgs, dump, c)) != 0 || len(breakdown(pkgs, "unknown", defaults())) != 0 {
		t.Fatal("unexpected data")
	}
}
