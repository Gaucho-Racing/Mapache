//go:build devsim

package service

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/gaucho-racing/mapache/simulator/sim"
)

// Simulator owns the admin loggers in this local dev stack. Run lifetime
// is independent of the browser tab and the request that started it.
type Simulator struct {
	mu     sync.Mutex
	run    func(context.Context, sim.Options, func(int)) error
	check  func(context.Context) sim.Report
	cancel context.CancelFunc
	state  Simulation
}

type Simulation struct {
	ID          string
	Phase       string
	Options     sim.Options
	Started     time.Time
	Ended       time.Time
	Readings    int64
	Error       string
	Integration bool
	Report      *sim.Report
}

func (s Simulation) Active() bool {
	return s.ID != "" && s.Ended.IsZero()
}

func (s Simulation) Elapsed() string {
	if s.ID == "" {
		return "0s"
	}
	end := s.Ended
	if end.IsZero() {
		end = time.Now()
	}
	return end.Sub(s.Started).Truncate(time.Second).String()
}

func NewSimulator(compose bool) *Simulator {
	return &Simulator{
		run: func(ctx context.Context, o sim.Options, progress func(int)) error {
			return sim.RunAdmin(ctx, o, compose, progress)
		},
		check: func(ctx context.Context) sim.Report { return sim.CheckAdmin(ctx, compose) },
		state: Simulation{Phase: "Idle", Options: sim.Options{Scenario: "practice", Hz: 10, Duration: 10 * time.Minute}},
	}
}

func (s *Simulator) Status() Simulation {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

var ErrSimulationActive = errors.New("A simulation is already in progress. Stop it before starting another one.")

func (s *Simulator) Start(o sim.Options) error {
	if err := o.Validate(); err != nil {
		return err
	}
	if o.Duration < time.Second || o.Duration > 4*time.Hour {
		return errors.New("Use a duration between 1 second and 4 hours.")
	}
	return s.start(o, false)
}

func (s *Simulator) StartChecks() error {
	return s.start(sim.Options{}, true)
}

func (s *Simulator) start(o sim.Options, integration bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Active() {
		return ErrSimulationActive
	}
	ctx, cancel := context.WithCancel(context.Background())
	now := time.Now()
	s.cancel = cancel
	phase := "Starting"
	if integration {
		o = s.state.Options
		phase = "Checking"
	}
	s.state = Simulation{ID: strconv.FormatInt(now.UnixNano(), 36), Phase: phase, Started: now, Options: o, Integration: integration}
	go func() {
		defer cancel()
		var report sim.Report
		var err error
		if integration {
			report = s.check(ctx)
		} else {
			err = s.run(ctx, o, s.progress)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if integration {
			s.state.Readings = int64(report.Readings)
			if ctx.Err() == nil {
				s.state.Report = &report
			}
		}
		s.state.Ended = time.Now()
		s.cancel = nil
		switch {
		case ctx.Err() != nil:
			s.state.Phase = "Stopped"
		case integration && !report.Passed:
			s.state.Phase = "Failed"
		case err != nil:
			s.state.Phase = "Failed"
			s.state.Error = err.Error()
		default:
			s.state.Phase = "Completed"
		}
	}()
	return nil
}

func (s *Simulator) progress(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Phase == "Starting" {
		s.state.Phase = "Running"
	}
	s.state.Readings += int64(n)
}

// A stale page must never stop a newer run.
func (s *Simulator) Stop(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel == nil || s.state.ID != id {
		return false
	}
	s.state.Phase = "Stopping"
	s.cancel()
	return true
}
