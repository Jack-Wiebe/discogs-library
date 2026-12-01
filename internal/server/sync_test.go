package server

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// fakeClock hands the manager a time the test controls.
type fakeClock struct {
	mu  atomic.Int64 // unix nanos
	now func() time.Time
}

func newFakeClock(t *testing.T, start time.Time) *fakeClock {
	t.Helper()
	c := &fakeClock{}
	c.mu.Store(start.UnixNano())
	c.now = func() time.Time { return time.Unix(0, c.mu.Load()) }
	return c
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Add(int64(d))
}

func TestTriggerStartsSyncAndReportsSuccess(t *testing.T) {
	clock := newFakeClock(t, time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC))
	var calls atomic.Int32

	m := NewManager(func(ctx context.Context) (int, error) {
		calls.Add(1)
		return 70, nil
	}, Options{Now: clock.now, Cooldown: 30 * time.Second, Timeout: time.Second})

	if got := m.Trigger(false); got != OutcomeStarted {
		t.Fatalf("first Trigger = %v, want OutcomeStarted", got)
	}
	waitFor(t, m)

	st := m.Status()
	if calls.Load() != 1 {
		t.Errorf("doSync ran %d times, want 1", calls.Load())
	}
	if st.State != StateIdle {
		t.Errorf("State = %q, want %q", st.State, StateIdle)
	}
	if st.Count != 70 {
		t.Errorf("Count = %d, want 70", st.Count)
	}
	if st.SyncedAt == nil || !st.SyncedAt.Equal(clock.now()) {
		t.Errorf("SyncedAt = %v, want %v", st.SyncedAt, clock.now())
	}
	if st.Error != "" {
		t.Errorf("Error = %q, want empty", st.Error)
	}
}

func TestTriggerJoinsInFlightSyncInsteadOfStartingSecond(t *testing.T) {
	var calls atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})

	m := NewManager(func(ctx context.Context) (int, error) {
		calls.Add(1)
		close(entered)
		<-release
		return 3, nil
	}, Options{Cooldown: 30 * time.Second, Timeout: time.Second})

	if got := m.Trigger(false); got != OutcomeStarted {
		t.Fatalf("first Trigger = %v, want OutcomeStarted", got)
	}
	<-entered

	if got := m.Trigger(false); got != OutcomeJoined {
		t.Errorf("second Trigger = %v, want OutcomeJoined", got)
	}
	if got := m.Trigger(true); got != OutcomeJoined {
		t.Errorf("forced Trigger during run = %v, want OutcomeJoined", got)
	}

	close(release)
	waitFor(t, m)

	if calls.Load() != 1 {
		t.Errorf("doSync ran %d times, want exactly 1", calls.Load())
	}
	if st := m.Status(); st.Count != 3 {
		t.Errorf("Count = %d, want 3", st.Count)
	}
}

func TestTriggerRespectsCooldownWindow(t *testing.T) {
	clock := newFakeClock(t, time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC))
	var calls atomic.Int32

	m := NewManager(func(ctx context.Context) (int, error) {
		calls.Add(1)
		return 1, nil
	}, Options{Now: clock.now, Cooldown: 30 * time.Second, Timeout: time.Second})

	if got := m.Trigger(false); got != OutcomeStarted {
		t.Fatalf("first Trigger = %v, want OutcomeStarted", got)
	}
	waitFor(t, m)

	if got := m.Trigger(false); got != OutcomeCooldown {
		t.Errorf("Trigger inside cooldown = %v, want OutcomeCooldown", got)
	}

	clock.advance(29 * time.Second)
	if got := m.Trigger(false); got != OutcomeCooldown {
		t.Errorf("Trigger at 29s = %v, want OutcomeCooldown", got)
	}

	clock.advance(2 * time.Second)
	if got := m.Trigger(false); got != OutcomeStarted {
		t.Errorf("Trigger at 31s = %v, want OutcomeStarted", got)
	}
	waitFor(t, m)

	if calls.Load() != 2 {
		t.Errorf("doSync ran %d times, want 2", calls.Load())
	}
}

