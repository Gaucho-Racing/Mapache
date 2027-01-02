//go:build devsim

package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gaucho-racing/mapache/simulator/sim"
)

func waitForPhase(t *testing.T, s *Simulator, phase string) Simulation {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if r := s.Status(); r.Phase == phase {
			return r
		}
	}
	t.Fatalf("wanted phase %s, got %+v", phase, s.Status())
	return Simulation{}
}

func TestSimulatorLifecycle(t *testing.T) {
	s := NewSimulator(false)
	o := sim.Options{Hz: 10, Duration: time.Minute, Scenario: "query"}
	s.run = func(ctx context.Context, _ sim.Options, progress func(int)) error {
		progress(11)
		progress(4)
		<-ctx.Done()
		return ctx.Err()
	}
	var started atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := s.Start(o); err == nil {
				started.Add(1)
			} else if !errors.Is(err, ErrSimulationActive) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	r := waitForPhase(t, s, "Running")
	if started.Load() != 1 || !r.Active() || s.Stop("unrelated") || !s.Stop(r.ID) {
		t.Fatal("single-run or stop guard failed")
	}
	stopped := waitForPhase(t, s, "Stopped")
	if stopped.Active() || stopped.Readings != 15 || stopped.Error != "" {
		t.Fatalf("after stop: %+v", stopped)
	}
	if err := s.Start(o); err != nil {
		t.Fatal(err)
	}
	next := waitForPhase(t, s, "Running")
	if s.Stop(r.ID) || !s.Stop(next.ID) {
		t.Fatal("stale stop affected a later run")
	}
	waitForPhase(t, s, "Stopped")
}

func TestSimulatorResult(t *testing.T) {
	for _, phase := range []string{"Failed", "Completed"} {
		s := NewSimulator(false)
		s.run = func(ctx context.Context, _ sim.Options, progress func(int)) error {
			progress(100)
			if phase == "Failed" {
				return errors.New("gateway unavailable")
			}
			return nil
		}
		if err := s.Start(sim.Options{Days: 2, Scenario: "practice", Hz: 5, Duration: time.Minute}); err != nil {
			t.Fatal(err)
		}
		r := waitForPhase(t, s, phase)
		if r.Active() || r.Readings != 100 || (r.Error != "") != (phase == "Failed") {
			t.Fatalf("result: %+v", r)
		}
	}
}

func TestSimulatorRejectsUnboundedOrInvalidRuns(t *testing.T) {
	s := NewSimulator(false)
	for _, o := range []sim.Options{
		{Scenario: "practice", Hz: 10},
		{Scenario: "query", Hz: 5, Duration: 5 * time.Hour},
		{Scenario: "query", Hz: 5, Days: 2, Duration: 21 * time.Minute},
		{Scenario: "query", Hz: 999, Duration: time.Minute},
		{Scenario: "other", Hz: 10, Duration: time.Minute},
	} {
		if s.Start(o) == nil || s.Status().ID != "" {
			t.Fatalf("accepted %+v", o)
		}
	}
}

func TestIntegrationChecksShareRunLock(t *testing.T) {
	s := NewSimulator(false)
	s.check = func(ctx context.Context) sim.Report { <-ctx.Done(); return sim.Report{} }
	if err := s.StartChecks(); err != nil {
		t.Fatal(err)
	}
	r := waitForPhase(t, s, "Checking")
	if !r.Integration || !errors.Is(s.Start(r.Options), ErrSimulationActive) || !errors.Is(s.StartChecks(), ErrSimulationActive) {
		t.Fatal("concurrent start was allowed")
	}
	if !s.Stop(r.ID) {
		t.Fatal("stop failed")
	}
	if stopped := waitForPhase(t, s, "Stopped"); stopped.Report != nil {
		t.Fatal("published an incomplete report")
	}
	for _, passed := range []bool{false, true} {
		s.check = func(context.Context) sim.Report { return sim.Report{Passed: passed, Readings: 18732} }
		if err := s.StartChecks(); err != nil {
			t.Fatal(err)
		}
		phase := "Failed"
		if passed {
			phase = "Completed"
		}
		result := waitForPhase(t, s, phase)
		if result.Report == nil || result.Report.Passed != passed || result.Readings != 18732 {
			t.Fatal("incorrect report", result)
		}
	}
}
