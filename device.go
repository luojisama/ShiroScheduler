package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var home = "/data/adb/shiro_scheduler"

func read(p string) string { b, _ := os.ReadFile(p); return strings.TrimSpace(string(b)) }
func num(p string) float64 { v, _ := strconv.ParseFloat(read(p), 64); return v }
func load(name string, v any) bool {
	return json.Unmarshal([]byte(read(filepath.Join(home, name))), v) == nil
}
func save(name string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	p := filepath.Join(home, name)
	if e = os.WriteFile(p+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(p+".tmp", p)
}
func cmd(s string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 1800*time.Millisecond)
	defer cancel()
	b, _ := exec.CommandContext(ctx, s, args...).Output()
	return strings.TrimSpace(string(b))
}
func prop(k string) string { return cmd("getprop", k) }

const bat = "/sys/class/power_supply/battery/"
const touch = "/proc/sys/walt/input_boost/input_touch_boost_ms"
const shares = "/dev/cpuctl/background/cpu.shares"
const policy = "/sys/devices/system/cpu/cpufreq/policy"

var hiRE = regexp.MustCompile("^/sys/devices/system/cpu/cpufreq/policy[0-9]+/walt/hispeed_load$")

type Node struct{ Before, After int }
type Journal struct {
	Boot  string
	Nodes map[string]Node
}
type Tuner struct {
	Journal
	Block  map[string]bool
	Paths  []string
	Errors []string
}

func bounds(p string, v int) bool {
	switch p {
	case touch:
		return v >= 20 && v <= 500
	case shares:
		return v >= 32 && v <= 262144
	}
	return hiRE.MatchString(p) && v >= 50 && v <= 100
}
func writeNode(p string, v int) bool {
	if !bounds(p, v) {
		return false
	}
	f, e := os.OpenFile(p, os.O_WRONLY, 0)
	if e != nil {
		return false
	}
	_, e = fmt.Fprintln(f, v)
	f.Close()
	return e == nil && read(p) == strconv.Itoa(v)
}
func (t *Tuner) fail(p string) {
	if !t.Block[p] {
		t.Errors = append(t.Errors, p)
		t.Block[p] = true
	}
}
func newTuner() *Tuner {
	t := &Tuner{Block: map[string]bool{}}
	boot := read("/proc/sys/kernel/random/boot_id")
	load("journal", &t.Journal)
	if t.Boot != boot || t.Nodes == nil {
		t.Journal = Journal{boot, map[string]Node{}}
	}
	t.apply(0, Chip{})
	if boot == "" {
		return t
	}
	for _, p := range []string{shares, touch} {
		if bounds(p, int(num(p))) {
			t.Paths = append(t.Paths, p)
		}
	}
	dirs, _ := filepath.Glob(policy + "*")
	for _, d := range dirs {
		p := d + "/walt/hispeed_load"
		if read(d+"/scaling_governor") == "walt" && bounds(p, int(num(p))) {
			t.Paths = append(t.Paths, p)
		}
	}
	return t
}
func desired(p string, base, level int, c Chip) int {
	if level == 0 {
		return base
	}
	// Avoid over-shortening bursts when the curve favours higher power.
	if c.Best >= 1.9 && p != shares {
		level--
	}
	switch p {
	case shares:
		return max(32, base*[]int{100, 90, 80, 70}[level]/100)
	case touch:
		return max(20, base*[]int{100, 85, 70, 55}[level]/100)
	default:
		return min(100, base+level*2)
	}
}
func (t *Tuner) apply(level int, c Chip) {
	for p, n := range t.Nodes {
		if read(p) != strconv.Itoa(n.After) {
			t.fail(p)
			delete(t.Nodes, p)
			save("journal", t.Journal)
			continue
		}
		if level == 0 || desired(p, n.Before, level, c) != n.After {
			if writeNode(p, n.Before) {
				delete(t.Nodes, p)
				save("journal", t.Journal)
			} else {
				t.fail(p)
			}
		}
	}
	if level == 0 {
		return
	}
	for _, p := range t.Paths {
		if _, ok := t.Nodes[p]; ok || t.Block[p] {
			continue
		}
		base := int(num(p))
		v := desired(p, base, level, c)
		if !bounds(p, base) || base == v {
			continue
		}
		t.Nodes[p] = Node{base, v}
		if save("journal", t.Journal) != nil {
			delete(t.Nodes, p)
			t.fail(p)
			continue
		}
		if !writeNode(p, v) {
			t.fail(p)
			if read(p) != strconv.Itoa(v) {
				delete(t.Nodes, p)
				save("journal", t.Journal)
			}
		}
	}
}

