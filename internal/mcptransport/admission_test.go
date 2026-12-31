package mcptransport

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"
)

func waitApproval(t *testing.T, a *Admission) *Approval {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, approval := a.Status()
		if approval != nil {
			return approval
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("approval did not appear")
	return nil
}

func TestAdmissionHandoverWaitsForStartedWork(t *testing.T) {
	a := NewAdmission()
	local := netip.MustParseAddr("127.0.0.1")
	remote := netip.MustParseAddr("192.0.2.1")
	done, err := a.Begin(context.Background(), local, nil)
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		done func()
		err  error
	}
	resultCh := make(chan result, 1)
	go func() {
		finish, err := a.Begin(context.Background(), remote, nil)
		resultCh <- result{finish, err}
	}()
	approval := waitApproval(t, a)
	if approval.Current != local.String() || approval.Address != remote.String() {
		t.Fatalf("approval = %#v", approval)
	}
	if err := a.Decide(approval.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Begin(context.Background(), local, nil); !errors.Is(err, ErrAdmissionBusy) {
		t.Fatalf("old address during handover: %v", err)
	}
	select {
	case <-resultCh:
		t.Fatal("replacement admitted before old work finished")
	default:
	}
	done()
	got := <-resultCh
	if got.err != nil {
		t.Fatal(got.err)
	}
	got.done()
	selected, pending := a.Status()
	if selected != remote.String() || pending != nil {
		t.Fatalf("status = %q, %#v", selected, pending)
	}
	reconnect, err := a.Begin(context.Background(), remote, nil)
	if err != nil {
		t.Fatalf("same address reconnect: %v", err)
	}
	reconnect()
}

func TestAdmissionRejectsUnauthorizedAndDeniedRequests(t *testing.T) {
	a := NewAdmission()
	remote := netip.MustParseAddr("2001:db8::1")
	if _, err := a.Begin(context.Background(), remote, func() bool { return false }); !errors.Is(err, ErrCredential) {
		t.Fatalf("invalid credential: %v", err)
	}
	if _, pending := a.Status(); pending != nil {
		t.Fatal("unauthenticated request triggered approval")
	}
	result := make(chan error, 1)
	go func() {
		_, err := a.Begin(context.Background(), remote, nil)
		result <- err
	}()
	approval := waitApproval(t, a)
	if approval.Current != "" {
		t.Fatalf("first remote request has current address %q", approval.Current)
	}
	if _, err := a.Begin(context.Background(), netip.MustParseAddr("127.0.0.1"), nil); !errors.Is(err, ErrAdmissionBusy) {
		t.Fatalf("local request bypassed pending initial approval: %v", err)
	}
	if err := a.Decide(approval.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, ErrAdmissionDenied) {
		t.Fatalf("denied request: %v", err)
	}
	if selected, _ := a.Status(); selected != "" {
		t.Fatalf("denied request selected %q", selected)
	}
}

func TestAdmissionReleaseWaitsAndResets(t *testing.T) {
	a := NewAdmission()
	local := netip.MustParseAddr("::ffff:127.0.0.1")
	done, err := a.Begin(context.Background(), local, nil)
	if err != nil {
		t.Fatal(err)
	}
	resetStarted := make(chan struct{})
	resetFinished := make(chan error, 1)
	go func() {
		resetFinished <- a.Reset(func() error { close(resetStarted); return nil })
	}()
	<-resetStarted
	if _, err := a.Begin(context.Background(), local, nil); !errors.Is(err, ErrAdmissionBusy) {
		t.Fatalf("work during reset: %v", err)
	}
	select {
	case <-resetFinished:
		t.Fatal("reset finished before active work")
	default:
	}
	done()
	if err := <-resetFinished; err != nil {
		t.Fatal(err)
	}
	if selected, _ := a.Status(); selected != "" {
		t.Fatalf("reset kept address %q", selected)
	}
}

func TestAdmissionCancelledApprovalDoesNotTakeOver(t *testing.T) {
	a := NewAdmission()
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, err := a.Begin(ctx, netip.MustParseAddr("192.0.2.1"), nil)
		result <- err
	}()
	approval := waitApproval(t, a)
	cancel()
	if err := <-result; !errors.Is(err, ErrAdmissionDenied) {
		t.Fatalf("cancelled request: %v", err)
	}

	if err := a.Decide(approval.ID, true); err == nil {
		t.Fatal("cancelled approval remained valid")
	}
}

func TestAdmissionCancelsIdleStreamsOnHandover(t *testing.T) {
	a := NewAdmission()
	done, err := a.BeginStream(context.Background(), netip.MustParseAddr("127.0.0.1"), nil)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	untrack := a.TrackStream(cancel)
	defer untrack()
	result := make(chan func(), 1)
	go func() {
		finish, _ := a.Begin(context.Background(), netip.MustParseAddr("192.0.2.1"), nil)
		result <- finish
	}()
	approval := waitApproval(t, a)
	if err := a.Decide(approval.ID, true); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("idle stream was not cancelled")
	}
	done()
	finish := <-result
	if finish == nil {
		t.Fatal("replacement was not admitted")
	}
	finish()
}

func TestAdmissionStreamsDoNotConsumeWorkLimit(t *testing.T) {
	a := NewAdmission()
	local := netip.MustParseAddr("127.0.0.1")
	for i := 0; i < maxActiveStreams; i++ {
		done, err := a.BeginStream(context.Background(), local, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer done()
	}
	work, err := a.Begin(context.Background(), local, nil)
	if err != nil {
		t.Fatalf("stream listeners blocked work: %v", err)
	}
	work()
	if _, err := a.BeginStream(context.Background(), local, nil); !errors.Is(err, ErrAdmissionLimit) {
		t.Fatalf("excess stream: %v", err)
	}
}

func TestAdmissionShutdownCancelsPendingAndDrainsWork(t *testing.T) {
	a := NewAdmission()
	local := netip.MustParseAddr("127.0.0.1")
	done, err := a.Begin(context.Background(), local, nil)
	if err != nil {
		t.Fatal(err)
	}
	pending := make(chan error, 1)
	go func() {
		_, err := a.Begin(context.Background(), netip.MustParseAddr("192.0.2.1"), nil)
		pending <- err
	}()
	waitApproval(t, a)
	stopped := make(chan struct{})
	go func() {
		a.Shutdown()
		close(stopped)
	}()
	select {
	case err := <-pending:
		if !errors.Is(err, ErrAdmissionDenied) {
			t.Fatalf("pending request during shutdown: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown did not cancel pending approval")
	}
	select {
	case <-stopped:
		t.Fatal("shutdown did not wait for admitted work")
	default:
	}
	done()
	<-stopped
	if _, err := a.Begin(context.Background(), local, nil); !errors.Is(err, ErrAdmissionBusy) {
		t.Fatalf("work after shutdown: %v", err)
	}
}
