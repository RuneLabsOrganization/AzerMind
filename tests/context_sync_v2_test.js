'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const boot = require('./helpers/grimoire-vm');

// Decode wire bytes independently of the Lua encoder, including range copies.
function packet(wire, baseline = {}) {
  const b = Buffer.from(wire);
  const headerEnd = b.indexOf(10);
  const [schema, type, scope, revision, base, observedAt] = b.subarray(0, headerEnd).toString().split(' ');
  assert.equal(schema, 'AMCTX2');
  const fields = type === 'F' ? {} : { ...baseline };
  let literalBytes = 0;
  for (let i = headerEnd + 1; i < b.length;) {
    const end = b.indexOf(10, i);
    let [key, len] = b.subarray(i, end).toString().split(' ');
    const value = b.subarray(end + 1, end + 1 + Number(len));
    assert.equal(value.length, Number(len));
    i = end + 1 + value.length;
    if (!key.endsWith('@')) {
      fields[key] = value.toString();
      literalBytes += value.length;
      continue;
    }
    key = key.slice(0, -1);
    const previous = Buffer.from(baseline[key]);
    const parts = [];
    for (let cursor = 0; cursor < value.length;) {
      const lineEnd = value.indexOf(10, cursor);
      const op = value.subarray(cursor, lineEnd).toString();
      cursor = lineEnd + 1;
      if (op.startsWith('+')) {
        const size = Number(op.slice(1));
        parts.push(value.subarray(cursor, cursor + size));
        literalBytes += size;
        cursor += size;
      } else {
        assert.match(op, /^=\d+:\d+$/);
        const [from, size] = op.slice(1).split(':').map(Number);
        assert.ok(from + size <= previous.length);
        parts.push(previous.subarray(from, from + size));
      }
    }
    fields[key] = Buffer.concat(parts).toString();
  }
  return { type, scope, revision: Number(revision), base: Number(base), observedAt: Number(observedAt), fields, literalBytes };
}

function setup(t) {
  const vm = boot(t);
  vm.run(`
    allowed = {equipment=true,quests=true,progress=true}
    data = {equipment="Elmo de tecido épico equipado\\nBraçadeiras do sol\\nBotas de couro resistente", quests="123,450",progress="Money: 100 copper; XP: 401"}
    reads = {}; sent = 0
    AzerMind.ContextSettings = function()
      local copy = {}; for k,v in pairs(allowed) do copy[k]=v end
      return copy,true
    end
    AzerMind.InventoryContextMode = function() return "off" end
    AzerMind.GameContext = function(wanted,_,out,schema)
      assert(schema == 2)
      for k in pairs(data) do if wanted[k] then reads[k]=(reads[k] or 0)+1; out[k]=data[k] end end
    end
    AzerMind.SayHello = function() sent=sent+1 end
    function make(id,kind,evidence) return AzerMind.ContextPacket(AzerMindDB,id,kind or 'request',14000,2,evidence) end
  `);
  return vm;
}