type Device struct {
	Model, SoC, Device string
	CPU                Chip
	Clusters           []string
	Full               float64
	Paths              []string
}

func probe() Device {
	d := Device{Model: prop("ro.product.marketname"), Device: prop("ro.product.device"), SoC: prop("ro.soc.model"), Full: num(bat+"charge_full") / 1000}
	if d.Model == "" {
		d.Model = prop("ro.product.model")
	}
	if d.Full < 1000 || d.Full > 20000 {
		d.Full = num(bat+"charge_full_design") / 1000
	}
	if d.Full < 1000 || d.Full > 20000 {
		d.Full = 0
	}
	d.CPU = identify(d.SoC)
	dirs, _ := filepath.Glob(policy + "*")
	for _, p := range dirs {
		d.Clusters = append(d.Clusters, read(p+"/related_cpus")+" · "+read(p+"/scaling_governor")+" · "+read(p+"/cpuinfo_max_freq")+" kHz")
	}
	return d
}

var activity = regexp.MustCompile("(?m)(?:mResumedActivity|ResumedActivity|mCurrentFocus)[^\\n]*? ([A-Za-z0-9_.]+)/")

func foreground() string {
	s := cmd("sh", "-c", "dumpsys activity top-resumed | grep -m1 '^packageName=' | cut -d' ' -f1")
	for _, f := range strings.Fields(s) {
		if strings.HasPrefix(f, "packageName=") {
			p := strings.TrimPrefix(f, "packageName=")
			if pkg.MatchString(p) {
				return p
			}
		}
	}
	m := activity.FindStringSubmatch(s)
	if len(m) < 2 {
		m = activity.FindStringSubmatch(cmd("sh", "-c", "dumpsys window displays | grep 'mCurrentFocus=' | cut -d/ -f1 | sed 's#$#/#'"))
	}
	if len(m) > 1 {
		return m[1]
	}
	return ""
}
func lit() bool {
	b, _ := filepath.Glob("/sys/class/backlight/*/brightness")
	if len(b) > 0 {
		for _, p := range b {
			if num(p) > 0 {
				return true
			}
		}
		return false
	}
	return strings.Contains(cmd("dumpsys", "power"), "mWakefulness=Awake")
}

type CpuStat struct{ Total, Idle float64 }

func (prev *CpuStat) busy() float64 {
	line, _, _ := strings.Cut(read("/proc/stat"), "\n")
	fields := strings.Fields(line)
	if len(fields) < 9 {
		return -1
	}
	var current CpuStat
	for i, f := range fields[1:9] {
		n, _ := strconv.ParseFloat(f, 64)
		current.Total += n
		if i == 3 || i == 4 {
			current.Idle += n
		}
	}
	old := *prev
	*prev = current
	if old.Total == 0 || old.Total >= current.Total {
		return -1
	}
	return round(100 * (1 - (current.Idle-old.Idle)/(current.Total-old.Total)))
}
func gpuBusy() float64 {
	f := strings.Fields(read("/sys/class/kgsl/kgsl-3d0/gpu_busy_percentage"))
	if len(f) == 0 {
		return -1
	}
	v, e := strconv.ParseFloat(strings.TrimSuffix(f[0], "%"), 64)
	if e != nil || v < 0 || v > 100 {
		return -1
	}
	return v
}

type State struct {
	Hz, RequestHz                                int
	DisplayStatus                                string
	Busy, GPU                                    float64
	Time                                         int64
	Device                                       Device
	Mode, App, Scene, Status                     string
	Auto                                         map[string]float64
	Average, Watts, Target, Temp, Percent, Hours float64
	Level, Applied                               int
	Errors                                       []string
	History                                      []float64
	Learned                                      int64
}

