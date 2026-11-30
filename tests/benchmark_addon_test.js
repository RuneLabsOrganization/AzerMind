'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const boot = require('./helpers/grimoire-vm');

test('bench stop opens the report for manual copy; X and Escape release focus', t => {
  const vm = boot(t);
  vm.run(`
    local calls=0
    CopyToClipboard=function() calls=calls+1; error("restricted") end
    SlashCmdList.AZERMIND("bench start")
    SlashCmdList.AZERMIND("bench stop")
    local report=AzerMindCopyBox:GetText()
    assert(report:find("AzerMind benchmark (stopped)", 1, true))
    assert(AzerMindCopy:IsShown() and AzerMindCopyBox:HasFocus())
    AzerMindCopy.closeButton.scripts.OnClick(AzerMindCopy.closeButton)
    assert(not AzerMindCopy:IsShown() and not AzerMindCopyBox:HasFocus())
    SlashCmdList.AZERMIND("bench status")
    assert(AzerMindCopy:IsShown() and AzerMindCopyBox:GetText()==report)
    AzerMindCopyBox.scripts.OnEscapePressed(AzerMindCopyBox)
    assert(not AzerMindCopy:IsShown() and not AzerMindCopyBox:HasFocus())
    assert(calls==0, "bench attempted protected clipboard access")
  `);
});

test('manual messages record observed ACK, final, replay and cancellation separately from FPS', t => {
  const vm = boot(t, undefined, String.raw`
    STUB.sounds[ [[Interface\AddOns\AzerMind\ctl\valid.wav]] ] = true
  `);
  vm.run(`
    local polls=0
    GetFramerate=function() polls=polls+1; return 60 end
    STUB.Tick(); assert(polls==0)
    SlashCmdList.AZERMIND("bench start")
    STUB.now=1001; STUB.Tick()
    AzerMind.IsConnected=function() return true end
    AzerMind.Send("private first question")
    local chat=AzerMind.SettingsState()
    FIRST=chat.pendingId
    local start=AzerMind.Bench.active.rows[FIRST].sentWall * 1000.0
    STUB.sounds[string.format("Interface\\\\AddOns\\\\AzerMind\\\\ack\\\\%03d.wav", ((FIRST-1)%200)+1)]=true
    STUB.now=1002; STUB.Tick()
    assert(AzerMind.Bench.active.rows[FIRST].ack==1000)
    STUB.onLoadAddOn=function()
      AzerMind_SlotData={now=time(), replies={{chat=chat.id,id=FIRST,status="done",text="private first reply",providerMs=1200,
        receivedAtMs=start+1000,readyAtMs=start+2500}}}
    end
    STUB.now=1004; AzerMind.Send("")
    assert(chat.pendingId==nil and AzerMind.Bench.active.rows[FIRST].final==3000)
    AzerMind.Send("private cancelled"); local second=chat.pendingId
    AzerMind.Resend()
    AzerMind.Send("") -- replay from an older slot
    SlashCmdList.AZERMIND("cancel")
    AzerMind.Send("private outstanding")
    STUB.onLoadAddOn=function()
      AzerMind_SlotData={now=time(),replies={{chat=chat.id,id=second,status="error",text="late error"}}}
    end
    AzerMind.Send("")
    SlashCmdList.AZERMIND("bench stop")
    local n=polls; STUB.now=1010; STUB.Tick(); assert(polls==n)
  `);
  const report = vm.value('AzerMindCopyBox:GetText()');
  assert.match(report, /Tracked 3 user requests/);
  assert.match(report, /done 1, errors 0, cancelled 1, no terminal yet 1, no explicit ACK 2/);
  assert.match(report, /Send to explicit ACK \(n=1\): p50 1000.0 ms/);
  assert.match(report, /Send to final .*p95 3000.0 ms/);
  assert.match(report, /Provider turnaround \(paired replies\) \(n=1\): p50 1200.0 ms/);
  assert.match(report, /Addon, queue, bridge and polling \(paired residual\) \(n=1\): p50 1800.0 ms/);
  assert.match(report, /Send to decoded request \(estimate\) \(n=1\): p50 500.0 ms/);
  assert.match(report, /Decoded request to reply ready \(includes provider\) \(n=1\): p50 1500.0 ms/);
  assert.match(report, /Reply ready to addon read \(estimate, includes publishing\) \(n=1\): p50 1000.0 ms/);
  assert.match(report, /Terminal read via signal 0, schedule 0, manual 1, reload inbox 0/);
  assert.match(report, /Retries 1; repeated terminal records observed in snapshots 1; arrivals after cancellation 1/);
  assert.match(report, /FPS (idle|busy).*p5 60.0/);
  assert.doesNotMatch(report, /private|chat:|fixture|Testchar/);
  assert.equal(vm.value('AzerMindDB.benchmark.rows'), 'nil');
});

