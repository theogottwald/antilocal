package server

import (
	"testing"

	"agy-byom/internal/config"
	"agy-byom/internal/router"
)

func TestContextVariantsGenerateDistinctResolvableURLs(t *testing.T) {
	primary := config.ModelConfig{
		ID: "glm-5.4", Alias: "glm-5.4", Name: "glm-5.4 (1M)", Enabled: true,
		ContextWindow: 1048576, MaxTokens: 131072, DefaultMaxOut: 32768,
		Reasoning: true, Thinking: config.ThinkingConfig{Mode: "anthropic-adaptive", Efforts: []string{"low", "high", "max"}, DefaultLevel: "high"},
	}
	variant := primary
	variant.Alias = "glm-5.4-512k"
	variant.Name = "glm-5.4 (512K)"
	variant.ContextWindow = 524288

	cfg := config.DefaultConfig()
	cfg.Antigravity.UnlockOrchestrator = false
	cfg.Providers = []config.ProviderConfig{{
		ID: "zai", Name: "Z.AI", Enabled: true, API: "openai-compatible", AuthType: "bearer",
		BaseURL: "https://api.z.ai/api/paas/v4", APIKey: config.NewSecret("test-key"),
		Models: []config.ModelConfig{primary, variant},
	}}

	index := router.NewModelIndex(cfg)
	t1, ok1 := index.ResolveExplicit("glm-5.4-512k")
	t2, ok2 := index.ResolveExplicit("glm-5.4")
	if !ok1 || !ok2 {
		t.Fatalf("explicit resolve failed: %v %v", ok1, ok2)
	}
	if t1.Model.ContextWindow != 524288 || t2.Model.ContextWindow != 1048576 {
		t.Fatalf("context windows wrong: 512k=%d 1M=%d", t1.Model.ContextWindow, t2.Model.ContextWindow)
	}

	// Flat (non-grouped) catalog
	plans := planBYOMCatalogModels(cfg, false, nil)
	if len(plans) != 2 {
		t.Fatalf("expected 2 plans, got %d", len(plans))
	}
	u1, safe1 := catalogModelURL(index, cfg, "zai", plans[0].wireID, primary, "")
	u2, safe2 := catalogModelURL(index, cfg, "zai", plans[1].wireID, variant, "")
	if !safe1 || !safe2 {
		t.Fatalf("catalog URL generation failed: %v %v (u1=%q u2=%q)", safe1, safe2, u1, u2)
	}
	if u1 == u2 {
		t.Fatalf("expected distinct modelUrls, both = %q", u1)
	}
	t.Logf("1M modelUrl=%s, 512K modelUrl=%s", u1, u2)
}
