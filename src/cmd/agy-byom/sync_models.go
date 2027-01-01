package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"agy-byom/internal/config"
)

// syncModelsResult summarises one provider's sync outcome.
type syncModelsResult struct {
	Provider string   `json:"provider"`
	Endpoint string   `json:"endpoint"`
	Added    []string `json:"added,omitempty"`
	Known    int      `json:"known"`
	Error    string   `json:"error,omitempty"`
}

// syncModelsFromProviders queries each enabled provider's model listing and
// appends newly released chat models to the vault. It is append-only: models
// the user configured are never removed or overwritten, and credentials stay
// untouched.
func syncModelsFromProviders(ctx context.Context, cfg config.Config, client *http.Client) ([]syncModelsResult, config.Config) {
	return syncModelsFromProvidersWithOptions(ctx, cfg, client, false)
}

func syncModelsFromProvidersWithOptions(ctx context.Context, cfg config.Config, client *http.Client, refreshSpecs bool) ([]syncModelsResult, config.Config) {
	results := make([]syncModelsResult, 0, len(cfg.Providers))
	next := cfg

	// ValidateConfig rejects duplicate model aliases across the whole vault,
	// so the merge needs every alias already in use to avoid producing a
	// config that cannot be saved.
	usedAliases := collectModelAliases(cfg)

	for i := range cfg.Providers {
		prov := cfg.Providers[i]
		if !prov.Enabled || prov.API == "kiro" || prov.AuthType == "chatgpt-oauth" {
			continue
		}
		// Local runtimes are reached through the "autodetect" model, whose id
		// is a display name that changes whenever the runtime swaps models.
		// Syncing it would add a permanent, meaningless entry.
		if prov.Source == "local" {
			continue
		}
		if prov.AuthType == "none" && !strings.Contains(prov.BaseURL, "127.0.0.1") && !strings.Contains(prov.BaseURL, "localhost") {
			continue
		}
		models, endpoint, err := fetchProviderModels(ctx, prov, client)
		res := syncModelsResult{Provider: prov.ID, Endpoint: endpoint}
		if err != nil {
			res.Error = err.Error()
			results = append(results, res)
			continue
		}
		res.Known = len(models)
		discovered := make([]config.DiscoveredModel, 0, len(models))
		for _, m := range models {
			if !config.IsChatModelID(m.ID) {
				continue
			}
			discovered = append(discovered, m)
		}
		merged, added := config.MergeDiscoveredModels(prov, next.Providers[i].Models, discovered, usedAliases)
		if len(added) > 0 {
			next.Providers[i].Models = merged
			res.Added = added
		}
		if refreshSpecs {
			for j := range next.Providers[i].Models {
				m := &next.Providers[i].Models[j]
				if strings.HasSuffix(strings.ToLower(m.Alias), "-512k") || strings.EqualFold(m.ID, "autodetect") {
					continue
				}
				if spec, ok := config.SpecFor(prov, m.ID); ok {
					config.ApplySpecToModel(m, spec)
				}
			}
		}
		results = append(results, res)
	}

	// Run context-label + 512K-variant pass across ALL enabled providers
	// (including local providers skipped above).
	for i := range next.Providers {
		if !next.Providers[i].Enabled {
			continue
		}
		if refreshSpecs {
			for j := range next.Providers[i].Models {
				m := &next.Providers[i].Models[j]
				if strings.EqualFold(m.ID, "autodetect") && m.ContextWindow < config.MinimumContextWindow {
					m.ContextWindow = config.MinimumContextWindow
				}
			}
		}
		withVariants, addedVariants := config.EnsureContextVariants(next.Providers[i].Models, usedAliases)
		if len(addedVariants) > 0 {
			next.Providers[i].Models = withVariants
			for k := range results {
				if results[k].Provider == next.Providers[i].ID {
					results[k].Added = append(results[k].Added, addedVariants...)
				}
			}
		}
	}
	return results, next
}

// collectModelAliases gathers every model alias already used in the vault so
// newly discovered models can be given a non-colliding alias.
func collectModelAliases(cfg config.Config) map[string]bool {
	used := map[string]bool{}
	for _, p := range cfg.Providers {
		for _, m := range p.Models {
			alias := strings.ToLower(strings.TrimSpace(m.Alias))
			if alias == "" {
				alias = config.SanitizeModelAlias(m.ID)
			}
			if alias != "" {
				used[alias] = true
			}
		}
	}
	return used
}

