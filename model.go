package main

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// GB6 fitted multi-core curve: >=95% of best observed score/W.
// Never compare these values directly to battery discharge power.
type Chip struct {
	Name            string
	Low, High, Best float64
}

var chips = map[string]Chip{
	"SM8950": {Name: "8 Elite Gen 6"}, "SM8975": {"8 Elite Extreme Gen 6", .85, 2.02, .85},
	"SM8350": {"888", 1.90, 2.95, 2.07}, "SM8350-AC": {Name: "888+"},
	"SM8450": {"8 Gen 1", 1.98, 2.62, 1.98},
	"SM8475": {"8+ Gen 1", 1.49, 1.85, 1.49},
	"SM8550": {"8 Gen 2", 1.66, 2.22, 1.66},
	"SM8650": {"8 Gen 3", 1.46, 1.85, 1.46},
	"SM8635": {"8s Gen 3", 2.28, 3.47, 2.28},
	"SM8735": {"8s Gen 4", 2.12, 2.56, 2.12},
	"SM8750": {"8 Elite", 1.44, 2.72, 1.67},
	"SM8845": {"8 Gen 5", 1.40, 3.42, 2.07},
	"SM8850": {"8 Elite Gen 5", 1.37, 2.82, 1.52},
	"SM7450": {Name: "7 Gen 1"}, "SM7475": {Name: "7+ Gen 2"}, "SM7675": {Name: "7+ Gen 3"},
	"SM7550": {Name: "7 Gen 3"}, "SM7750": {Name: "7 Gen 4"}, "SM7435": {Name: "7s Gen 2"},
	"SM7635": {Name: "7s Gen 3"}, "SM7635-AC": {Name: "7s Gen 4"},
}

func identify(s string) Chip {
	s = strings.ToUpper(strings.TrimSpace(s))
	if c, ok := chips[s]; ok {
		return c
	}
	if base, _, ok := strings.Cut(s, "-"); ok {
		if c, found := chips[base]; found {
			return Chip{Name: c.Name + " (" + s + ")"}
		}
	}
	if strings.Contains(s, "EXTREME") && strings.Contains(s, "GEN 6") {
		return Chip{"8 Elite Extreme Gen 6", .85, 2.02, .85}
	}
	if strings.Contains(s, "ELITE GEN 6") {
		return Chip{Name: "8 Elite Gen 6"}
	}
	return Chip{Name: s}
}

var modes = []string{"save", "balanced", "performance"}

type Config struct {
	Mode     string
	Limits   map[string]float64
	Apps     map[string]string
	Paused   bool
	NoStats  bool
	Excluded map[string]bool
}

func defaults() Config {
	return Config{Mode: "balanced", Limits: map[string]float64{"save": -1, "balanced": -1, "performance": -1}, Apps: map[string]string{}, Excluded: map[string]bool{}}
}
func valid(s string) bool {
	for _, m := range modes {
		if m == s {
			return true
		}
	}
	return false
}

var pkg = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_]*(\\.[A-Za-z0-9_]+)+$")

func (c *Config) change(a []string) error {
	if len(a) == 2 && a[0] == "collect" && (a[1] == "on" || a[1] == "off") {
		c.NoStats = a[1] == "off"
		return nil
	}
	if len(a) == 2 && pkg.MatchString(a[1]) && len(a[1]) <= 200 {
		switch a[0] {
		case "exclude":
			c.Excluded[a[1]] = true
			return nil
		case "include":
			delete(c.Excluded, a[1])
			return nil
		}
	}

	if len(a) == 2 && a[0] == "mode" && valid(a[1]) {
		c.Mode = a[1]
		c.Paused = false
		return nil
	}
	if len(a) == 3 && a[0] == "limit" && valid(a[1]) {
		v, e := strconv.ParseFloat(a[2], 64)
		if e == nil && (v == 0 || v == -1 || (v >= .5 && v <= 20 && math.Abs(v*20-math.Round(v*20)) < 1e-6)) {
			c.Limits[a[1]] = v
			return nil
		}
	}
	if len(a) == 3 && a[0] == "app" && pkg.MatchString(a[1]) && len(a[1]) <= 200 {
		if a[2] == "remove" {
			delete(c.Apps, a[1])
			return nil
		}
		if valid(a[2]) {
			c.Apps[a[1]] = a[2]
			return nil
		}
	}
	if len(a) == 1 {
		switch a[0] {
		case "reset":
			old := *c
			*c = defaults()
			c.NoStats = old.NoStats
			c.Excluded = old.Excluded
		case "pause":
			c.Paused = true
		case "resume":
			c.Paused = false
		default:
			return errors.New("unknown command")
		}
		return nil
	}
	return errors.New("invalid setting")
}

type Sample struct {
	T    int64
	Q, V float64
}
type Window []Sample

