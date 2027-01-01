package config

import (
	"strings"
)

// ModelSpec describes the documented capabilities of one upstream model.
// Provider catalogues change often (MiniMax M2.5 -> M3.1 -> M4, GLM 5.3 ->
// 5.4, Kimi K2 -> K3), so the gateway keeps a curated table and enriches it
// with whatever the provider actually lists at runtime.
type ModelSpec struct {
	ContextWindow int      `json:"contextWindow"`
	MaxTokens     int      `json:"maxTokens"`
	Reasoning     bool     `json:"reasoning"`
	Efforts       []string `json:"efforts,omitempty"`
	DefaultEffort string   `json:"defaultEffort,omitempty"`
	ThinkingMode  string   `json:"thinkingMode,omitempty"`
	Inputs        []string `json:"inputs,omitempty"`
	// Retired marks a superseded generation. Retired models stay routable
	// (fallbackOrder, tierMap, subagentRoutes, explicit refs) but are hidden
	// from the Antigravity picker so the model list stays current.
	Retired bool `json:"retired,omitempty"`
}

// specRule maps a provider family + model-id prefix to its documented spec.
// The first matching rule wins, so more specific prefixes come first.
type specRule struct {
	provider string // lowercase provider family
	prefix   string // lowercase model id prefix
	exact    string // lowercase exact model id
	spec     ModelSpec
}

func rule(provider, prefix string, spec ModelSpec) specRule {
	return specRule{provider: provider, prefix: prefix, spec: spec}
}

func exactRule(provider, id string, spec ModelSpec) specRule {
	return specRule{provider: provider, exact: id, spec: spec}
}

// Effort sets are provider-specific and were verified live against each API.
// They are NOT interchangeable: MiniMax rejects "ultra" (HTTP 400), Kimi K3
// accepts only low/high/max, and IFM K2 rejects xhigh/max (HTTP 422).
var (
	// effortsFull is the widest set: low, medium, high, xhigh, max.
	effortsFull = []string{"low", "medium", "high", "xhigh", "max"}
	// effortsWide adds "ultra" (Z.AI GLM and Agnes AI accept it).
	effortsWide = []string{"low", "medium", "high", "xhigh", "max", "ultra"}
	// effortsKimi is the Kimi K3 set: low, high, max.
	effortsKimi = []string{"low", "high", "max"}
	// effortsKimiWide is the Kimi K3.2 / K2.7 / K2.6 set.
	effortsKimiWide = []string{"low", "medium", "high", "xhigh", "max"}
	// effortsIFM is the IFM K2 set: low, medium, high (xhigh/max return 422).
	effortsIFM = []string{"low", "medium", "high"}
)

// retiredZAI, retiredMiniMax, retiredAgnes and retiredK2 describe superseded
// generations. They are matched before the current-generation rules so that a
// broad prefix (e.g. "glm-4") cannot be shadowed by a narrower one.
var (
	retiredZAI = ModelSpec{
		ContextWindow: 128000, MaxTokens: 32768, Reasoning: false,
		ThinkingMode: "off", Inputs: []string{"text"}, Retired: true,
	}
	retiredMiniMax = ModelSpec{
		ContextWindow: 200000, MaxTokens: 32768, Reasoning: true,
		Efforts: effortsFull, DefaultEffort: "high",
		ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}, Retired: true,
	}
	retiredAgnes = ModelSpec{
		ContextWindow: 200000, MaxTokens: 32768, Reasoning: false,
		ThinkingMode: "off", Inputs: []string{"text"}, Retired: true,
	}
	retiredK2 = ModelSpec{
		ContextWindow: 128000, MaxTokens: 16384, Reasoning: false,
		ThinkingMode: "off", Inputs: []string{"text"}, Retired: true,
	}
)

