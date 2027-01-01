package config

import (
	"strings"
)

// DiscoveredModel is one model a provider reported on its /models endpoint.
type DiscoveredModel struct {
	ID            string
	Name          string
	ContextWindow int
	MaxTokens     int
	Reasoning     bool
	HasReasoning  bool
	Inputs        []string
	// Retired marks a superseded generation: it stays routable but is hidden
	// from the Antigravity picker so the model list stays current.
	Retired bool
}

// MergeDiscoveredModels appends newly discovered chat models to a provider.
//
// It never removes models the user configured, never overwrites an existing
// entry's manual edits, and only adds models that are not present yet.
//
// usedAliases holds every alias already used anywhere in the vault. ValidateConfig
// rejects duplicate aliases globally, so the merge guarantees the aliases it
// returns are unique - a collision would otherwise make the whole vault
// unsaveable.
//
// It returns the updated model list and the ids that were added.
func MergeDiscoveredModels(p ProviderConfig, existing []ModelConfig, discovered []DiscoveredModel, usedAliases map[string]bool) ([]ModelConfig, []string) {
	known := make(map[string]bool, len(existing))
	for _, m := range existing {
		known[strings.ToLower(strings.TrimSpace(m.ID))] = true
	}
	out := existing
	var added []string
	for _, d := range discovered {
		id := strings.TrimSpace(d.ID)
		if id == "" {
			continue
		}
		key := strings.ToLower(id)
		if known[key] {
			continue
		}
		known[key] = true

		var mc ModelConfig
		if spec, ok := SpecFor(p, id); ok {
			// Retired generations are not added: the provider still lists them
			// but they are superseded, and adding them would only clutter the
			// picker. A retired model the user already has stays untouched.
			if spec.Retired {
				continue
			}
			mc = ModelFromSpec(id, spec)
		} else {
			ctx := d.ContextWindow
			if ctx <= 0 {
				ctx = MinimumContextWindow
			}
			maxOut := d.MaxTokens
			if maxOut <= 0 {
				maxOut = 32768
			}
			inputs := d.Inputs
			if len(inputs) == 0 {
				inputs = []string{"text"}
			}
			reasoning := d.HasReasoning && d.Reasoning
			mc = ModelConfig{
				ID: id, Name: d.Name, Enabled: true, Hidden: d.Retired,
				Inputs: inputs, Reasoning: reasoning,
				ContextWindow: ctx, MaxTokens: maxOut, DefaultMaxOut: min(32768, maxOut),
				SupportsTools: true,
			}
			if d.Name != "" {
				mc.Name = d.Name
			}
			if reasoning {
				mc.Thinking = ThinkingConfig{Mode: "anthropic-adaptive", Efforts: []string{"low", "medium", "high"}, DefaultLevel: "high"}
			} else {
				mc.Thinking = ThinkingConfig{Mode: "off"}
			}
		}
		mc.Alias = uniqueModelAlias(mc.Alias, id, usedAliases)
		out = append(out, mc)
		added = append(added, id)
	}
	return out, added
}

// uniqueModelAlias returns an alias that is not already used in the vault.
// The first choice is the sanitized id; on collision a numeric suffix is
// appended so the alias stays readable and still a single path segment.
func uniqueModelAlias(alias, id string, used map[string]bool) string {
	base := strings.TrimSpace(alias)
	if base == "" {
		base = SanitizeModelAlias(id)
	}
	if base == "" {
		base = "model"
	}
	if !used[base] {
		used[base] = true
		return base
	}
	for i := 2; i < 1000; i++ {
		candidate := base + "-" + itoa(i)
		if !used[candidate] {
			used[candidate] = true
			return candidate
		}
	}
	return base
}

// itoa is a tiny integer formatter used for alias suffixes.
func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [8]byte
	pos := len(buf)
	for v > 0 {
		pos--
		buf[pos] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[pos:])
}

// nonChatTokens are id fragments that mark a model as something other than a
// chat-completion model. Providers publish embeddings, rerankers, speech and
// image models on the same /models endpoint, and those must never reach the
// Antigravity picker.
//
// Matching is token-based: the id is split on separators, so "image" blocks
// "agnes-image-2.5-flash" and "text-embedding-3" without accidentally
// blocking unrelated ids that merely contain the letters.
var nonChatTokens = []string{
	"embed", "embedding", "embeddings", "rerank", "reranker",
	"whisper", "tts", "stt", "asr", "speech", "audio", "voice",
	"image", "images", "video", "dall", "imagen", "veo", "sora",
	"midjourney", "diffusion", "generation", "moderation", "safety", "ocr",
}

// nonChatSuffixes are id endings that mark a non-chat model even when the id
// carries no distinguishing token (e.g. "IFM/Jais-ASR").
var nonChatSuffixes = []string{"-asr", "-tts", "-stt", "-ocr", "-embedding"}

// chatModelDenylist is an explicit list of provider model ids that are known
// not to be chat models even though their id looks harmless. Keys are matched
// case-insensitively against the full model id.
var chatModelDenylist = map[string]bool{
	"ifm/jais-asr": true,
}

// IsChatModelID reports whether a discovered model id looks like a chat
// completion model (providers also list embedding, image, and audio models).
func IsChatModelID(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(id))
	if lower == "" {
		return false
	}
	if chatModelDenylist[lower] {
		return false
	}
	for _, suffix := range nonChatSuffixes {
		if strings.HasSuffix(lower, suffix) {
			return false
		}
	}
	for _, token := range strings.FieldsFunc(lower, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		for _, blocked := range nonChatTokens {
			if token == blocked {
				return false
			}
		}
	}
	return true
}

// EndpointAdvertisesChat reports whether an advertised endpoint list contains
// a chat-completion route. Providers expose this inconsistently: Z.AI and
// MiniMax list nothing, Agnes uses endpoint types ("openai"), and IFM lists
// concrete paths ("/v1/chat/completions"). A model whose advertised endpoints
// contain no chat route is not a chat model.
func EndpointAdvertisesChat(endpoints []string) bool {
	for _, endpoint := range endpoints {
		lower := strings.ToLower(strings.TrimSpace(endpoint))
		if lower == "" {
			continue
		}
		if strings.Contains(lower, "chat") ||
			strings.Contains(lower, "completion") ||
			strings.Contains(lower, "responses") ||
			strings.Contains(lower, "messages") ||
			strings.Contains(lower, "generate") ||
			strings.Contains(lower, "openai") ||
			strings.Contains(lower, "anthropic") {
			return true
		}
	}
	return false
}
