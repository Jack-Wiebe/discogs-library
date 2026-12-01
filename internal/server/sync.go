package server

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Sync states reported over the status endpoint.
const (
	StateIdle    = "idle"
	StateSyncing = "syncing"
)

// Outcome describes what happened when a sync was requested.
type Outcome int

const (
	// OutcomeStarted means a new sync run was launched.
	OutcomeStarted Outcome = iota
	// OutcomeJoined means a run was already in flight and was reused.
	OutcomeJoined
	// OutcomeCooldown means the request was refused because the cooldown
	// window has not elapsed yet.
	OutcomeCooldown
)

func (o Outcome) String() string {
	switch o {
	case OutcomeStarted:
		return "started"
	case OutcomeJoined:
		return "joined"
	case OutcomeCooldown:
		return "cooldown"
	default:
		return "unknown"
	}
}

// Status is the JSON shape served by /api/status.
type Status struct {
	State       string     `json:"state"`
	SyncedAt    *time.Time `json:"synced_at,omitempty"`
	AttemptedAt *time.Time `json:"attempted_at,omitempty"`
	Error       string     `json:"error,omitempty"`
	Count       int        `json:"count"`
	RetryInMS   int64      `json:"retry_in_ms,omitempty"`
}

// Options configures a Manager. Zero values fall back to sane defaults.
type Options struct {
	// Now supplies the clock; tests replace it to avoid sleeping.
	Now func() time.Time
	// Cooldown is the minimum gap between two non-forced syncs. Zero selects
	// the default; a negative value disables the window entirely.
	Cooldown time.Duration
	// Timeout bounds a single sync run.
	Timeout time.Duration
}

const (
	defaultCooldown = 30 * time.Second
	defaultTimeout  = 5 * time.Minute
)

// Manager serialises sync runs so a manual button press and the periodic
// timer can never produce two concurrent fetches, and so the cooldown window
// is enforced against a single source of truth.
//
// It owns no I/O: the actual work is injected as doSync, which reports the
// number of records it stored. A failed run deliberately leaves the previously
// recorded sync time and count untouched — that is what makes the page keep
// serving its last good cache when Discogs is unreachable.
type Manager struct {
	doSync   func(ctx context.Context) (int, error)
	now      func() time.Time
	cooldown time.Duration
	timeout  time.Duration

	mu            sync.Mutex
	running       bool
	finished      chan struct{}
	cooldownUntil time.Time
	syncedAt      *time.Time
	attemptedAt   *time.Time
	lastErr       string
	count         int
}

// NewManager returns a manager that runs doSync when a sync is triggered.
func NewManager(doSync func(ctx context.Context) (int, error), opts Options) *Manager {
	if doSync == nil {
		panic("server: NewManager called with a nil doSync")
	}
	m := &Manager{
		doSync:   doSync,
		now:      opts.Now,
		cooldown: opts.Cooldown,
		timeout:  opts.Timeout,
	}
	if m.now == nil {
		m.now = time.Now
	}
	if m.cooldown == 0 {
		m.cooldown = defaultCooldown
	}
	if m.cooldown < 0 {
		m.cooldown = 0
	}
	if m.timeout <= 0 {
		m.timeout = defaultTimeout
	}
	return m
}

// Prime seeds the last-known-good snapshot so the status endpoint reflects an
// existing cache before the first sync of this process runs.
func (m *Manager) Prime(syncedAt time.Time, count int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	t := syncedAt
	m.syncedAt = &t
	m.count = count
}

// Trigger requests a sync. A forced trigger ignores the cooldown and is what
// the periodic timer uses; an unforced trigger models the button press.
func (m *Manager) Trigger(force bool) Outcome {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return OutcomeJoined
	}
	now := m.now()
	if !force && now.Before(m.cooldownUntil) {
		m.mu.Unlock()
		return OutcomeCooldown
	}

	m.running = true
	m.lastErr = ""
	m.cooldownUntil = now.Add(m.cooldown)
	attempted := now
	m.attemptedAt = &attempted
	done := make(chan struct{})
	m.finished = done
	m.mu.Unlock()

	go m.run(done)

	return OutcomeStarted
}

func (m *Manager) run(done chan struct{}) {
	defer close(done)

	ctx, cancel := context.WithTimeout(context.Background(), m.timeout)
	defer cancel()

	count, err := m.doSync(ctx)

	m.mu.Lock()
	defer m.mu.Unlock()

	if err != nil {
		m.lastErr = err.Error()
	} else {
		m.lastErr = ""
		m.count = count
		completed := m.now()
		m.syncedAt = &completed
	}
	m.running = false
	m.finished = nil
}

// Status returns the current sync state.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()

	st := Status{
		State: StateIdle,
		Count: m.count,
		Error: m.lastErr,
	}
	if m.running {
		st.State = StateSyncing
	}
	if m.syncedAt != nil {
		t := *m.syncedAt
		st.SyncedAt = &t
	}
	if m.attemptedAt != nil {
		t := *m.attemptedAt
		st.AttemptedAt = &t
	}
	if remaining := m.cooldownUntil.Sub(m.now()); remaining > 0 {
		st.RetryInMS = remaining.Milliseconds()
	}
	return st
}

// Wait blocks until no sync is running, or until ctx is done. It is used by
// tests and by graceful shutdown.
func (m *Manager) Wait(ctx context.Context) error {
	for {
		m.mu.Lock()
		if !m.running {
			m.mu.Unlock()
			return nil
		}
		ch := m.finished
		m.mu.Unlock()

		if ch == nil {
			return nil
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return fmt.Errorf("server: wait for sync: %w", ctx.Err())
		}
	}
}
