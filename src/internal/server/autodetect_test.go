package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"agy-byom/internal/config"
	"agy-byom/internal/telemetry"
)

func TestAutodetectProbeInfernixPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"object": "list",
			"data": [{
				"id": "Infernix Muse Glimmer 1.5 1M 8 Slots",
				"max_model_len": 1048576,
				"chat_template_caps": {"supports_tools": true},
				"meta": {"n_ctx": 1048576, "n_ctx_train": 1048576}
			}]
		}`))
	}))
	defer srv.Close()

	got, err := probeAutodetectModel(context.Background(), srv.Client(), srv.URL+"/v1")
	if err != nil {
		t.Fatalf("probeAutodetectModel() error = %v", err)
	}
	if got.ID != "Infernix Muse Glimmer 1.5 1M 8 Slots" {
		t.Fatalf("ID = %q, want Infernix Muse Glimmer 1.5 1M 8 Slots", got.ID)
	}
	if got.ContextWindow != 1048576 {
		t.Fatalf("ContextWindow = %d, want 1048576", got.ContextWindow)
	}
	if !got.HasSupportsTools || !got.SupportsTools {
		t.Fatalf("SupportsTools = (%v, %v), want (true, true)", got.HasSupportsTools, got.SupportsTools)
	}
}

func TestAutodetectContextFallbackChain(t *testing.T) {
	t.Run("slots_fallback", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1/models":
				_, _ = w.Write([]byte(`{"data":[{"id":"qwen-local-slots"}]}`))
			case "/slots":
				_, _ = w.Write([]byte(`[{"id":0,"n_ctx":262144}]`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		got, err := probeAutodetectModel(context.Background(), srv.Client(), srv.URL+"/v1")
		if err != nil {
			t.Fatalf("probeAutodetectModel() error = %v", err)
		}
		if got.ContextWindow != 262144 {
			t.Fatalf("ContextWindow = %d, want 262144", got.ContextWindow)
		}
	})

	t.Run("props_fallback", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1/models":
				_, _ = w.Write([]byte(`{"data":[{"id":"llama-local-props"}]}`))
			case "/props":
				_, _ = w.Write([]byte(`{"default_generation_settings":{"n_ctx":131072}}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		got, err := probeAutodetectModel(context.Background(), srv.Client(), srv.URL+"/v1")
		if err != nil {
			t.Fatalf("probeAutodetectModel() error = %v", err)
		}
		if got.ContextWindow != 131072 {
			t.Fatalf("ContextWindow = %d, want 131072", got.ContextWindow)
		}
	})

	t.Run("configured_256k_fallback", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v1/models" {
				_, _ = w.Write([]byte(`{"data":[{"id":"bare-openai-server"}]}`))
				return
			}
			http.NotFound(w, r)
		}))
		defer srv.Close()

		s := &Server{
			httpClient: srv.Client(),
			autodetect: newAutodetectCache(autodetectDefaultCacheTTL),
		}
		got, err := s.resolveAutodetectModel(context.Background(), srv.URL+"/v1", config.ModelConfig{ContextWindow: 262144}, true)
		if err != nil {
			t.Fatalf("resolveAutodetectModel() error = %v", err)
		}
		if got.ContextWindow != 262144 {
			t.Fatalf("ContextWindow = %d, want 262144", got.ContextWindow)
		}
	})
}

func TestAutodetectCatalogInjectionHotSwap(t *testing.T) {
	var mu sync.Mutex
	curID := "Model-1M"
	curCtx := 1048576

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		id, ctxWin := curID, curCtx
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{
				"id":            id,
				"max_model_len": ctxWin,
			}},
		})
	}))
	defer upstream.Close()

	cfg := config.DefaultConfig()
	cfg.Providers = []config.ProviderConfig{{
		ID:       "local-8080",
		Name:     "Local LLM (:8080)",
		Enabled:  true,
		API:      "openai-compatible",
		BaseURL:  upstream.URL + "/v1",
		AuthType: "none",
		Source:   "local",
		Models: []config.ModelConfig{{
			ID:            "autodetect",
			Alias:         "autodetect-model",
			Name:          "Autodetect Model",
			Enabled:       true,
			Inputs:        []string{"text"},
			ContextWindow: 262144,
			MaxTokens:     32768,
			DefaultMaxOut: 8192,
			SupportsTools: true,
		}},
	}}

	s := &Server{
		httpClient: upstream.Client(),
		autodetect: newAutodetectCache(autodetectDefaultCacheTTL),
	}

	// First catalog fetch: 1M context.
	doc1 := map[string]any{"models": map[string]any{}}
	InjectBYOMModelsIntoCatalog(doc1, s.enrichAutodetectConfig(context.Background(), cfg))
	models1 := doc1["models"].(map[string]any)
	entry1, ok := models1["byom/autodetect-model"].(map[string]any)
	if !ok {
		t.Fatalf("missing byom/autodetect-model entry in catalog: %#v", models1)
	}
	if entry1["displayName"] != "Autodetect Model" {
		t.Fatalf("displayName = %v, want Autodetect Model", entry1["displayName"])
	}
	if got := entry1["maxTokens"]; got != 1048576+40000 {
		t.Fatalf("first maxTokens = %v, want %d", got, 1048576+40000)
	}
	url1 := entry1["modelUrl"]

	// Swap loaded model to 256K context.
	mu.Lock()
	curID = "Model-256K"
	curCtx = 262144
	mu.Unlock()

	doc2 := map[string]any{"models": map[string]any{}}
	InjectBYOMModelsIntoCatalog(doc2, s.enrichAutodetectConfig(context.Background(), cfg))
	entry2 := doc2["models"].(map[string]any)["byom/autodetect-model"].(map[string]any)
	if got := entry2["maxTokens"]; got != 262144+40000 {
		t.Fatalf("second maxTokens = %v, want %d", got, 262144+40000)
	}
	if entry2["modelUrl"] != url1 {
		t.Fatalf("modelUrl changed across model swap: %v vs %v", entry2["modelUrl"], url1)
	}
}

