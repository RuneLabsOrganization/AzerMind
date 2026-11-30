# Foundation audit and transport decision

## AZ-001 · 2026-11-27 baseline

The active checkout is `wow-ai`, branch `main`, HEAD `1ef1beb2adf0b8f261a04314dafd1231b225f2f4` (origin/main at inspection). The remote is mateusmaaia/AzerMind-wow. The sibling worktree `azermind-go-companion` at `021e945` contains a separate Windows companion. Work here uses the existing main-branch Go bridge. The sibling worktree was inspected as a source of Windows components.

| Path | Role at baseline | Verification surface |
|---|---|---|
| addon/AzerMind/AzerMind.toc | Interface 16001, session and chat UI, context, settings, items, quests, routes, auction and instance adapters | Lua 5.1 static check, Fengari with game API stubs, then real Forever client |
| addon/AzerMind_Data* | Version 1.0.12, schema 1, layout 2, QuestieDB commit 4d31c10394b11bd133069ecf1662062cdf4d8691, 21,442 items and 5,233 quests | Catalog build, license/coverage manifest, chunk and indexing tests |
| bridge/ | Node CLI adapters, capture helpers for Windows/macOS/X11, multipart job decoder, Inbox and reply slots, transcript/state stores | Node tests, Windows PowerShell pixel-decoder fixtures |
| client-go/ | Go module, CLI entry, capture, state, model choices and five provider drivers | Windows Go tests and executable smoke; race tests on supported CI runners |
| setup.js / tools/ | WoW detection, slot creation, asset verification, release packager with human visual gate | Isolated installation and package inspection. Existing user installation is outside the test prefix |
| website/ | Guides, downloads and product site | Preserve current work and distribution claims until release gates pass |
| tests/ and .github/workflows/test.yml | Node >=22.2, Fengari, luaparse, Windows/Linux CI | At start 349/349 Node tests passed and 16 Windows decoder cases passed |

Initial tracked edits covered AzerMind.lua, the TOC, AGENTS and installation docs, package.json, the Lua stub/VM helper and website files. Untracked work included SessionXP.lua, its three textures, art and tests, backup material and website assets, guides, downloads and QA. The roadmap imported into the checkout had 42 permanent IDs. Three were originally deferred. Node v22.18.0 and Go 1.24.5 were available on Windows amd64. The installed Wow.exe reported 1.60.1.71139. No WoW process was present at inspection. A mock provider measures the bridge separately from real model latency.

## AZ-004 · Sources and licensing

Versions identify observed publications. A license on an addon listing applies to that artifact. The license of a standalone companion or third-party database requires separate verification before redistribution.

| Project | Observed evidence | Decision for AzerMind |
|---|---|---|
| Forever AI Companion | Listed addon 1.10.5, MIT. Project describes a Windows/macOS companion, optional silent voice, screen fallback, reply addons and selection of guide sections. The project explicitly seeks clarification from Blizzard. [Project](https://github.com/lucasmenares/forever-ai-companion) · [Listing](https://www.curseforge.com/wow/addons/forever-ai-companion) | Compare installation and bounded context selection. Keep voice transport outside this implementation. |
| Spellmind | 0.6.7 beta, MIT addon listing. Describes optional Questie/Auctionator, local advice and selectable model providers. [Project](https://github.com/jcouser/spellmind) · [Listing](https://www.curseforge.com/wow/addons/spellmind-ai-companion) | Preserve optional dependencies and a useful local fallback. |
| Wisp | Product site v0.3.2 describes cached auction data, optional integrations and MCP. Addon listing identifies GPLv3. [Site](https://wisp.fedeya.sh/en) · [Addon license](https://www.curseforge.com/wow/addons/wisp-ai) | Keep historical prices labelled. No external implementation imported. |
| Seer | 0.6.0, MIT, Forever 1.60.1. Published changelog describes window reads, screenshot fallback, multi-frame sends and a short-lived tooltip cache. [Versioned release](https://www.curseforge.com/wow/addons/seer/files/9744067) · [License](https://www.curseforge.com/wow/addons/seer/license) | Benchmark the existing capture path and coalesce context events before considering another transport. |

Blizzard's UI policy covers free distribution, visible addon code, client/realm performance and adherence to the game terms. Its third-party software statement addresses client modification and software that bypasses game security. The cited documents do not grant a project-specific approval for the AzerMind companion, silent-voice signaling or reply slots. Record any direct clarification with its date and scope before changing the release decision. [UI policy](https://us.forums.blizzard.com/en/wow/t/ui-add-on-development-policy/24534) · [Third-party software statement](https://us.forums.blizzard.com/en/wow/t/prohibitions-on-third-party-software/2142972)

## ADR-002 · Retain existing transport (AZ-006, AZ-007)

Decision accepted for local engineering on 2026-11-27. At baseline AzerMind draws a pixel strip and samples the client window externally. Calling this simply “taking a screenshot” obscures the difference between periodic region capture and asking WoW to save screenshots to disk. Replies travel through the existing Inbox/slot mechanism. Codec-only timings and the published design of another addon cannot establish in-game latency, frame impact or Blizzard approval.

| Candidate | Direction / constraints | Latency, maintenance and disposition |
|---|---|---|
| Existing region capture and slots | Strip outbound, Inbox/reply addon slots inbound. Current codec, multipart assembly and installed slot capacity bound a session. Needs platform capture helper and a visible, readable region where required. | Keep existing path and fallback. Measure foreground/background, UI scale, refresh, slot exhaustion and FPS in game. |
| WoW screenshot files | Outbound only. Adds encoded full-frame files, disk I/O, cleanup and privacy concerns. Still requires a reply path. | No implementation; latency and FPS unmeasured on this machine. |
| SavedVariables plus Inbox | Existing disk fallback. Outbound changes flush on client persistence (logout/reload); fresh Inbox can be loaded on reload. | Preserve for recovery, legacy clients and deterministic tests. Unsuitable as a promise of interactive streaming. |
| Additional load-on-demand addon slots | Return direction only. Each slot can be loaded once per UI session; installation/restart discovers addons. Reload replenishes the pool. | Retain the installed scheme. No increase in slot count or polling frequency to hide limitations. |
| SAPI/TTS | Potential outbound channel. Requires OS-specific components and still needs a distinct return path. Product documentation reports different requirements on Mac and Windows. | No PoC. Permission, maintenance, accessibility impact and end-to-end latency are unresolved. |

Fallback is the existing record format on the same transport and the Node runtime with its existing setup. Switch runtimes with the first process stopped. Revisit a candidate after written rules clarification, measurements on the same client and a reversible trial with explicit player control. No account interaction, provider login, signed release or external publication forms part of this local audit.