// modelSpecs is the curated capability table. It intentionally covers only
// families we ship presets for; anything else falls back to the provider's
// own metadata and finally to conservative defaults.
//
// Ordering matters: the first matching rule wins, so retired (narrower)
// rules are listed before the current-generation fallbacks.
var modelSpecs = []specRule{
	// --- Retired Z.AI / BigModel GLM generations ---
	// These stay routable but hidden so the picker shows only current models.
	rule("zai", "glm-5.3-flashx", retiredZAI), // glm-5.3-flashx, glm-5.3-flashx-legal
	exactRule("zai", "glm-5v-turbo", retiredZAI),
	exactRule("zai", "glm-5-turbo", retiredZAI),
	rule("zai", "glm-5.2", retiredZAI),
	rule("zai", "glm-5.1", retiredZAI),
	exactRule("zai", "glm-5", retiredZAI),
	rule("zai", "glm-4", retiredZAI), // glm-4.5, 4.6, 4.7, 4-32b and variants

	// --- Retired MiniMax generations ---
	// MiniMax rejects "ultra" (HTTP 400) but accepts low/medium/high/xhigh/max.
	exactRule("minimax", "minimax-m3", retiredMiniMax),
	rule("minimax", "minimax-m2", retiredMiniMax), // M2, M2.1, M2.5, M2.7 + highspeed

	// --- Retired Agnes AI generations ---
	// Verified live: agnes-2.5-pro accepts only low/medium (high -> 400,
	// xhigh/max -> 422) and agnes-2.5-pro-theta accepts low/medium/xhigh.
	// Both are superseded by the 3.x generation: routable but hidden.
	rule("agnes", "agnes-2.5-pro-theta", ModelSpec{
		ContextWindow: 200000, MaxTokens: 32768, Reasoning: true,
		Efforts: []string{"low", "medium", "xhigh"}, DefaultEffort: "medium",
		ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}, Retired: true,
	}),
	rule("agnes", "agnes-2.5", ModelSpec{
		ContextWindow: 200000, MaxTokens: 32768, Reasoning: true,
		Efforts: []string{"low", "medium"}, DefaultEffort: "medium",
		ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}, Retired: true,
	}),
	// agnes-sys1-1.0 rejects every reasoning effort (HTTP 400) and only
	// serves the "systemone" endpoint type - it is not a chat model.
	rule("agnes", "agnes-sys1-1.0", ModelSpec{
		ContextWindow: 200000, MaxTokens: 32768, Reasoning: false,
		ThinkingMode: "off", Inputs: []string{"text"}, Retired: true,
	}),

	// --- Retired IFM / K2 generations ---
	// IFM/Jais-3-32B accepts only low and high (medium -> 400, xhigh/max -> 422).
	rule("k2", "ifm/jais", ModelSpec{
		ContextWindow: 131072, MaxTokens: 32768, Reasoning: false,
		ThinkingMode: "off", Inputs: []string{"text"}, Retired: true,
	}),

	// --- Z.AI / BigModel GLM (current) ---
	// Verified live: GLM accepts low/medium/high/xhigh/max/ultra; max_tokens
	// cap verified at 131072 (131073 -> HTTP 400 code 1210).
	exactRule("zai", "glm-5.4", ModelSpec{ContextWindow: 1048576, MaxTokens: 131072, Reasoning: true, Efforts: effortsWide, DefaultEffort: "max", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image", "video"}}),
	rule("zai", "glm-5.3", ModelSpec{ContextWindow: 1048576, MaxTokens: 131072, Reasoning: true, Efforts: effortsWide, DefaultEffort: "max", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image", "video"}}),
	rule("zai", "glm-5", ModelSpec{ContextWindow: 262144, MaxTokens: 131072, Reasoning: true, Efforts: effortsWide, DefaultEffort: "max", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image"}}),
	rule("zai", "glm-", ModelSpec{ContextWindow: 262144, MaxTokens: 32768, Reasoning: false, ThinkingMode: "off", Inputs: []string{"text"}}),

	// --- MiniMax (OpenAI-compatible) ---
	// Verified live via MiniMax 400 validation messages:
	//   MiniMax-M4         max tokens <= 262144 (524288 rejected)
	//   MiniMax-M3.1-Flash max tokens <= 524288 (1048576 rejected)
	//   DeepSeek-Flash     max tokens <= 393216 (524288 rejected)
	// MiniMax rejects "ultra" (HTTP 400).
	exactRule("minimax", "minimax-m4", ModelSpec{ContextWindow: 1000000, MaxTokens: 262144, Reasoning: true, Efforts: effortsFull, DefaultEffort: "max", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image", "video"}}),
	rule("minimax", "minimax-m3.1-flash", ModelSpec{ContextWindow: 1000000, MaxTokens: 524288, Reasoning: true, Efforts: effortsFull, DefaultEffort: "max", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image", "video"}}),
	rule("minimax", "minimax-m3", ModelSpec{ContextWindow: 1000000, MaxTokens: 131072, Reasoning: true, Efforts: effortsFull, DefaultEffort: "max", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image", "video"}}),
	rule("minimax", "deepseek-flash", ModelSpec{ContextWindow: 1000000, MaxTokens: 393216, Reasoning: true, Efforts: effortsFull, DefaultEffort: "max", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image"}}),
	rule("minimax", "minimax-m", ModelSpec{ContextWindow: 262144, MaxTokens: 32768, Reasoning: true, ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}}),

	// --- Moonshot / Kimi ---
	// Kimi Code (api.kimi.ai/coding/v1) exposes bare IDs (k3.2-flash, k3.1-pro,
	// k3, k3-256k) alongside kimi-for-coding; Moonshot API uses kimi-k3* IDs.
	// Verified live: valid_efforts are ["low", "high", "max"], default "high",
	// 1M context (262144 for k3-256k). Kimi docs: max output up to 131072.
	exactRule("kimi", "kimi-for-coding-highspeed", ModelSpec{ContextWindow: 262144, MaxTokens: 65536, Reasoning: true, Efforts: effortsKimi, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image", "video"}, Retired: true}),
	rule("kimi", "k3.2", ModelSpec{ContextWindow: 1048576, MaxTokens: 131072, Reasoning: true, Efforts: effortsKimi, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image", "video"}}),
	rule("kimi", "k3.1", ModelSpec{ContextWindow: 1048576, MaxTokens: 131072, Reasoning: true, Efforts: effortsKimi, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image", "video"}}),
	exactRule("kimi", "k3-256k", ModelSpec{ContextWindow: 262144, MaxTokens: 131072, Reasoning: true, Efforts: effortsKimi, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image"}}),
	rule("kimi", "k3", ModelSpec{ContextWindow: 1048576, MaxTokens: 131072, Reasoning: true, Efforts: effortsKimi, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image", "video"}}),
	rule("kimi", "kimi-k3.2", ModelSpec{ContextWindow: 1048576, MaxTokens: 131072, Reasoning: true, Efforts: effortsKimi, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image", "video"}}),
	rule("kimi", "kimi-k3.1", ModelSpec{ContextWindow: 1048576, MaxTokens: 131072, Reasoning: true, Efforts: effortsKimi, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image", "video"}}),
	rule("kimi", "kimi-k3", ModelSpec{ContextWindow: 1048576, MaxTokens: 131072, Reasoning: true, Efforts: effortsKimi, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image", "video"}}),
	rule("kimi", "kimi-k2.7", ModelSpec{ContextWindow: 262144, MaxTokens: 131072, Reasoning: true, Efforts: effortsKimiWide, DefaultEffort: "max", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}}),
	rule("kimi", "kimi-k2.6", ModelSpec{ContextWindow: 262144, MaxTokens: 131072, Reasoning: true, Efforts: effortsKimiWide, DefaultEffort: "max", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}}),
	rule("kimi", "kimi-k2.5", ModelSpec{ContextWindow: 262144, MaxTokens: 32768, Reasoning: true, Efforts: effortsKimi, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}}),
	rule("kimi", "kimi-for-coding", ModelSpec{ContextWindow: 1048576, MaxTokens: 131072, Reasoning: true, Efforts: effortsKimi, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text", "image", "video"}}),
	rule("kimi", "kimi-", ModelSpec{ContextWindow: 262144, MaxTokens: 65536, Reasoning: true, Efforts: effortsKimi, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}}),

	// --- DeepSeek ---
	rule("deepseek", "deepseek-reasoner", ModelSpec{ContextWindow: 1000000, MaxTokens: 393216, Reasoning: true, Efforts: effortsKimi, DefaultEffort: "max", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}}),
	rule("deepseek", "deepseek-chat", ModelSpec{ContextWindow: 1000000, MaxTokens: 131072, Reasoning: true, Efforts: effortsKimi, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}}),

	// --- Agnes AI ---
	// Verified live against apihub.agnes-ai.com:
	//   agnes-3.1-pro   1M context, max_tokens <= 65536 (131072 -> 400)
	//   agnes-3.0-pro   1M context, max_tokens = 131072 (200 OK)
	//   agnes-3.0-flash 512K context, max_tokens <= 65536 (131072 -> 400),
	//                   efforts low/medium/high/xhigh/max (ultra -> 400)
	exactRule("agnes", "agnes-3.1-pro", ModelSpec{ContextWindow: 1048576, MaxTokens: 65536, Reasoning: true, Efforts: effortsWide, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}}),
	exactRule("agnes", "agnes-3.0-pro", ModelSpec{ContextWindow: 1048576, MaxTokens: 131072, Reasoning: true, Efforts: effortsWide, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}}),
	exactRule("agnes", "agnes-3.0-flash", ModelSpec{ContextWindow: 524288, MaxTokens: 65536, Reasoning: true, Efforts: effortsFull, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}}),
	rule("agnes", "agnes-3.1-flash", ModelSpec{ContextWindow: 1048576, MaxTokens: 65536, Reasoning: true, Efforts: effortsFull, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}}),
	rule("agnes", "agnes-3", ModelSpec{ContextWindow: 524288, MaxTokens: 65536, Reasoning: true, Efforts: effortsFull, DefaultEffort: "high", ThinkingMode: "anthropic-adaptive", Inputs: []string{"text"}}),
	rule("agnes", "agnes-", ModelSpec{ContextWindow: 262144, MaxTokens: 65536, Reasoning: false, ThinkingMode: "off", Inputs: []string{"text"}}),

	// --- IFM / K2 ---
	// Verified live: K2-Horizon context_length=524288 (from /models), rejects
	// xhigh/max reasoning effort (HTTP 422), accepts max_tokens >= 131072.
	rule("k2", "ifm/k2-horizon", ModelSpec{ContextWindow: 524288, MaxTokens: 131072, Reasoning: false, ThinkingMode: "off", Inputs: []string{"text"}}),
	rule("k2", "ifm/", ModelSpec{ContextWindow: 262144, MaxTokens: 32768, Reasoning: false, ThinkingMode: "off", Inputs: []string{"text"}}),
}

// providerFamily maps a configured provider to the family key used by the
// curated table. It looks at the provider id first and falls back to the
// base URL so renamed providers still resolve.
func providerFamily(p ProviderConfig) string {
	id := strings.ToLower(strings.TrimSpace(p.ID))
	url := strings.ToLower(p.BaseURL)
	switch {
	case strings.Contains(id, "zai") || strings.Contains(id, "glm") || strings.Contains(url, "api.z.ai") || strings.Contains(url, "bigmodel.cn"):
		return "zai"
	case strings.Contains(id, "minimax") || strings.Contains(url, "minimax"):
		return "minimax"
	case strings.Contains(id, "kimi") || strings.Contains(id, "moonshot") || strings.Contains(url, "moonshot") || strings.Contains(url, "api.kimi."):
		return "kimi"
	case strings.Contains(id, "deepseek") || strings.Contains(url, "deepseek"):
		return "deepseek"
	case strings.Contains(id, "agnes") || strings.Contains(url, "agnes-ai"):
		return "agnes"
	case strings.Contains(id, "k2") || strings.Contains(url, "api.ifm.ai"):
		return "k2"
	default:
		return id
	}
}

// SpecFor returns the curated spec for a model id, if one is known.
func SpecFor(p ProviderConfig, modelID string) (ModelSpec, bool) {
	family := providerFamily(p)
	id := strings.ToLower(strings.TrimSpace(modelID))
	if id == "" {
		return ModelSpec{}, false
	}
	for _, r := range modelSpecs {
		if r.provider != family {
			continue
		}
		if r.exact != "" {
			if id == r.exact {
				return r.spec, true
			}
			continue
		}
		if r.prefix != "" && strings.HasPrefix(id, r.prefix) {
			return r.spec, true
		}
	}
	return ModelSpec{}, false
}

// ModelFromSpec builds a ModelConfig from a curated spec.
func ModelFromSpec(id string, spec ModelSpec) ModelConfig {
	inputs := spec.Inputs
	if len(inputs) == 0 {
		inputs = []string{"text"}
	}
	mc := ModelConfig{
		ID:            id,
		Alias:         SanitizeModelAlias(id),
		Name:          id,
		Enabled:       true,
		Hidden:        spec.Retired,
		Inputs:        inputs,
		Reasoning:     spec.Reasoning,
		ContextWindow: spec.ContextWindow,
		MaxTokens:     spec.MaxTokens,
		DefaultMaxOut: min(32768, spec.MaxTokens),
		SupportsTools: true,
	}
	if spec.Reasoning {
		mode := spec.ThinkingMode
		if mode == "" {
			mode = "anthropic-adaptive"
		}
		efforts := spec.Efforts
		if len(efforts) == 0 {
			efforts = []string{"low", "medium", "high"}
		}
		defaultLevel := spec.DefaultEffort
		if defaultLevel == "" {
			defaultLevel = "high"
		}
		mc.Thinking = ThinkingConfig{Mode: mode, Efforts: efforts, DefaultLevel: defaultLevel}
	} else {
		mc.Thinking = ThinkingConfig{Mode: "off"}
	}
	return mc
}
