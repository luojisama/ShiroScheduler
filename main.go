package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	_ "time/tzdata"
)

func fatal(e error) {
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func lock(name string) *os.File {
	f, e := os.OpenFile(home+"/"+name, os.O_CREATE|os.O_RDWR, 0600)
	fatal(e)
	fatal(syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB))
	return f
}
func main() {
	fatal(os.MkdirAll(home, 0700))
	a := os.Args[1:]
	if len(a) == 0 {
		a = []string{"status"}
	}
	enc := json.NewEncoder(os.Stdout)
	switch a[0] {
	case "insights":
		c := config()
		enc.Encode(map[string]Report{"context": summarize(filteredDiary(c)), "legacy": evaluate(legacy(savedUsage(c)), "legacy")})
	case "export":
		f := lock("config.lock")
		defer f.Close()
		path, err := exportReport(config())
		fatal(err)
		enc.Encode(path)
	case "standby":
		s := Standby{}
		load("standby.json", &s)
		enc.Encode(s)
	case "background":
		c := config()
		if c.NoStats || c.Paused {
			fatal(fmt.Errorf("统计或调度已暂停"))
		}
		packages := cmd("cmd", "package", "list", "packages", "-U", "--user", "0")
		if packages == "" {
			fatal(fmt.Errorf("无法读取应用 UID"))
		}
		dump := cmd("dumpsys", "batterystats", "--charged")
		if dump == "" {
			fatal(fmt.Errorf("无法读取系统电量统计"))
		}
		enc.Encode(breakdown(packages, dump, config()))
	case "stats":
		u := Usage{}
		load("usage.json", &u)
		enc.Encode(u)
	case "clear":
		f := lock("config.lock")
		defer f.Close()
		os.Remove(home + "/analysis.json")
		fatal(save("clear", true))
		fatal(save("wake", true))
		enc.Encode(true)
	case "probe":
		enc.Encode(map[string]any{"device": probe(), "app": foreground(), "lit": lit(), "conflict": conflict()})
	case "daemon", "recover":
		f := lock("daemon.lock")
		defer f.Close()
		if a[0] == "recover" {
			restoreDisplay()
			if len(newTuner().Nodes) > 0 {
				fatal(fmt.Errorf("restore incomplete"))
			}
			return
		}
		ex, e := os.Executable()
		fatal(e)
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
		go func() { <-sig; save("wake", true); os.WriteFile(home+"/stop", nil, 0600) }()
		os.Remove(home + "/stop")
		daemon(filepath.Dir(filepath.Dir(ex)))
	case "status":
		var s State
		load("state", &s)
		enc.Encode(map[string]any{"state": s, "config": config(), "online": time.Now().Unix()-s.Time < 45})
	default:
		f := lock("config.lock")
		defer f.Close()
		c := config()
		fatal(c.change(a))
		fatal(save("config.json", c))
		if a[0] == "exclude" {
			os.Remove(home + "/analysis.json")
		}
		fatal(save("wake", true))
		enc.Encode(c)
	}
}
