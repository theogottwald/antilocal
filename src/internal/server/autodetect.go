package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"agy-byom/internal/config"
)

const (
	autodetectModelID          = "autodetect"
	defaultAutodetectContext   = 262144
	autodetectProbeTimeout     = 500 * time.Millisecond
	autodetectDefaultCacheTTL  = 2 * time.Second
	maxAutodetectResponseBytes = 512 << 10
)

func isAutodetectModelID(id string) bool {
	return strings.EqualFold(strings.TrimSpace(id), autodetectModelID)
}

type detectedLocalModel struct {
	ID               string
	ContextWindow    int
	SupportsTools    bool
	HasSupportsTools bool
}

type autodetectCacheEntry struct {
	model     detectedLocalModel
	fetchedAt time.Time
}

type autodetectCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	entries map[string]autodetectCacheEntry
	lastLog map[string]string
}

func newAutodetectCache(ttl time.Duration) *autodetectCache {
	if ttl <= 0 {
		ttl = autodetectDefaultCacheTTL
	}
	return &autodetectCache{
		ttl:     ttl,
		entries: make(map[string]autodetectCacheEntry),
		lastLog: make(map[string]string),
	}
}

func (c *autodetectCache) get(baseURL string, now time.Time) (detectedLocalModel, bool) {
	if c == nil {
		return detectedLocalModel{}, false
	}
	key := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	c.mu.Lock()
	defer c.mu.Unlock()
	ent, ok := c.entries[key]
	if !ok || now.Sub(ent.fetchedAt) >= c.ttl {
		return detectedLocalModel{}, false
	}
	return ent.model, true
}

func (c *autodetectCache) getStale(baseURL string) (detectedLocalModel, bool) {
	if c == nil {
		return detectedLocalModel{}, false
	}
	key := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	c.mu.Lock()
	defer c.mu.Unlock()
	ent, ok := c.entries[key]
	if !ok {
		return detectedLocalModel{}, false
	}
	return ent.model, true
}

func (c *autodetectCache) set(baseURL string, model detectedLocalModel, now time.Time) {
	if c == nil {
		return
	}
	key := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	c.mu.Lock()
	c.entries[key] = autodetectCacheEntry{model: model, fetchedAt: now}
	sig := fmt.Sprintf("%s|%d", model.ID, model.ContextWindow)
	changed := c.lastLog[key] != sig
	if changed {
		c.lastLog[key] = sig
	}
	c.mu.Unlock()

	if changed {
		log.Printf("[autodetect] %s -> model=%q ctx=%d", key, model.ID, model.ContextWindow)
	}
}

func (c *autodetectCache) Invalidate(baseURL string) {
	if c == nil {
		return
	}
	key := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	c.mu.Lock()
	delete(c.entries, key)
	c.mu.Unlock()
}

type autodetectModelEntry struct {
	ID               string `json:"id"`
	MaxModelLen      int    `json:"max_model_len"`
	ContextLength    int    `json:"context_length"`
	NCtx             int    `json:"n_ctx"`
	ChatTemplateCaps struct {
		SupportsTools *bool `json:"supports_tools"`
	} `json:"chat_template_caps"`
	Meta struct {
		NCtx      int `json:"n_ctx"`
		NCtxTrain int `json:"n_ctx_train"`
	} `json:"meta"`
}

func autodetectEndpoints(baseURL string) (modelsURL, serverRoot string, err error) {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	b = strings.TrimSuffix(b, "/chat/completions")
	if b == "" {
		return "", "", fmt.Errorf("empty baseURL")
	}
	u, err := url.Parse(b)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", "", fmt.Errorf("invalid baseURL %q", baseURL)
	}
	serverRoot = u.Scheme + "://" + u.Host
	if hasVersionedOrOpenAISuffix(b) {
		modelsURL = b + "/models"
	} else {
		modelsURL = b + "/v1/models"
	}
	return modelsURL, serverRoot, nil
}

func fetchAutodetectJSON(ctx context.Context, client *http.Client, targetURL string) ([]byte, int, error) {
	reqCtx, cancel := context.WithTimeout(ctx, autodetectProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAutodetectResponseBytes))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

