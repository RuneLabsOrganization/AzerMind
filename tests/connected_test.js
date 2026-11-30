'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const boot = require('./helpers/grimoire-vm');
const { codexParser } = require('../bridge/agents');
const { withoutObservations } = require('../bridge/protocol');
const addon = path.join(__dirname, '../addon/AzerMind');

test('binding and slash command preview only the hovered entity and enforce consent again on send', t => {
  const toc = fs.readFileSync(path.join(addon, 'AzerMind.toc'), 'utf8');
  assert.match(toc, /^Connected\.lua\s*$/m);
  const binding = fs.readFileSync(path.join(addon, 'Bindings.xml'), 'utf8')
    .match(/name="AZERMIND_ASK_CURSOR"[^>]*>([\s\S]*?)<\/Binding>/)[1];
  const vm = boot(t);
  vm.run(`
    CHAT = AzerMind.SettingsState()
    AzerMind.InventoryContextMode("off"); AzerMind.SaveContextSettings({},true)
    GameTooltip:Show()
    GameTooltip.GetItem=function() return "Linen Cloth","|Hitem:2589:0|h[Linen Cloth]|h" end
    SlashCmdList.AZERMIND("cursor")
    assert(not CHAT.draft or CHAT.draft=="")
    AzerMind.InventoryContextMode("summary")
  `);
  vm.run(binding);
  assert.match(vm.value('CHAT.draft'), /Cursor item: \[\[item:2589:Linen Cloth\]\]/);
  assert.equal(vm.value('CHAT.pendingId'), 'nil');
  vm.run('ORIGINAL=CHAT.draft; AzerMind.InventoryContextMode("off"); AzerMind.SendFromInput()');
  assert.equal(vm.value('CHAT.draft == ORIGINAL and CHAT.pendingId == nil'), 'true');
  assert.match(vm.value('STUB.prints[#STUB.prints]'), /remove its Cursor line/);
  vm.run(`
    GameTooltip:Hide(); AzerMind.ClearDraft()
    UnitName=function() return "Ash Spider" end
    UnitGUID=function() return "Creature-0-1-2-3-999-00000001" end
    Questie={API={isReady=true,GetQuestObjectiveIconForUnit=function(guid)
      assert(guid=="Creature-0-1-2-3-999-00000001")
      return "quest-icon" end}}
    AzerMind.SaveContextSettings({quests=true},true)
    SlashCmdList.AZERMIND("cursor")
  `);
  assert.match(vm.value('CHAT.draft'), /npc:999:Ash Spider.*Questie/);
  vm.run('AzerMind.ClearDraft(); UnitGUID=function() return "Player-123-123" end; SlashCmdList.AZERMIND("cursor")');
  assert.equal(vm.value('CHAT.draft'), 'nil');
});

test('optional integrations expose only available data, cache age and own waypoints', t => {
  const vm = boot(t);
  vm.run(`
    assert(AzerMind.AtlasLootDropRate(10,20)==nil)
    assert(AzerMind.SyndicatorItemSummary(20)==nil)
    Auctionator={API={v1={GetAuctionPriceByItemID=function(caller,id)
      assert(caller=="AzerMind" and id==20); return 12500 end,
      GetAuctionAgeByItemID=function() return 2 end}}}
    assert(AzerMind.AuctionItemDetails(20,true):find("2 days ago",1,true))
    Auctionator.API.v1.GetAuctionAgeByItemID=function() error("disabled") end
    assert(AzerMind.AuctionItemDetails(20):find("age unknown",1,true))
    AtlasLoot={Data={Droprate={GetData=function(_,npc,item) assert(npc==10 and item==20); return 12.5 end}}}
    assert(AzerMind.AtlasLootDropRate(10,20):find("12.5%",1,true))
    Syndicator={API={GetCurrentCharacter=function() return "Self-Realm" end,
      GetInventoryInfoByItemID=function(id,realm,faction)
        assert(id==20 and realm and faction)
        return {characters={{character="Other",realmNormalized="Realm",bags=100,bank=100},
          {character="Self",realmNormalized="Realm",bags=2,bank=3}}}
      end}}
    assert(AzerMind.SyndicatorItemSummary(20):match("bags 2, bank 3"))
    local removed={}
    TomTom={AddWaypoint=function(_,m,x,y,opts)
      assert(m==7 and x==0.25 and y==0.5 and opts.persistent==false); return opts end,
      RemoveWaypoint=function(_,mark) table.insert(removed,mark) end}
    assert(AzerMindMap.MarkQuest(1,"Quest",{7,25,50}))
    assert(AzerMindMap.MarkQuest(1,"Quest",{7,25,50}))
    AzerMindMap.RemoveQuestMark(1)
    TomTom.AddWaypoint=function() return {from="Player"} end
    AzerMind.SetTomTomMark(1,"Quest",{7,25,50})
    AzerMind.RemoveTomTomMark(1)
    assert(#removed==2)
  `);
});

