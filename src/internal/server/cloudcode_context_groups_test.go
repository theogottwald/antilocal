package server

import (
	"testing"

	"agy-byom/internal/config"
	"agy-byom/internal/router"
)

// groupedTestConfig builds one provider with a 1M model and its 512K companion
// (same upstream ID, distinct aliases), mirroring what EnsureContextVariants
// writes into config.json.
func groupedTestConfig() config.Config {
	cfg := config.DefaultConfig()
	primary := config.ModelConfig{
		ID: "glm-5.4", Alias: "glm-5.4", Name: "glm-5.4", Enabled: true,
		Reasoning: true, ContextWindow: 1048576, MaxTokens: 131072, DefaultMaxOut: 32768,
		Thinking: config.ThinkingConfig{Mode: "anthropic-adaptive", DefaultLevel: "max", Efforts: []string{"low", "high", "max"}},
	}
	companion := primary
	companion.Alias = "glm-5.4-512k"
	companion.ContextWindow = 524288
	cfg.Providers = []config.ProviderConfig{{
		ID: "zai", Name: "Z.AI", Enabled: true, API: "openai-compatible", BaseURL: "https://example.invalid",
		Models: []config.ModelConfig{primary, companion},
	}}
	return cfg
}

// TestContextGroupCollapsesCompanionIntoOneRow verifies the 3-level picker:
// one groupedModels row, a context x effort sub-column, and matching rows.
func TestContextGroupCollapsesCompanionIntoOneRow(t *testing.T) {
	cfg := groupedTestConfig()
	doc := map[string]any{"models": map[string]any{}, "groupedModels": map[string]any{}}
	InjectBYOMModelsIntoCatalog(doc, cfg)

	models := doc["models"].(map[string]any)
	groups := doc["groupedModels"].(map[string]any)

	if len(groups) != 1 {
		t.Fatalf("expected exactly one picker row (group), got %d: %v", len(groups), groups)
	}
	group, ok := groups["byom/glm-5.4"].(map[string]any)
	if !ok {
		t.Fatalf("expected group byom/glm-5.4, got %v", groups)
	}
	levels, _ := group["supportedThinkingLevels"].([]map[string]any)
	if len(levels) != 6 {
		t.Fatalf("expected 6 sub-entries (2 ctx x 3 efforts), got %d: %v", len(levels), group["supportedThinkingLevels"])
	}
	want := []struct{ suffix, display string }{
		{"1m-high", "1M \u00b7 High"}, {"1m-max", "1M \u00b7 Max"},
		{"512k-low", "512K \u00b7 Low"}, {"512k-max", "512K \u00b7 Max"},
	}
	bySuffix := map[string]string{}
	for _, lvl := range levels {
		s, _ := lvl["thinkingSuffix"].(string)
		d, _ := lvl["thinkingDisplayName"].(string)
		bySuffix[s] = d
	}
	for _, w := range want {
		if bySuffix[w.suffix] != w.display {
			t.Fatalf("sub-entry %q display = %q, want %q", w.suffix, bySuffix[w.suffix], w.display)
		}
	}
	if group["defaultThinkingSuffix"] != "1m-max" {
		t.Fatalf("default suffix = %v, want 1m-max", group["defaultThinkingSuffix"])
	}

	// Every context x effort row exists and carries the right context window.
	for _, ctx := range []struct {
		suffix string
		want   int
	}{{"1m", 1048576}, {"512k", 524288}} {
		for _, effort := range []string{"low", "high", "max"} {
			key := "byom/glm-5.4-" + ctx.suffix + "-" + effort
			entry, ok := models[key].(map[string]any)
			if !ok {
				t.Fatalf("missing context x effort row %q; have %v", key, models)
			}
			// maxTokens = ContextWindow + max(MaxTokens, 40000)
			if got, _ := entry["maxTokens"].(int); got != ctx.want+131072 {
				t.Fatalf("%s maxTokens = %v, want %d", key, got, ctx.want+131072)
			}
		}
	}

	// The companion no longer has its own flat picker row.
	if _, exists := models["byom/glm-5.4-512k"]; exists {
		t.Fatalf("companion must not appear as a flat picker row")
	}

	// agentModelSorts lists only context x effort rows (no bare group key).
	sorts, _ := doc["agentModelSorts"].([]any)
	sort0 := sorts[0].(map[string]any)
	groups0 := sort0["groups"].([]any)
	ids := groups0[0].(map[string]any)["modelIds"].([]any)
	if len(ids) != 6 {
		t.Fatalf("expected 6 sorted rows (2 ctx x 3 efforts), got %d: %v", len(ids), ids)
	}
	// Default selection (1M x max) comes first.
	if ids[0] != "byom/glm-5.4-1m-max" {
		t.Fatalf("first sorted row = %v, want byom/glm-5.4-1m-max", ids[0])
	}
}

// TestContextGroupRowsResolveToDistinctContexts verifies each context row's
// modelUrl routes to a target with the right ContextWindow and effort.
func TestContextGroupRowsResolveToDistinctContexts(t *testing.T) {
	cfg := groupedTestConfig()
	doc := map[string]any{"models": map[string]any{}, "groupedModels": map[string]any{}}
	InjectBYOMModelsIntoCatalog(doc, cfg)
	models := doc["models"].(map[string]any)
	index := router.NewModelIndex(cfg)

	for _, ctx := range []struct {
		suffix string
		want   int
	}{{"1m", 1048576}, {"512k", 524288}} {
		for _, effort := range []string{"low", "high", "max"} {
			key := "byom/glm-5.4-" + ctx.suffix + "-" + effort
			entry := models[key].(map[string]any)
			ref := trimCatalogURLPrefix(entry["modelUrl"].(string))
			modelRef, gotEffort := splitModelEffortSuffixWithIndex(index, ref)
			target, ok := index.ResolveExplicit(modelRef)
			if !ok {
				t.Fatalf("%s: modelUrl %q does not resolve", key, ref)
			}
			if gotEffort != effort {
				t.Fatalf("%s: effort = %q, want %q", key, gotEffort, effort)
			}
			if target.Model.ContextWindow != ctx.want {
				t.Fatalf("%s: ContextWindow = %d, want %d", key, target.Model.ContextWindow, ctx.want)
			}
			if target.Model.ID != "glm-5.4" {
				t.Fatalf("%s: upstream ID = %q, want glm-5.4", key, target.Model.ID)
			}
		}
	}
}

func trimCatalogURLPrefix(raw string) string {
	const prefix = "gemini-api://"
	if len(raw) > len(prefix) && raw[:len(prefix)] == prefix {
		return raw[len(prefix):]
	}
	return raw
}

// TestContextGroupHandlesNilMapsForRolePlanning guards against the nil-map panic
// when /v1internal:listExperiments or /v1alpha:fetchConfig calls
// populateBYOMCatalog with modelsMap=nil, groupedMap=nil.
func TestContextGroupHandlesNilMapsForRolePlanning(t *testing.T) {
	cfg := groupedTestConfig()
	expDoc := map[string]any{"flags": []any{}}
	InjectOrchestratorRolesIntoExperiments(expDoc, cfg)
	aiDoc := map[string]any{}
	InjectOrchestratorRolesIntoAICodeConfig(aiDoc, cfg)
}
