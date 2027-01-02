package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"agy-byom/internal/antigravity"
)

const defaultIdleExitWithoutAG = 10 * time.Minute

// Watchdog hooks for deterministic unit tests.
var (
	isAntigravityRunning = defaultIsAntigravityRunning
	idleWatchdogInterval = 30 * time.Second
)

func defaultIsAntigravityRunning() bool {
	procs, err := antigravity.ListWindowsProcesses()
	if err != nil {
		// If process enumeration fails transiently, treat AG as present so we
		// never kill the gateway on a transient OS query error.
		return true
	}
	for _, p := range procs {
		if isAntigravityProcessName(p.Name, p.Exe) {
			return true
		}
	}
	return false
}

func isAntigravityProcessName(name, exe string) bool {
	check := func(raw string) bool {
		n := strings.ToLower(strings.TrimSpace(raw))
		return n == "antigravity.exe" || n == "antigravity ide.exe" || n == "antigravity"
	}
	if check(name) {
		return true
	}
	if exe != "" && check(filepath.Base(exe)) {
		return true
	}
	return false
}

// resolveIdleExitDuration returns the configured idle timeout without
// Antigravity. Defaults to 10 minutes; set ANTILOCAL_IDLE_EXIT_MIN=0 (or AGY_BYOM_IDLE_EXIT_MIN=0) to disable.
func resolveIdleExitDuration() time.Duration {
	raw := strings.TrimSpace(os.Getenv("ANTILOCAL_IDLE_EXIT_MIN"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("AGY_BYOM_IDLE_EXIT_MIN"))
	}
	if raw == "" {
		return defaultIdleExitWithoutAG
	}
	mins, err := strconv.Atoi(raw)
	if err != nil {
		return defaultIdleExitWithoutAG
	}
	if mins <= 0 {
		return 0
	}
	return time.Duration(mins) * time.Minute
}

// startAntigravityIdleWatchdog monitors whether Google Antigravity is running
// and triggers graceful shutdown via stop() once no Antigravity process has
// been seen for idleLimit continuously.
func startAntigravityIdleWatchdog(ctx context.Context, idleLimit time.Duration, stop func()) {
	if idleLimit <= 0 || stop == nil {
		return
	}
	interval := idleWatchdogInterval
	if interval <= 0 || interval > idleLimit/2 {
		interval = idleLimit / 2
		if interval < 10*time.Millisecond {
			interval = 10 * time.Millisecond
		}
	}
	go func() {
		lastSeen := time.Now()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if isAntigravityRunning() {
					lastSeen = time.Now()
					continue
				}
				if time.Since(lastSeen) >= idleLimit {
					fmt.Fprintf(os.Stderr, "→ No Antigravity process detected for %s — shutting down AntiLocal cleanly.\n", idleLimit.Round(time.Second))
					stop()
					return
				}
			}
		}
	}()
}
