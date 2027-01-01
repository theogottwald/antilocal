package server

import (
	"fmt"
	"strings"

	"agy-byom/internal/config"
	"agy-byom/internal/router"
)

// Context-window picker groups (3-level model picker).
//
// Antigravity's native picker offers exactly one sub-column per model group
// (`groupedModels[key].supportedThinkingLevels`), which maps
// `<baseKey>-<suffix>` catalog rows onto a secondary menu. agy-byom reuses that
// mechanism to collapse a 1M model and its 512K companion into ONE picker row:
//
//	Level 1: glm-5.4                 (one row per model; no duplicated 1M/512K rows)
//	Level 2: 1M · Hoch / 1M · Maximal / 512K · Hoch / 512K · Maximal
//	                                 (context window x thinking effort)
//
// Each context row carries the exact per-variant ContextWindow so
// Antigravity's compaction threshold tracks the chosen window.

// Context sub-entry suffixes (ordered as shown in the picker).
const (
	contextSuffix1M   = "1m"
	contextSuffix512K = "512k"
)

// contextVariantDisplay labels a context suffix for the picker.
func contextVariantDisplay(suffix string) string {
	if strings.EqualFold(suffix, contextSuffix512K) {
		return "512K"
	}
	return "1M"
}

// isContextVariantSuffix reports whether suffix names a context sub-entry.
func isContextVariantSuffix(suffix string) bool {
	return strings.EqualFold(suffix, contextSuffix1M) || strings.EqualFold(suffix, contextSuffix512K)
}

// contextVariantRowKey builds the catalog key of one context x effort row.
func contextVariantRowKey(baseKey, contextSuffix, effortSuffix string) string {
	key := baseKey + "-" + contextSuffix
	if effortSuffix != "" {
		key += "-" + effortSuffix
	}
	return key
}

// contextVariantRowDisplay builds the picker label of one context x effort row.
func contextVariantRowDisplay(displayName, contextSuffix, effortDisplay string) string {
	label := contextVariantDisplay(contextSuffix)
	if effortDisplay != "" {
		label += " · " + effortDisplay
	}
	return fmt.Sprintf("%s (%s)", displayName, label)
}

// stripContextLabel removes a trailing " (1M)" / " (512K)" / " (256K)" label
// (as written by EnsureContextVariants) from a model's display name.
func stripContextLabel(name, id string) string {
	s := strings.TrimSpace(name)
	for _, label := range []string{" (1M)", " (512K)", " (256K)"} {
		if strings.HasSuffix(s, label) {
			s = strings.TrimSpace(strings.TrimSuffix(s, label))
			break
		}
	}
	if s == "" {
		return id
	}
	return s
}

// contextVariantRowURLRef builds the model ref a context x effort row routes to.
// The 512K companion has its own configured alias, so it is addressed by alias
// and carries the @effort suffix; the 1M row uses the primary model's wire ref.
func contextVariantRowURLRef(index *router.ModelIndex, cfg config.Config, providerID, wireID string, m config.ModelConfig, effortSuffix string) (string, bool) {
	return catalogModelURL(index, cfg, providerID, wireID, m, effortSuffix)
}

// contextGroupMember is one context window of a group (primary or companion).
type contextGroupMember struct {
	suffix  string // "1m" or "512k"
	model   config.ModelConfig
	wireID  string
	baseKey string
}

// injectContextGroup emits ONE picker row for a 1M model paired with its 512K
// companion. The sub-column lists every context x effort combination; every row
// is a normal catalog entry so the thinking level still drives effort upstream.
func injectContextGroup(
	res *catalogEmitResult,
	cfg config.Config,
	index *router.ModelIndex,
	p config.ProviderConfig,
	group *contextGroupPlan,
	baseKey, wireID string,
	levels []thinkingLevelSpec,
	displayName string,
	modelsMap, groupedMap map[string]any,
	allocSlot func() string,
	checkpointerTemplate map[string]any,
) {
	// The group row already names the model; the context label belongs in the
	// sub-column, so strip a redundant " (1M)"/" (512K)" suffix from the name.
	displayName = stripContextLabel(displayName, group.primary.ID)
	members := []contextGroupMember{
		{suffix: contextSuffix1M, model: group.primary, wireID: wireID, baseKey: baseKey},
		{suffix: contextSuffix512K, model: group.companion, wireID: group.companionWire, baseKey: baseKey},
	}

	variantKeys := make([]string, 0, len(members)*len(levels))
	defaultIdx := -1
	defaultRowSuffix := ""
	wantDefault := stringsLower(strings.TrimSpace(group.primary.Thinking.DefaultLevel))
	if wantDefault == "" {
		wantDefault = "high"
	}

	for _, member := range members {
		for _, lvl := range levels {
			modelURL, safe := catalogModelURL(index, cfg, p.ID, member.wireID, member.model, lvl.suffix)
			if !safe {
				continue
			}
			slot := allocSlot()
			if slot == "" {
				break
			}
			variantKey := contextVariantRowKey(baseKey, member.suffix, lvl.suffix)
			if modelsMap != nil {
				modelsMap[variantKey] = buildCatalogModelEntry(
					slot, modelURL, p, member.model, cfg,
					contextVariantRowDisplay(displayName, member.suffix, lvl.display),
					lvl.levelNum, checkpointerTemplate,
				)
			}
			idx := len(variantKeys)
			variantKeys = append(variantKeys, variantKey)
			// Default selection: 1M x configured default effort.
			if defaultIdx < 0 && member.suffix == contextSuffix1M && lvl.suffix == wantDefault {
				defaultIdx = idx
				defaultRowSuffix = member.suffix + "-" + lvl.suffix
			}
		}
	}
	if len(variantKeys) == 0 {
		return
	}
	if defaultIdx < 0 {
		defaultIdx = 0
		defaultRowSuffix = contextSuffix1M + "-" + levels[0].suffix
	}

	// Place the default row first in agentModelSorts so it is preselected.
	res.addedKeys = append(res.addedKeys, variantKeys[defaultIdx])
	for i, k := range variantKeys {
		if i != defaultIdx {
			res.addedKeys = append(res.addedKeys, k)
		}
	}

	// The sub-column lists every context x effort combination. Antigravity
	// resolves a sub-selection to the catalog row "<groupKey>-<thinkingSuffix>",
	// so the suffix must be the combined "<ctx>-<effort>" row-key suffix.
	groupLevels := make([]map[string]any, 0, len(members)*len(levels))
	for _, member := range members {
		for _, lvl := range levels {
			groupLevels = append(groupLevels, map[string]any{
				"thinkingSuffix":      member.suffix + "-" + lvl.suffix,
				"thinkingDisplayName": contextVariantDisplay(member.suffix) + " \u00b7 " + lvl.display,
			})
		}
	}
	if groupedMap != nil {
		groupedMap[baseKey] = map[string]any{
			"displayName":             displayName,
			"defaultThinkingSuffix":   defaultRowSuffix,
			"supportedThinkingLevels": groupLevels,
		}
	}
	res.emittedPlans = append(res.emittedPlans, catalogModelPlan{
		provider: p, model: group.primary, baseKey: baseKey, wireID: wireID, levels: levels, grouped: true,
	})
}

func stringsLower(s string) string {
	return strings.ToLower(s)
}
