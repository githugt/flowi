// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"context"
	"slices"
	"strconv"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/replay"

	"github.com/githugt/flowi/app/internal/vm"
)

// The calls of vm.ServingBackend, over the state in Backend.

func (f *Backend) Schedules() []model.Schedule {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.ScheduleList)
}

func (f *Backend) AddSchedule(s model.Schedule) error {
	f.record("AddSchedule " + s.Name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.ScheduleErr != nil {
		return f.ScheduleErr
	}
	f.ScheduleList = append(f.ScheduleList, s)
	return nil
}

func (f *Backend) SaveSchedule(old string, s model.Schedule) error {
	f.record("SaveSchedule " + old + " " + s.Name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.ScheduleErr != nil {
		return f.ScheduleErr
	}
	if i := slices.IndexFunc(f.ScheduleList, func(x model.Schedule) bool { return x.Name == old }); i >= 0 {
		f.ScheduleList[i] = s
	}
	return nil
}

func (f *Backend) RemoveSchedule(name string) error {
	f.record("RemoveSchedule " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.ScheduleErr != nil {
		return f.ScheduleErr
	}
	f.ScheduleList = slices.DeleteFunc(f.ScheduleList, func(x model.Schedule) bool { return x.Name == name })
	return nil
}

func (f *Backend) TriggerTokens() ([]flowi.TriggerTokenInfo, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.TriggerTokenList), nil
}

func (f *Backend) NewTriggerToken(name string) (string, error) {
	f.record("NewTriggerToken " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.TokenErr != nil {
		return "", f.TokenErr
	}
	f.TriggerTokenList = append(f.TriggerTokenList, flowi.TriggerTokenInfo{Name: name})
	return "tok-123", nil
}

func (f *Backend) SetTriggerTokenDisabled(name string, disabled bool) error {
	f.record("SetTriggerTokenDisabled " + name + " " + strconv.FormatBool(disabled))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if i := slices.IndexFunc(f.TriggerTokenList, func(t flowi.TriggerTokenInfo) bool { return t.Name == name }); i >= 0 {
		f.TriggerTokenList[i].Disabled = disabled
	}
	return f.TokenErr
}

func (f *Backend) RemoveTriggerToken(name string) error {
	f.record("RemoveTriggerToken " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.TriggerTokenList = slices.DeleteFunc(f.TriggerTokenList, func(t flowi.TriggerTokenInfo) bool { return t.Name == name })
	return f.TokenErr
}

func (f *Backend) TriggerCalls() ([]flowi.TriggerCall, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.TriggerCallList), nil
}

// ForwardTargets returns the targets the test set up (ForwardTargetList).
func (f *Backend) ForwardTargets(env string) []flowi.ForwardTarget {
	f.record("ForwardTargets " + env)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.ForwardTargetList)
}

func (f *Backend) ServeDefaults() flowi.ServeOptions {
	return flowi.ServeOptions{ReplayAddr: "127.0.0.1:8525", TriggerAddr: "127.0.0.1:8526", ShutdownTimeout: 30 * time.Second, MaxRuns: 4, TrafficLog: 1000}
}

func (f *Backend) Serve(ctx context.Context, o flowi.ServeOptions) (vm.Serving, error) {
	f.record("Serve " + o.ReplayAddr)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.ServedWith = append(f.ServedWith, o)
	if f.ServeErr != nil {
		return nil, f.ServeErr
	}
	if f.ServeLog == nil {
		f.ServeLog = replay.NewLog(100)
	}
	s := &Serving{notes: f.ServeNotes, addr: o.ReplayAddr, log: f.ServeLog, err: f.ServeWait, done: make(chan struct{})}
	go func() { <-ctx.Done(); close(s.done) }() // the fake server stops with its context
	return s, nil
}
