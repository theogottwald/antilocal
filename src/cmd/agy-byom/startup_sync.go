package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"agy-byom/internal/config"
)

// runStartupModelSync refreshes the vault's model catalogue in the
// background shortly after the gateway starts. It is append-only and
// best-effort: a provider that is offline or slow never blocks startup.
func runStartupModelSync(store *config.Store) {
	if os.Getenv("ANTILOCAL_NO_MODEL_SYNC") != "" || os.Getenv("AGY_BYOM_NO_MODEL_SYNC") != "" {
		return
	}
	go func() {
		// Give the listener a moment so the gateway is reachable first.
		time.Sleep(2 * time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cfg := store.Get()
		results, next := syncModelsFromProviders(ctx, cfg, newSyncHTTPClient(cfg))
		changed := false
		for _, res := range results {
			if len(res.Added) > 0 {
				changed = true
				fmt.Fprintf(os.Stderr, "! model sync: %s +%s\n", res.Provider, joinIDs(res.Added))
			}
		}
		if !changed {
			return
		}
		if err := store.Save(next); err != nil {
			fmt.Fprintf(os.Stderr, "! model sync: save failed: %v\n", err)
			return
		}
		notifyGatewayReload(store.Get())
	}()
}
