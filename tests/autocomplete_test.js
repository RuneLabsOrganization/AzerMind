'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const boot = require('./helpers/grimoire-vm');

const game = `
  local tracked = {questID=1036, title="Avast Ye, Scallywag", level=42}
  local active = {questID=3341, title="Bring the End", level=42}
  C_QuestLog = {
    GetNumQuestLogEntries=function() return 2,2 end,
    GetInfo=function(i) return ({active,tracked})[i] end,
    GetNumQuestWatches=function() return 1 end,
    GetQuestIDForQuestWatchIndex=function(i) if i==1 then return tracked.questID end end,
    GetQuestWatchType=function(id) if id==tracked.questID then return 1 end end,
  }
  function IsQuestWatched(i) return i==2 end
  EQUIPPED = "|cff1eff00|Hitem:9945:0:0:0:0:0:1885:0|h[Abjurer's Sash of Shadow Wrath]|h|r"
  IN_BAG = "|cff1eff00|Hitem:9945:0:0:0:0:0:1886:0|h[Abjurer's Sash of the Owl]|h|r"
  function GetInventoryItemLink(unit,slot) if unit=="player" and slot==6 then return EQUIPPED end end
  C_Container = {
    GetContainerNumSlots=function(bag) return bag==0 and 1 or 0 end,
    GetContainerItemLink=function(bag,slot) if bag==0 and slot==1 then return IN_BAG end end,
  }
  C_Item.GetItemInfo=function(link)
    if type(link)=="string" then return link:match("|h%[(.-)%]|h"),link end
  end
  AzerMindCatalog = {
    manifest={layout=2,version="fixture"}, loaded={}, itemIndex={
      [9945]={id=9945,name="Abjurer's Sash"},
      [279391]={id=279391,name="Taurajo Headband"},
    }, questIndex={
      [1036]={id=1036,name="Avast Ye, Scallywag"},
      [3341]={id=3341,name="Bring the End"},
      [75]={id=75,name="Taurajo Delivery"},
    },
  }
  for i=1,11 do AzerMindCatalog.itemIndex[5000+i]={id=5000+i,name="Practice Sword "..i} end
`;

function composer(t) {
  const vm = boot(t, undefined, game);
  vm.run(`
    local box=AzerMindInput
    function Emit(script,...)
      local fn=box:GetScript(script)
      if fn then fn(box,...) end
      for _,hook in ipairs(box.hooks[script] or {}) do hook(box,...) end
    end
    -- The WoW client reports EditBox cursor positions as byte offsets in raw text.
    function box:GetCursorPosition() return self.byteCursor or #self:GetText() end
    function box:SetCursorPosition(value) self.byteCursor=math.max(0,math.min(value,#self:GetText())) end
    function box:Insert(value)
      local s,pos=self:GetText(),self:GetCursorPosition()
      self:SetText(s:sub(1,pos)..value..s:sub(pos+1))
      self:SetCursorPosition(pos+#value)
      Emit("OnTextChanged",true)
    end
    function TypeAt(before,after)
      box:SetFocus()
      box:SetText(before..(after or ""))
      box:SetCursorPosition(#before)
      Emit("OnTextChanged",true)
      Emit("OnCursorChanged",0,0,1,14)
      STUB.RunTimers()
    end
    function PopupOpen() return AzerMindAutocomplete and AzerMindAutocomplete:IsShown() or false end
    function Only(kind,query) return AzerMind.AutocompleteSearch(kind,query) end
    function Has(rows,id,source)
      for _,r in ipairs(rows) do if r.id==id and r.source==source then return r end end
    end
    function Pick(source)
      for _,button in ipairs(AzerMindAutocomplete.rows) do
        if button:IsShown() and button.entry and button.entry.source==source then
          button.scripts.OnClick(button,"LeftButton");return
        end
      end
      error("no visible source "..source)
    end
  `);
  return vm;
}

test('suggestions combine the quest log and inventory with bounded, type-filtered catalog matches', t => {
  const vm = composer(t);
  vm.run(`
    local idle=Only(nil,"")
    assert(#idle>0 and #idle<=6)
    assert(Has(idle,1036,"Tracked") and Has(idle,9945,"Equipped"))
    for _,r in ipairs(idle) do assert(r.source~="Catalog") end
    local owned=Only("item","Abjurer")
    assert(Has(owned,9945,"Equipped").link:find("1885",1,true))
    assert(Has(owned,9945,"In bags").link:find("1886",1,true))
    assert(not Has(owned,9945,"Catalog"))
    local both=Only(nil,"taurajo")
    assert(Has(both,279391,"Catalog") and Has(both,75,"Catalog"))
    local items=Only("item","taurajo")
    local quests=Only("quest","taurajo")
    assert(#items==1 and items[1].id==279391 and items[1].kind=="item")
    assert(#quests==1 and quests[1].id==75 and quests[1].kind=="quest")
    assert(#Only("item","Practice Sword")==6)
    local selected=Only("quest","bring the end")
    assert(#selected==1 and selected[1].source=="Active" and selected[1].id==3341)
    assert(not STUB.loaded.AzerMind_Data_ItemDetails and not STUB.loaded.AzerMind_Data_QuestDetails)
  `);
});

