# ADR-004 · Character context, consent and recovery

Accepted for the local Go companion on 2026-11-27. The user-facing Forever smoke test is pending.

## Behavior

The character settings panel controls automatic sharing. With no saved sharing preferences, all categories start enabled and bags start in full mode. Existing profiles keep their selections. All available restores full bags, while Basic and Clear selection turn bags off. It applies the selected fields, inventory mode and master switch together. Realm and guild require both identity and character consent. Bags are a separate off/summary/full choice. Group size and party/raid status have a separate checkbox. An older saved Full preset keeps group information private until the player selects it. Basic shares game, character and zone. Player-entered guide URLs and explicitly linked tooltips are independent choices. The companion configuration option `gameContext: false` suppresses game context, configured guides, automatic observations and character tools. Public catalog lookups remain available.

The companion binds provider conversations and tool reads to the addon's session, an opaque player scope and the current consent revision. The scope changes with the character/realm. GUIDs used to choose scopes stay in SavedVariables. The Go cache lives in memory. Each admitted tool reads the current authorization and can return current, stale, unavailable or denied. Missing fields never imply an empty inventory or a completed quest. New full requests restore the cache after a companion restart.

A policy reduction retires unconfirmed outgoing uploads and keeps the question as a draft. Confirmed requests may finish. Revoked views lose character access. New requests start a separate provider conversation. History remains local and already-delivered information remains with the provider that received it. Retrying a previously sent question strips its old automatically generated evidence. Bridge transcripts retain the player's question and omit automatic observation blocks.

## Negotiated incremental transport (AMCTX2)

**Faction reputation.** Config → Character → Faction reputation lets the player share observed faction IDs, localized names, standing ranks and absolute points. Existing settings require an explicit choice. Structured packets include this category only when the companion advertises `protocol.reputationContext`. An `UPDATE_FACTION` event invalidates the observation for the next question. Missing or stale points cannot establish eligibility. The local quest tooltip can compare standings on the player's machine even when sharing is off. Attaching that catalog entry to chat exports its public requirements.

With a companion advertising `protocol.contextSchema=2`, the addon reads sharing preferences from Config → Character. Equipment, quests, bags and progress events invalidate the relevant collectors. Changes accumulate locally while idle. A question refreshes dirty, volatile or expired observations. A full request or hello establishes the authorized base. Its receipt identifies the addon's session, chat, full request ID and whether that revision was applied. A WAV is only a wake-up hint. A receipt for a different character, session or an older pending revision cannot establish a new base.

The header is `AMCTX2 F|D scope revision base unixSeconds policyRevision\n`. Like v1, each category has a byte-length header and value. A delta with no fields refers to the confirmed base. For a changed field, `category@ byteLength\n` carries a sequence of `=start:length\n` (zero-based byte range in the previous value) and `+length\n<bytes>` operations. Applying the patch reproduces the updated UTF-8 field. A partial client read may retain a previous observation without refreshing its timestamp. Complete empty slots, a zero balance and completed objectives have distinct representations. The optional `evidence` field holds supplemental observations for the current question, subject to its sharing policy.

Stable character scopes and confirmed fingerprints can survive UI reloads. The companion holds current structured values in RAM. It validates every patch atomically, and binds tools to the active character and permission generation. The existing SavedVariables recovery outbox carries a full version of the pending question. A repairable cache miss requests a full snapshot for the same ID before calling the provider. A superseded request receives a rejection. To redeliver a finished answer after restart, the bridge keeps the last rendered result for up to 30 chats on disk. Those results may include character details that appeared in the answer. Forgetting the chat removes its retained result.

## Legacy schema and transport

The Go inbox and slots advertise `contextSchema = 1`. The addon reuses the existing optional context field, on both the pixel and SavedVariables paths. Node clients receive the existing plain-text format. Legacy context may be used in a session-scoped prompt, but grants no per-category tool authorization. The Node bridge fails a structured request from a stale slot after switching backends, so reconnecting can renegotiate the format. Older unmodified clients continue to receive plain context.

Schema v1 has a first line of space-separated ASCII fields ending in LF.

```text
AMCTX1 F|D scope revision base unixSeconds policyRevision
```

Each subsequent category consists of `category byteLength\n` followed immediately by exactly that many UTF-8 bytes. The request ID is the revision. A full snapshot has base zero and lists its whole authorization set. Presence with zero bytes means permitted but unavailable, omission means denied. Deltas carry changed values only and must match the previous character, policy and base revision. Invalid, oversized and divergent packets discard read access. Replayed lower IDs cannot restore older permissions. Every chat request and reconnect sends a full snapshot, so a dropped event costs at most the time until the next full packet. Schema v1 has a 14,000-byte limit. The sender reserves metadata space and omits whole unavailable values, preserving UTF-8 and category boundaries.

Categories are game, character (including any explicitly permitted identity), zone, position, progress, quests, talents, professions, skills, spells, equipment, inventory, group and guides. The Go view tracks the source, original observation time and a SHA-256 fingerprint of each normalized value. After five minutes, a previously present observation is stale. Lua coalesces supported game events, checks changed values and emits at most one event packet per ten seconds. A full question refresh also covers movement and APIs without suitable events. The sender triggers no periodic idle snapshots. The provider prompt includes the basic fields plus categories matched to the question in Portuguese or English. Tool calls can request other consented fields.

Using the current transport avoids new APIs or a separate background channel. Request snapshots cost more bytes than delta-only requests. They also restore authorization and observations without an ACK/resync extension in older capture paths. Wire deltas and prompt selection serve different purposes. A full local packet does not send every field to the AI.

## Verification

- `node --test tests/addon_test.js tests/gear_intelligence_test.js tests/bridge_test.js tests/grimoire_settings_test.js` exercises the real Lua send/slot path, settings, UTF-8 size limits, legacy clear, retries, delta coalescing, policy narrowing and guide/tooltip independence.
- In `client-go`, `go test ./internal/gamecontext ./internal/state ./internal/bridge` covers invalid and lost deltas, duplicate fields, interleaved sessions, character changes, revocations, stale values, prompt selection and the native tool path.
- In Forever, enable only Zone. Send a location question, move across a zone boundary and repeat. Enable equipment, run `/tool get_equipment {}` in the AzerMind chat, disable equipment, and repeat in the same chat. The permission state must change to denied. Restart the companion and resend. Switch to an alt on a different realm, leave character sharing off and verify the prior character never appears. Separately verify an explicitly linked tooltip and a configured guide with automatic character sharing disabled. Actual gameplay, capture latency, optional addon data and live provider accounts require observation on the player's installation.
