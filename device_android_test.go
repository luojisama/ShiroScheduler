package main

import (
	"os"
	"testing"
	"time"
)

func TestRoundTrip(t *testing.T) {
	if os.Getenv("SHIRO_NODE_TEST") != "1" {
		t.Skip()
	}
	home = t.TempDir()
	if conflict() {
		t.Fatal("Tuner active")
	}
	tuner := newTuner()
	original := map[string]string{}
	for _, p := range tuner.Paths {
		original[p] = read(p)
	}
	if len(original) == 0 {
		t.Fatal("no tunable nodes")
	}
	defer tuner.apply(0, Chip{})
	for _, level := range []int{1, 2, 3, 0} {
		tuner.apply(level, identify(prop("ro.soc.model")))
		time.Sleep(150 * time.Millisecond)
		for _, p := range tuner.Paths {
			t.Log(level, p, original[p], read(p))
		}
		if level != 0 && len(tuner.Nodes) == 0 {
			t.Error("no changes")
		}
	}
	for p, v := range original {
		if v != read(p) {
			t.Error(p, "restore failed")
		}
	}
	if len(tuner.Errors) > 0 {
		t.Error(tuner.Errors)
	}
}
