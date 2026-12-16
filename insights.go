package main

import (
	"math"
	"sort"
	"time"
)

// Each cell is a daily aggregate. Neither timestamps nor individual readings survive.
type ContextKey struct{ Day, App, Mode, Network, Light string }
type Cell struct {
	ContextKey
	Seconds                                                                                         int64
	MWh                                                                                             float64
	CPUSeconds, GPUSeconds, TempSeconds, HzSeconds, AppliedSeconds, RequestedSeconds, TargetSeconds int64
	CPUAvg, GPUAvg, TempAvg, HzAvg, TargetAvg                                                       float64
	Levels                                                                                          [4]int64
}
type Diary struct {
	Rows     []Cell
	Rejected map[string]int64
}
type Frame struct {
	Observation
	Network, Light            string
	CPU, GPU, Temp, Target    float64
	Level, Applied, Requested int
}

func average(prev *float64, seconds *int64, v float64, dt int64) {
	*seconds += dt
	*prev += (v - *prev) * float64(dt) / float64(*seconds)
}

func (d *Diary) prune(day string, c Config) bool {
	today, e := time.Parse("2006-01-02", day)
	if e != nil {
		return false
	}
	start := today.AddDate(0, 0, -13).Format("2006-01-02")
	out := d.Rows[:0]
	changed := false
	for _, r := range d.Rows {
		if r.Day < start || r.Day > day || c.Excluded[r.App] || sensitive.MatchString(r.App) {
			changed = true
			continue
		}
		out = append(out, r)
	}
	d.Rows = out
	for k := range d.Rejected {
		if k < start || k > day {
			delete(d.Rejected, k)
			changed = true
		}
	}
	return changed
}

func (d *Diary) add(a, b Frame) bool {
	dt := b.T - a.T
	if a.App == "" || b.App == "" || !a.Discharging || !b.Discharging || a.Day != b.Day || dt < 1 {
		return false
	}
	if d.Rejected == nil {
		d.Rejected = map[string]int64{}
	}
	e, ok := intervalEnergy(a.Observation, b.Observation)
	if !ok || a.Mode != b.Mode || a.App != b.App || a.Target != b.Target {
		d.Rejected[a.Day]++
		return true
	}
	k := ContextKey{a.Day, a.App, a.Mode, a.Network, a.Light}
	// Only today's trailing rows can match. Cap dimensional growth on unusual devices.
	var r *Cell
	for i := len(d.Rows) - 1; i >= 0; i-- {
		if d.Rows[i].ContextKey == k {
			r = &d.Rows[i]
			break
		}
	}
	if r == nil {
		if len(d.Rows) >= 8192 {
			d.Rejected[a.Day]++
			return true
		}
		d.Rows = append(d.Rows, Cell{ContextKey: k})
		r = &d.Rows[len(d.Rows)-1]
	}
	r.Seconds += dt
	r.MWh = math.Round((r.MWh+e)*10000) / 10000
	// CPU busy is the delta ending at b. Settings at a governed this interval.
	if b.CPU >= 0 && b.CPU <= 100 {
		average(&r.CPUAvg, &r.CPUSeconds, b.CPU, dt)
	}
	if b.GPU >= 0 && b.GPU <= 100 {
		average(&r.GPUAvg, &r.GPUSeconds, b.GPU, dt)
	}
	if a.Temp > 0 && a.Temp < 80 {
		average(&r.TempAvg, &r.TempSeconds, a.Temp, dt)
	}
	if a.Hz > 0 && a.Hz <= 360 {
		average(&r.HzAvg, &r.HzSeconds, float64(a.Hz), dt)
	}
	if a.Target > 0 {
		average(&r.TargetAvg, &r.TargetSeconds, a.Target, dt)
	}
	if a.Applied > 0 {
		r.AppliedSeconds += dt
	}
	if a.Requested > 0 {
		r.RequestedSeconds += dt
	}
	if a.Level >= 0 && a.Level <= 3 {
		r.Levels[a.Level] += dt
	}
	return true
}

type energy struct {
	Seconds int64
	MWh     float64
}

func (e *energy) add(s int64, m float64) { e.Seconds += s; e.MWh += m }
func (e energy) watts() float64 {
	if e.Seconds <= 0 {
		return 0
	}
	return e.MWh * 3.6 / float64(e.Seconds)
}
func (e energy) blend(prior float64) float64 {
	// Ten minutes of prior weight stabilises short observations.
	return (e.MWh*3.6 + 600*prior) / (float64(e.Seconds) + 600)
}

type Prediction struct {
	Baseline, Context float64
	Support           int64
}

func forecast(history map[group]energy, all energy, r Cell) Prediction {
	p := Prediction{Baseline: all.watts(), Context: all.watts()}
	for _, g := range r.groups() {
		if v := history[g]; v.MWh > 0 {
			p.Context = v.blend(p.Context)
			p.Support = v.Seconds
		}
	}
	return p
}

