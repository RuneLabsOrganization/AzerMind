'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const P = require('../bridge/protocol');
const fixture = require('./fixtures/transport-v2.json');
const { lua, lauxlib, lualib, to_luastring, to_jsstring } = require('fengari');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const { execFileSync } = require('node:child_process');

test('reload fallback publishes one provider reply across slots and ignores a replay after restart', t => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'azermind-transport-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const source = path.join(__dirname, '../bridge');
  for (const name of fs.readdirSync(source).filter(name => name.endsWith('.js'))) {
    fs.copyFileSync(path.join(source, name), path.join(dir, name));
  }
  const addonDir = path.join(dir, 'addons');
  fs.mkdirSync(path.join(addonDir, 'AzerMind'), { recursive: true });
  fs.writeFileSync(path.join(addonDir, 'AzerMind/AzerMind.toc'), '## Interface: 16001\n');
  const savedVariablesFile = path.join(dir, 'SavedVariables.lua');
  const text = Buffer.from('private-prompt-fixture').toString('hex');
  const rule = Buffer.from('Bash(private-tool-rule)').toString('hex');
  fs.writeFileSync(savedVariablesFile, 'AzerMindDB = { ["outbox"] = { ["id"] = 1, ["bench"] = true, ["session"] = "privatetoken", ["chat"] = "c1", ["text"] = "' + text + '", ["allow"] = "' + rule + '" } }');
  const fakeProvider = path.join(dir, 'codex-fixture.js');
  fs.writeFileSync(fakeProvider, [
    "require('node:fs').appendFileSync('calls', '1');",
    "process.stdin.resume();",
    "process.stdin.on('end', () => {",
    "console.error('private-provider-stderr');",
    "console.log(JSON.stringify({type:'thread.started', thread_id:'fixture'}));",
    "console.log(JSON.stringify({type:'item.completed', item:{type:'agent_message',text:'PONG'}}));",
    "console.log(JSON.stringify({type:'turn.completed'})); });"
  ].join('\n'));
  const config = { agent: 'codex', agents: { codex: { path: fakeProvider, permissionMode: 'default' } },
    defaultCwd: dir, addonDir, savedVariablesFile, slots: 2, actMax: 2, presenceMax: 4,
    capture: { enabled: false }, timeoutMs: 5000 };
  fs.writeFileSync(path.join(dir, 'config.json'), JSON.stringify(config));
  const execute = (...args) => execFileSync(process.execPath, args, { cwd: dir, encoding: 'utf8', timeout: 15000 });
  execute('install-slots.js');
  const first = execute('bridge.js', '--project', dir, '--once');
  for (const name of ['AzerMind', 'AzerMind_S001', 'AzerMind_S002']) {
    const body = fs.readFileSync(path.join(addonDir, name, 'Inbox.lua'), 'utf8');
    assert.match(body, /status = "done"/);
    assert.match(body, /providerMs = \d+/);
    const times = body.match(/receivedAtMs = (\d+), readyAtMs = (\d+)/);
    assert.ok(times && Number(times[1]) > 0 && Number(times[2]) >= Number(times[1]));
    assert.match(body, /text = "PONG"/);
    assert.match(body, /fragmentChecksum = "adler32"/);
  }
  const second = execute('bridge.js', '--project', dir, '--once');
  assert.equal(fs.readFileSync(path.join(dir, 'calls'), 'utf8'), '1');
  const log = fs.readFileSync(path.join(dir, 'bridge.log'), 'utf8');
  for (const privateValue of ['private-prompt-fixture','private-tool-rule','private-provider-stderr','privatetoken','PONG',dir]) {
    assert.ok(!(first + second + log).includes(privateValue), 'private value appeared in operating logs');
  }
});

test('capture diagnostic text and ambiguous game accounts stay private', t => {
  const { captureDiagnostic, savedVariablesFile } = require('../bridge/input-transport');
  for (const key of ['info', 'warn', 'error']) {
    assert.ok(!captureDiagnostic({ [key]: 'attached to private-title' }).includes('private-title'));
  }
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'azermind-account-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  assert.equal(savedVariablesFile(root), '');
  const accounts = path.join(root, 'WTF', 'Account');
  fs.mkdirSync(path.join(accounts,'One'), { recursive:true });
  assert.equal(savedVariablesFile(root), path.join(accounts,'One','SavedVariables','AzerMind.lua'));
  fs.mkdirSync(path.join(accounts,'Two'));
  assert.equal(savedVariablesFile(root), '');
});

