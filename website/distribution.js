/* Set the exact public project URL after CurseForge approval. No guessed slug. */
window.AzerMindDistribution = Object.freeze({
  curseForgeURL: null,
  publicSiteURL: null,
  demoVideoURL: null,
  demoVerified: false,
  demoCaptions: { pt: null, en: null, es: null },
  // Populate only after actual clean-install + in-game validation, not cross-compilation.
  // { platform: 'windows', architecture: 'x64', testedAt: 'YYYY-MM-DD', evidence: 'public URL' }
  validatedTargets: [],
});