type Report struct {
	ModelTests                                                                                                     int
	OnlineMAE                                                                                                      float64
	ByNetwork                                                                                                      map[string]*energy
	ByLight                                                                                                        map[string]*energy
	ByMode                                                                                                         map[string]*energy
	Source                                                                                                         string
	Days, TestDays, Pairs                                                                                          int
	Seconds, TestSeconds, MatchedSeconds, AppliedSeconds, RequestedSeconds, NetworkSeconds, LightSeconds, Rejected int64
	MeanW, MAE, BaseMAE, MatchedSaveW, MatchedBalancedW                                                            float64
}

func legacy(u Usage) []Cell {
	var rows []Cell
	for day, apps := range u {
		for app, modes := range apps {
			for mode, v := range modes {
				if v != nil {
					rows = append(rows, Cell{ContextKey: ContextKey{day, app, mode, "unknown", "unknown"}, Seconds: v.MeterSeconds, MWh: v.MWh})
				}
			}
		}
	}
	return rows
}

type group struct{ app, mode, network, light string }

func (r Cell) groups() []group {
	g := []group{{app: r.App}, {app: r.App, mode: r.Mode}}
	if r.Network != "unknown" || r.Light != "unknown" {
		g = append(g, group{r.App, r.Mode, r.Network, r.Light})
	}
	return g
}
func evaluate(rows []Cell, source string) Report {
	result := Report{Source: source, ByNetwork: map[string]*energy{}, ByLight: map[string]*energy{}, ByMode: map[string]*energy{}}
	aggregate := func(m map[string]*energy, k string, r Cell) {
		if m[k] == nil {
			m[k] = &energy{}
		}
		m[k].add(r.Seconds, r.MWh)
	}
	byDay := map[string][]Cell{}
	var days []string
	for _, r := range rows {
		if r.Seconds <= 0 || r.MWh < 0 || r.MWh*3.6 >= 80*float64(r.Seconds) {
			continue
		}
		if byDay[r.Day] == nil {
			days = append(days, r.Day)
		}
		byDay[r.Day] = append(byDay[r.Day], r)
	}
	sort.Strings(days)
	result.Days = len(days)
	var all energy
	history := map[group]energy{}
	for _, day := range days {
		batch := byDay[day]
		previous := result.TestSeconds
		// Pick using only *earlier* test days, never the results being scored.
		useContext := result.TestDays >= 3 && result.MAE < result.BaseMAE*0.95

		for _, r := range batch {
			aggregate(result.ByNetwork, r.Network, r)
			aggregate(result.ByLight, r.Light, r)
			aggregate(result.ByMode, r.Mode, r)
			result.AppliedSeconds += r.AppliedSeconds
			result.RequestedSeconds += r.RequestedSeconds
			if r.Network != "unknown" {
				result.NetworkSeconds += r.Seconds
			}
			if r.Light != "unknown" {
				result.LightSeconds += r.Seconds
			}
			// Freeze training before the test day. Score only meaningful daily cells.
			if all.Seconds < 1800 || all.MWh <= 0 || r.Seconds < 120 || r.MWh <= 0 {
				continue
			}
			prediction := forecast(history, all, r)
			base, pred := prediction.Baseline, prediction.Context
			actual := r.MWh * 3.6 / float64(r.Seconds)
			chosen := base
			if useContext {
				chosen = pred
			}
			result.OnlineMAE += math.Abs(actual-chosen) * float64(r.Seconds)
			result.MAE += math.Abs(actual-pred) * float64(r.Seconds)
			result.BaseMAE += math.Abs(actual-base) * float64(r.Seconds)
			result.TestSeconds += r.Seconds
		}
		if result.TestSeconds > previous {
			result.TestDays++
			if useContext {
				result.ModelTests++
			}
		}
		type pair struct{ save, balanced energy }
		pairs := map[group]*pair{}
		for _, r := range batch {
			all.add(r.Seconds, r.MWh)
			for _, g := range r.groups() {
				v := history[g]
				v.add(r.Seconds, r.MWh)
				history[g] = v
			}
			if r.Light == "unknown" || r.Network == "unknown" {
				continue
			}
			key := group{app: r.App, network: r.Network, light: r.Light}
			if pairs[key] == nil {
				pairs[key] = &pair{}
			}
			p := pairs[key]
			switch r.Mode {
			case "save":
				p.save.add(r.Seconds, r.MWh)
			case "balanced":
				p.balanced.add(r.Seconds, r.MWh)
			}
		}
		for _, p := range pairs {
			weight := min(p.save.Seconds, p.balanced.Seconds)
			if weight < 120 || p.save.MWh <= 0 || p.balanced.MWh <= 0 {
				continue
			}
			result.MatchedSeconds += weight
			result.Pairs++
			result.MatchedSaveW += float64(weight) * p.save.watts()
			result.MatchedBalancedW += float64(weight) * p.balanced.watts()
		}
	}
	result.MeanW = all.watts()
	result.Seconds = all.Seconds
	if result.TestSeconds > 0 {
		result.OnlineMAE /= float64(result.TestSeconds)
		result.MAE /= float64(result.TestSeconds)
		result.BaseMAE /= float64(result.TestSeconds)
	}
	if result.MatchedSeconds > 0 {
		result.MatchedSaveW /= float64(result.MatchedSeconds)
		result.MatchedBalancedW /= float64(result.MatchedSeconds)
	}
	return result
}