test('Lua fragments with a negotiated record checksum reach Node once and intact', () => {
  const vm = lauxlib.luaL_newstate();
  lualib.luaL_openlibs(vm);
  const codec = fs.readFileSync(path.join(__dirname, '../addon/AzerMind/Codec.lua'), 'utf8');
  assert.equal(lauxlib.luaL_dostring(vm, to_luastring(codec)), lua.LUA_OK);
  const text = fixture.unit.repeat(fixture.repeat);
  const record = [...fixture.fields, text].join('\x1f');
  lua.lua_pushstring(vm, to_luastring(record));
  lua.lua_setglobal(vm, to_luastring('record'));
  function evaluate(source) {
    assert.equal(lauxlib.luaL_dostring(vm, to_luastring(source)), lua.LUA_OK);
    const value = to_jsstring(lua.lua_tostring(vm, -1));
    lua.lua_pop(vm, 1);
    return value;
  }
  assert.equal(evaluate('return AzerMind_Codec.RecordChecksum(record)'), fixture.checksum);
  const chunks = Array.from({ length: fixture.pieces }, (_, i) =>
    evaluate('return AzerMind_Codec.Fragment("Az19",801,record,' + (i + 1) + ',AzerMind_Codec.RecordChecksum(record))'));
  const assemble = P.createStripAssembler();
  assert.equal(assemble(chunks[1]), null);
  assert.equal(assemble(chunks[1]), null);
  assert.equal(assemble(chunks[0]), null);
  const [job] = P.jobsFromStrip(801, assemble(chunks[2]));
  assert.equal(job.text, text);
  assert.equal(job.ctx, 'Level 48');
  const corrupt = chunks.map(c => c.replace(fixture.checksum, '00000000'));
  for (const frame of corrupt) assert.equal(assemble(frame), null);
  for (const frame of chunks) assert.deepEqual(P.jobsFromStrip(801, frame), []); // v1 reader ignores F2
});

function frames(text, session = 'session1', id = 8) {
  const record = [session, 'chat1', id, 'C:/work', 'c;agent=codex', 'Items', 'character context', text].join('\x1F');
  const bytes = Buffer.from(record);
  const count = Math.ceil(bytes.length / 1100);
  return Array.from({ length: count }, (_, i) => ['F1', session, id, i + 1, count, bytes.subarray(i * 1100, (i + 1) * 1100).toString('hex')].join('\x1F'));
}

test('reassembles 48 KB of UTF-8, reordered and repeated, as one complete job', () => {
  const text = 'ação 🧙 '.repeat(3000);
  const parts = frames(text);
  const assemble = P.createStripAssembler();
  for (const part of parts.slice(1).reverse()) {
    assert.equal(assemble(part), null);
    assert.equal(assemble(part), null);
    assert.ok(Buffer.byteLength(part) <= 2392);
  }
  const payload = assemble(parts[0]);
  const jobs = P.jobsFromStrip(8, payload);
  assert.equal(jobs.length, 1);
  assert.equal(jobs[0].text, text);
  assert.equal(jobs[0].ctx, 'character context');
  assert.equal(jobs[0].agent, 'codex');
});

test('independent sessions, expired fragments and unchanged legacy messages', () => {
  const a = frames('a'.repeat(7000));
  const b = frames('b'.repeat(7000), 'other');
  const assemble = P.createStripAssembler();
  assert.equal(assemble('legacy'), 'legacy');
  assert.equal(assemble(a[0], 0), null);
  for (const part of a.slice(1)) assert.equal(assemble(part, 120001), null);
  for (const part of b.slice(1)) assert.equal(assemble(part, 120001), null);
  assert.equal(P.jobsFromStrip(8, assemble(b[0], 120001))[0].text, 'b'.repeat(7000));
  assert.equal(P.jobsFromStrip(8, assemble(a[0], 120001))[0].text, 'a'.repeat(7000));
});

test('rejects malformed fragments and envelopes with mismatched identity', () => {
  const assemble = P.createStripAssembler();
  for (const value of ['F1\x1Fs\x1F1\x1F0\x1F2\x1Faa', 'F1\x1Fs\x1F1\x1F1\x1F10000\x1Faa', 'F1\x1Fs\x1F1\x1F1\x1F2\x1Fxyz']) assert.equal(assemble(value), null);
  const parts = frames('x'.repeat(7000)).map(s => s.replace('F1\x1Fsession1', 'F1\x1Fforged'));
  for (const part of parts) assert.equal(assemble(part), null);
});
