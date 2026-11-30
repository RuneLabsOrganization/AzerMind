'use strict';

// Exercise the same addon files and Go binary selected for the local candidate.
// WoW's SavedVariables write and slot-loading APIs are the simulated boundaries.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {spawn, spawnSync} = require('node:child_process');
const {setTimeout: delay} = require('node:timers/promises');
const boot = require('./helpers/grimoire-vm');

async function check(binary, addons, root) {
  const saved = path.join(root, 'AzerMind.lua');
  const config = path.join(root, 'config.json');
  const folder = path.join(addons, 'AzerMind');
  const inbox = path.join(folder, 'Inbox.lua');
  const slot = path.join(addons, 'AzerMind_S001', 'Inbox.lua');
  const agents = Object.fromEntries(['claude', 'codex', 'grok', 'agy', 'hermes']
    .map(name => [name, {path: path.join(root, 'absent-provider.exe')}]));
  fs.mkdirSync(root, {recursive: true});
  fs.writeFileSync(config, JSON.stringify({
    addonDir: addons, inboxFile: inbox, savedVariablesFile: saved,
    agent: 'codex', agents, defaultCwd: root, slots: 32, actMax: 3,
    presenceMax: 4, presenceIntervalMs: 60000, pollMs: 40, capture: {enabled: false}
  }));
  function command(...args) {
    const result = spawnSync(binary, ['--config', config, ...args], {encoding: 'utf8', timeout: 15000, windowsHide: true});
    assert.equal(result.status, 0, result.error?.message || result.stderr);
  }
  command('--install-slots');
  command('--inject', '/tool');
  const cleanup = [];
  const vm = boot({after: fn => cleanup.push(fn)}, folder,
    'STUB.epoch=' + (Math.floor(Date.now()/1000) - 1000));
  vm.run('STUB.onLoadAddOn=function()\n'+fs.readFileSync(slot, 'utf8')+'\nend; STUB.Tick()');
  // Seed Inbox.lua was rendered by the actual binary. Setting the zone and
  // character options exercises persistent consent rather than a synthetic packet.
  vm.run('AzerMindDB.settings.context = true; AzerMindDB.settings.contextMode="basic"; AzerMindDB.settings.contextFields=nil; AzerMindDB.settings.inventoryContextMode="off"');
  vm.run(`
    local options = AzerMind.ContextOptions()
    options.reputation = true
    AzerMindDB.settings.contextFields = options
    FACTION = {name="Bloodsail Buccaneers", factionID=87, reaction=4, currentStanding=2950, isHeader=false}
    C_Reputation = {
      GetNumFactions=function() return 1 end,
      GetFactionDataByIndex=function(index) if index==1 then return FACTION end end,
      GetFactionDataByID=function(id) if id==87 then return FACTION end end,
    }
  `);
  vm.run(`local encode = AzerMind_Codec.Encode
    AzerMind_Codec.Encode=function(id, payload)
      TEST_PIXEL_PAYLOAD=payload
      return encode(id,payload)
    end`);
  const child = spawn(binary, ['--managed', '--config', config], {windowsHide: true, stdio: ['pipe','ignore','pipe']});
  const exited = new Promise((resolve, reject) => { child.on('exit', resolve); child.on('error', reject); });
  let errors = '';
  child.stderr.setEncoding('utf8').on('data', data => { errors = (errors + data).slice(-2000); });
  try {
    async function send(question, viaSavedVariables = false) {
      vm.run('AzerMind.Send(...)', question);
      assert.notEqual(vm.value('AzerMind.SettingsState().pendingId'), 'nil', 'Player question did not start');
      const requestID = vm.num('AzerMindDB.outbox.id');
      let wire;
      if (viaSavedVariables) {
        // Changing consent paints the priority policy update first. Exercise the
        // persisted full request while that update is still awaiting a receipt.
        wire = Buffer.from(vm.value('AzerMindDB.outbox.ctx'), 'hex').toString('utf8');
      } else {
        const records = vm.value('TEST_PIXEL_PAYLOAD').split('\x1e').map(row => row.split('\x1f'));
        const record = records.find(fields => Number(fields[2]) === requestID);
        assert.ok(record && record.length === 8, 'Expected a complete context request in a pixel frame');
        wire = record[6];
      }
      // Replay the context bytes actually rendered for capture through the
      // other supported bridge input. The persisted fallback is always full.
      const ctxHex = Buffer.from(wire).toString('hex');
      const outbox = vm.value(`(function()
        local lines={}
        for k,v in pairs(AzerMindDB.outbox) do
          if k=="ctx" then v="${ctxHex}" end
          table.insert(lines, "["..string.format("%q",k).."] = "..(type(v)=="string" and string.format("%q",v) or tostring(v)))
        end
        return 'AzerMindDB = { ["outbox"] = {'..table.concat(lines,",")..'} }'
      end)()`);
      fs.writeFileSync(saved + '.tmp', outbox);
      fs.renameSync(saved + '.tmp', saved);
      let seen = '';
      for (let i = 0; i < 120; i++) {
        if (child.exitCode !== null) throw Error('Bridge stopped: ' + errors);
        const data = fs.readFileSync(slot, 'utf8');
        if (data !== seen) {
          seen = data;
          vm.run('STUB.onLoadAddOn=function()\n'+data+'\nend; AzerMind.Send("")');
          if (vm.value('AzerMind.SettingsState().pendingId') === 'nil') {
            const message = vm.value('(function() local h=AzerMind.SettingsState().history; return h[#h].text end)()');
            return {wire, message};
          }
        }
        await delay(50);
      }
      throw Error('Timed out waiting for the installed bridge: ' + errors);
    }
    const first = await send('/tool get_location {}');
    assert.match(first.wire, /^AMCTX2 F /);
    assert.match(first.message, /Duskwood/);
    const second = await send('/tool get_location {}');
    assert.match(second.wire, /^AMCTX2 D [^\n]+\n$/);
    assert.match(second.message, /Duskwood/);
    vm.run('STUB.zone="Elwynn Forest"; STUB.subzone="Goldshire"; STUB.FireEvent("ZONE_CHANGED_NEW_AREA")');
    const changed = await send('/tool get_location {}');
    assert.match(changed.wire, /^AMCTX2 D /);
    assert.doesNotMatch(changed.wire, /Testchar/);
    assert.match(changed.message, /Elwynn Forest/);
    const lookup = await send('/tool search_quests {"query":"Avast Ye, Scallywag"}');
    const quest = JSON.parse(lookup.message).data.find(row => row.minimumReputation?.factionID === 87);
    assert.equal(quest.minimumReputation.points, 3000);
    assert.equal(quest.maximumReputationExclusive.factionID, 21);
    assert.equal(quest.maximumReputationExclusive.points, -6000);
    const readReputation = async () => JSON.parse((await send('/tool get_reputation {"factionID":87}')).message);
    const before = await readReputation();
    assert.equal(before.status, 'current');
    assert.equal(quest.minimumReputation.points - before.data.points, 50);
    vm.run('FACTION.currentStanding=3000; FACTION.reaction=5; STUB.FireEvent("UPDATE_FACTION")');
    assert.equal((await readReputation()).data.points, quest.minimumReputation.points);
    const missing = JSON.parse((await send('/tool get_reputation {"factionID":21}')).message);
    assert.equal(missing.status, 'unavailable');
    vm.run('local opts=AzerMind.ContextOptions(); opts.reputation=false; AzerMind.SaveContextSettings(opts,true)');
    const revoked = await send('/tool get_reputation {"factionID":87}', true);
    assert.doesNotMatch(revoked.wire, /Bloodsail|\nreputation /);
    assert.deepEqual(JSON.parse(revoked.message), {status:'denied'});
    console.log('PASS installed addon and Go client: context reuse, event updates, quest reputation limits, unknown faction and revoked sharing.');
  } finally {
    child.stdin.on('error', () => {});
    child.stdin.end('{"version":1,"command":"stop"}\n');
    const timeout = setTimeout(() => child.kill(), 4000);
    try { await exited; } finally { clearTimeout(timeout); for (const fn of cleanup) fn(); }
  }
}

check(...process.argv.slice(2)).catch(error => { console.error(error); process.exitCode = 1; });