func conflict() bool {
	p := "/data/adb/modules/KernelSU-Tuner/"
	return read(p+"module.prop") != "" && !exists(p+"disable")
}
func exists(p string) bool    { _, e := os.Stat(p); return e == nil }
func config() Config          { c := defaults(); load("config.json", &c); return c }
func round(v float64) float64 { return math.Round(v*100) / 100 }
func daemon(dir string) {
	t := newTuner()
	defer t.apply(0, Chip{})
	d := probe()
	d.Paths = t.Paths
	restoreDisplay()
	screen := display(d)
	defer screen.release()
	u := Usage{}
	if !load("usage.json", &u) || u == nil {
		u = Usage{}
	}
	rest := Standby{}
	if !load("standby.json", &rest) || rest == nil {
		rest = Standby{}
	}
	var idle Observation
	var restFlush int64
	var restDirty bool
	defer func() {
		if restDirty {
			save("standby.json", rest)
		}
	}()
	rec := newRecorder()
	defer func() { rec.flush(0) }()
	var last Observation
	var hzSamples []int
	var lastFlush int64
	zone, err := time.LoadLocation(prop("persist.sys.timezone"))
	if err != nil {
		zone = time.Local
	}
	defer func() { save("usage.json", u) }()
	key := prop("ro.build.fingerprint") + read("/proc/version")
	var learn Learn
	load("learn", &learn)
	if learn.Key != key {
		learn = Learn{Key: key}
	}
	var w Window
	var suspended bool
	var cpu CpuStat
	var ctl Control
	var changed, lastLog, lastApp, lastLearn int64
	var app, previous, prevMode string
	var history []float64
	var prevTarget float64
	for !exists(dir+"/disable") && !exists(dir+"/remove") && !exists(home+"/stop") {
		now := time.Now().Unix()
		cfg := config()
		if full := num(bat+"charge_full") / 1000; full >= 1000 && full <= 20000 {
			d.Full = full
		}
		s := State{Device: d, Time: now, Mode: cfg.Mode, Auto: targets(d.Device, d.Full, d.CPU, learn), Temp: num(bat+"temp") / 10, Percent: num(bat + "capacity"), Learned: learn.Seconds}
		discharge := read(bat+"status") == "Discharging"
		awake := lit()
		if awake && now-lastApp >= 5 {
			app = foreground()
			lastApp = now
		}
		if !awake {
			app = ""
			lastApp = 0
		}
		if app != previous {
			changed = now
			previous = app
		}
		s.App = app
		s.Scene = scene(app)
		if m := cfg.Apps[app]; valid(m) {
			s.Mode = m
		}
		s.Target = cfg.Limits[s.Mode]
		if s.Target < 0 {
			s.Target = s.Auto[s.Mode]
		}
		if prevMode != s.Mode || prevTarget != s.Target {
			ctl = Control{Level: map[string]int{"save": 2, "balanced": 1}[s.Mode], Changed: now}
			prevMode = s.Mode
			prevTarget = s.Target
		}
		v := num(bat+"voltage_now") / 1e6
		q := num(bat + "charge_counter")
		s.Busy = -1
		s.GPU = -1
		if discharge && awake {
			s.Busy = cpu.busy()
			s.GPU = gpuBusy()
			s.Watts = round(math.Abs(num(bat+"current_now")) * v / 1e6)
			sample := Sample{now, q, v}
			if suspended {
				s.Average = round(w.resume(sample))
				suspended = false
			} else {
				s.Average = round(w.add(sample))
			}
			if s.Average > 0 && d.Full > 0 {
				s.Hours = round(math.Max(0, s.Percent-5) * .01 * d.Full * .0039 / s.Average)
			}
			if now-lastLog >= 60 && s.Average > 0 {
				history = append(history, s.Average)
				if len(history) > 60 {
					history = history[1:]
				}
				lastLog = now
			}
		} else {
			cpu = CpuStat{}
			if !discharge || len(w) == 0 || now-w[len(w)-1].T > 120 {
				w = nil
				history = nil
				suspended = false
			} else {
				suspended = true
			}
		}
		switch {
		case cfg.Paused:
			s.Status = "paused"
		case conflict():
			s.Status = "conflict"
		case !discharge:
			s.Status = "power"
		case !awake:
			s.Status = "off"
		case d.CPU.Name == strings.ToUpper(d.SoC) || d.CPU.Name == "" || len(t.Paths) == 0:
			s.Status = "monitor"
		case q <= 0 || v < 2.5 || v > 10:
			s.Status = "meter"
		case d.Device != "popsicle" && learn.Seconds < 21600 && cfg.Limits[s.Mode] < 0:
			s.Status = "learning"
		case now-changed < 5 || s.Scene == "protected" || (s.Scene == "unknown" && !valid(cfg.Apps[app])) || s.Busy >= 60 || s.GPU >= 65:
			s.Status = "stock"
		default:
			s.Status = "active"
			s.Level = ctl.step(now, s.Mode, s.Average, s.Target)
			if s.Scene == "video" && s.Mode != "performance" && s.Busy >= 0 && s.Busy < 15 && s.Level > 0 {
				s.Level = min(3, s.Level+1)
			}
			if s.Busy >= 35 || s.GPU >= 45 {
				s.Level = min(s.Level, 1)
			}
		}
		if s.Status != "active" {
			prevMode = ""
		}
		if s.Status == "learning" && s.Average > 0 && now-lastLearn >= 60 {
			learn.Seconds += 60
			learn.Wh += s.Average / 60
			save("learn", learn)
			lastLearn = now
		}
		t.apply(s.Level, d.CPU)
		s.Applied = len(t.Nodes)
		s.Errors = t.Errors
		s.History = history
		screen.update(&s, awake && !cfg.Paused && s.Status != "conflict" && s.Status != "monitor" && d.CPU.Name != strings.ToUpper(d.SoC))
		if awake {
			s.Hz = rate()
		}
		day := time.Unix(now, 0).In(zone).Format("2006-01-02")
		point := Observation{Day: day, Mode: s.Mode, Sample: Sample{now, q, v}, Discharging: discharge, Hz: s.Hz}
		if awake && allowed(app, cfg) {
			point.App = app
		}
		dirty := u.prune(day, cfg)
		restDirty = rest.prune(day) || restDirty
		clearing := exists(home + "/clear")
		rec.step(point, s, cfg, clearing)
		if clearing {
			os.Remove(home + "/analysis.json")
			u = Usage{}
			last = Observation{}
			rest = Standby{}
			idle = Observation{}
			restDirty = true
			restFlush = 0
			dirty = true

		}
		if !awake && !cfg.NoStats && !cfg.Paused && discharge {
			before := rest[day]
			rest.record(idle, point)
			restDirty = restDirty || rest[day] != before
			idle = point
		} else {
			idle = Observation{}
		}
		if restDirty && (clearing || idle.T == 0 || now-restFlush >= 60 || now < restFlush) {
			if save("standby.json", rest) == nil {
				restDirty = false
				restFlush = now
			}
		}
		if u.add(last, point) {
			u.refine(last, point, hzSamples)
		}
		hzSamples = hzSamples[:0]
		if dirty || last.App != point.App || now-lastFlush >= 60 && point.App != "" {
			if save("usage.json", u) == nil {
				lastFlush = now
				if clearing && !restDirty && !rec.dirty {
					os.Remove(home + "/clear")
				}
			}
		}
		last = point
		s.App = ""
		save("state", s)
		wait := 5
		if !awake {
			wait = 15
			if suspended {
				wait = 5
			}
		}
		for i := 0; i < wait; i++ {
			time.Sleep(time.Second)
			if point.App != "" && screen.Local {
				hzSamples = append(hzSamples, int(num(fpsPath)))
			}
			if exists(home+"/wake") || exists(dir+"/disable") || exists(dir+"/remove") {
				os.Remove(home + "/wake")
				break
			}
		}
	}
}
