package main

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Rest struct {
	Seconds        int64
	MWh            float64
	LongGapSeconds int64 `json:",omitempty"`
}
type Standby map[string]Rest

// Only count pairs of screen-off samples. Long suspend gaps may hide a charge.
func (s Standby) record(a, b Observation) bool {
	dt := b.T - a.T
	if !a.Discharging || !b.Discharging || dt < 1 || a.Day != b.Day || a.Mode != b.Mode {
		return false
	}
	if dt > 1800 {
		if dt <= 86400 {
			v := s[b.Day]
			v.LongGapSeconds += dt
			s[b.Day] = v
		}
		return false
	}
	dq := a.Q - b.Q
	if !(a.Q > 0 && b.Q > 0 && dq >= 0 && dq <= 5000000 && a.V >= 2.5 && a.V <= 10 && b.V >= 2.5 && b.V <= 10) {
		return false
	}
	e := dq * (a.V + b.V) / 2000
	if e*3.6/float64(dt) >= 80 {
		return false
	}
	v := s[b.Day]
	v.Seconds += dt
	v.MWh = math.Round((v.MWh+e)*10000) / 10000
	s[b.Day] = v
	return true
}
func (s Standby) prune(day string) bool {
	d, err := time.Parse("2006-01-02", day)
	if err != nil {
		return false
	}
	start := d.AddDate(0, 0, -13).Format("2006-01-02")
	dirty := false
	for k := range s {
		if k < start || k > day {
			delete(s, k)
			dirty = true
		}
	}
	return dirty
}

type Drain struct {
	Package string
	BG, FGS *float64
}

var uidRow = regexp.MustCompile(`^UID (u0a[0-9]+|[0-9]+): `)
var stateMah = regexp.MustCompile(`(?:^|\s)(bg|fgs):\s*([0-9]+(?:\.[0-9]+)?)`)
var packageUID = regexp.MustCompile(`^package:([^ ]+)\s+uid:([0-9]+)$`)

// Reject shared UIDs, unmapped packages and other users. Never apportion total UID drain.
func breakdown(packages, dump string, c Config) []Drain {
	out := []Drain{}
	if c.NoStats || c.Paused {
		return out
	}
	names := map[int]string{}
	for _, line := range strings.Split(packages, "\n") {
		m := packageUID.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		id, _ := strconv.Atoi(m[2])
		if _, seen := names[id]; seen {
			names[id] = ""
		} else {
			names[id] = m[1]
		}
	}
	_, section, ok := strings.Cut(dump, "Estimated power use (mAh):")
	if !ok {
		return out
	}
	for _, line := range strings.Split(section, "\n") {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "Estimated power use (mAh):") {
			break
		}
		m := uidRow.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		id, err := strconv.Atoi(strings.TrimPrefix(m[1], "u0a"))
		if err != nil {
			continue
		}
		if strings.HasPrefix(m[1], "u0a") {
			id += 10000
		}
		p := names[id]
		if id < 10000 || id > 19999 || !allowed(p, c) {
			continue
		}
		// Older releases put per-component details on the same line.
		header, _, _ := strings.Cut(line, " ( ")
		row := Drain{Package: p}
		for _, pair := range stateMah.FindAllStringSubmatch(header, -1) {
			value, err := strconv.ParseFloat(pair[2], 64)
			if err != nil {
				continue
			}
			if pair[1] == "bg" {
				row.BG = &value
			} else {
				row.FGS = &value
			}
		}
		if row.BG != nil || row.FGS != nil {
			out = append(out, row)
			delete(names, id)
		}
	}
	total := func(r Drain) float64 {
		var v float64
		if r.BG != nil {
			v += *r.BG
		}
		if r.FGS != nil {
			v += *r.FGS
		}
		return v
	}
	sort.SliceStable(out, func(i, j int) bool { return total(out[i]) > total(out[j]) })
	return out
}
