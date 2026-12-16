package main

import (
	"math"
	"regexp"
	"time"
)

var sensitive = regexp.MustCompile("(?i)(bank|wallet|alipay|unionpay|finance|payment|security|authenticator|password|keychain|keepass|bitwarden|vault|health|medical|hospital|clinic|dating|keyboard|inputmethod|camera|gallery|photos|contacts|telecom|incall|dialer|android.mms|permissioncontroller|systemui|biometric|\\.otp|\\.vpn)")

func allowed(p string, c Config) bool {
	return !c.NoStats && !c.Paused && pkg.MatchString(p) && len(p) <= 200 && !sensitive.MatchString(p) && !c.Excluded[p]
}
func chooseRate(mode string, busy, gpu float64, scene string) int {
	if mode == "performance" {
		return 120
	}
	high := busy >= 20 || gpu >= 30 || scene == "protected"
	if mode == "save" {
		if high {
			return 90
		}
		return 60
	}
	if high {
		return 120
	}
	return 90
}

type Totals struct {
	Seconds, MeterSeconds int64
	MWh                   float64
	HzSeconds             map[int]int64
}
type Usage map[string]map[string]map[string]*Totals
type Observation struct {
	Day, App, Mode string
	Sample
	Discharging bool
	Hz          int
}

func (u Usage) add(a, b Observation) bool {
	dt := b.T - a.T
	if a.App == "" || a.App != b.App || a.Mode != b.Mode || a.Day != b.Day || dt < 1 || dt > 18 {
		return false
	}
	if u[b.Day] == nil {
		u[b.Day] = map[string]map[string]*Totals{}
	}
	if u[b.Day][b.App] == nil {
		u[b.Day][b.App] = map[string]*Totals{}
	}
	modes := u[b.Day][b.App]
	v := modes[b.Mode]
	if v == nil {
		v = &Totals{HzSeconds: map[int]int64{}}
		modes[b.Mode] = v
	}
	v.Seconds += dt
	if a.Hz > 0 {
		v.HzSeconds[a.Hz] += dt
	}
	if energy, ok := intervalEnergy(a, b); ok {
		v.MeterSeconds += dt
		v.MWh = math.Round((v.MWh+energy)*10000) / 10000
	}
	return true
}

func intervalEnergy(a, b Observation) (float64, bool) {
	dt := b.T - a.T
	if dt < 1 || dt > 18 {
		return 0, false
	}
	dq := a.Q - b.Q
	if a.Discharging && b.Discharging && a.V >= 2.5 && a.V <= 10 && b.V >= 2.5 && b.V <= 10 && a.Q > 0 && b.Q > 0 && dq >= 0 && dq <= 120000 {
		energy := dq * (a.V + b.V) / 2000
		if energy*3.6/float64(dt) < 80 {
			return energy, true
		}
	}
	return 0, false

}

// Refine the start-of-interval estimate with low-cost panel samples.
func (u Usage) refine(a, b Observation, readings []int) {
	v := u[a.Day][a.App][a.Mode]
	for i, h := range readings {
		if int64(i+1) >= b.T-a.T {
			break
		}
		if h <= 0 || h > 360 || h == a.Hz {
			continue
		}
		if a.Hz > 0 {
			v.HzSeconds[a.Hz]--
			if v.HzSeconds[a.Hz] == 0 {
				delete(v.HzSeconds, a.Hz)
			}
		}
		v.HzSeconds[h]++
	}
}
func (u Usage) prune(today string, c Config) bool {
	t, e := time.Parse("2006-01-02", today)
	if e != nil {
		return false
	}
	start := t.AddDate(0, 0, -13).Format("2006-01-02")
	changed := false
	for day, apps := range u {
		if day < start || day > today {
			delete(u, day)
			changed = true
			continue
		}
		for p := range apps {
			if c.Excluded[p] || sensitive.MatchString(p) {
				delete(apps, p)
				changed = true
			}
		}
		if len(apps) == 0 {
			delete(u, day)
			changed = true
		}
	}
	return changed
}
