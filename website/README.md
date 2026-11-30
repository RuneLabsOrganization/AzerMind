# AzerMind — Official landing page

## Languages

The landing page is fully localized for **English (EN)**, **Português (PT)** and **Español (ES)**. A language switcher appears in the main navigation on desktop and mobile. The browser language is detected for the first visit (English is the fallback), and manual selections are saved locally. You may also use `?lang=en`, `?lang=pt` or `?lang=es` to override the initial language. The translation dictionary is maintained in `i18n.js`, including headings, descriptions, accessibility labels and release notices. Dates and file sizes are formatted for the selected locale. Release notes published by third parties on GitHub remain in their original language.


A complete, responsive, Portuguese-language landing page designed around the **actual AzerMind addon UI** and its leather, parchment, burgundy, ivory, and aged-bronze visual identity.

## Run locally

No bundler or package install required:

```sh
cd website
python3 -m http.server 8080
```

Open <http://localhost:8080>. You can also use `npx serve .`.

## Deploy

Publish the contents of this directory to GitHub Pages, Cloudflare Pages, Netlify, or any static host. The website has no server, cookies, analytics, or signup requirement.

For GitHub Pages in the same repository, copy this directory to `/docs` **only if your existing `/docs` can be moved** (the addon already uses it for documentation). Prefer a dedicated `/website` folder and a Pages deployment workflow instead; do not overwrite the addon documentation. The `website-pages.yml` workflow provided in this package deploys `website/` with GitHub Actions once the files are added at that location.

## Releases and downloads

The player-facing flow is **CurseForge addon → desktop Client → play**. Git/npm setup is no longer on the landing page. Source remains available via the download panel and footer.

- `distribution.js` holds the exact public CurseForge project URL. It is currently `null`: the addon button stays unavailable until an approved URL is configured. Do not invent a slug.
- `downloads.js` suggests Windows/macOS/Linux using browser hints with a user-agent fallback. Mobile devices and unknown systems receive no suggestion. Manual OS selection is always available. CPU architecture is explicitly selected, never inferred from the browser.
- `script.js` reads `https://api.github.com/repos/mateusmaaia/AzerMind-wow/releases?per_page=30`. Stable and Beta stay separate. Only real, named Client assets for the selected system and architecture enable a download. No source ZIP or addon folder is substituted for a Client.
- A universal package may be offered without a CPU choice. Otherwise users select Intel/AMD x64 or ARM64. Language changes preserve that selection.
- Missing packages, empty channels and API failures produce localized status messages; source and all releases remain accessible as secondary links.

Required naming examples (use the actual published version):

- `AzerMind-client-windows-x64-v1.0.0.exe`
- `AzerMind-client-windows-arm64-v1.0.0.exe`
- `AzerMind-client-macos-arm64-v1.0.0.dmg`
- `AzerMind-client-macos-x64-v1.0.0.dmg`
- `AzerMind-client-macos-universal-v1.0.0.dmg`
- `AzerMind-client-linux-x64-v1.0.0.AppImage`
- `AzerMind-client-linux-arm64-v1.0.0.tar.gz`

`companion` may replace `client`; `darwin`, `amd64`, `aarch64` and `universal2` aliases are supported. Supported package extensions: exe, msi, dmg, pkg, zip, tar.gz, tar.xz, AppImage, deb and rpm. Names lacking an explicit architecture or a unique OS are intentionally rejected.

**Publication prerequisites:** configure and verify the public CurseForge URL, publish actual supported Client packages and check the complete install/chat flow on Windows, macOS and Linux. This website change does not build or validate those applications. Do not launch with unavailable distribution buttons. Changelog still uses actual GitHub release notes with the existing repository-history fallback.

Run the download regression checks from the repository root:

```sh
node --test website/scripts/downloads.test.cjs
```

## Visual identity

`assets/addon-screenshot.webp` is derived from the **real user-supplied interface screenshot**, with only the export overlay “Screen Captured” removed. `assets/emblem.webp` and the leather/parchment material originate from that screenshot. Scenic backgrounds are derived from previously approved AzerMind design concepts, rather than being copied from third-party game art. Rebuild instructions are in `scripts/build-assets.py` (which requires the source images in the original creation workspace; the built website does not).

The six `assets/icon-*.webp` feature icons were generated with PixelLab Pixen (128×128, transparent backgrounds) on 2026-11-17 and exported as lossless WebP. The approved scenic backgrounds and genuine addon screenshot are preserved.

## Accessibility and compatibility

Semantic sections, descriptive alt text, keyboard-operable navigation and screenshot dialog, disclosure FAQ, announcement states, contrast-aware components, and reduced-motion support. Desktop, tablet, and mobile responsive layouts. No tracking scripts or external JS libraries. Google Fonts are optional; system fallbacks are supplied.

## Repository and rights