test('Tab and click insert two exact links at the UTF-8 cursor and preserve the rest of the draft until Enter', t => {
  const vm = composer(t);
  vm.run(`
    TypeAt("Missão: /quest avast"," ou não?")
    assert(PopupOpen(),"quest menu did not open")
    Emit("OnTabPressed")
    local text=AzerMindInput:GetText()
    assert(text:find("^Missão: ") and text:find("|Hquest:1036",1,true) and text:find(" ou não%?$"))
    assert(not text:find("/quest",1,true))
    local prefix=text:sub(1,text:find(" ou não?",1,true)-1)
    TypeAt(prefix.." com /item abjurer"," amanhã?")
    Pick("In bags")
    ANSWER=AzerMindInput:GetText()
    assert(ANSWER:find(prefix,1,true)==1 and ANSWER:find("|Hitem:9945",1,true) and ANSWER:find("1886",1,true))
    assert(ANSWER:find(" amanhã%?$") and not ANSWER:find("/item",1,true))
    assert(not AzerMind.SettingsState().pendingId)
    local chatID=AzerMindDB.activeChat
    AzerMind.NewChat("Other")
    AzerMind.SwitchChat(chatID)
    assert(AzerMindInput:GetText()==ANSWER)
    AzerMind.IsConnected=function() return true end
    Emit("OnEnterPressed")
    assert(AzerMind.SettingsState().pendingId)
    local text=AzerMind.SettingsState().history[#AzerMind.SettingsState().history].text
    assert(text:find("Avast Ye",1,true) and text:find("Sash of the Owl",1,true))
    assert(text:find("1036",1,true) and text:find("9945",1,true))
  `);
});

test('arrows navigate, Escape dismisses, Shift+Enter adds a line and Enter inserts before sending', t => {
  const vm = composer(t);
  vm.run(`
    TypeAt("/")
    assert(PopupOpen())
    local initial=AzerMindAutocomplete.selected
    Emit("OnArrowPressed","DOWN")
    assert(AzerMindAutocomplete.selected~=initial)
    Emit("OnArrowPressed","UP")
    assert(AzerMindAutocomplete.selected==initial)
    Emit("OnEscapePressed")
    assert(not PopupOpen() and AzerMindInput:HasFocus() and AzerMindInput:GetText()=="/")
    Emit("OnEscapePressed")
    assert(not AzerMindInput:HasFocus())
    TypeAt("/item taur")
    IsShiftKeyDown=function() return true end
    Emit("OnEnterPressed")
    assert(AzerMindInput:GetText()=="/item taur\\n" and not AzerMind.SettingsState().pendingId)
    TypeAt("/quest bring")
    assert(PopupOpen())
    IsShiftKeyDown=function() return false end
    AzerMind.IsConnected=function() return true end
    Emit("OnEnterPressed")
    assert(not AzerMind.SettingsState().pendingId and not PopupOpen() and AzerMindInput:HasFocus())
    assert(AzerMindInput:GetText():find("|Hquest:3341",1,true))
    Emit("OnEnterPressed")
    assert(AzerMind.SettingsState().pendingId)
    local text=AzerMind.SettingsState().history[#AzerMind.SettingsState().history].text
    assert(text:find("[Bring the End]",1,true) and text:find("quest 3341",1,true) and not text:find("/quest bring",1,true))
  `);
});

test('Enter inserts the highlighted result at the cursor and waits for the latest query', t => {
  const vm = composer(t);
  vm.run(`
    AzerMind.IsConnected=function() return true end
    TypeAt("Compare /item Abjurer"," com esta peça")
    Emit("OnArrowPressed","DOWN")
    local link=AzerMindAutocomplete.rows[2].entry.link
    Emit("OnEnterPressed")
    assert(AzerMindInput:GetText()=="Compare "..AzerMindTheme.PaperText(link).." com esta peça" and not AzerMind.SettingsState().pendingId)
    assert(AzerMindInput:GetText():find("|cff246021|Hitem:",1,true))
    TypeAt("/item taur")
    local b=AzerMindInput
    b:SetText("/quest bring"); b:SetCursorPosition(#b:GetText()); Emit("OnTextChanged",true)
    Emit("OnEnterPressed")
    STUB.RunTimers()
    assert(b:GetText():find("|cff765013|Hquest:3341",1,true) and not PopupOpen() and not AzerMind.SettingsState().pendingId)
    TypeAt("/quest unknown-xyz")
    Emit("OnEnterPressed")
    assert(b:GetText()=="/quest unknown-xyz" and not AzerMind.SettingsState().pendingId)
    Emit("OnEscapePressed"); Emit("OnEnterPressed")
    assert(AzerMind.SettingsState().pendingId)
  `);
});

