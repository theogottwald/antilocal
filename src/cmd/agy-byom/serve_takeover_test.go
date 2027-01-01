package main

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestListenWithAutoTakeoverReplacesExistingAntiLocal(t *testing.T) {
	// Hold a real loopback port to simulate an older running AntiLocal instance.
	oldLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen old: %v", err)
	}
	addr := oldLn.Addr().String()
	defer oldLn.Close()

	origProbe := probeExistingGateway
	origSignal := signalGatewayPID
	origStop := stopExistingGateways
	origTimeout := takeoverTimeout
	origPoll := takeoverPollInterval
	t.Cleanup(func() {
		probeExistingGateway = origProbe
		signalGatewayPID = origSignal
		stopExistingGateways = origStop
		takeoverTimeout = origTimeout
		takeoverPollInterval = origPoll
	})

	var signaledPID atomic.Int64
	probeExistingGateway = func(gotAddr string) (healthzProbe, bool) {
		if gotAddr != addr {
			return healthzProbe{}, false
		}
		return healthzProbe{OK: true, Version: "1.5.14", PID: 424242}, true
	}
	signalGatewayPID = func(pid int) bool {
		signaledPID.Store(int64(pid))
		// Simulate the old gateway releasing the port shortly after receiving the shutdown event.
		go func() {
			time.Sleep(40 * time.Millisecond)
			_ = oldLn.Close()
		}()
		return true
	}
	stopExistingGateways = func(int) error { return nil }
	takeoverTimeout = 2 * time.Second
	takeoverPollInterval = 20 * time.Millisecond

	newLn, err := listenWithAutoTakeover(addr)
	if err != nil {
		t.Fatalf("listenWithAutoTakeover failed: %v", err)
	}
	defer newLn.Close()

	if signaledPID.Load() != 424242 {
		t.Fatalf("signaled PID = %d, want 424242", signaledPID.Load())
	}
}

func TestListenWithAutoTakeoverDoesNotTouchForeignProcess(t *testing.T) {
	foreignLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen foreign: %v", err)
	}
	defer foreignLn.Close()
	addr := foreignLn.Addr().String()

	origProbe := probeExistingGateway
	origSignal := signalGatewayPID
	origStop := stopExistingGateways
	t.Cleanup(func() {
		probeExistingGateway = origProbe
		signalGatewayPID = origSignal
		stopExistingGateways = origStop
	})

	var touched atomic.Bool
	probeExistingGateway = func(string) (healthzProbe, bool) { return healthzProbe{}, false }
	signalGatewayPID = func(int) bool { touched.Store(true); return true }
	stopExistingGateways = func(int) error { touched.Store(true); return nil }

	ln, err := listenWithAutoTakeover(addr)
	if err == nil {
		ln.Close()
		t.Fatal("expected bind error when foreign process holds port")
	}
	if touched.Load() {
		t.Fatal("must not signal or stop processes when port is held by a non-AntiLocal app")
	}
}

func TestAntigravityIdleWatchdogStopsAfterTimeout(t *testing.T) {
	origCheck := isAntigravityRunning
	origInterval := idleWatchdogInterval
	t.Cleanup(func() {
		isAntigravityRunning = origCheck
		idleWatchdogInterval = origInterval
	})

	var agPresent atomic.Bool
	agPresent.Store(true)
	isAntigravityRunning = func() bool { return agPresent.Load() }
	idleWatchdogInterval = 15 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	stopped := make(chan struct{}, 1)
	startAntigravityIdleWatchdog(ctx, 80*time.Millisecond, func() {
		select {
		case stopped <- struct{}{}:
		default:
		}
		cancel()
	})

	// While AG is running, watchdog must NOT fire even after > idleLimit.
	time.Sleep(120 * time.Millisecond)
	select {
	case <-stopped:
		t.Fatal("watchdog stopped while Antigravity was still running")
	default:
	}

	// Now AG closes: watchdog must trigger graceful stop shortly after idleLimit.
	agPresent.Store(false)
	select {
	case <-stopped:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("watchdog did not trigger after Antigravity closed")
	}
}
