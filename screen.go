package main

import (
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const fpsPath = "/sys/class/mi_display/disp-DSI-0/dynamic_fps"

func rate() int {
	h := int(num(fpsPath))
	if h >= 1 && h <= 360 {
		return h
	}
	fields := strings.Fields(cmd("dumpsys", "SurfaceFlinger", "--latency"))
	if len(fields) > 0 {
		ns, _ := strconv.Atoi(fields[0])
		if ns >= 2500000 && ns <= 1000000000 {
			return int(math.Round(1e9 / float64(ns)))
		}
	}
	return 0
}

type Display struct {
	Local         bool
	Modes         map[int]string
	Width, Height string
	Last          int
	Check, Change int64
	Hot, Blocked  bool
}

var screenRE = regexp.MustCompile("Resolution: ([0-9]+)x([0-9]+), Refresh Rate: +([0-9]+)")

func display(d Device) *Display {
	x := &Display{Modes: map[int]string{}}
	if d.Device == "popsicle" && d.SoC == "SM8850" && prop("ro.build.version.incremental") == "OS4.0.5.0.XPBCNXM" {
		// Verified primary panel modes on this build only. Do not reuse SF ids on another ROM.
		s := cmd("dumpsys", "display")
		for _, m := range []struct{ id, hz string }{{"0", "120"}, {"5", "90"}, {"6", "60"}} {
			for _, line := range strings.Split(s, "\n") {
				if strings.Contains(line, "sfModeId="+m.id+",") && strings.Contains(line, "width=1200, height=2608, fps="+m.hz+".") {
					n, _ := strconv.Atoi(m.hz)
					x.Modes[n] = m.id
					break
				}
			}
		}
		if len(x.Modes) == 3 {
			x.Local = true
			return x
		}
		x.Modes = map[int]string{}
	}
	active := screenRE.FindStringSubmatch(cmd("cmd", "display", "get-active-mode", "0"))
	if len(active) != 4 {
		return x
	}
	x.Width, x.Height = active[1], active[2]
	for _, m := range screenRE.FindAllStringSubmatch(cmd("cmd", "display", "get-supported-modes", "0"), -1) {
		if m[1] == x.Width && m[2] == x.Height {
			n, _ := strconv.Atoi(m[3])
			x.Modes[n] = m[3]
		}
	}
	return x
}
func restoreDisplay() {
	path := home + "/screen"
	how := read(path)
	if how == "" {
		return
	}
	if how == "sf" {
		cmd("service", "call", "SurfaceFlinger", "1035", "i32", "-1")
		cmd("service", "call", "SurfaceFlinger", "1036", "i32", "0")
	} else if how == "preferred" {
		cmd("cmd", "display", "reset-user-preferred-display-mode", "0")
	}
	os.Remove(path)
}
func (x *Display) release() {
	if x.Last != 0 {
		restoreDisplay()
		x.Last = 0
	}
}
func (x *Display) update(s *State, enabled bool) {
	if x.Local && num("/sys/class/backlight/panel0-backlight/brightness") <= 0 {
		enabled = false
	}
	if !enabled || x.Blocked || len(x.Modes) == 0 {
		x.release()
		return
	}
	if s.Time-x.Check >= 15 {
		x.Check = s.Time
		status := cmd("sh", "-c", "dumpsys thermalservice | grep -m1 'Thermal Status:'")
		x.Hot = !(strings.HasSuffix(status, ": 0") || strings.HasSuffix(status, ": 1")) || cmd("settings", "get", "global", "low_power") == "1"
	}
	if x.Hot || s.Temp >= 41 {
		x.release()
		s.DisplayStatus = "system"
		return
	}
	want := chooseRate(s.Mode, s.Busy, s.GPU, s.Scene)
	if x.Modes[want] == "" {
		if x.Modes[120] != "" {
			want = 120
		} else if x.Modes[90] != "" {
			want = 90
		} else if x.Modes[60] != "" {
			want = 60
		} else {
			return
		}
	}
	s.RequestHz = want
	if x.Last != want {
		if x.Last != 0 && s.Time-x.Change < 5 {
			return
		}
		if x.Local {
			if os.WriteFile(home+"/screen", []byte("sf"), 0600) != nil {
				return
			}
			r := cmd("service", "call", "SurfaceFlinger", "1035", "i32", x.Modes[want])
			if !strings.Contains(r, "Parcel(NULL)") {
				restoreDisplay()
				x.Blocked = true
				return
			}
		} else {
			if os.WriteFile(home+"/screen", []byte("preferred"), 0600) != nil {
				return
			}
			cmd("cmd", "display", "set-user-preferred-display-mode", x.Width, x.Height, x.Modes[want], "0", "false")
		}
		x.Last = want
		x.Change = s.Time
		time.Sleep(100 * time.Millisecond)
	}
	s.DisplayStatus = "requested"
}