func TestForcedTriggerIgnoresCooldown(t *testing.T) {
	clock := newFakeClock(t, time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC))
	var calls atomic.Int32

	m := NewManager(func(ctx context.Context) (int, error) {
		calls.Add(1)
		return 1, nil
	}, Options{Now: clock.now, Cooldown: time.Hour, Timeout: time.Second})

	if got := m.Trigger(false); got != OutcomeStarted {
		t.Fatalf("first Trigger = %v, want OutcomeStarted", got)
	}
	waitFor(t, m)

	if got := m.Trigger(false); got != OutcomeCooldown {
		t.Errorf("unforced Trigger = %v, want OutcomeCooldown", got)
	}
	if got := m.Trigger(true); got != OutcomeStarted {
		t.Errorf("forced Trigger = %v, want OutcomeStarted", got)
	}
	waitFor(t, m)

	if calls.Load() != 2 {
		t.Errorf("doSync ran %d times, want 2", calls.Load())
	}
}

func TestFailedSyncKeepsPreviousValues(t *testing.T) {
	primedAt := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

	m := NewManager(func(ctx context.Context) (int, error) {
		return 0, errors.New("discogs unreachable")
	}, Options{Cooldown: 0, Timeout: time.Second})
	m.Prime(primedAt, 70)

	if got := m.Trigger(false); got != OutcomeStarted {
		t.Fatalf("Trigger = %v, want OutcomeStarted", got)
	}
	waitFor(t, m)

	st := m.Status()
	if st.State != StateIdle {
		t.Errorf("State = %q, want %q", st.State, StateIdle)
	}
	if st.Error == "" {
		t.Error("Error is empty; want the failure reason")
	}
	if st.SyncedAt == nil || !st.SyncedAt.Equal(primedAt) {
		t.Errorf("SyncedAt = %v, want the primed %v (cache must survive a failed sync)", st.SyncedAt, primedAt)
	}
	if st.Count != 70 {
		t.Errorf("Count = %d, want 70 (record count must survive a failed sync)", st.Count)
	}
}

func TestStatusReportsSyncingWhileInFlight(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})

	m := NewManager(func(ctx context.Context) (int, error) {
		close(entered)
		<-release
		return 1, nil
	}, Options{Cooldown: 0, Timeout: time.Second})

	if got := m.Trigger(false); got != OutcomeStarted {
		t.Fatalf("Trigger = %v, want OutcomeStarted", got)
	}
	<-entered

	if st := m.Status(); st.State != StateSyncing {
		t.Errorf("State = %q, want %q", st.State, StateSyncing)
	}

	close(release)
	waitFor(t, m)
}

func TestSyncHonoursTimeout(t *testing.T) {
	m := NewManager(func(ctx context.Context) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	}, Options{Cooldown: 0, Timeout: 20 * time.Millisecond})

	if got := m.Trigger(false); got != OutcomeStarted {
		t.Fatalf("Trigger = %v, want OutcomeStarted", got)
	}
	waitFor(t, m)

	if st := m.Status(); st.Error == "" {
		t.Error("Error is empty; want a timeout error")
	}
}

func TestCooldownRemainingCountsDown(t *testing.T) {
	clock := newFakeClock(t, time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC))

	m := NewManager(func(ctx context.Context) (int, error) { return 0, nil },
		Options{Now: clock.now, Cooldown: 30 * time.Second, Timeout: time.Second})

	if got := m.Trigger(false); got != OutcomeStarted {
		t.Fatalf("Trigger = %v, want OutcomeStarted", got)
	}
	waitFor(t, m)

	clock.advance(10 * time.Second)
	if got := m.Status().RetryInMS; got != 20_000 {
		t.Errorf("RetryInMS = %d, want 20000", got)
	}

	clock.advance(30 * time.Second)
	if got := m.Status().RetryInMS; got != 0 {
		t.Errorf("RetryInMS after window = %d, want 0", got)
	}
}

func waitFor(t *testing.T, m *Manager) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := m.Wait(ctx); err != nil {
		t.Fatalf("wait for sync: %v", err)
	}
}
