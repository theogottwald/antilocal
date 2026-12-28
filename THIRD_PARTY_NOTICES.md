# Third-Party Notices & Attribution

**AntiLocal v1.0.0** is a hardened, audited, local-only distribution and MIT-licensed fork built on top of **agy-byom**.

## Upstream Project

- **Project:** `agy-byom`
- **Repository:** https://github.com/minhdevtry/agy-byom
- **Pinned Base Commit:** `13d29ea0917df84116f0edd4fcc2cc2305e253b4` (v1.5.13)
- **License:** MIT License (`Copyright (c) 2026 agy-byom contributors`)

## SindByte Software Modifications (`AntiLocal v1.0.0`)

1. **Dynamic `Autodetect Model` Slot (`src/internal/server/autodetect.go`, `autodetect_test.go`, `server.go`, `cloudcode.go`, `proxy.go`):**
   - Live-probes `http://127.0.0.1:8080/v1/models` (plus `/slots` and `/props` fallback) to detect the single currently loaded local model and its active context window (`max_model_len`, `meta.n_ctx`, `n_ctx`, defaulting to `262144` / 256K if omitted) and tool-calling capability.
   - Exposes a single stable **`Autodetect Model`** picker entry (`byom/autodetect-model`) while transparently routing requests to whichever model is currently loaded on port `8080` and recording per-model telemetry under the actual loaded model ID.
   - Supports mid-session model swaps (with automatic 400/404 cache-invalidation retry) and clean back-and-forth switching with native Gemini models.
2. **Hardened Safe-by-Default Configuration & Launchers:**
   - Pre-configured isolated `config/config.json` (`unlockOrchestrator: false`, `update.mode: "off"`, `backgroundGuard: false`).
   - Safe foreground launcher `start-gateway-safe.cmd` (`AGY_BYOM_NO_USER_ENV=1`, `AGY_BYOM_NO_UPDATE_CHECK=1`, `AGY_BYOM_CONFIG_DIR=%~dp0config`).
   - Scoped Antigravity launcher `launch-antigravity-local.cmd` (zero `HKCU\Environment` or Startup Registry changes).
3. **Certum Code-Signed Windows Binary:**
   - Compiled locally from Go 1.26.12 stdlib with zero third-party Go modules and Authenticode-signed by Theo Robert Gottwald (`Certum Code Signing 2021 CA`).