test('reload measurement restores original send time and distinguishes a final without a separate ACK', t => {
  const vm = boot(t);
  vm.run(`
    AzerMind.IsConnected=function() return true end
    SlashCmdList.AZERMIND("mode reload"); SlashCmdList.AZERMIND("bench start")
    AzerMind.Send("player pressed Enter")
    local chat=AzerMind.SettingsState()
    AzerMind_Inbox={replies={{id=chat.pendingId,chat=chat.id,status="done",text="reply"}}}
    assert(STUB.reloaded and chat.pendingId)
    AzerMind.Bench.active=nil; STUB.now=1005; STUB.FireEvent("PLAYER_LOGIN")
    assert(not chat.pendingId)
    SlashCmdList.AZERMIND("bench stop")
  `);
  const report = vm.value('AzerMindCopyBox:GetText()');
  assert.match(report, /reload: done 1, errors 0, cancelled 0, no terminal yet 0, no explicit ACK 1/);
  assert.match(report, /Send to explicit ACK \(n=0\): unavailable/);
  assert.match(report, /Provider turnaround \(paired replies\) \(n=0\): unavailable/);
  assert.match(report, /Send to decoded request \(estimate\) \(n=0\): unavailable/);
  assert.match(report, /Terminal read via signal 0, schedule 0, manual 0, reload inbox 1/);
  assert.match(report, /p50 5000.0 ms/);
});

test('stage estimates reject incompatible clocks and retain the first read path', t => {
  const vm = boot(t);
  vm.run(`
    SlashCmdList.AZERMIND("bench start")
    local b=AzerMind.Bench
    for id=1,3 do b.Sent(id,"example","pixel",2,0) end
    local wall=time()*1000.0
    STUB.now=STUB.now+3
    b.Event(1,"example","done",50,{receivedAtMs=wall-5000,readyAtMs=wall-4000},"signal")
    b.Event(2,"example","error",nil,{receivedAtMs=wall+250,readyAtMs=wall+100},"schedule")
    b.Event(3,"example","done",nil,{receivedAtMs=wall+1500,readyAtMs=wall+2000},"schedule")
    b.Event(3,"example","done",nil,{},"manual")
    b.active=nil; b.Resume()
    assert(b.active.rows[1].uploadMs==nil and b.active.rows[2].uploadMs==nil)
    assert(b.active.rows[3].processingMs==500 and b.active.rows[3].readPath=="schedule")
    SlashCmdList.AZERMIND("bench stop")
  `);
  assert.match(vm.value('AzerMindCopyBox:GetText()'), /Terminal read via signal 1, schedule 2, manual 0/);
});