func (w *Window) add(s Sample) float64 {
	if s.Q <= 0 || s.V < 2.5 || s.V > 10 {
		*w = nil
		return 0
	}
	if n := len(*w); n > 0 {
		last := (*w)[n-1]
		if s.T <= last.T || s.T-last.T > 30 || s.Q > last.Q+3000 || last.Q-s.Q > 120000 {
			*w = nil
		}
	}
	*w = append(*w, s)
	for len(*w) > 1 && s.T-(*w)[1].T >= 300 {
		*w = (*w)[1:]
	}
	if s.T-(*w)[0].T < 300 {
		return 0
	}
	var wh float64
	for i, b := range (*w)[1:] {
		a := (*w)[i]
		if b.T == a.T {
			continue
		} // discontinuity at resume
		fraction := math.Min(1, float64(b.T-(s.T-300))/float64(b.T-a.T))
		wh += (a.Q - b.Q) * (a.V + b.V) * .5e-6 * fraction
	}
	if wh <= 0 || wh*12 > 60 {
		return 0
	}
	return wh * 12
}

// Shift the older samples forward to omit an unmeasured screen-off gap.
// A duplicate timestamp marks the cut. The two charge readings must not be integrated.
func (w *Window) resume(s Sample) float64 {
	if len(*w) == 0 {
		return w.add(s)
	}
	last := (*w)[len(*w)-1]
	gap := s.T - last.T
	if gap <= 0 || gap > 120 || s.Q > last.Q+3000 || s.Q <= 0 || s.V < 2.5 || s.V > 10 {
		*w = nil
		return w.add(s)
	}
	for i := range *w {
		(*w)[i].T += gap
	}
	if len(*w) > 1 && (*w)[len(*w)-2].T == s.T {
		*w = (*w)[:len(*w)-1]
	}
	*w = append(*w, s)
	return 0
}

type Learn struct {
	Seconds int64
	Wh      float64
	Key     string
}

func targets(device string, capacity float64, c Chip, l Learn) map[string]float64 {
	base := 2.65
	if device != "popsicle" {
		// Provisional prior only. Scale estimated screen hours sublinearly with capacity.
		scale := math.Sqrt(math.Max(.5, math.Min(2, capacity/7146)))
		base *= scale
		if c.Best > 0 {
			base *= 1 + .1*(c.Best-1.52)
		}
		if l.Seconds >= 21600 {
			base = math.Max(1, math.Min(8, l.Wh*3600/float64(l.Seconds)/1.05))
		}
	}
	round := func(v float64) float64 { return math.Round(v*100) / 100 }
	return map[string]float64{"save": round(base / 1.1), "balanced": round(base), "performance": 0}
}
func scene(p string) string {
	switch p {
	case "com.max.xiaoheihe", "com.donews.nga", "gov.pianzong.androidnga", "com.hupu.games", "com.douban.frodo", "com.sina.weibolite", "com.tencent.news", "com.tencent.mtt", "com.UCMobile", "com.quark.browser", "com.ss.android.article.lite", "com.dragon.read", "com.qidian.QDReader":
		return "daily"
	case "com.tencent.tim", "com.tencent.qqlite", "org.telegram.messenger", "com.discord", "com.tencent.weread", "com.zhihu.android", "com.coolapk.market", "com.taobao.taobao", "com.jingdong.app.mall", "com.xiaomi.market", "com.android.settings", "com.android.systemui.home", "com.microsoft.emmx", "org.mozilla.firefox", "com.android.mms", "com.baidu.tieba", "com.ss.android.article.news":
		return "daily"
	case "com.tencent.qqlive", "com.qiyi.video", "com.youku.phone", "com.ss.android.ugc.live":
		return "video"
	case "com.autonavi.minimap", "com.baidu.BaiduMap", "com.tencent.map", "com.tencent.voovmeeting", "com.tencent.wemeet.app":
		return "protected"
	}
	switch {
	case strings.Contains(p, "camera") || strings.Contains(p, "maps") || strings.Contains(p, "navi") || strings.Contains(p, "incall") || strings.Contains(p, "dialer") || strings.Contains(p, "game") || strings.Contains(p, "tmgp") || strings.Contains(p, "mihoyo"):
		return "protected"
	case strings.Contains(p, "aweme") || strings.Contains(p, "bili") || strings.Contains(p, "gifshow") || strings.Contains(p, "video") || strings.Contains(p, "youtube"):
		return "video"
	case strings.Contains(p, "tencent.mm") || strings.Contains(p, "mobileqq") || strings.Contains(p, "weibo") || strings.Contains(p, "xingin") || strings.Contains(p, "browser") || strings.Contains(p, "chrome") || strings.Contains(p, "reader") || strings.Contains(p, "launcher") || strings.Contains(p, "miui.home"):
		return "daily"
	}
	return "unknown"
}

type Control struct {
	Level   int
	Changed int64
}

func (c *Control) step(now int64, mode string, avg, budget float64) int {
	base := map[string]int{"save": 2, "balanced": 1}[mode]
	if budget <= 0 || avg <= 0 {
		c.Level = base
		c.Changed = now
		return base
	}
	if now-c.Changed >= int64(time.Minute/time.Second) {
		if avg > budget*1.05 && c.Level < 3 {
			c.Level++
		} else if avg < budget*.93 && c.Level > 0 {
			c.Level--
		}
		c.Changed = now
	}
	return c.Level
}
