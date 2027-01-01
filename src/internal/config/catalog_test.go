package config

import "testing"

// TestIsChatModelIDFiltersNonChatModels makes sure provider catalogues that
// mix chat models with embedding, speech, image and video models only let
// the chat models through.
func TestIsChatModelIDFiltersNonChatModels(t *testing.T) {
	blocked := []string{
		"IFM/Jais-ASR",
		"ifm/jais-asr",
		"text-embedding-3-large",
		"bge-reranker-v2",
		"whisper-1",
		"tts-1-hd",
		"agnes-video-2.5-flash",
		"agnes-video-3.0-preview",
		"agnes-image-2.1-flash",
		"agnes-image-2.5-flash",
		"dall-e-3",
		"imagen-4",
		"veo-3",
		"text-moderation-latest",
		"stable-diffusion-xl",
		"sora-2",
	}
	for _, id := range blocked {
		if IsChatModelID(id) {
			t.Errorf("IsChatModelID(%q) = true, want false", id)
		}
	}

	allowed := []string{
		"glm-5.4",
		"glm-5.3-flash",
		"MiniMax-M4",
		"MiniMax-M3.1-Flash",
		"DeepSeek-Flash",
		"agnes-3.1-pro",
		"agnes-3.0-flash",
		"IFM/K2-Horizon-375B-A23B",
		"IFM/Jais-3-32B",
		"kimi-for-coding",
		"kimi-k3.2-flash",
	}
	for _, id := range allowed {
		if !IsChatModelID(id) {
			t.Errorf("IsChatModelID(%q) = false, want true", id)
		}
	}
}

// TestEndpointAdvertisesChat covers the provider endpoint metadata: a model
// that only serves an audio route is not a chat model.
func TestEndpointAdvertisesChat(t *testing.T) {
	if EndpointAdvertisesChat([]string{"/v1/audio/transcriptions"}) {
		t.Error("audio-only endpoint must not count as chat")
	}
	if EndpointAdvertisesChat([]string{"/v1/chat/completions"}) != true {
		t.Error("chat completions endpoint must count as chat")
	}
	if EndpointAdvertisesChat([]string{"/v1/responses"}) != true {
		t.Error("responses endpoint must count as chat")
	}
	if EndpointAdvertisesChat([]string{"openai"}) != true {
		t.Error("generic openai endpoint type must count as chat")
	}
	if EndpointAdvertisesChat(nil) {
		t.Error("no endpoints must not count as chat")
	}
}

// TestMergeDiscoveredModelsIsAppendOnly verifies that the merge never
// removes or rewrites an existing model entry.
func TestMergeDiscoveredModelsIsAppendOnly(t *testing.T) {
	prov := ProviderConfig{ID: "zai", BaseURL: "https://api.z.ai/api/paas/v4"}
	existing := []ModelConfig{{
		ID: "glm-5.3", Alias: "glm-5.3", Name: "My Custom GLM", Enabled: true,
		ContextWindow: 111, MaxTokens: 222,
	}}
	discovered := []DiscoveredModel{
		{ID: "glm-5.3", Name: "GLM 5.3"},
		{ID: "glm-5.4", Name: "GLM 5.4"},
	}
	out, added := MergeDiscoveredModels(prov, existing, discovered, map[string]bool{"glm-5.3": true})
	if len(out) != 2 {
		t.Fatalf("expected 2 models, got %d", len(out))
	}
	if out[0].Name != "My Custom GLM" || out[0].ContextWindow != 111 || out[0].MaxTokens != 222 {
		t.Fatalf("existing model was modified: %+v", out[0])
	}
	if len(added) != 1 || added[0] != "glm-5.4" {
		t.Fatalf("added = %v, want [glm-5.4]", added)
	}
	if out[1].ContextWindow != 1048576 || out[1].MaxTokens != 131072 {
		t.Fatalf("curated spec not applied to glm-5.4: %+v", out[1])
	}
	if out[1].Thinking.Mode != "anthropic-adaptive" || out[1].Thinking.DefaultLevel != "max" {
		t.Fatalf("thinking config wrong for glm-5.4: %+v", out[1].Thinking)
	}
}

// TestMergeDiscoveredModelsDeduplicatesAliases guards the vault-wide alias
// uniqueness rule: ValidateConfig rejects duplicate aliases globally, so a
// merge must never introduce one.
func TestMergeDiscoveredModelsDeduplicatesAliases(t *testing.T) {
	prov := ProviderConfig{ID: "zai", BaseURL: "https://api.z.ai/api/paas/v4"}
	used := map[string]bool{"glm-5.4": true}
	discovered := []DiscoveredModel{{ID: "glm-5.4", Name: "GLM 5.4"}}
	out, added := MergeDiscoveredModels(prov, nil, discovered, used)
	if len(added) != 1 {
		t.Fatalf("expected the model to be added, added=%v", added)
	}
	if out[0].Alias == "glm-5.4" {
		t.Fatal("duplicate alias was not disambiguated")
	}
	if out[0].Alias != "glm-5.4-2" {
		t.Fatalf("alias = %q, want glm-5.4-2", out[0].Alias)
	}
}