func TestAutodetectProxyHotSwapAndPerModelTelemetry(t *testing.T) {
	var mu sync.Mutex
	curID := "Model-A-1M"
	curCtx := 1048576
	var seenModels []string

	localLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			mu.Lock()
			id, ctxWin := curID, curCtx
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{{
					"id":            id,
					"max_model_len": ctxWin,
				}},
			})
		case "/v1/chat/completions":
			var req struct {
				Model string `json:"model"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mu.Lock()
			active := curID
			seenModels = append(seenModels, req.Model)
			mu.Unlock()
			if req.Model != active {
				http.Error(w, "model not loaded", http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "chatcmpl-test",
				"choices": []map[string]any{{
					"index": 0,
					"message": map[string]any{
						"role":    "assistant",
						"content": "ok:" + req.Model,
					},
					"finish_reason": "stop",
				}},
				"usage": map[string]any{
					"prompt_tokens":     10,
					"completion_tokens": 5,
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer localLLM.Close()

	tmpDir := t.TempDir()
	store, err := config.NewStore(filepath.Join(tmpDir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	cfg := config.DefaultConfig()
	cfg.Server.AllowInsecureLAN = true
	cfg.Routing.BackgroundGuard = false
	cfg.Routing.MultimodalAutoRoute = false
	cfg.Routing.FallbackEnabled = false
	cfg.Update.Mode = "off"
	cfg.Providers = []config.ProviderConfig{{
		ID:       "local-8080",
		Name:     "Local LLM (:8080)",
		Enabled:  true,
		API:      "openai-compatible",
		BaseURL:  localLLM.URL + "/v1",
		AuthType: "none",
		Source:   "local",
		Models: []config.ModelConfig{{
			ID:            "autodetect",
			Alias:         "autodetect-model",
			Name:          "Autodetect Model",
			Enabled:       true,
			Inputs:        []string{"text"},
			ContextWindow: 262144,
			MaxTokens:     32768,
			DefaultMaxOut: 8192,
			SupportsTools: true,
		}},
	}}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	tel := telemetry.NewStore(filepath.Join(tmpDir, "data"))
	srv := New(store, tel)

	sendChat := func() *httptest.ResponseRecorder {
		body := `{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`
		req := httptest.NewRequest(http.MethodPost, "/models/local-8080/autodetect:generateContent", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.mux.ServeHTTP(rec, req)
		return rec
	}

	// Request 1 -> Model-A-1M
	rec1 := sendChat()
	if rec1.Code != http.StatusOK {
		t.Fatalf("rec1 status = %d, body = %s", rec1.Code, rec1.Body.String())
	}
	if got := rec1.Header().Get("X-BYOM-Model"); got != "Model-A-1M" {
		t.Fatalf("rec1 X-BYOM-Model = %q, want Model-A-1M", got)
	}

	// Swap loaded model immediately (even inside 2s window) -> Model-B-256K
	mu.Lock()
	curID = "Model-B-256K"
	curCtx = 262144
	mu.Unlock()

	rec2 := sendChat()
	if rec2.Code != http.StatusOK {
		t.Fatalf("rec2 status = %d, body = %s", rec2.Code, rec2.Body.String())
	}
	if got := rec2.Header().Get("X-BYOM-Model"); got != "Model-B-256K" {
		t.Fatalf("rec2 X-BYOM-Model = %q, want Model-B-256K", got)
	}

	mu.Lock()
	gotSeen := append([]string(nil), seenModels...)
	mu.Unlock()
	if len(gotSeen) != 2 || gotSeen[0] != "Model-A-1M" || gotSeen[1] != "Model-B-256K" {
		t.Fatalf("upstream models seen = %v, want [Model-A-1M Model-B-256K]", gotSeen)
	}

	summary := tel.Summary(0)
	if len(summary.ByModel) != 2 {
		t.Fatalf("telemetry ByModel count = %d, want 2 (%+v)", len(summary.ByModel), summary.ByModel)
	}
}