test('opt-in storage is bounded, expires, tolerates malformed saved data and ignores controls', t => {
  const vm = boot(t);
  vm.run(`
    local b=AzerMind.Bench
    for _,bad in ipairs({false, 7, {version=0}, {version=1, rows={}}, {version=1,report={}}}) do
      AzerMindDB.benchmark=bad; b.Resume(); assert(not b.active and AzerMindDB.benchmark==nil)
    end
    SlashCmdList.AZERMIND("bench start")
    AzerMind.SayHello(); assert(b.active.count==0)
    for i=1,265 do b.Sent(i,"chat","pixel",10,2) end
    b.Event(1,"chat","done",999999999); assert(b.active.rows[1].provider==nil)
    b.Event(2,"chat","error",-5); assert(b.active.rows[2].provider==nil)
    for i=1,650 do STUB.now=STUB.now+1; GetFramerate=function() return i end; b.Tick(STUB.now,false) end
    assert(#b.active.fps.idle==600 and b.active.count==256 and b.active.excluded==9)
    b.active.nextFPS=nil; b.Resume(); assert(not b.active and AzerMindDB.benchmark==nil)
    SlashCmdList.AZERMIND("bench start"); STUB.now=STUB.now+7201; b.Tick(STUB.now,false)
    assert(not b.active and AzerMindDB.benchmark.report:find("expired",1,true))
  `);
});

test('painted strip measures each record only while visible, across redraws, retries and reloads', t => {
  const vm = boot(t);
  vm.run(`
    local b = AzerMind.Bench
    b.Command("start")
    b.Sent(501, "test", "pixel", 4, 50)
    b.Sent(502, "test", "pixel", 4, 11)
    b.Strip({501, 99}, true, 32, {[99]="connection"})
    STUB.now = STUB.now + 0.125
    b.Strip({501, 502}, true, 48)
    STUB.now = STUB.now + 0.125
    b.Strip(nil, false)
    STUB.now = STUB.now + 3
    b.Strip({501}, true, 25)
    STUB.now = STUB.now + 0.25
    b.Command("status")
    assert(b.active.rows[501].stripMs == 250)
    STUB.FireEvent("PLAYER_LOGOUT")
    STUB.now = STUB.now + 8
    b.Resume()
    assert(b.active.rows[501].stripMs == 500)
    assert(b.active.rows[502].stripMs == 125)
    assert(b.active.rows[501].stripArea == 48)
    b.Slot()
    b.Command("stop")
    b.Resume(); assert(AzerMindDB.benchmark.report)
  `);
  const report = vm.value('AzerMindCopyBox:GetText()');
  assert.match(report, /Strip visible per request \(all pulses\) \(n=2\): p50 125.0 ms, p95 500.0 ms/);
  assert.match(report, /Largest painted frame per request \(n=2\): p50 48.0 px\^2/);
  assert.match(report, /Visible pulses per request \(n=2\): p50 1.0, p95 2.0/);
  assert.match(report, /Strip appearances by record: request 3, context 0, connection 1, control 0, other 0/);
  assert.match(report, /Reply slots consumed: 1/);
});

test('receipt and publication intervals reflect observed records and reject impossible timestamps', t => {
  const vm = boot(t);
  vm.run(`
    local b = AzerMind.Bench
    b.Command("start")
    b.Sent(501, "test", "pixel", 4, 50)
    b.Sent(502, "test", "pixel", 4, 50)
    local start = time() * 1000.0
    STUB.now = STUB.now + 1
    b.Event(501, "test", "ack", nil, {receivedAtMs=start+300, ackReadyAtMs=start+350}, "signal")
    b.Event(502, "test", "ack", nil, nil, "signal")
    STUB.now = STUB.now + 3
    b.Event(501, "test", "done", 950, {receivedAtMs=start+300, readyAtMs=start+2300,
      publishedAtMs=start+2350}, "receipt")
    b.Event(502, "test", "done", 950, {receivedAtMs=start+300, readyAtMs=start+2300,
      publishedAtMs=start+7300}, "schedule")
    b.Command("stop")
  `);
  const report = vm.value('AzerMindCopyBox:GetText()');
  assert.match(report, /First explicit ACK via receipt 1, legacy signal 1/);
  assert.match(report, /Decode to ACK publication start \(n=1\): p50 50.0 ms/);
  assert.match(report, /Terminal read via signal 0, schedule 1, manual 0, reload inbox 0, other 0, receipt probe 1/);
  assert.match(report, /Reply ready to slot\/inbox write start \(n=1\): p50 50.0 ms/);
  assert.match(report, /Slot\/inbox write start to addon read \(estimate\) \(n=1\): p50 1800.0 ms/);
});