// TestRetiredModelsAreHidden checks that superseded generations stay
// routable but are hidden from the picker.
func TestRetiredModelsAreHidden(t *testing.T) {
	cases := []struct {
		provider string
		model    string
	}{
		{"zai", "glm-4.7"},
		{"zai", "glm-5.2"},
		{"minimax-openai", "MiniMax-M2.5"},
		{"minimax-openai", "MiniMax-M3"},
		{"agnes-ai", "agnes-2.5-pro"},
		{"k2", "IFM/Jais-3-32B"},
	}
	for _, tc := range cases {
		prov := ProviderConfig{ID: tc.provider, BaseURL: "https://example.com/v1"}
		spec, ok := SpecFor(prov, tc.model)
		if !ok {
			t.Fatalf("no spec for %s/%s", tc.provider, tc.model)
		}
		if !spec.Retired {
			t.Errorf("%s/%s should be marked retired", tc.provider, tc.model)
		}
		mc := ModelFromSpec(tc.model, spec)
		if !mc.Hidden {
			t.Errorf("%s/%s should be hidden from the picker", tc.provider, tc.model)
		}
		if !mc.Enabled {
			t.Errorf("%s/%s must stay enabled (routable)", tc.provider, tc.model)
		}
	}

	current := []struct {
		provider string
		model    string
	}{
		{"zai", "glm-5.4"},
		{"zai", "glm-5.3"},
		{"minimax-openai", "MiniMax-M4"},
		{"minimax-openai", "MiniMax-M3.1-Flash"},
		{"agnes-ai", "agnes-3.1-pro"},
		{"k2", "IFM/K2-Horizon-375B-A23B"},
	}
	for _, tc := range current {
		prov := ProviderConfig{ID: tc.provider, BaseURL: "https://example.com/v1"}
		spec, ok := SpecFor(prov, tc.model)
		if !ok {
			t.Fatalf("no spec for %s/%s", tc.provider, tc.model)
		}
		if spec.Retired {
			t.Errorf("%s/%s must not be marked retired", tc.provider, tc.model)
		}
		if ModelFromSpec(tc.model, spec).Hidden {
			t.Errorf("%s/%s must stay visible in the picker", tc.provider, tc.model)
		}
	}
}

// TestEffortSetsMatchLiveAPI pins the verified reasoning-effort sets. These
// were probed live: MiniMax rejects "ultra", Kimi K3 takes low/high/max only,
// and IFM K2 rejects xhigh and max.
func TestEffortSetsMatchLiveAPI(t *testing.T) {
	cases := []struct {
		provider string
		model    string
		efforts  []string
	}{
		{"zai", "glm-5.4", []string{"low", "medium", "high", "xhigh", "max", "ultra"}},
		{"minimax-openai", "MiniMax-M4", []string{"low", "medium", "high", "xhigh", "max"}},
		{"minimax-openai", "MiniMax-M3.1-Flash", []string{"low", "medium", "high", "xhigh", "max"}},
		{"agnes-ai", "agnes-3.1-pro", []string{"low", "medium", "high", "xhigh", "max", "ultra"}},
		{"kimi", "kimi-for-coding", []string{"low", "high", "max"}},
		{"kimi-coding", "k3.2-flash", []string{"low", "high", "max"}},
		{"kimi-coding", "k3.1-pro", []string{"low", "high", "max"}},
		{"kimi-coding", "k3", []string{"low", "high", "max"}},
		{"kimi-coding", "k3-256k", []string{"low", "high", "max"}},
	}
	for _, tc := range cases {
		prov := ProviderConfig{ID: tc.provider, BaseURL: "https://example.com/v1"}
		spec, ok := SpecFor(prov, tc.model)
		if !ok {
			t.Fatalf("no spec for %s/%s", tc.provider, tc.model)
		}
		if len(spec.Efforts) != len(tc.efforts) {
			t.Fatalf("%s/%s efforts = %v, want %v", tc.provider, tc.model, spec.Efforts, tc.efforts)
		}
		for i := range tc.efforts {
			if spec.Efforts[i] != tc.efforts[i] {
				t.Fatalf("%s/%s efforts = %v, want %v", tc.provider, tc.model, spec.Efforts, tc.efforts)
			}
		}
	}
}

// TestIFMK2EffortsRejectUnsupported pins the IFM K2 effort set: xhigh and max
// come back as HTTP 422 from the live API.
func TestIFMK2EffortsRejectUnsupported(t *testing.T) {
	prov := ProviderConfig{ID: "k2", BaseURL: "https://api.ifm.ai/v1"}
	spec, ok := SpecFor(prov, "IFM/K2-Horizon-375B-A23B")
	if !ok {
		t.Fatal("no spec for IFM/K2-Horizon-375B-A23B")
	}
	for _, effort := range spec.Efforts {
		if effort == "xhigh" || effort == "max" || effort == "ultra" {
			t.Fatalf("K2-Horizon rejects %q (HTTP 422), efforts=%v", effort, spec.Efforts)
		}
	}
	if spec.Reasoning {
		t.Fatal("K2-Horizon does not emit reasoning_content; it must not be marked reasoning")
	}
}
