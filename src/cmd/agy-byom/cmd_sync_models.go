package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"agy-byom/internal/antigravity"
	"agy-byom/internal/config"
)

// cmdSyncModels queries every enabled provider for its live model list and
// appends newly released chat models to the vault. Existing models, keys and
// manual edits are preserved.
func cmdSyncModels(args []string) error {
	fs := flag.NewFlagSet("sync-models", flag.ExitOnError)
	cfgPath := fs.String("config", "", "Path to config.json vault")
	dryRun := fs.Bool("dry-run", false, "List what would be added without saving")
	refreshSpecs := fs.Bool("refresh-specs", false, "Also update existing models to curated context/max-output limits and add 512K variants")
	syncFlag := fs.Bool("sync", false, "Apply Antigravity sync after saving")
	jsonOut := fs.Bool("json", false, "Emit JSON output")
	_ = fs.Parse(args)

	store, err := config.NewStore(*cfgPath)
	if err != nil {
		return err
	}
	cfg := store.Get()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	results, next := syncModelsFromProvidersWithOptions(ctx, cfg, newSyncHTTPClient(cfg), *refreshSpecs)
	changed := *refreshSpecs
	for _, res := range results {
		if len(res.Added) > 0 {
			changed = true
		}
	}

	if changed && !*dryRun {
		if err := store.Save(next); err != nil {
			return fmt.Errorf("save synced models: %w", err)
		}
		notifyGatewayReload(store.Get())
	}
	if *syncFlag && changed && !*dryRun {
		if _, err := antigravity.ApplySync(store.Get()); err != nil {
			fmt.Fprintf(os.Stderr, "! Antigravity sync failed: %v\n", err)
		}
	}

	if *jsonOut {
		out := map[string]any{"ok": true, "changed": changed, "dryRun": *dryRun, "providers": results}
		b, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	for _, res := range results {
		if res.Error != "" {
			fmt.Printf("  %-18s ! %s\n", res.Provider, res.Error)
			continue
		}
		if len(res.Added) > 0 {
			fmt.Printf("  %-18s + %d new model(s): %s\n", res.Provider, len(res.Added), joinIDs(res.Added))
			continue
		}
		fmt.Printf("  %-18s = %d model(s), no changes\n", res.Provider, res.Known)
	}
	if !changed {
		fmt.Println("No new models found.")
		return nil
	}
	if *dryRun {
		fmt.Println("Dry run: nothing was saved.")
		return nil
	}
	fmt.Println("Vault updated.")
	return nil
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ", "
		}
		out += id
	}
	return out
}
