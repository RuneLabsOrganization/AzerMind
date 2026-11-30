'use strict';
const test = require('node:test');
const fs = require('node:fs');
const path = require('node:path');
const {lua, lauxlib, lualib, to_luastring, to_jsstring} = require('fengari');
const source = fs.readFileSync(path.join(__dirname, '../addon/AzerMind/SessionXP.lua'), 'utf8');
const assert = require('node:assert/strict');
const boot = require('./helpers/grimoire-vm');
function check(code) {
  const L = lauxlib.luaL_newstate(); lualib.luaL_openlibs(L);
  const run = s => { if (lauxlib.luaL_dostring(L, to_luastring(s)) !== lua.LUA_OK) throw Error(to_jsstring(lua.lua_tostring(L, -1))); };
  try {
    run(`AzerMind = {}; AzerMindDB = {}; xp=100; maximum=1000; level=10; guid="one"
      function UnitXP() return xp end
      function UnitXPMax() return maximum end
      function UnitLevel() return level end
      function UnitGUID() return guid end
      function CreateFrame() return {RegisterEvent=function() end, SetScript=function(_,_,fn) event=fn end} end`);
    run(source);
    run('function Fire(e,a,b) event(nil,e,a,b) end; Fire("PLAYER_LOGIN"); Fire("PLAYER_ENTERING_WORLD",true,false)');
    run(code);
  } finally { lua.lua_close(L); }
}
test('counts gains once, ignores other units, and resets the baseline', () => check(`
  xp=350; Fire("PLAYER_XP_UPDATE","pet"); assert(AzerMindDB.sessionXP.one.total==0)
  Fire("PLAYER_XP_UPDATE","player"); assert(AzerMindDB.sessionXP.one.total==250)
  Fire("PLAYER_XP_UPDATE","player"); assert(AzerMindDB.sessionXP.one.total==250)
  AzerMind.SessionXP.Reset(); assert(AzerMindDB.sessionXP.one.total==0)
  xp=400; Fire("PLAYER_XP_UPDATE","player"); assert(AzerMindDB.sessionXP.one.total==50)
`));
test('level-up counts the old remaining XP and new level progress', () => check(`
  xp=900; Fire("PLAYER_XP_UPDATE","player")
  xp=150; maximum=1200; level=11; Fire("PLAYER_XP_UPDATE","player")
  assert(AzerMindDB.sessionXP.one.total==1050)
  xp=300; Fire("PLAYER_XP_UPDATE","player"); assert(AzerMindDB.sessionXP.one.total==1200)
`));
test('reload and zone changes preserve XP; fresh login and characters reset independently', () => check(`
  xp=300; Fire("PLAYER_XP_UPDATE","player")
  Fire("PLAYER_LOGIN"); Fire("PLAYER_ENTERING_WORLD",false,true)
  assert(AzerMindDB.sessionXP.one.total==200)
  Fire("PLAYER_ENTERING_WORLD",false,false); assert(AzerMindDB.sessionXP.one.total==200)
  guid="two"; Fire("PLAYER_LOGIN"); Fire("PLAYER_ENTERING_WORLD",true,false)
  assert(AzerMindDB.sessionXP.two.total==0 and AzerMindDB.sessionXP.one.total==200)
  guid="one"; Fire("PLAYER_LOGIN"); Fire("PLAYER_ENTERING_WORLD",true,false)
  assert(AzerMindDB.sessionXP.one.total==0)
`));
test('final level transition retains earned XP with zero XP maximum', () => check(`
  xp=0; maximum=0; level=11; Fire("PLAYER_XP_UPDATE","player")
  assert(AzerMindDB.sessionXP.one.total==900)
  Fire("PLAYER_XP_UPDATE","player"); assert(AzerMindDB.sessionXP.one.total==900)
`));
test('main window exposes XP, info tooltip and a working reset menu', t => {
  const vm = boot(t);
  assert.equal(vm.value('AzerMindSessionXP.value:GetText()'), 'XP Gained: 0');
  assert.equal(vm.value('AzerMindSessionXPMenu:IsShown()'), 'false');
  vm.run(`AzerMindSessionXPInfo.scripts.OnEnter(AzerMindSessionXPInfo)
    AzerMindSessionXPActions.scripts.OnClick()
    assert(AzerMindSessionXPMenu:IsShown())
    AzerMindDB.sessionXP[UnitGUID("player")].total=450
    AzerMind.SessionXP.Refresh()`);
  assert.equal(vm.value('AzerMindSessionXP.value:GetText()'), 'XP Gained: 450');
  vm.run('AzerMindSessionXPReset.scripts.OnClick()');
  assert.equal(vm.value('AzerMindSessionXP.value:GetText()'), 'XP Gained: 0');
  assert.equal(vm.value('AzerMindSessionXPMenu:IsShown()'), 'false');
});