AzerMind repository: <https://github.com/mateusmaaia/AzerMind-wow>

AzerMind is an independent community addon. It is not affiliated with Blizzard Entertainment. This website credits the upstream project and does not bundle third-party game assets.
### Hero banner illustration

The hero background `assets/hero-arcane-library.webp` is an optimized original arcane-library illustration with subtle code motifs. The readable text and UI remain native HTML, above layered CSS gradients rather than baked into the image. The focal point is adjusted for narrow screens. The original screenshot preview is unchanged.


### Living grimoire polish — 2026-11-17

`grimoire.css` layers the cinematic leather/bronze/violet treatment over the original stylesheet. `atmosphere.js` adds one-time scroll reveals, sparse ambient particles, offscreen animation pausing, tab-visibility pausing and a persistent motion control. System reduced-motion preference takes precedence. Without JavaScript, content remains visible. No frameworks or runtime dependencies were added.

Browser validation: EN/PT/ES at 360, 768 and 1440 px, with no horizontal overflow or clipping in the checked navigation, hero copy, feature cards and demo copy. All six icons loaded. Mobile menu opening/closing, screenshot dialog opening/Escape, FAQ disclosure, Stable/Beta switching and particle pause/resume were checked. No browser console errors were captured. Syntax checks passed for all three JS files. This is local validation; no deployment, Lighthouse run or real-device performance measurement was performed.

Evidence: `qa/desktop.jpg`, `qa/features.jpg`, `qa/mobile.jpg`, `qa/responsive-checks.json`. Browser dimensions are emulated, not physical-device testing.

The final CTA uses `assets/final-horde-stronghold.webp`, an original AI-generated Horde-inspired stronghold illustration (built-in image generation, 2026-11-17). Art brief: red canyon fortress, crimson banners, firelight at dusk, quiet central space, no baked-in text. CSS gradients supply the readability overlay; the previous asset is preserved.


### Distribution flow validation — 2026-11-27

Nine Node regression tests passed: desktop/mobile OS suggestions, explicit CPU choice, native/universal package matching, rejection of addon/source/ambiguous packages, valid CurseForge URLs, translations, render integration, stale-link removal, independent Stable/Beta channels, empty releases and fetch failure. Positive package/link tests use fixtures, not published installers.

Browser checks passed for EN/PT/ES at 360, 768 and 1440 px. Manual macOS/ARM64 selection survived all language changes. No document overflow; the existing bronze corner ornament extends 9px beyond the panel, while controls and panel children fit. Windows/x64 and Linux/ARM64 selectors were also exercised. No console errors were captured. The live release query returned no releases in the selected stable channel; the CurseForge URL remains unconfigured. These are pending distribution prerequisites, not completed builds.

Evidence: `qa/downloads-desktop.jpg`, `qa/downloads-mobile.jpg`, `qa/download-language-checks.json`, `qa/download-tests.txt`. No automatic pull, commit, push or deployment was performed. Existing unrelated addon edits were preserved.


### Player guides — 2026-11-27

`guides.html` now provides linked CurseForge, Windows, macOS, Linux/Wine, AI agent preparation, first conversation and troubleshooting sections in EN/PT/ES. `guides.css` reuses the landing’s leather/bronze typography and colors. `guides-i18n.js` supplies guide-only translations to the shared `i18n.js` engine. Language is carried in internal navigation URLs, including when originally selected via `?lang=`.

The landing links to these guides rather than the old Node setup documents. Existing `docs/INSTALL-WINDOWS.md`, `docs/INSTALL-LINUX.md` and `docs/AGENTS.md` are preserved and labelled advanced/source reference. They remain linked under the guide’s advanced section. Official preparation resources: OpenAI Codex CLI, Anthropic Claude Code quickstart, xAI Grok Build overview, Google Antigravity CLI getting started, and Nous Research Hermes installation (consulted 2026-11-27).

The guide explicitly remains pre-launch: it does not claim packaged installation has been tested, invent Client screens or prescribe a final installer format. macOS permissions and Linux X11 notes reflect the current capture scripts, with final package/OS validation still required. Update the instructions and remove the pre-launch status only after installing real release packages and confirming an in-game response on each supported platform.

Validation: 12 tests passed across `scripts/downloads.test.cjs` and `scripts/guides.test.cjs`. These cover translations, local assets and anchors, public-vs-advanced separation, plus the existing download scenarios. Browser checks passed at 360/768/1440 px in PT/EN/ES: no overflow/clipping, language preserved from landing to guides and back, help disclosures opened, no console errors. This is website QA, not real-device or Client installation testing.

Evidence: `qa/guides-desktop.jpg`, `qa/guides-mobile.jpg`, `qa/guide-language-checks.json`, `qa/guide-validation.json`.

```sh
node --test website/scripts/downloads.test.cjs website/scripts/guides.test.cjs
```