test('pasted paths, fractions, native commands and URL slashes leave the composer alone', t => {
  const vm = composer(t);
  for (const text of ['https://', 'https://example.org/taurajo', '10/10', 'foo/item', '/tool', '/tool search_quests {}']) {
    vm.run('TypeAt(...)', text);
    assert.equal(vm.value('PopupOpen()'), 'false', text);
    assert.equal(vm.value('AzerMindInput:GetText()'), text);
  }
  vm.run('assert(not AzerMind.SettingsState().pendingId)');
});

test('vertical native key events select exactly one row and retain the insertion point', t => {
  const vm = composer(t);
  vm.run(`
    TypeAt("Compare /item Practice Sword"," please")
    local menu=AzerMindAutocomplete
    local b=AzerMindInput
    local cursor=b:GetCursorPosition()
    Emit("OnKeyDown","DOWN")
    Emit("OnArrowPressed","DOWN")
    assert(menu.selected==2 and menu.rows[2].indicator:IsShown())
    b:SetCursorPosition(0)
    Emit("OnCursorChanged",0,0,1,14)
    assert(b:GetCursorPosition()==cursor)
    Emit("OnArrowPressed","UP")
    Emit("OnKeyDown","UP")
    assert(menu.selected==1)
    Emit("OnKeyDown","DOWN")
    local id=menu.rows[2].entry.id
    Emit("OnEnterPressed")
    assert(b:GetText():find("|Hitem:"..id.."|h",1,true) and b:GetText():find(" please$"))
    assert(not PopupOpen() and not AzerMind.SettingsState().pendingId)
  `);
});

test('typing in a hurry or leaving the composer cannot insert an obsolete suggestion', t => {
  const vm = composer(t);
  vm.run(`
    TypeAt("/quest avast")
    assert(PopupOpen())
    AzerMindInput:SetText("/item taur")
    AzerMindInput:SetCursorPosition(#AzerMindInput:GetText())
    Emit("OnTextChanged",true)
    STUB.RunTimers()
    assert(PopupOpen() and AzerMindAutocomplete.rows[1].entry.id==279391)
    AzerMindInput:ClearFocus()
    Emit("OnEditFocusLost")
    STUB.RunTimers()
    assert(not PopupOpen() and AzerMindInput:GetText()=="/item taur")
    assert(not AzerMind.SettingsState().pendingId)
  `);
});

test('character suggestions still work when the optional catalog cannot load', t => {
  const vm = composer(t);
  vm.run(`
    AzerMindCatalog=nil
    C_AddOns.LoadAddOn=function(name) error("catalog unavailable: "..name) end
    TypeAt("Onde faço /quest bring")
    assert(PopupOpen() and AzerMindAutocomplete.rows[1].entry.id==3341)
    Emit("OnTabPressed")
    assert(AzerMindInput:GetText():find("|Hquest:3341",1,true))
    assert(not AzerMind.SettingsState().pendingId)
  `);
});

test('repeated native cursor notifications cannot postpone the same quest lookup indefinitely', t => {
  const vm = composer(t);
  vm.run(`
    AzerMindCatalog.questIndex[7028]={name="Twisted Evils",id=7028}
    local now, timers, searches=0,{},0
    C_Timer.After=function(delay,callback) table.insert(timers,{at=now+delay,callback=callback}) end
    local search=AzerMind.AutocompleteSearch
    AzerMind.AutocompleteSearch=function(...) searches=searches+1; return search(...) end
    local b=AzerMindInput
    b:SetFocus(); b:SetText("/quest Twist"); b:SetCursorPosition(#b:GetText())
    Emit("OnTextChanged",true)
    for frame=1,35 do
      now=frame/120
      Emit("OnCursorChanged",90,0,1,14)
      local due=timers; timers={}
      for _,timer in ipairs(due) do
        if timer.at<=now then timer.callback() else table.insert(timers,timer) end
      end
    end
    assert(PopupOpen(),"cursor notifications starved the menu")
    assert(searches==1 and AzerMindAutocomplete.rows[1].entry.id==7028)
    Emit("OnTabPressed")
    assert(b:GetText():find("|Hquest:7028",1,true) and not AzerMind.SettingsState().pendingId)
  `);
});

test('a row click retains the drawn token when the edit box loses focus and resets its caret', t => {
  const vm = composer(t);
  vm.run(`
    TypeAt("Posso fazer /quest bring"," agora?")
    local row=AzerMindAutocomplete.rows[1]
    local b=AzerMindInput
    b:ClearFocus()
    b:SetCursorPosition(0)
    Emit("OnEditFocusLost")
    row.scripts.OnClick(row,"LeftButton")
    STUB.RunTimers()
    local draft=b:GetText()
    assert(draft:find("^Posso fazer ") and draft:find("|Hquest:3341",1,true) and draft:find(" agora%?$"))
    assert(b:HasFocus() and not PopupOpen() and not AzerMind.SettingsState().pendingId)
    TypeAt("/quest bring")
    b:ClearFocus()
    Emit("OnEditFocusLost")
    b:SetText("outro rascunho")
    row.scripts.OnClick(row,"LeftButton")
    STUB.RunTimers()
    assert(b:GetText()=="outro rascunho" and not PopupOpen() and not b:HasFocus())
  `);
});
