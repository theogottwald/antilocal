# Security & Build Audit Report — `AntiLocal v1.0.0`

- **Audit Date:** 2026-12-28
- **Upstream Base:** `https://github.com/minhdevtry/agy-byom` at pinned commit `13d29ea0917df84116f0edd4fcc2cc2305e253b4` (v1.5.13, MIT License)
- **SindByte Distribution:** `https://github.com/theogottwald/antilocal` (`v1.0.0`, MIT License + 100% Freeware)
- **Toolchain:** Go `go1.26.12 windows/amd64` (`CGO_ENABLED=0`, `GOTOOLCHAIN=local`, `-trimpath`)
- **Signed Executable:** `dist\antilocal.exe`
  - **Size:** `11,207,336` bytes
  - **SHA-256:** `b0bf575116a744a29f99d01412d9b4add86f8eafc8ac2d51c09ce54b1bcf36ba`
  - **Code Signature:** Valid Authenticode signature (`Theo Robert Gottwald`, `Certum Code Signing 2021 CA`, timestamped by `Certum Timestamp 2026`)

---

## 1. Dependency & Supply-Chain Verification

- **Zero External Go Modules:** `src\go.mod` declares only `module agy-byom` and `go 1.26` with zero third-party `require` dependencies and no `go.sum`.
- **Embedded Plugin Parity:** `src\plugin\` and `src\internal\plugin\dist\` matched 100%, and `build_studio.mjs --check` verified all 624 UI template/locale keys with zero external CDN or telemetry calls.

## 2. Source Code Security Audit

1. **Loopback Isolation & Network Destinations:**
   - Gateway binds strictly to loopback (`127.0.0.1:24180`).
   - Native Google Antigravity requests forward only to official Google Cloud Code / AICode hosts (`daily-cloudcode-pa.googleapis.com`, `cloudcode-pa.googleapis.com`, `aicode.googleapis.com`).
   - `CheckRedirect` blocks remote redirects into loopback/private networks and strips auth headers cross-host.
   - `RequestEvent` stores operational counts only (`logPrompts: false`), and `sanitizeTelemetryError` strips upstream HTTP error bodies.
2. **Hardened Local-Only Defaults:**
   - `antigravity.unlockOrchestrator` defaults to `false` (no tier/experiment spoofing).
   - `start-gateway-safe.cmd` sets `AGY_BYOM_NO_USER_ENV=1` (prevents `HKCU\Environment` edits), `AGY_BYOM_NO_UPDATE_CHECK=1` (disables GitHub update polling), and `AGY_BYOM_CONFIG_DIR=%~dp0config`.
   - `launch-antigravity-local.cmd` scopes proxy variables strictly to that launched Antigravity session without Windows Startup persistence.
3. **SindByte `Autodetect Model` Patch (`src\internal\server\autodetect.go`):**
   - Live-probes `http://127.0.0.1:8080/v1/models` (bounded `500ms` timeout, `512 KiB` cap) with `/slots` and `/props` fallback (`262144` / 256K default fallback) to route the single `Autodetect Model` slot cleanly across model swaps.

## 3. Build & Test Verification

- `go vet ./...` — **PASSED** (exit code `0`)
- `go test ./...` — **PASSED** (exit code `0`, all 10 test packages passed, including `TestAutodetectProbeInfernixPayload`, `TestAutodetectContextFallbackChain`, `TestAutodetectCatalogInjectionHotSwap`, and `TestAutodetectProxyHotSwapAndPerModelTelemetry`)
- `dist\antilocal.exe version` — **PASSED** (`agy-byom v1.5.13`, exit code `0`)
