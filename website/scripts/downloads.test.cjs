const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');
const { detectPlatform, classify, selectAsset, curseForgeURL } = require('../downloads.js');
const asset = name => ({ name, size: 1024, browser_download_url: `https://github.com/example/releases/download/v1/${name}` });

test('OS hints and fallback suggest desktop platforms', () => {
  assert.equal(detectPlatform({ userAgentData: { platform: 'Windows' } }), 'windows');
  assert.equal(detectPlatform({ userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15)' }), 'macos');
  assert.equal(detectPlatform({ userAgent: 'Mozilla/5.0 (X11; Linux x86_64)' }), 'linux');
  assert.equal(detectPlatform({ userAgentData: { platform: 'macOS' } }), 'macos');
  assert.equal(detectPlatform({}), '');
});
test('phones, iPad desktop mode and unknown systems never become desktop downloads', () => {
  for (const nav of [
    { userAgent: 'Mozilla/5.0 (Linux; Android 15)' },
    { userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS)' },
    { userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X)', platform: 'MacIntel', maxTouchPoints: 5 },
    { userAgentData: { platform: 'Linux', mobile: true } },
    { userAgent: 'Something unknown' },
  ]) assert.equal(detectPlatform(nav), '');
});
test('platform and architecture must match; x64 is never inferred', () => {
  const win = asset('AzerMind-client-windows-x64-v1.exe');
  const mac = asset('AzerMind-client-macos-arm64-v1.dmg');
  const linux = asset('AzerMind-companion-linux-amd64-v1.tar.gz');
  const release = { assets: [win, mac, linux] };
  assert.equal(selectAsset(release, 'windows', 'x64'), win);
  assert.equal(selectAsset(release, 'macos', 'arm64'), mac);
  assert.equal(selectAsset(release, 'linux', 'x64'), linux);
  assert.equal(selectAsset(release, 'windows', 'arm64'), null);
  assert.equal(selectAsset(release, 'macos'), null);
  assert.equal(selectAsset(release, ''), null);
  assert.equal(selectAsset(undefined, 'linux', 'x64'), null);
});
test('universal works without an architecture; native installer wins for explicit choice', () => {
  const universal = asset('AzerMind-client-darwin-universal2-v1.dmg');
  const native = asset('AzerMind-client-macos-arm64-v1.dmg');
  assert.equal(selectAsset({ assets: [universal, native] }, 'macos'), universal);
  assert.equal(selectAsset({ assets: [universal, native] }, 'macos', 'arm64'), native);
});
test('addon, source, checksums, ambiguous names and unsafe URLs cannot be client packages', () => {
  for (const name of ['AzerMind-addon-windows-x64.zip', 'AzerMind-client-source-windows-x64.zip',
    'AzerMind-client-windows.exe', 'other-client-linux-arm64.zip',
    'AzerMind-client-windows-linux-x64.zip', 'AzerMind-client-linux-x64-arm64.zip',
    'AzerMind-client-linux-x64.sha256']) assert.equal(classify(asset(name)), null, name);
  assert.equal(classify({ ...asset('AzerMind-client-windows-x64.exe'), browser_download_url: 'javascript:alert(1)' }), null);
});
test('CurseForge requires an exact HTTPS addon project URL', () => {
  assert.equal(curseForgeURL(null), null);
  assert.equal(curseForgeURL('https://www.curseforge.com/wow/addons/example'), 'https://www.curseforge.com/wow/addons/example');
  for (const url of ['https://curseforge.com', 'https://evil.test/wow/addons/example',
    'http://curseforge.com/wow/addons/example', 'https://www.curseforge.com/wow/addons/example?redirect=evil']) assert.equal(curseForgeURL(url), null);
});
test('new labels are present in all three languages and source access remains available', () => {
  const website = path.resolve(__dirname, '..');
  const i18n = fs.readFileSync(path.join(website, 'i18n.js'), 'utf8');
  const rowsStart = i18n.indexOf('  const rows =');
  const rowsEnd = i18n.indexOf('  const dict =');
  const translationContext = { window: {} };
  vm.runInNewContext(fs.readFileSync(path.join(website,'launch-i18n.js'),'utf8'), translationContext);
  const rows = vm.runInNewContext(i18n.slice(rowsStart, rowsEnd) + '\nrows;', translationContext);
  const dict = new Map(rows.map(row => [row[0], row]));
  const script = fs.readFileSync(path.join(website, 'script.js'), 'utf8');
  for (const key of [...script.matchAll(/\bt\('([^']+)'\)/g)].map(m => m[1])) {
    assert.ok(dict.has(key), `missing translation: ${key}`);
    assert.ok(dict.get(key).every(value => typeof value === 'string' && value.length), key);
  }
  assert.equal(dict.get('Começar a usar')[1], 'Get started');
  assert.equal(dict.get('Sistema operacional')[2], 'Sistema operativo');
  const html = fs.readFileSync(path.join(website, 'index.html'), 'utf8');
  assert.ok(!html.includes('npm install'));
  assert.ok(!html.includes('git clone'));
  assert.ok(html.includes('Código aberto no GitHub'));
});

async function launchPage(releases, { error = false, curseforge = null, fetcher = null } = {}) {
  function element(value = '') {
    return { value, textContent: '', attrs: {}, handlers: {},
      classList: { toggle() {} },
      setAttribute(key, val) { this.attrs[key] = val; },
      removeAttribute(key) { delete this.attrs[key]; },
      removeAttributeCalls: [],
      addEventListener(key, fn) { this.handlers[key] = fn; },
    };
  }
  const ids = ['client-download','addon-download','release-notice','download-platform',
    'download-architecture','addon-label','addon-subtitle','platform-hint',
    'release-subtitle','release-tag','hero-version','client-label','client-subtitle',
    'changelog-version','changelog-date','changelog-source','changelog-link','refresh-releases','arm64-option'];
  const nodes = Object.fromEntries(ids.map(id => [id, element()]));
  for (const id of ['client-download','addon-download']) nodes[id].href = 'must-be-cleared';
  // Model native removeAttribute('href') for stale-link regression coverage.
  for (const node of Object.values(nodes)) {
    node.removeAttribute = function (key) { delete this.attrs[key]; if (key === 'href') delete this.href; };
  }
  const channels = ['stable','prerelease'].map(channel => ({ ...element(), dataset: { channel } }));
  const events = {};
  const window = {
    AzerMindDownloads: require('../downloads.js'),
    AzerMindDistribution: { curseForgeURL: curseforge },
    AzerMindI18n: { t: key => key, locale: 'pt-BR' },
    addEventListener: (key, fn) => { events[key] = fn; },
  };
  const document = { getElementById: id => nodes[id] || null, querySelectorAll: () => channels };
  const context = { window, document, navigator: { userAgent: 'Windows NT' },
    AbortController, Intl, setTimeout, clearTimeout,
    fetch: async () => { if (fetcher) return fetcher(); if (error) throw new Error('offline'); return { ok: true, json: async () => releases }; },
  };
  vm.runInNewContext(fs.readFileSync(path.resolve(__dirname,'../script.js'),'utf8'), context);
  await new Promise(resolve => setImmediate(resolve));
  return { nodes, channels, window, events };
}
test('page enables only real compatible links and clears stale links after platform changes', async () => {
  const win = asset('AzerMind-client-windows-x64-v1.exe');
  const page = await launchPage([{ tag_name:'v1', assets:[win], prerelease:false }],
    { curseforge:'https://www.curseforge.com/wow/addons/example' });
  const { nodes, events, window } = page;
  assert.equal(nodes['download-platform'].value, 'windows');
  assert.equal(nodes['client-download'].href, undefined); // CPU was not guessed.
  nodes['download-architecture'].value = 'x64';
  nodes['download-architecture'].handlers.change();
  assert.equal(nodes['client-download'].href, win.browser_download_url);
  assert.equal(nodes['addon-download'].href, 'https://www.curseforge.com/wow/addons/example');
  nodes['download-platform'].value = 'linux';
  nodes['download-platform'].handlers.change();
  assert.equal(nodes['client-download'].href, undefined);
  assert.equal(nodes['client-download'].attrs['aria-disabled'], 'true');
  window.AzerMindI18n.t = key => `translated:${key}`;
  events['azermind:languagechange']();
  assert.equal(nodes['download-platform'].value, 'linux');
  assert.equal(nodes['download-architecture'].value, 'x64');
  assert.ok(nodes['release-notice'].textContent.startsWith('translated:'));
});
test('Stable/Beta stay separate; missing CurseForge, empty API and errors never offer source as Client', async () => {
  const betaAsset = asset('AzerMind-client-macos-universal-v2.dmg');
  const page = await launchPage([{tag_name:'v2-beta', assets:[betaAsset], prerelease:true}]);
  page.nodes['download-platform'].value = 'macos';
  page.nodes['download-platform'].handlers.change();
  assert.equal(page.nodes['client-download'].href, undefined);
  page.channels[1].handlers.click();
  assert.equal(page.nodes['client-download'].href, betaAsset.browser_download_url);
  assert.equal(page.nodes['addon-download'].href, undefined);
  for (const error of [false,true]) {
    const empty = await launchPage([], { error });
    assert.equal(empty.nodes['client-download'].href, undefined);
    assert.equal(empty.nodes['addon-download'].href, undefined);
    assert.match(empty.nodes['release-notice'].textContent, error ? /Não foi possível/ : /Ainda não há/);
  }
});
test('retry recovers from failure without losing OS, CPU or channel', async () => {
  let calls = 0;
  const file = asset('AzerMind-client-linux-arm64-v1.tar.gz');
  const page = await launchPage([], { fetcher: async () => {
    if (++calls === 1) throw new Error('offline');
    return { ok: true, json: async () => [{ tag_name:'v1-beta', prerelease:true, assets:[file] }] };
  }});
  assert.equal(page.nodes['refresh-releases'].textContent, 'Tentar novamente');
  page.nodes['download-platform'].value = 'linux';
  page.nodes['download-architecture'].value = 'arm64';
  page.channels[1].handlers.click();
  await page.nodes['refresh-releases'].handlers.click();
  assert.equal(calls, 2);
  assert.equal(page.nodes['client-download'].href, file.browser_download_url);
  assert.equal(page.nodes['download-platform'].value, 'linux');
  assert.equal(page.nodes['download-architecture'].value, 'arm64');
  assert.equal(page.nodes['refresh-releases'].disabled, false);
});
test('refresh ignores duplicate requests while a query is in flight', async () => {
  let calls = 0, finish;
  const page = await launchPage([], { fetcher: () => {
    calls++;
    return new Promise(resolve => { finish = resolve; });
  }});
  await page.nodes['refresh-releases'].handlers.click();
  assert.equal(calls, 1);
  assert.equal(page.nodes['refresh-releases'].disabled, true);
  finish({ ok:true, json:async()=>[] });
  await new Promise(resolve=>setImmediate(resolve));
  assert.equal(page.nodes['refresh-releases'].disabled, false);
});