func probeAutodetectModel(ctx context.Context, client *http.Client, baseURL string) (detectedLocalModel, error) {
	if client == nil {
		client = &http.Client{Timeout: autodetectProbeTimeout}
	}
	modelsURL, serverRoot, err := autodetectEndpoints(baseURL)
	if err != nil {
		return detectedLocalModel{}, err
	}

	body, status, err := fetchAutodetectJSON(ctx, client, modelsURL)
	if err != nil {
		return detectedLocalModel{}, err
	}
	if status >= 400 {
		return detectedLocalModel{}, fmt.Errorf("GET %s returned HTTP %d", modelsURL, status)
	}

	var parsed struct {
		Data   []autodetectModelEntry `json:"data"`
		Models []autodetectModelEntry `json:"models"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return detectedLocalModel{}, fmt.Errorf("decode %s: %w", modelsURL, err)
	}

	candidates := parsed.Data
	if len(candidates) == 0 {
		candidates = parsed.Models
	}
	var chosen *autodetectModelEntry
	for i := range candidates {
		if id := strings.TrimSpace(candidates[i].ID); id != "" {
			chosen = &candidates[i]
			chosen.ID = id
			break
		}
	}
	if chosen == nil {
		return detectedLocalModel{}, fmt.Errorf("no loaded model reported by %s", modelsURL)
	}

	ctxWin := firstPositiveInt(
		chosen.MaxModelLen,
		chosen.Meta.NCtx,
		chosen.ContextLength,
		chosen.NCtx,
	)
	if ctxWin <= 0 {
		ctxWin = probeSlotsNCtx(ctx, client, serverRoot)
	}
	if ctxWin <= 0 {
		ctxWin = probePropsNCtx(ctx, client, serverRoot)
	}
	if ctxWin <= 0 && chosen.Meta.NCtxTrain > 0 {
		ctxWin = chosen.Meta.NCtxTrain
	}

	out := detectedLocalModel{
		ID:            chosen.ID,
		ContextWindow: ctxWin,
	}
	if chosen.ChatTemplateCaps.SupportsTools != nil {
		out.HasSupportsTools = true
		out.SupportsTools = *chosen.ChatTemplateCaps.SupportsTools
	}
	return out, nil
}

func firstPositiveInt(vals ...int) int {
	for _, v := range vals {
		if v > 0 {
			return v
		}
	}
	return 0
}

func probeSlotsNCtx(ctx context.Context, client *http.Client, serverRoot string) int {
	body, status, err := fetchAutodetectJSON(ctx, client, serverRoot+"/slots")
	if err != nil || status >= 400 {
		return 0
	}
	var slots []struct {
		NCtx int `json:"n_ctx"`
	}
	if json.Unmarshal(body, &slots) != nil || len(slots) == 0 {
		return 0
	}
	if slots[0].NCtx > 0 {
		return slots[0].NCtx
	}
	return 0
}

func probePropsNCtx(ctx context.Context, client *http.Client, serverRoot string) int {
	body, status, err := fetchAutodetectJSON(ctx, client, serverRoot+"/props")
	if err != nil || status >= 400 {
		return 0
	}
	var props struct {
		DefaultGenerationSettings struct {
			NCtx int `json:"n_ctx"`
		} `json:"default_generation_settings"`
	}
	if json.Unmarshal(body, &props) != nil {
		return 0
	}
	if props.DefaultGenerationSettings.NCtx > 0 {
		return props.DefaultGenerationSettings.NCtx
	}
	return 0
}

func (s *Server) resolveAutodetectModel(ctx context.Context, baseURL string, fallback config.ModelConfig, bypassCache bool) (detectedLocalModel, error) {
	now := time.Now()
	if !bypassCache {
		if cached, ok := s.autodetect.get(baseURL, now); ok {
			return applyAutodetectFallback(cached, fallback), nil
		}
	}
	client := s.httpClient
	if client == nil {
		client = &http.Client{Timeout: autodetectProbeTimeout}
	}
	detected, err := probeAutodetectModel(ctx, client, baseURL)
	if err != nil {
		return detectedLocalModel{}, err
	}
	detected = applyAutodetectFallback(detected, fallback)
	s.autodetect.set(baseURL, detected, now)
	return detected, nil
}

func applyAutodetectFallback(detected detectedLocalModel, fallback config.ModelConfig) detectedLocalModel {
	if detected.ContextWindow <= 0 {
		if fallback.ContextWindow > 0 {
			detected.ContextWindow = fallback.ContextWindow
		} else {
			detected.ContextWindow = defaultAutodetectContext
		}
	}
	return detected
}

func hasAutodetectModel(cfg config.Config) bool {
	for _, p := range cfg.Providers {
		if !p.Enabled || p.API != "openai-compatible" {
			continue
		}
		for _, m := range p.Models {
			if m.Enabled && isAutodetectModelID(m.ID) {
				return true
			}
		}
	}
	return false
}

// enrichAutodetectConfig live-probes any enabled openai-compatible provider
// hosting the "autodetect" model slot so Antigravity's catalog reflects the
// currently loaded model's real context window while keeping the stable
// "Autodetect Model" picker entry.
func (s *Server) enrichAutodetectConfig(ctx context.Context, cfg config.Config) config.Config {
	if !hasAutodetectModel(cfg) {
		return cfg
	}
	out := cfg
	out.Providers = append([]config.ProviderConfig(nil), cfg.Providers...)
	for i := range out.Providers {
		p := &out.Providers[i]
		if !p.Enabled || p.API != "openai-compatible" {
			continue
		}
		hasMatch := false
		for _, m := range p.Models {
			if m.Enabled && isAutodetectModelID(m.ID) {
				hasMatch = true
				break
			}
		}
		if !hasMatch {
			continue
		}
		baseURL, err := config.ExpandProviderURL(p.BaseURL, p.AccountID)
		if err != nil {
			continue
		}
		p.Models = append([]config.ModelConfig(nil), p.Models...)
		for j := range p.Models {
			m := &p.Models[j]
			if !m.Enabled || !isAutodetectModelID(m.ID) {
				continue
			}
			detected, perr := s.resolveAutodetectModel(ctx, baseURL, *m, true)
			if perr != nil {
				if cached, ok := s.autodetect.getStale(baseURL); ok {
					detected = applyAutodetectFallback(cached, *m)
				} else {
					continue
				}
			}
			if detected.ContextWindow > 0 {
				m.ContextWindow = detected.ContextWindow
			}
			if detected.HasSupportsTools {
				m.SupportsTools = detected.SupportsTools
			}
		}
	}
	return out
}