// fetchProviderModels reads the provider's model listing and returns the
// chat-capable models it advertises, with whatever capability metadata the
// provider supplies. It mirrors the gateway's discovery rules: no redirects,
// a bounded body, and the provider's own auth header.
func fetchProviderModels(ctx context.Context, prov config.ProviderConfig, client *http.Client) ([]config.DiscoveredModel, string, error) {
	base, err := url.Parse(strings.TrimRight(prov.BaseURL, "/"))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, "", fmt.Errorf("invalid provider URL")
	}
	base.Path = strings.TrimSuffix(base.Path, "/v1")
	base.Path += "/v1/models"
	endpoint := base.String()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, endpoint, fmt.Errorf("invalid model listing request")
	}
	req.Header.Set("Accept", "application/json")
	if prov.API == "anthropic-messages" {
		req.Header.Set("anthropic-version", "2023-06-01")
	}
	switch prov.AuthType {
	case "bearer", "apiKey", "":
		if key := prov.APIKey.Expose(); key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, endpoint, fmt.Errorf("model listing failed: %s", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil {
		return nil, endpoint, fmt.Errorf("failed to read model listing")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, endpoint, fmt.Errorf("model listing returned HTTP %d", resp.StatusCode)
	}
	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, endpoint, fmt.Errorf("model listing was not valid JSON")
	}
	var entries []any
	switch value := payload.(type) {
	case []any:
		entries = value
	case map[string]any:
		for _, key := range []string{"data", "models", "result"} {
			if list, ok := value[key].([]any); ok {
				entries = list
				break
			}
		}
	}
	models := make([]config.DiscoveredModel, 0, len(entries))
	for _, raw := range entries {
		switch item := raw.(type) {
		case string:
			if id := strings.TrimSpace(item); id != "" {
				models = append(models, config.DiscoveredModel{ID: id, Name: id})
			}
		case map[string]any:
			// A model whose advertised endpoints contain no chat route is not
			// a chat model (IFM lists "/v1/audio/transcriptions" for ASR).
			if endpoints := stringList(item, "supported_endpoints", "supported_endpoint_types", "endpoints"); len(endpoints) > 0 {
				if !config.EndpointAdvertisesChat(endpoints) {
					continue
				}
			}
			id := ""
			for _, key := range []string{"id", "name", "model"} {
				if value, ok := item[key].(string); ok && strings.TrimSpace(value) != "" {
					id = strings.TrimSpace(value)
					break
				}
			}
			if id == "" {
				continue
			}
			name := id
			for _, key := range []string{"name", "display_name", "displayName"} {
				if value, ok := item[key].(string); ok && strings.TrimSpace(value) != "" {
					name = strings.TrimSpace(value)
					break
				}
			}
			dm := config.DiscoveredModel{
				ID:            id,
				Name:          name,
				ContextWindow: discoveredContextLength(item),
				MaxTokens:     discoveredMaxTokens(item),
			}
			if reasoning, ok := item["reasoning"].(bool); ok {
				dm.Reasoning = reasoning
				dm.HasReasoning = true
			} else if supportsReasoning, ok := item["supports_reasoning"].(bool); ok {
				dm.Reasoning = supportsReasoning
				dm.HasReasoning = true
			} else if features := stringList(item, "supported_features", "supported_parameters"); len(features) > 0 {
				for _, feature := range features {
					if strings.EqualFold(feature, "reasoning") || strings.EqualFold(feature, "reasoning_effort") {
						dm.Reasoning = true
						dm.HasReasoning = true
						break
					}
				}
			}
			dm.Inputs = stringList(item, "input_modalities", "inputModalities", "inputs")
			if len(dm.Inputs) == 0 {
				if mods, ok := item["modalities"].(map[string]any); ok {
					dm.Inputs = stringList(mods, "input", "inputs")
				}
			}
			models = append(models, dm)
		}
	}
	return models, endpoint, nil
}

// stringList reads a list of strings from an object under any of the given
// keys. Providers use several spellings for endpoint metadata.
func stringList(object map[string]any, keys ...string) []string {
	for _, key := range keys {
		raw, ok := object[key]
		if !ok {
			continue
		}
		switch value := raw.(type) {
		case []any:
			out := make([]string, 0, len(value))
			for _, item := range value {
				if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
					out = append(out, strings.TrimSpace(text))
				}
			}
			if len(out) > 0 {
				return out
			}
		case string:
			if strings.TrimSpace(value) != "" {
				return []string{strings.TrimSpace(value)}
			}
		}
	}
	return nil
}

// discoveredContextLength extracts a context window from a provider's model
// entry using the various key spellings the providers use.
func discoveredContextLength(object map[string]any) int {
	for _, key := range []string{"context_length", "context_window", "max_context_length", "contextLength", "max_model_len", "n_ctx"} {
		if value, ok := numberValue(object[key]); ok && value > 0 {
			return value
		}
	}
	if meta, ok := object["meta"].(map[string]any); ok {
		for _, key := range []string{"n_ctx", "context_length"} {
			if value, ok := numberValue(meta[key]); ok && value > 0 {
				return value
			}
		}
	}
	return 0
}

// discoveredMaxTokens extracts an output-token limit from a provider's model
// entry.
func discoveredMaxTokens(object map[string]any) int {
	for _, key := range []string{"max_output_length", "max_output_tokens", "max_tokens", "maxTokens", "max_completion_tokens"} {
		if value, ok := numberValue(object[key]); ok && value > 0 {
			return value
		}
	}
	return 0
}

// numberValue reads a numeric JSON value that may be encoded as a number or a
// numeric string.
func numberValue(raw any) (int, bool) {
	switch value := raw.(type) {
	case float64:
		return int(value), true
	case int:
		return value, true
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return 0, false
		}
		return int(parsed), true
	default:
		return 0, false
	}
}

// newSyncHTTPClient builds a client for model listings: no redirects, a
// bounded response header timeout, and the configured outbound proxy.
func newSyncHTTPClient(cfg config.Config) *http.Client {
	timeout := time.Duration(cfg.Server.UpstreamTimeout) * time.Second
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: config.NewOutboundTransport(func() string { return cfg.Server.ProxyURL }, timeout),
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
