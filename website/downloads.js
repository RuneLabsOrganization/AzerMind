/* Shared with the Node tests. Detection suggests an OS, never a CPU architecture. */
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.AzerMindDownloads = api;
})(typeof window !== 'undefined' ? window : globalThis, () => {
  'use strict';
  function detectPlatform(nav = {}) {
    const ua = nav.userAgent || '';
    const hint = nav.userAgentData?.platform || '';
    // Android contains Linux; iPad desktop mode can claim to be a Mac.
    if (nav.userAgentData?.mobile || /Android|iPhone|iPad|iPod/i.test(ua) ||
      (/Mac/i.test(hint + ' ' + (nav.platform || '')) && nav.maxTouchPoints > 1)) return '';
    const platform = hint || ua;
    if (/Windows|Win32|Win64/i.test(platform)) return 'windows';
    if (/macOS|Macintosh|Mac OS X/i.test(platform)) return 'macos';
    if (/Linux/i.test(platform)) return 'linux';
    return '';
  }
  function classify(asset) {
    const name = asset?.name || '';
    const url = asset?.browser_download_url || '';
    if (!/^https:\/\//i.test(url) || !/azermind/i.test(name) ||
      !/(?:client|companion|desktop|installer|setup)/i.test(name) ||
      /(?:addon|checksum|sha256|symbols|source)/i.test(name) ||
      !/\.(?:exe|msi|dmg|pkg|zip|tar\.gz|tar\.xz|appimage|deb|rpm)$/i.test(name)) return null;
    const platforms = [];
    if (/(?:^|[-_. ])(?:windows|win32|win64)(?:[-_. ]|$)/i.test(name) || /\.(?:exe|msi)$/i.test(name)) platforms.push('windows');
    if (/(?:^|[-_. ])(?:macos|darwin|osx)(?:[-_. ]|$)/i.test(name) || /\.(?:dmg|pkg)$/i.test(name)) platforms.push('macos');
    if (/(?:^|[-_. ])linux(?:[-_. ]|$)/i.test(name) || /\.(?:appimage|deb|rpm)$/i.test(name)) platforms.push('linux');
    if (platforms.length !== 1) return null;
    const archs = [];
    if (/(?:^|[-_. ])(?:amd64|x64|x86_64)(?:[-_. ]|$)/i.test(name)) archs.push('x64');
    if (/(?:^|[-_. ])(?:arm64|aarch64)(?:[-_. ]|$)/i.test(name)) archs.push('arm64');
    if (/(?:^|[-_. ])(?:universal|universal2)(?:[-_. ]|$)/i.test(name)) archs.push('universal');
    // Unlabelled architecture is not guessed from the browser or the extension.
    if (archs.length !== 1) return null;
    return { asset, platform: platforms[0], architecture: archs[0] };
  }
  function selectAsset(release, platform, architecture = '') {
    if (!platform) return null;
    const matches = (Array.isArray(release?.assets) ? release.assets : []).map(classify).filter(Boolean)
      .filter(item => item.platform === platform &&
        (item.architecture === architecture || item.architecture === 'universal'));
    // Prefer a native installer and the explicitly selected architecture.
    matches.sort((a,b) => {
      const score = item => (item.architecture === architecture ? 10 : 0) +
        (/\.(?:exe|dmg|appimage)$/i.test(item.asset.name) ? 2 : /\.(?:msi|pkg)$/i.test(item.asset.name) ? 1 : 0);
      return score(b) - score(a);
    });
    return matches[0]?.asset || null;
  }
  function curseForgeURL(value) {
    try {
      const url = new URL(value);
      return url.protocol === 'https:' && ['www.curseforge.com','curseforge.com'].includes(url.hostname) &&
        /^\/wow\/addons\/[^/]+\/?$/.test(url.pathname) && !url.search && !url.hash ? url.href : null;
    } catch { return null; }
  }
  function latestCompatible(releases, platform, architecture) {
    for (const release of releases) {
      const asset = selectAsset(release, platform, architecture);
      if (asset) return { release, asset };
    }
    return null;
  }
  return { detectPlatform, classify, selectAsset, curseForgeURL, latestCompatible };
});
