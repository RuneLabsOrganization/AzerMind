(function (root, factory) {
  const api = factory(typeof module === 'object' && module.exports ? require('./downloads.js') : root.AzerMindDownloads);
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.AzerMindLaunch = api;
})(typeof window !== 'undefined' ? window : globalThis, downloads => {
  'use strict';
  const mediaPath = value => typeof value === 'string' && /^assets\/[a-zA-Z0-9_./-]+\.(mp4|webm|vtt)$/.test(value) && !value.includes('..');
  function demoReady(config = {}) {
    return config.demoVerified === true && mediaPath(config.demoVideoURL) && /\.(mp4|webm)$/.test(config.demoVideoURL) &&
      ['pt','en','es'].every(lang=>mediaPath(config.demoCaptions?.[lang]) && config.demoCaptions[lang].endsWith('.vtt'));
  }
  function validatedTarget(target) {
    if (!target || !['windows','macos','linux'].includes(target.platform) || !['x64','arm64'].includes(target.architecture)) return false;
    if (!/^\d{4}-\d{2}-\d{2}$/.test(target.testedAt || '') || !/^https:\/\//.test(target.evidence || '')) return false;
    const date = new Date(target.testedAt);
    return Number.isFinite(date.getTime()) && date.toISOString().slice(0,10) === target.testedAt;
  }
  function siteURL(value) {
    try {
      const url = new URL(value);
      return url.protocol === 'https:' && !url.username && !url.password && !url.search && !url.hash &&
        !['localhost','127.0.0.1','example.com','example.org'].includes(url.hostname) ? url.href.replace(/\/$/,'') : null;
    } catch { return null; }
  }
  function inspect(config = {}, releases = []) {
    const pending = [];
    if (!downloads.curseForgeURL(config.curseForgeURL)) pending.push('Official CurseForge project URL is missing.');
    if (!siteURL(config.publicSiteURL)) pending.push('Production HTTPS website URL is missing.');
    if (!demoReady(config)) pending.push('Verified real demonstration with PT/EN/ES captions is missing.');
    const stable = releases.filter(r=>r && !r.draft && !r.prerelease)
      .sort((a,b)=>new Date(b.published_at || 0)-new Date(a.published_at || 0));
    const targets = (config.validatedTargets || []).filter(validatedTarget);
    for (const platform of ['windows','macos','linux']) {
      const supported = targets.filter(t=>t.platform===platform);
      if (!supported.length) pending.push(`Clean-install and in-game evidence is missing for ${platform}.`);
      for (const target of supported) {
        if (!downloads.latestCompatible(stable, platform, target.architecture)) pending.push(`Public stable Client package is missing for ${platform}/${target.architecture}.`);
      }
    }
    return { ready:pending.length===0, pending, targets };
  }
  return { mediaPath, demoReady, validatedTarget, siteURL, inspect };
});
