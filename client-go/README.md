# AzerMind Go client (experimental)

This is an incremental Go replacement for the Node bridge. The Lua addon negotiates supported capabilities with each bridge. **Do not run the Go and Node clients at the same time**: both read/write the same transport slots and state files.

## Supported so far

- Reads the existing `bridge/config.json` and the Lua SavedVariables fallback.
- Receives the existing pixel-strip framing from `bridge/capture.ps1` (Windows), `capture_mac.py` (macOS) or `capture_x11.py` (Linux). Reassembles multipart records.
- Writes `AzerMind_Inbox`, reply slots, ACK, SIG, action and presence WAV files; creates missing slots idempotently with `--install-slots`.
- Runs Claude, Codex, Grok, Agy and Hermes CLIs with configurable model, reasoning effort, permissions, project folders, timeout and basic session resume. Streams progress and publishes final replies.
- Handles multiple chats, queuing, cancellation, deduplication and state persistence, including legacy numeric handled-ID format.
- Exposes model choices from local Codex cache and compatibility defaults. Supports game-side default model configuration and on-demand Grok/Agy model discovery.

## Local candidate and validation

The Go client supports structured macro buttons and map layers from provider replies, including the legacy JSONL map-file interface. The prompt uses the Node bridge's Forever lookup and player-selected guide policy. The game confirms macro creation. Restoring a layer does not move the character.

The Windows client package includes the bridge, its tray, capture helper and a configuration template. The addon and data catalog are installed separately. A clean-prefix installation and a simulated provider exercise the same executable used by the tray. The game build, provider login and live Windows notification area have separate acceptance checks. Node remains available for rollback.

- [Roadmap, evidence and release gates](../AZERMIND_ROADMAP.md)
- [Windows installation, doctor, update and rollback](../docs/roadmap-distribution.md)
- [Node/Go parity, provider settings and process lifecycle](../docs/roadmap-parity.md)
- [Transport compatibility and measurement](../docs/roadmap-transport.md)

## Build and test

Requires Go 1.22+:

```sh
cd client-go
go test ./...
go test -race ./...             # Linux/macOS
go vet ./...
GOOS=windows GOARCH=amd64 go build -o AzerMind.exe ./cmd/azermind
```

Run from the repository root (first install the addon and slots using the existing setup flow):

```sh
./client-go/AzerMind.exe --config bridge/config.json
./client-go/AzerMind.exe --config bridge/config.json --project path/to/project
./client-go/AzerMind.exe --config bridge/config.json --once
./client-go/AzerMind.exe --config bridge/config.json --inject "Hello" --agent codex
./client-go/AzerMind.exe --config bridge/config.json --install-slots
```

The Go binary invokes the configured provider CLI. A provider distributed as JavaScript requires its own runtime. Source builds use the platform capture scripts in `bridge/`. The Windows package includes its matching helper. `state.json`, `Inbox.lua` and slot filenames intentionally remain compatible with the Node implementation. Back up your state/transcripts before switching clients, and keep the Node implementation as the rollback path.

Tests use fake WoW folders and a mocked CLI; passing tests do **not** demonstrate that every real agent and the game client work on Windows.
