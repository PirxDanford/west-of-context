package mcptransport

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"time"
)

var (
	ErrAdmissionDenied = errors.New("connection was not approved")
	ErrAdmissionBusy   = errors.New("another connection approval or handover is in progress")
	ErrAdmissionLimit  = errors.New("too many requests are in progress")
	ErrCredential      = errors.New("authentication required")
)

const (
	approvalTimeout  = time.Minute
	maxActiveWork    = 2
	maxActiveStreams = 2
)

type Approval struct {
	ID      uint64 `json:"id"`
	Current string `json:"current,omitempty"`
	Address string `json:"address"`
}

type approvalRequest struct {
	Approval
	decided  bool
	approved bool
}

type Admission struct {
	mu            sync.Mutex
	selected      netip.Addr
	active        int
	activeStreams int
	draining      bool
	stopped       bool
	nextID        uint64
	pending       *approvalRequest
	changed       chan struct{}
	streams       map[uint64]context.CancelFunc
	nextStream    uint64
}

func NewAdmission() *Admission {
	return &Admission{changed: make(chan struct{}), streams: make(map[uint64]context.CancelFunc)}
}

func (a *Admission) signalLocked() {
	close(a.changed)
	a.changed = make(chan struct{})
}

func (a *Admission) Status() (string, *Approval) {
	a.mu.Lock()
	defer a.mu.Unlock()
	selected := ""
	if a.selected.IsValid() {
		selected = a.selected.String()
	}
	if a.pending == nil || a.pending.decided {
		return selected, nil
	}
	pending := a.pending.Approval
	return selected, &pending
}

func (a *Admission) Decide(id uint64, approve bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pending == nil || a.pending.ID != id || a.pending.decided {
		return errors.New("connection approval is no longer pending")
	}
	a.pending.decided = true
	a.pending.approved = approve
	if approve {
		a.draining = true
		a.cancelStreamsLocked()
	}
	a.signalLocked()
	return nil
}

func (a *Admission) cancelStreamsLocked() {
	for _, cancel := range a.streams {
		cancel()
	}
}

func (a *Admission) TrackStream(cancel context.CancelFunc) func() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.draining || a.stopped {
		cancel()
		return func() {}
	}
	a.nextStream++
	id := a.nextStream
	a.streams[id] = cancel
	return func() {
		a.mu.Lock()
		delete(a.streams, id)
		a.mu.Unlock()
	}
}

// Begin admits one unit of work. authenticate is called while the admission
// lock is held, so credential changes and admission cannot race.
func (a *Admission) Begin(ctx context.Context, address netip.Addr, authenticate func() bool) (func(), error) {
	return a.begin(ctx, address, authenticate, false)
}

func (a *Admission) BeginStream(ctx context.Context, address netip.Addr, authenticate func() bool) (func(), error) {
	return a.begin(ctx, address, authenticate, true)
}

func (a *Admission) begin(ctx context.Context, address netip.Addr, authenticate func() bool, stream bool) (func(), error) {
	if !address.IsValid() || ctx.Err() != nil {
		return nil, ErrAdmissionDenied
	}
	address = address.Unmap()
	a.mu.Lock()
	if authenticate != nil && !authenticate() {
		a.mu.Unlock()
		return nil, ErrCredential
	}
	if a.draining || a.stopped {
		a.mu.Unlock()
		return nil, ErrAdmissionBusy
	}

	if a.pending != nil && a.selected != address {
		a.mu.Unlock()
		return nil, ErrAdmissionBusy
	}
	if a.selected == address || (!a.selected.IsValid() && address.IsLoopback()) {
		if (stream && a.activeStreams >= maxActiveStreams) || (!stream && a.active-a.activeStreams >= maxActiveWork) {
			a.mu.Unlock()
			return nil, ErrAdmissionLimit
		}
		a.selected = address
		a.active++
		if stream {
			a.activeStreams++
		}
		a.mu.Unlock()
		return a.finish(stream), nil
	}
	a.nextID++
	current := ""
	if a.selected.IsValid() {
		current = a.selected.String()
	}
	pending := &approvalRequest{Approval: Approval{ID: a.nextID, Current: current, Address: address.String()}}
	a.pending = pending
	a.signalLocked()
	ctx, cancel := context.WithTimeout(ctx, approvalTimeout)
	defer cancel()
	for {
		if ctx.Err() != nil {
			a.pending = nil
			if pending.approved {
				a.draining = false
			}
			a.signalLocked()
			a.mu.Unlock()
			return nil, ErrAdmissionDenied
		}
		if pending.decided && !pending.approved {
			a.pending = nil
			a.signalLocked()
			a.mu.Unlock()
			return nil, ErrAdmissionDenied
		}
		if pending.decided && a.active == 0 {
			if authenticate != nil && !authenticate() {
				a.pending = nil
				a.draining = false
				a.signalLocked()
				a.mu.Unlock()
				return nil, ErrCredential
			}
			a.pending = nil
			a.selected = address
			a.draining = false
			a.active++
			if stream {
				a.activeStreams++
			}
			a.signalLocked()
			a.mu.Unlock()
			return a.finish(stream), nil
		}
		changed := a.changed
		a.mu.Unlock()
		select {
		case <-ctx.Done():
			a.mu.Lock()
			if a.pending == pending {
				a.pending = nil
				if pending.approved {
					a.draining = false
				}
				a.signalLocked()
			}
			a.mu.Unlock()
			return nil, ErrAdmissionDenied
		case <-changed:
			a.mu.Lock()
			if a.pending != pending {
				a.mu.Unlock()
				return nil, ErrAdmissionDenied
			}
		}
	}
}

func (a *Admission) finish(stream bool) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			a.mu.Lock()
			a.active--
			if stream {
				a.activeStreams--
			}
			a.signalLocked()
			a.mu.Unlock()
		})
	}
}

// Reset prevents new work while existing work finishes and clears admission.
func (a *Admission) Reset(changeCredential func() error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.draining {
		return ErrAdmissionBusy
	}
	a.draining = true
	if changeCredential != nil {
		if err := changeCredential(); err != nil {
			a.draining = false
			a.signalLocked()
			return err
		}
	}
	a.cancelStreamsLocked()
	a.pending = nil
	a.signalLocked()
	for a.active != 0 {
		changed := a.changed
		a.mu.Unlock()
		<-changed
		a.mu.Lock()
	}
	a.selected = netip.Addr{}
	a.draining = false
	a.signalLocked()
	return nil
}

// Shutdown prevents new work and waits for admitted work to finish.
func (a *Admission) Shutdown() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.stopped = true
	a.draining = true
	a.pending = nil
	a.cancelStreamsLocked()
	a.signalLocked()
	for a.active != 0 {
		changed := a.changed
		a.mu.Unlock()
		<-changed
		a.mu.Lock()
	}
	a.selected = netip.Addr{}
}
