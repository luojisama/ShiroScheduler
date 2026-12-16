package main

import (
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Classify traffic, not connectivity or radio generation. Never persist names,
// IP addresses, traffic volumes, SSIDs or cell identifiers.
type traffic struct {
	wifi, cell uint64
	observed   bool
}

func trafficAt(raw string) traffic {
	var out traffic
	for _, line := range strings.Split(raw, "\n") {
		name, stats, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		f := strings.Fields(stats)
		if len(f) < 9 {
			continue
		}
		rx, err := strconv.ParseUint(f[0], 10, 64)
		if err != nil {
			continue
		}
		tx, err := strconv.ParseUint(f[8], 10, 64)
		if err != nil {
			continue
		}
		name = strings.TrimSpace(name)
		switch {
		case strings.HasPrefix(name, "wlan"):
			out.wifi += rx + tx
		case strings.HasPrefix(name, "rmnet_data"), strings.HasPrefix(name, "ccmni"):
			out.cell += rx + tx
		default:
			continue
		}
		out.observed = true
	}
	return out
}
func (t traffic) since(a traffic) string {
	if !a.observed || !t.observed || t.wifi < a.wifi || t.cell < a.cell {
		return "unknown"
	}
	w, c := t.wifi > a.wifi, t.cell > a.cell
	switch {
	case w && c:
		return "mixed"
	case w:
		return "wifi"
	case c:
		return "cell"
	}
	return "idle"
}
func lightBand(value, maximum float64) string {
	if !(value > 0 && maximum >= value) {
		return "unknown"
	}
	switch {
	case value <= maximum*.25:
		return "low"
	case value <= maximum*.65:
		return "mid"
	}
	return "high"
}

type Recorder struct {
	diary     Diary
	excluded  map[string]bool
	last      Frame
	prev      traffic
	light     string
	max       float64
	lastFlush int64
	day       string
	dirty     bool
}

func newRecorder() *Recorder {
	x := &Recorder{}
	if !load("insights.json", &x.diary) {
		x.diary = Diary{}
	}
	paths, _ := filepath.Glob("/sys/class/backlight/*/max_brightness")
	for _, p := range paths {
		if len(paths) == 1 || filepath.Base(filepath.Dir(p)) == "panel0-backlight" {
			x.max = num(p)
			x.light = filepath.Join(filepath.Dir(p), "brightness")
			break
		}
	}
	return x
}
func (x *Recorder) flush(now int64) {
	if x.dirty && save("insights.json", x.diary) == nil {
		x.lastFlush = now
		x.dirty = false
	}
}
func (x *Recorder) step(o Observation, s State, c Config, clear bool) {
	if clear {
		x.diary = Diary{}
		x.last = Frame{}
		x.dirty = true
	}
	if x.day != o.Day || !maps.Equal(c.Excluded, x.excluded) {
		if x.diary.prune(o.Day, c) {
			x.dirty = true
			x.lastFlush = 0
		}
		x.excluded = maps.Clone(c.Excluded)
		if x.day != o.Day {
			os.Remove(home + "/analysis.json")
		}
		x.day = o.Day
	}
	end := x.last.App != "" && o.App == ""
	if o.App != "" && o.Discharging && allowed(o.App, c) {
		f := Frame{Observation: o, Light: "unknown", CPU: s.Busy, GPU: s.GPU, Temp: s.Temp, Level: s.Level, Applied: s.Applied, Requested: s.RequestHz, Target: s.Target}
		if x.max > 0 {
			f.Light = lightBand(num(x.light), x.max)
		}
		current := trafficAt(read("/proc/net/dev"))
		x.last.Network = current.since(x.prev)
		x.dirty = x.diary.add(x.last, f) || x.dirty
		x.last = f
		x.prev = current
	} else {
		x.last = Frame{}
		x.prev = traffic{}
	}
	if clear || end || o.T-x.lastFlush >= 120 || o.T < x.lastFlush || c.NoStats || c.Paused {
		x.flush(o.T)
	}
}

func localDay() string {
	zone, e := time.LoadLocation(prop("persist.sys.timezone"))
	if e != nil {
		zone = time.Local
	}
	return time.Now().In(zone).Format("2006-01-02")
}
func filteredDiary(c Config) Diary {
	var d Diary
	if !load("insights.json", &d) || exists(home+"/clear") {
		return Diary{}
	}
	d.prune(localDay(), c)
	return d
}

// Export only the bounded, aggregate fields used in analysis.
func savedUsage(c Config) Usage {
	u := Usage{}
	if !load("usage.json", &u) || exists(home+"/clear") {
		return Usage{}
	}
	u.prune(localDay(), c)
	return u
}

func exportReport(c Config) (string, error) {
	if exists(home + "/clear") {
		return "", os.ErrNotExist
	}
	d := filteredDiary(c)
	u := savedUsage(c)
	rest := Standby{}
	load("standby.json", &rest)
	rest.prune(localDay())
	err := save("analysis.json", map[string]any{"schema": 1, "usage": u, "standby": rest, "insights": d, "report": summarize(d), "legacy": evaluate(legacy(u), "legacy")})
	return home + "/analysis.json", err
}
func summarize(d Diary) Report {
	r := evaluate(d.Rows, "context")
	for _, n := range d.Rejected {
		r.Rejected += n
	}
	return r
}
