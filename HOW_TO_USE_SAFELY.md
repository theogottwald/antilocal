# Safe Usage Guide — AntiLocal `v1.5.14` (Local `:8080` `Autodetect Model`)

AntiLocal is pre-configured with **one** dynamic local slot:

- **Picker Entry:** **`Autodetect Model`** (`http://127.0.0.1:8080/v1`)
- **No `freellmapi`** or external free cloud providers
- **No `--unlock-orchestrator`** (`unlockOrchestrator: false`)
- **No global `HKCU\Environment` edits** (`AGY_BYOM_NO_USER_ENV=1`)
- **No Windows Startup persistence** (`CurrentVersion\Run` stays clean)
- **No automatic GitHub update checks** (`AGY_BYOM_NO_UPDATE_CHECK=1`, `update.mode: "off"`)

All configuration, local TLS certs, and telemetry stay isolated inside the `.\config\` subfolder next to `start-gateway-safe.cmd`.

---

## 1. How to Run

1. Start your local LLM server on `http://127.0.0.1:8080`.
2. Start the isolated gateway in a foreground window:
   ```cmd
   start-gateway-safe.cmd
   ```
   Keep this window open while using local models (press **Ctrl+C** anytime to stop it cleanly).
3. Close any already-open Antigravity windows, then launch Antigravity routed through the gateway:
   ```cmd
   launch-antigravity-local.cmd
   ```
4. In Antigravity's model selector, pick **`Autodetect Model`**.

---

## 2. How **`Autodetect Model`** Behaves When Swapping Models on Port `8080`

- **Every request to `Autodetect Model`** live-probes `http://127.0.0.1:8080/v1/models` (plus `/slots` and `/props` if needed, falling back to `262144` / 256K if the server omits context size).
- **Swapping models mid-session:** As soon as you load a different model on port `8080`, the very next message you send to `Autodetect Model` automatically targets the new model ID and logs telemetry under that actual loaded model name.
- **Switching `Autodetect Model` -> Gemini -> `Autodetect Model`:**
  - Switching to a native Gemini model passes through cleanly to Google using your own sign-in (synthetic thought signatures are sanitized so transcripts stay valid).
  - Switching back to **`Autodetect Model`** picks up whatever model is currently loaded on port `8080`.
  - If the new model has a different context size (e.g., switching between 256K and 1M) and you want Antigravity's UI compaction/context budget updated too, refresh the model list or start a fresh chat after swapping.

---

## 3. Using a Different Local Port

If your local runtime runs on a port other than `8080` (for example LM Studio on `1234` or Ollama on `11434`), edit `baseUrl` in `config\config.json` (e.g., `http://127.0.0.1:1234/v1`) and restart `start-gateway-safe.cmd`.