test('observation redaction respects consent across Node and plain/hex Lua outboxes', t => {
  const vm = boot(t);
  const prompt = 'Cursor item: [[item:10:Hidden]]\nCompare with [[item:2:Explicit]].\nCursor npc: [[npc:11:Private]]\nThanks!';
  const expected = 'Compare with [[item:2:Explicit]].\nThanks!';
  assert.equal(withoutObservations(prompt), expected);
  vm.run('PROMPT=...', prompt);
  assert.equal(vm.value('AzerMind.WithoutObservations(PROMPT)'), expected);
  vm.run('HEX=...', Buffer.from(prompt).toString('hex'));
  assert.equal(vm.value('AzerMind.WithoutObservations(HEX,true)'), Buffer.from(expected).toString('hex'));
  assert.match(vm.value('AzerMind.MessageText("user",PROMPT)'), /Cursor item:/);
});

test('rendered cards keep allowed links, sources and plain fallback; history search opens a local copy', t => {
  const vm = boot(t);
  vm.run(`
    local cards="[[item:2:Cloth]]\\n[[quest:3:Fetch]]\\n[[exec:1:unrecognized]]"
    local rendered=AzerMind.RichMessage("assistant",cards)
    assert(rendered:match("Item  |c%x+|Hitem:2"))
    assert(rendered:match("Quest  |c%x+|Hquest:3:%-1"))
    assert(rendered:find("unrecognized",1,true) and not rendered:find("|Hexec",1,true))
    assert(not AzerMind.RichMessage("assistant","[[item:0:Bad]]"):find("|H",1,true))
    assert(AzerMind.CopyMessage("assistant",cards):find("[Cloth]",1,true))
    local chat=AzerMind.SettingsState()
    chat.history={{role="user",text="Earlier question"},{role="assistant",text="Final reply"},{role="system",text="Third entry"}}
    SlashCmdList.AZERMIND("history")
    local menu=AzerMindChoiceMenu
    menu.search:SetText("FINAL")
    menu.search.scripts.OnTextChanged(menu.search)
    assert(#menu.visible==1)
    menu.rows[1].scripts.OnClick(menu.rows[1])
    assert(AzerMindCopyBox:GetText()=="Final reply" and #chat.history==3 and not chat.pendingId)
    GetCursorPosition=function() return 200,200 end
    UIParent.GetEffectiveScale=function() return 1 end
    AzerMind.ShowEntityMenu("item",2,"item:2","Final")
    for _,row in ipairs(AzerMindEntityMenu.rows) do
      if row:GetText()=="Find in this chat" then row.scripts.OnClick(row) end
    end
    assert(menu.search:GetText()=="Final" and #menu.visible==1)
  `);
});

test('provider MCP progress reaches the pending status without rendering arguments, result or untrusted tool names', t => {
  const vm = boot(t);
  const parser = codexParser();
  const item = { id: 'a', type: 'mcp_tool_call', server: 'azermind', tool: 'search_items', arguments: {q:'private'} };
  for (const [event, changes, caption] of [
    ['item.started', {}, 'Looking up items'],
    ['item.completed', {result:{isError:true}}, 'Tool call failed'],
    ['item.completed', {result:{}}, 'Tool call finished'],
  ]) {
    const {progress} = parser.feed({type:event, item:{...item,...changes}});
    assert.equal(progress.length, 1);
    vm.run('PROGRESS=...', progress[0]);
    assert.equal(vm.value('AzerMind.PendingState({progress=PROGRESS})'), caption);
  }
  assert.equal(vm.value('AzerMind.PendingState({progress="search: query\\nnew text"})'), 'Thinking');
  vm.run(`
    local chat=AzerMind.SettingsState()
    chat.pendingId=97; chat.progress="tool: azermind.get_inventory"
    SlashCmdList.AZERMIND("cancel")
    assert(chat.pendingId==nil and chat.progress==nil)
    assert(chat.history[#chat.history].text:find("Cancellation sent",1,true))
  `);
});
