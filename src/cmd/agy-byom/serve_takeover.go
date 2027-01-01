package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"agy-byom/internal/antigravity"
)

type healthzProbe struct {
	OK        bool   `json:"ok"`
	UptimeSec int64  `json:"uptimeSec"`
	Version   string `json:"version"`
	PID       int    `json:"pid"`
}

// takeoverHooks allow unit tests to verify single-instance takeover without
// touching real OS processes.
var (
	probeExistingGateway = defaultProbeExistingGateway
	signalGatewayPID     = antigravity.SignalShutdownEvent
	stopExistingGateways = antigravity.StopRunningServeProcesses
	takeoverTimeout      = 5 * time.Second
	takeoverPollInterval = 100 * time.Millisecond
)

func defaultProbeExistingGateway(addr string) (healthzProbe, bool) {
	client := &http.Client{Timeout: 1 * time.Second}
	resp, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		return healthzProbe{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return healthzProbe{}, false
	}
	var p healthzProbe
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil || !p.OK {
		return healthzProbe{}, false
	}
	return p, true
}

// listenWithAutoTakeover binds addr. If another AntiLocal / agy-byom gateway is
// already listening on addr, it asks that older instance to shut down cleanly
// and takes over the port automatically. If an unrelated program holds addr,
// the original bind error is returned unchanged.
func listenWithAutoTakeover(addr string) (net.Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err == nil {
		return ln, nil
	}

	probe, isAntiLocal := probeExistingGateway(addr)
	if !isAntiLocal {
		return nil, err
	}

	oldVer := strings.TrimSpace(probe.Version)
	if oldVer == "" {
		oldVer = "older"
	}
	fmt.Fprintf(os.Stderr, "→ Existing AntiLocal gateway (%s) detected on http://%s — stopping it cleanly...\n", oldVer, addr)

	signaled := false
	if probe.PID > 0 && probe.PID != os.Getpid() {
		signaled = signalGatewayPID(probe.PID)
	}
	if !signaled {
		// Fallback for older AntiLocal versions that did not report PID in /healthz,
		// or if the named shutdown event was not registered.
		_ = stopExistingGateways(os.Getpid())
	}

	deadline := time.Now().Add(takeoverTimeout)
	for time.Now().Before(deadline) {
		ln, retryErr := net.Listen("tcp", addr)
		if retryErr == nil {
			fmt.Fprintf(os.Stderr, "✓ Replaced existing AntiLocal gateway on http://%s\n", addr)
			return ln, nil
		}
		time.Sleep(takeoverPollInterval)
	}

	// One final attempt after falling back to full process stop (in case the
	// PID shutdown event was slow or ignored).
	if signaled {
		_ = stopExistingGateways(os.Getpid())
		if ln, retryErr := net.Listen("tcp", addr); retryErr == nil {
			fmt.Fprintf(os.Stderr, "✓ Replaced existing AntiLocal gateway on http://%s\n", addr)
			return ln, nil
		}
	}

	return nil, fmt.Errorf("existing AntiLocal gateway on %s did not release the port in time: %w", addr, err)
}
