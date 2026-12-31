package main

import (
	"os"
	"runtime"
	"testing"
	"time"
)

// The test's own process stands in for a busy program.
func TestBusyProgramIsMeasured(t *testing.T) {
	s := NewSampler()
	s.self = 0
	if _, err := s.Sample(); err != nil {
		t.Fatal(err)
	}
	stop := time.Now().Add(1500 * time.Millisecond)
	for x := 0; time.Now().Before(stop); x++ {
	}
	list, err := s.Sample()
	if err != nil {
		t.Fatal(err)
	}
	want, total := 100/float64(runtime.NumCPU()), 0.0
	me := friendlyName(uint32(os.Getpid()), "derby.test.exe")
	found := false
	for _, p := range list {
		total += p.CPU
		if p.Name == me {
			found = true
			if p.CPU < want*.5 || p.CPU > want*2.5 {
				t.Errorf("one busy core measured as %.2f%%, want about %.2f%%", p.CPU, want)
			}
		}
	}
	if !found || total > 110 || len(list) < 10 {
		t.Errorf("found %v, total %.1f%%, %d programs", found, total, len(list))
	}
}

func TestTheRaceHasNoHorseOfItsOwn(t *testing.T) {
	a := NewSampler()
	me := friendlyName(uint32(os.Getpid()), "derby.test.exe")
	list, err := a.Sample()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if p.Name == me {
			t.Error("the race entered itself")
		}
	}
	all := map[uint32]process{1: {pid: 1, created: 5, image: "derby.exe"}, 2: {pid: 2, parent: 1, created: 6, image: "msedgewebview2.exe"}, 3: {pid: 3, parent: 2, created: 7, image: "msedgewebview2.exe"}, 4: {pid: 4, parent: 1, created: 2, image: "msedgewebview2.exe"}}
	if hostOf(all[3], all).pid != 1 {
		t.Error("a helper was not credited to its program")
	}
	if hostOf(all[4], all).pid != 4 {
		t.Error("a helper was credited to a newer program with a reused number")
	}
}

func TestNamesFitTheRaceCard(t *testing.T) {
	for in, want := range map[string]string{
		"A\x00B\n®C":                          "A B C",
		"Contoso Extremely Long Program Name": "Contoso Extremely",
		"Supercalifragilisticexpialidocious":  "Supercalifragilistic",
		"  ":                                  "",
	} {
		if got := tidy(in); got != want {
			t.Errorf("tidy(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestShowSample(t *testing.T) {
	if !testing.Verbose() {
		t.Skip("prints this computer's programs")
	}
	s := NewSampler()
	s.Sample()
	time.Sleep(time.Second)
	began := time.Now()
	list, _ := s.Sample()
	t.Logf("%d programs in %v", len(list), time.Since(began))
	for i, p := range list {
		if i < 25 || p.Window {
			t.Logf("%-22s %5.1f%% %6d MB %3d window=%v background=%v", p.Name, p.CPU, p.MemoryMB, p.Processes, p.Window, p.Background)
		}
	}
}