test('reputation uses saved consent, faction IDs, absolute points and confirmed deltas', t => {
  const vm = boot(t, undefined, 'AzerMindDB={settings={contextMode="full",inventoryContextMode="off"}}');
  vm.run(`
    assert(not AzerMind.ContextOptions().reputation)
    AzerMind.QuestReputationFactionIDs={21,22,23,24}
    repReads=0; idleEvents=0
    AzerMind.SayHello=function(kind) if kind=="event" then idleEvents=idleEvents+1 end end
    factionRows={
      {factionID=20,name="Cities",isHeader=true,currentStanding=0,reaction=4},
      {factionID=21,name="Booty Bay",currentStanding=0,reaction=4},
      {factionID=24,name="Guild",isHeader=true,isHeaderWithRep=true,currentStanding=9001,reaction=6},
    }
    local hidden={factionID=22,name="Bloodsail",currentStanding=-8700,reaction=1}
    C_Reputation={
      GetNumFactions=function() repReads=repReads+1; return #factionRows end,
      GetFactionDataByIndex=function(index) return factionRows[index] end,
      GetFactionDataByID=function(id) if id==22 then return hidden end end
    }
    function repPacket(id, allow)
      return AzerMind.ContextPacket(AzerMindDB,id,"request",14000,2,nil,allow)
    end
    function legacyRep(allow)
      return AzerMind.ContextPacket(AzerMindDB,50,"request",14000,1,nil,allow)
    end
    AzerMind.SaveContextSettings({}, true, "off")
  `);
  assert.equal(packet(vm.value('repPacket(35,true)')).fields.reputation, undefined);
  vm.run(`
    AzerMind.ShowContextSettings()
    local toggle=AzerMindContextSettings.checks.reputation
    toggle:SetChecked(true); toggle.scripts.OnClick(toggle)
    AzerMindContextSettings.save.scripts.OnClick(AzerMindContextSettings.save)
    assert(AzerMind.ContextOptions().reputation)
  `);
  assert.equal(packet(vm.value('repPacket(36,false)')).fields.reputation, undefined);
  assert.doesNotMatch(vm.value('legacyRep(false)'), /reputation/);
  assert.equal(vm.num('repReads'), 0);
  const initial = packet(vm.value('repPacket(37,true)'));
  assert.equal(initial.fields.reputation, '21\t0\t4\tBooty Bay\n22\t-8700\t1\tBloodsail\n24\t9001\t6\tGuild');
  vm.run(`
    AzerMind.ConfirmContext(37)
    factionRows[2].currentStanding=3123; factionRows[2].reaction=5
    STUB.FireEvent("UPDATE_FACTION")
    AzerMind.FlushContextEvents(1000,2,false,true)
  `);
  assert.equal(vm.num('idleEvents'), 0);
  assert.equal(vm.num('repReads'), 1);
  const changed = packet(vm.value('repPacket(38,true)'), initial.fields);
  assert.match(changed.fields.reputation, /21\t3123\t5\tBooty Bay/);
  vm.run('AzerMind.ConfirmContext(38)');
  assert.equal(packet(vm.value('repPacket(39,true)'), changed.fields).literalBytes, 0);
  assert.match(vm.value('AzerMind.GameContext()'), /Booty Bay \(#21\): 3123/);
  vm.run('AzerMind.SaveContextSettings({},true,"off")');
  assert.equal(packet(vm.value('repPacket(40,true)')).fields.reputation, undefined);
});

test('legacy faction APIs distinguish zero from unobserved and preserve negative points', t => {
  const vm = boot(t);
  vm.run(`
    C_Reputation=nil
    AzerMind.QuestReputationFactionIDs={21,22,23,24}
    GetNumFactions=function() return 1 end
    GetFactionInfo=function() return "Booty Bay", "", 4, 0, 3000, 0, nil,nil,false,nil,nil,nil,nil,21 end
    GetFactionInfoByID=function(id)
      if id==22 then return "Bloodsail", "", 2,-6000,-3000,-4500 end
      if id==23 then error("unknown") end
      if id==24 then return "header", "", 4,0,3000,0,nil,nil,true end
    end
  `);
  assert.equal(vm.value('AzerMind.FactionReputationContext(true)'), '21\t0\t4\tBooty Bay\n22\t-4500\t2\tBloodsail');
  assert.equal(vm.value('AzerMind.ReputationByFactionID(23)'), 'nil');
  vm.run('GetFactionInfo=nil; GetFactionInfoByID=nil');
  assert.equal(vm.value('AzerMind.FactionReputationContext(true)'), 'nil');
  assert.match(vm.value('AzerMind.GameContext({reputation=true})'), /unavailable/);
});

test('only a confirmed base can omit context, idle updates wait for the next request', t => {
  const vm = setup(t);
  const first = packet(vm.value('make(11)'));
  assert.equal(first.type, 'F');
  assert.equal(packet(vm.value('make(12)')).type, 'F');
  vm.run('AzerMind.ConfirmContext(11)');
  const second = packet(vm.value('make(13)'), first.fields);
  assert.equal(second.base, 11);
  assert.equal(second.literalBytes, 0);
  const before = vm.num('reads.equipment');
  vm.run(`
    data.equipment = data.equipment:gsub("épico", "único")
    STUB.FireEvent('PLAYER_EQUIPMENT_CHANGED'); STUB.FireEvent('PLAYER_EQUIPMENT_CHANGED')
    STUB.FireEvent('QUEST_LOG_UPDATE'); data.quests = '123,450,670'
    STUB.FireEvent('PLAYER_MONEY'); data.progress = 'Money: 0 copper; XP: 401'
    AzerMind.FlushContextEvents(1400,2,false)
  `);
  assert.equal(vm.num('reads.equipment'), before);
  assert.equal(vm.num('sent'), 0);
  const changed = vm.value('make(14)');
  assert.doesNotMatch(changed, /Braçadeiras|Botas/);
  assert.equal(vm.num('reads.equipment'), before + 1);
  const update = packet(changed, first.fields);
  assert.equal(update.fields.equipment, vm.value('data.equipment'));
  assert.equal(update.fields.quests, '123,450,670');
  assert.equal(update.fields.progress, 'Money: 0 copper; XP: 401');
  vm.run('AzerMind.ConfirmContext(14); AzerMind.ConfirmContext(12)');
  assert.equal(packet(vm.value('make(15)'), update.fields).base, 14);
  const repair = packet(vm.value("make(15,'repair')"));
  assert.equal(repair.type, 'F');
  assert.deepEqual(repair.fields, update.fields);
});

test('same-name characters have stable isolated scopes and revocation forgets every prior base', t => {
  const vm = setup(t);
  vm.run(`
    UnitGUID=function() return nil end
    UnitName=function() return 'EqualName' end
    realm='Realm A'; GetRealmName=function() return realm end
    AzerMind.BindContextCharacter(AzerMindDB)
  `);
  const a = packet(vm.value('make(20)'));
  vm.run("AzerMind.ConfirmContext(20); realm='Realm B'; AzerMind.BindContextCharacter(AzerMindDB)");
  const b = packet(vm.value('make(21)'));
  assert.equal(b.type, 'F');
  assert.notEqual(b.scope, a.scope);
  vm.run("AzerMind.ConfirmContext(21); realm='Realm A'; AzerMind.BindContextCharacter(AzerMindDB)");
  const back = packet(vm.value('make(22)'), a.fields);
  assert.equal(back.scope, a.scope);
  assert.equal(back.base, 20);
  assert.equal(back.literalBytes, 0);
  vm.run('allowed.equipment=nil; AzerMind.InvalidateContext(); AzerMind.ConfirmContext(22)');
  const revoked = packet(vm.value('make(23)'));
  assert.equal(revoked.type, 'F');
  assert.ok(!Object.hasOwn(revoked.fields, 'equipment'));
  vm.run("AzerMind.ConfirmContext(23); realm='Realm B'; AzerMind.BindContextCharacter(AzerMindDB)");
  assert.equal(packet(vm.value('make(24)')).type, 'F');
});

test('request evidence has its own category and reload only retains fingerprints', t => {
  const vm = setup(t);
  const first = packet(vm.value("make(30,'request','quest evidence secret')"));
  assert.equal(first.fields.evidence, 'quest evidence secret');
  vm.run(`AzerMind.ConfirmContext(30)
    function contains(t, s)
      for k,v in pairs(t) do
        if type(v)=='string' and v:find(s,1,true) then return true end
        if type(v)=='table' and contains(v,s) then return true end
      end
      return false
    end`);
  assert.equal(vm.value("contains(AzerMindDB.contextProfiles,'secret')"), 'false');
  vm.run(fs.readFileSync(path.join(__dirname, '../addon/AzerMind/ContextSync.lua'), 'utf8'));
  vm.run('AzerMind.BindContextCharacter(AzerMindDB)');
  const cleared = packet(vm.value('make(31)'), first.fields);
  assert.equal(cleared.type, 'D');
  assert.equal(cleared.base, 30);
  assert.equal(cleared.literalBytes, 0);
  assert.equal(cleared.fields.evidence, '');
  vm.run('AzerMind.ConfirmContext(31); STUB.now = STUB.now + 301');
  const observed = packet(vm.value('make(32)'), cleared.fields);
  assert.equal(observed.literalBytes, 0);
  const calls = vm.num('reads.progress');
  assert.ok(calls >= 2);
});

test('partial reads and oversized snapshots keep the confirmed observation and recovery carries full data', t => {
  const vm = setup(t);
  const first = packet(vm.value('make(40)'));
  vm.run(`
    AzerMind.ConfirmContext(40)
    local collect = AzerMind.GameContext
    AzerMind.GameContext = function(mask,mode,out,schema)
      collect(mask,mode,out,schema)
      if mask.equipment then out.equipment = 'partial slot'; out._incomplete = {equipment=true} end
      if mask.quests then out.quests = string.rep('x',15000) end
    end
    STUB.FireEvent('PLAYER_EQUIPMENT_CHANGED'); STUB.FireEvent('QUEST_LOG_UPDATE')
    STUB.now=STUB.now+320
  `);
  const next = packet(vm.value('make(41)'), first.fields);
  assert.equal(next.literalBytes, 0);
  assert.deepEqual(next.fields, first.fields);
  const recovery = packet(vm.value('AzerMind.FullContextForOutbox(41)'));
  assert.equal(recovery.type, 'F');
  assert.deepEqual(recovery.fields, first.fields);
  assert.equal(recovery.observedAt, first.observedAt, 'offline recovery preserves the last good sample time');
  assert.equal(packet(vm.value('make(41)'), first.fields).type, 'D');
  const repaired = packet(vm.value("make(41,'repair')"));
  assert.deepEqual(repaired, recovery);
  vm.run('AzerMind.ConfirmContext(41)');
  assert.equal(vm.num('AzerMindDB.contextProfiles[AzerMindDB.contextCharacter].base.times.equipment'), first.observedAt);
  const readsBefore = vm.num('reads.equipment');
  vm.run('STUB.now=STUB.now+1; make(42)');
  assert.equal(vm.num('reads.equipment'), readsBefore + 1, 'a partial scan is retried on the next request');
});

test('reloading a pending v2 question polls the reply without uploading login context', t => {
  const vm = boot(t, undefined, `
    caps = {contextSchema=2,stripProfile=2}
    AzerMind_Inbox = {protocol=caps}
    AzerMindDB = {
      session="s", lastSeq=42, contextCharacter="Player-Testchar", contextScope="abc",
      activeChat="c", chats={{id="c",name="Chat",cwd="",history={},pendingId=42}},
      outbox={id=42,chat="c",session="s",ctx="414d435458322046"},
    }
    captures = {}
    local encode = AzerMind_Codec.Encode
    AzerMind_Codec.Encode = function(id, wire, ...)
      captures[#captures+1] = wire
      return encode(id, wire, ...)
    end
    STUB.onLoadAddOn = function()
      AzerMind_SlotData = {now=time(),protocol=caps,replies=slotReplies or {}}
    end
  `);
  vm.run(`
    AzerMind.IsConnected = function() return true end
    STUB.FireEvent("PLAYER_MONEY"); STUB.FireEvent("QUEST_LOG_UPDATE")
    STUB.Tick(); STUB.RunTimers()
    assert(AzerMindDB.lastSeq == 43 and #captures == 1)
  `);
  const hello = vm.value('captures[1]').split('\x1f');
  assert.equal(hello[4], 'h');
  assert.equal(hello.length, 7);
  vm.run(`
    slotReplies = {{id=42,chat="c",addonSession="s",status="done",text="RELOAD-OK"}}
    STUB.now = STUB.now + 10; STUB.Tick()
    assert(not AzerMindDB.chats[1].pendingId)
    assert(AzerMindDB.chats[1].history[1].text == "RELOAD-OK")
    assert(AzerMindDB.lastSeq == 43)
  `);
});

test('real chat negotiates v2, accepts only its own receipt and repairs the same request before the next chat', t => {
  const vm = boot(t);
  vm.run(`
    AzerMindDB.settings.context=true
    AzerMindDB.settings.contextFields={zone=true, equipment=true}
    AzerMindDB.settings.inventoryContextMode="off"
    local rawEncode = AzerMind_Codec.Encode
    captures={}
    AzerMind_Codec.Encode=function(id,wire,...)
      captures[#captures+1]=wire
      return rawEncode(id,wire,...)
    end
    caps={contextSchema=2,stripProfile=2,version=2,fragmentChecksum='adler32'}
    function nextSlot(replies)
      STUB.onLoadAddOn=function() AzerMind_SlotData={now=time(),contextSchema=1,protocol=caps,replies=replies} end
    end
    function deliver(status,session,applied,text)
      local q = AzerMindDB.outbox
      nextSlot({{id=q.id,chat=q.chat,status=status,session=session,contextApplied=applied,text=text}})
      AzerMind.Send("")  -- read the next slot via the pending chat
    end
    STUB.RunTimers(); nextSlot({{session=AzerMindDB.session,id=AzerMindDB.lastSeq,status="hello-ack"}}); STUB.now=STUB.now+6; STUB.Tick()
    AzerMind.GearQuestionContext=function() return "\\n\\n--- Addon gear observations ---\\nUnchanged buff." end
    AzerMind.ActionBarQuestionContext=function() end
    AzerMind.RouteQuestionContext=function() end
    assert(AzerMind.IsConnected())
  `);
  function outgoing(id) {
    const records = vm.value('captures[#captures]').split('\x1e').map(r => r.split('\x1f'));
    const fields = records.find(r => Number(r[2]) === id);
    assert.ok(fields, 'question present in real strip record');
    assert.ok(fields[4].split(';').includes('c'));
    return { wire: fields[6], text: fields[7] };
  }
  const submit = text => { vm.run(`AzerMind.Send(${JSON.stringify(text)})`); return vm.num('AzerMindDB.outbox.id'); };
  const firstId = submit('check gear');
  const first = outgoing(firstId);
  const full = packet(first.wire);
  assert.equal(full.type, 'F');
  assert.match(full.fields.evidence, /Unchanged buff/);
  assert.equal(first.text, 'check gear');
  assert.equal(Buffer.from(vm.value('AzerMindDB.outbox.ctx'), 'hex').toString(), first.wire);
  vm.run(`deliver('ack','other-addon-session',true)
    assert(not AzerMindDB.contextProfiles[AzerMindDB.contextCharacter].base)
    deliver('ack',AzerMindDB.session,true)
    assert(AzerMindDB.contextProfiles[AzerMindDB.contextCharacter].base.rev == AzerMindDB.outbox.id)
    deliver('done','provider-session',nil,'ok')
    assert(not AzerMindDB.chats[#AzerMindDB.chats].pendingId)
    nextSlot({}); STUB.Tick(); STUB.RunTimers()
    countBeforeIdle=#captures
    STUB.FireEvent('PLAYER_MONEY'); STUB.FireEvent('QUEST_LOG_UPDATE'); STUB.FireEvent('PLAYER_EQUIPMENT_CHANGED')
    STUB.now=STUB.now+12; STUB.Tick(); STUB.RunTimers()
    assert(#captures == countBeforeIdle and not AzerMindStrip.shown)
  `);
  const secondId = submit('check gear again');
  const next = outgoing(secondId);
  const delta = packet(next.wire, full.fields);
  assert.equal(delta.type, 'D');
  assert.equal(delta.base, firstId);
  assert.equal(delta.literalBytes, 0);
  assert.equal(next.text, 'check gear again');
  const persisted = Buffer.from(vm.value('AzerMindDB.outbox.ctx'), 'hex').toString();
  assert.deepEqual(packet(persisted).fields, full.fields);
  vm.run("deliver('context-resync',AzerMindDB.session,nil)");
  assert.equal(vm.num('AzerMindDB.outbox.id'), secondId);
  assert.equal(outgoing(secondId).wire, persisted);
  vm.run("deliver('ack',AzerMindDB.session,true); deliver('done','provider',nil,'second ok')");
  assert.equal(vm.num('AzerMindDB.contextProfiles[AzerMindDB.contextCharacter].base.rev'), secondId);
  assert.equal(vm.value('AzerMindDB.chats[#AzerMindDB.chats].history[#AzerMindDB.chats[#AzerMindDB.chats].history].text'), 'second ok');
  const thirdId = submit('not yet confirmed');
  vm.run("AzerMind.SaveContextSettings({zone=true},true,'off')");
  assert.equal(vm.value('AzerMindDB.outbox'), 'nil');
  const policyId = vm.num('AzerMindDB.lastSeq');
  assert.ok(policyId > thirdId);
  const revoked = packet(outgoing(policyId).wire);
  assert.equal(revoked.type, 'F');
  assert.ok(!Object.hasOwn(revoked.fields, 'equipment'));
  assert.equal(revoked.fields.evidence, '');
  vm.run(`AzerMind.ConfirmContext(${thirdId})`);
  assert.equal(vm.value('AzerMindDB.contextProfiles[AzerMindDB.contextCharacter].base'), 'nil');
});
