package config

import "testing"

func TestEnsureContextVariantsAdds512KFor1MModels(t *testing.T) {
	models := []ModelConfig{
		{ID: "glm-5.4", Alias: "glm-5.4", Name: "glm-5.4", Enabled: true, ContextWindow: 1048576, MaxTokens: 131072, Reasoning: true},
		{ID: "agnes-3.0-flash", Alias: "agnes-3.0-flash", Name: "agnes-3.0-flash", Enabled: true, ContextWindow: 524288, MaxTokens: 65536},
		{ID: "IFM/K2-Horizon-375B-A23B", Alias: "ifm-k2-horizon-375b-a23b", Name: "IFM/K2-Horizon-375B-A23B", Enabled: true, ContextWindow: 200000, MaxTokens: 32768},
		{ID: "hidden-1m", Alias: "hidden-1m", Enabled: true, Hidden: true, ContextWindow: 1048576, MaxTokens: 65536},
	}
	used := map[string]bool{"glm-5.4": true, "agnes-3.0-flash": true, "ifm-k2-horizon-375b-a23b": true}
	out, added := EnsureContextVariants(models, used)

	// Only glm-5.4 is 1M and visible, so exactly one 512K variant is added.
	if len(added) != 1 || len(out) != 5 {
		t.Fatalf("added=%v len(out)=%d, want 1 variant (5 total)", added, len(out))
	}
	if out[0].Name != "glm-5.4 (1M)" || out[0].ContextWindow != 1048576 {
		t.Errorf("1M primary label/ctx wrong: %+v", out[0])
	}
	if out[1].ContextWindow != 524288 {
		t.Errorf("agnes-3.0-flash 512K ctx should stay 524288: %d", out[1].ContextWindow)
	}
	if out[2].ContextWindow < MinimumContextWindow {
		t.Errorf("K2 ctx %d is below 256K minimum", out[2].ContextWindow)
	}

	var variant ModelConfig
	found := false
	for _, m := range out {
		if m.Alias == "glm-5.4-512k" {
			variant = m
			found = true
			break
		}
	}
	if !found {
		t.Fatal("glm-5.4-512k variant not found")
	}
	if variant.ID != "glm-5.4" || variant.ContextWindow != 524288 || variant.Name != "glm-5.4 (512K)" {
		t.Errorf("variant fields wrong: %+v", variant)
	}
	if variant.MaxTokens != 131072 {
		t.Errorf("variant MaxTokens changed: %d", variant.MaxTokens)
	}

	// Running again must be idempotent.
	out2, added2 := EnsureContextVariants(out, used)
	if len(added2) != 0 || len(out2) != len(out) {
		t.Fatalf("EnsureContextVariants not idempotent: added2=%v", added2)
	}
}

func TestMinimumContextWindowIs256K(t *testing.T) {
	if MinimumContextWindow != 262144 {
		t.Fatalf("MinimumContextWindow = %d, want 262144", MinimumContextWindow)
	}
}
