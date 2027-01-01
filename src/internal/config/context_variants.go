package config

import (
	"fmt"
	"strings"
)

// MinimumContextWindow is the smallest context window allowed in the picker.
// Master asked for 256K minimum (no 200K-context models).
const MinimumContextWindow = 262144

// ContextVariant describes an extra context-window entry for a model in the
// Antigravity picker (e.g. selecting a 1M-context model as 512K instead).
type ContextVariant struct {
	ContextWindow int
	Suffix        string // alias suffix, e.g. "512k"
	Label         string // display label, e.g. "512K"
}

// ContextLabel formats a context window as a short picker label.
func ContextLabel(ctx int) string {
	switch {
	case ctx >= 1000000:
		return "1M"
	case ctx >= 524288:
		return "512K"
	case ctx >= 262144:
		return "256K"
	default:
		return fmt.Sprintf("%dK", ctx/1024)
	}
}

// ApplySpecToModel updates an existing model's spec fields (context window,
// max output, reasoning/thinking metadata, inputs) to the curated spec while
// preserving its alias, enabled/hidden flags and custom display name. Used by
// `sync-models --refresh-specs` to fix stale or guessed metadata.
func ApplySpecToModel(mc *ModelConfig, spec ModelSpec) {
	fresh := ModelFromSpec(mc.ID, spec)
	mc.ContextWindow = fresh.ContextWindow
	mc.MaxTokens = fresh.MaxTokens
	mc.DefaultMaxOut = fresh.DefaultMaxOut
	mc.Reasoning = fresh.Reasoning
	mc.Thinking = fresh.Thinking
	mc.Inputs = fresh.Inputs
	mc.SupportsTools = true
	mc.Hidden = spec.Retired
}

// EnsureContextVariants labels model display names with their context size
// (e.g. "k3.2-flash (1M)", "agnes-3.0-flash (512K)") and adds a 512K companion
// entry for every enabled 1M model that does not have one yet.
//
// Each companion shares the upstream model ID but has its own alias and
// ContextWindow, so Antigravity's left-column picker lets the user choose
// between 1M and 512K directly (the right column stays thinking effort).
func EnsureContextVariants(models []ModelConfig, usedAliases map[string]bool) ([]ModelConfig, []string) {
	// Index existing variants by "<provider>/<id>/<alias>" intent using Alias.
	byAlias := make(map[string]bool, len(models))
	for _, m := range models {
		a := strings.ToLower(strings.TrimSpace(m.Alias))
		if a != "" {
			byAlias[a] = true
		}
	}

	out := make([]ModelConfig, len(models))
	copy(out, models)
	var added []string

	for i := range out {
		m := &out[i]
		if !m.Enabled || m.Hidden || strings.EqualFold(strings.TrimSpace(m.ID), "autodetect") {
			continue
		}
		// Ensure minimum context floor on non-autodetect models.
		if m.ContextWindow > 0 && m.ContextWindow < MinimumContextWindow {
			m.ContextWindow = MinimumContextWindow
		}
		label := ContextLabel(m.ContextWindow)
		baseName := strings.TrimSpace(m.Name)
		if baseName == "" || baseName == m.ID {
			m.Name = m.ID + " (" + label + ")"
		}

		// Add a 512K companion only for native 1M models.
		if m.ContextWindow < 1000000 {
			continue
		}
		baseAlias := SanitizeModelAlias(m.ID)
		if baseAlias == "" {
			baseAlias = strings.ToLower(strings.TrimSpace(m.Alias))
		}
		variantAlias := baseAlias + "-512k"
		if byAlias[variantAlias] {
			continue
		}
		if usedAliases != nil && usedAliases[variantAlias] {
			variantAlias = uniqueModelAlias(variantAlias, m.ID, usedAliases)
		}
		byAlias[variantAlias] = true

		companion := *m
		companion.Alias = variantAlias
		companion.Name = m.ID + " (512K)"
		companion.ContextWindow = 524288
		// Deep-copy slices so edits to the companion never mutate the primary.
		companion.Inputs = append([]string(nil), m.Inputs...)
		companion.Thinking.Efforts = append([]string(nil), m.Thinking.Efforts...)
		companion.Tags = append([]string(nil), m.Tags...)
		companion.Roles = append([]string(nil), m.Roles...)

		out = append(out, companion)
		added = append(added, companion.Name)
	}
	return out, added
}
