# AntiLocal `v1.5.16`

**100% Freeware & Open-Source (MIT) Local-Model Gateway for Google Antigravity.**  
Zero external Go dependencies · Authenticode-signed Windows binary · Zero Windows Registry edits · Live `:8080` **`Autodetect Model`** slot (`256K–1M+` context).

[English](#english) · [Deutsch](#deutsch) · [SindByte Antigravity Suite](#sindbyte-google-antigravity-suite)

---

<a id="english"></a>
## English

### What AntiLocal Does
**AntiLocal** connects your local OpenAI-compatible AI server (`llama-server`, `Basalt`, `LM Studio`, `Ollama`, `vLLM`, `Infernix`, etc. on `http://127.0.0.1:8080/v1`) directly into Google Antigravity's native model picker — **without** touching Windows Registry (`HKCU\Environment`), **without** installing Windows Startup persistence, **without** enabling `--unlock-orchestrator`, and **without** sending your code to third-party free cloud APIs.

### Highlights
- **Single `Autodetect Model` Picker Slot:** Live-probes `http://127.0.0.1:8080/v1/models` (with `/slots` and `/props` fallbacks) and automatically detects the loaded model's ID, real context window (e.g., `262144` / 256K up to `1048576` / 1M+), and tool-calling support.
- **Hot-Swap Models Mid-Session:** Load a different model on port `8080` and your very next prompt in Antigravity routes to the new model automatically — with telemetry/usage logged under the real loaded model ID.
- **Switch Cleanly With Gemini:** Switch between `Autodetect Model` and native Google Gemini models anytime without corrupting thought signatures.
- **Audited & Zero-Dependency Build:** Built strictly from Go 1.26 standard library (`go.mod` has zero external `require` packages) based on [`minhdevtry/agy-byom`](https://github.com/minhdevtry/agy-byom) (`13d29ea`, MIT License), and Authenticode-signed for Windows.
- **Per-Model Vision Capabilities:** The shipped `config\config.json` declares each model's real input modalities, live-verified against every upstream (2027-01-01). Image inputs are enabled only for models that accept `image_url` blocks — `MiniMax-M4`, `MiniMax-M3.1-Flash`, `DeepSeek-Flash`, the Agnes `3.x` family, the Kimi `k3` family, and `glm-5.4` / `glm-5.3-flash`. `glm-5.3` and `IFM/K2-Horizon` are text-only; `video` is not advertised until the `video_url` translation is verified.
- **100% Isolated & Reversible:** All config, local loopback TLS certificates, and telemetry stay inside `.\config\`. Close the gateway window (`Ctrl+C`) and Antigravity launches directly against Google again.

### Quick Start (Windows)
1. Start your local OpenAI-compatible server on `http://127.0.0.1:8080`.
2. Double-click or run **`start-gateway-safe.cmd`** (leave this console window open; press `Ctrl+C` to stop).
3. Close any open Antigravity windows, then run **`launch-antigravity-local.cmd`**.
4. Select **`Autodetect Model`** (or any configured local/cloud model) in Antigravity's model picker.

### Full Model Picker Menu (Live Screenshot)
![AntiLocal Full Model Picker Menu in Google Antigravity](Screenshots/model-picker-menu.webp)

---

<a id="deutsch"></a>
## Deutsch

### Was AntiLocal macht
**AntiLocal** bindet deinen lokalen OpenAI-kompatiblen KI-Server (`llama-server`, `Basalt`, `LM Studio`, `Ollama`, `vLLM`, `Infernix` usw. auf `http://127.0.0.1:8080/v1`) direkt in den Modell-Auswahldialog von Google Antigravity ein — **ohne** Änderungen an der Windows-Registry (`HKCU\Environment`), **ohne** Autostart-Eintrag, **ohne** `--unlock-orchestrator` und **ohne** kostenlose Cloud-Proxys.

### Highlights
- **Ein einziger `Autodetect Model`-Slot:** Fragt `http://127.0.0.1:8080/v1/models` (inkl. `/slots`- und `/props`-Fallback) live ab und erkennt Modellnamen, reales Kontextfenster (z. B. `262144` / 256K bis `1048576` / 1M+) sowie Tool-Calling automatisch.
- **Modellwechsel im laufenden Betrieb:** Sobald du ein anderes Modell auf Port `8080` lädst, nutzt bereits die nächste Nachricht das neue Modell — inklusive sauber getrennter Nutzungsstatistik pro Modell.
- **Nahtloser Wechsel mit Gemini:** Zwischen `Autodetect Model` und nativen Google-Gemini-Modellen kann jederzeit gewechselt werden.
- **Auditiert & ohne Fremdpakete:** Kompiliert ausschließlich mit der Go-1.26-Standardbibliothek (keine externen Module in `go.mod`) auf Basis von [`minhdevtry/agy-byom`](https://github.com/minhdevtry/agy-byom) (MIT-Lizenz) und digital signiert für Windows.
- **Pro Modell geprüfte Bild-Eingaben:** Die mitgelieferte `config\config.json` deklariert für jedes Modell die realen Eingabe-Modalitäten (live gegen alle Upstreams geprüft, 2027-01-01). Bild-Eingaben sind nur für Modelle aktiviert, die `image_url`-Blöcke akzeptieren — `MiniMax-M4`, `MiniMax-M3.1-Flash`, `DeepSeek-Flash`, die Agnes-`3.x`-Familie, die Kimi-`k3`-Familie sowie `glm-5.4` / `glm-5.3-flash`. `glm-5.3` und `IFM/K2-Horizon` sind text-only; `video` wird erst ausgeschrieben, wenn die `video_url`-Übersetzung geprüft ist.
- **Vollständig isoliert:** Konfiguration, lokale Zertifikate und Telemetrie bleiben im Ordner `.\config\`. Gateway per `Strg+C` schließen genügt.

### Schnellstart (Windows)
1. Lokalen OpenAI-kompatiblen Server auf `http://127.0.0.1:8080` starten.
2. **`start-gateway-safe.cmd`** starten (Fenster geöffnet lassen; Beenden mit `Strg+C`).
3. Laufende Antigravity-Fenster schließen und **`launch-antigravity-local.cmd`** starten.
4. Im Modell-Picker **`Autodetect Model`** auswählen.

---

## Build From Source (Go 1.26+)

```powershell
cd src
$env:CGO_ENABLED = "0"
$env:GOTOOLCHAIN = "local"
go vet ./...
go test ./...
go build -trimpath -ldflags "-s -w -X agy-byom/internal/version.BuildOrigin=source -X agy-byom/internal/version.DefaultUpdateRepo=theogottwald/antilocal" -o ..\dist\antilocal.exe ./cmd/agy-byom
```

---

<a id="sindbyte-google-antigravity-suite"></a>
## SindByte Google Antigravity Freeware Suite

All three companion tools are **100% Freeware (Private & Commercial Use)** by **Theo Gottwald · SindByte Software**:

| Product | Focus | GitHub Repository | Product Page |
|---|---|---|---|
| **AntiDottie** | Local AI Project Manager, 512K Context Monitor, Autocompact Supervisor, Agent Swarm & 23 MCP Tools | [theogottwald/antidottie](https://github.com/theogottwald/antidottie) | [smart-ai-robot.com/en/software/antidottie/](https://smart-ai-robot.com/en/software/antidottie/index.html) |
| **AntiTask** | Offline-First Task Manager & 2-Way Google Tasks REST Sync (PKCE OAuth), 4 Guided Modes & 18 MCP Tools | [theogottwald/antitask](https://github.com/theogottwald/antitask) | [smart-ai-robot.com/en/software/antitask/](https://smart-ai-robot.com/en/software/antitask/index.html) |
| **AntiLocal** | Signed Local-Model Gateway for Google Antigravity (`Autodetect Model` on `:8080`, 256K–1M+ Context, Zero Registry Edits) | [theogottwald/antilocal](https://github.com/theogottwald/antilocal) | [smart-ai-robot.com/en/software/antilocal/](https://smart-ai-robot.com/en/software/antilocal/index.html) |

## License & Contact
MIT License + 100% Freeware (Private & Commercial Use) — see [`LICENSE`](LICENSE) and [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md).  
Theo Gottwald · SindByte Software · Herrenstr. 11, 76706 Dettenheim, Germany · `info@it-berater.org` · https://smart-ai-robot.com/
