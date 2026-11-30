const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const root = path.resolve(__dirname, '..');
const html = fs.readFileSync(path.join(root, 'guides.html'), 'utf8');
const i18n = fs.readFileSync(path.join(root, 'i18n.js'), 'utf8');
const context = { window: {} };
vm.runInNewContext(fs.readFileSync(path.join(root, 'guides-i18n.js'), 'utf8'), context);
vm.runInNewContext(fs.readFileSync(path.join(root, 'launch-i18n.js'), 'utf8'), context);
const rows = vm.runInNewContext(i18n.slice(i18n.indexOf('  const rows ='), i18n.indexOf('  const dict =')) + '\nrows;', context);
const dict = new Map(rows.map(row => [row[0], row]));

test('every guide text and accessibility label has EN/PT/ES coverage', () => {
  const invariant = new Set(['AzerMind','EN','PT','ES','Addon','Windows','macOS','Linux / Wine','·',
    'Codex · OpenAI','Claude Code · Anthropic','Grok Build · xAI','Antigravity · Google','Hermes Agent · Nous Research']);
  const text = [...html.matchAll(/>([^<>]+)</g)].map(m => m[1].trim()).filter(Boolean);
  const labels = [...html.matchAll(/(?:aria-label|content)="([^"]+)"/g)].map(m=>m[1])
    .filter(s=>!s.startsWith('#')&&!s.includes('width=device-width'));
  for (const key of [...text,...labels]) {
    if (invariant.has(key)) continue;
    assert.ok(dict.has(key), `missing guide translation: ${key}`);
    assert.equal(dict.get(key).length, 3);
    assert.ok(dict.get(key).every(s => typeof s === 'string' && s.length > 0));
  }
});
test('all local guide destinations and assets exist, with valid fragment IDs', () => {
  const home = fs.readFileSync(path.join(root,'index.html'),'utf8');
  for (const page of [html,home]) {
    for (const [,href] of page.matchAll(/(?:href|src)="([^"]+)"/g)) {
      if (/^https?:/.test(href)) continue;
      const [fileWithQuery,hash] = href.split('#');
      const file = fileWithQuery.split('?')[0];
      const target = file ? path.join(root,file) : page === html ? path.join(root,'guides.html') : path.join(root,'index.html');
      assert.ok(fs.existsSync(target), `missing local destination: ${href}`);
      if (hash) assert.ok(fs.readFileSync(target,'utf8').includes(`id="${hash}"`), `missing anchor: ${href}`);
    }
  }
});
test('landing guides cover all platforms and keep source instructions in the advanced section', () => {
  const home = fs.readFileSync(path.join(root,'index.html'),'utf8');
  for (const section of ['windows','macos','linux','agents']) assert.ok(home.includes(`guides.html#${section}`));
  assert.ok(!home.includes('docs/INSTALL-'));
  assert.ok(!home.includes('docs/AGENTS.md'));
  const playerGuide = html.slice(0, html.indexOf('<section class="guide-section" id="advanced"'));
  assert.ok(!playerGuide.includes('npm install'));
  assert.ok(!playerGuide.includes('git clone'));
  assert.ok(html.includes('Guia de pré-lançamento'));
  assert.ok(html.includes('X11'));
  assert.ok(html.includes('docs/INSTALL-WINDOWS.md'));
});
