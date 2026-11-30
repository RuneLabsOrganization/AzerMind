'use strict';
const test=require('node:test'),assert=require('node:assert/strict');
const boot=require('./helpers/grimoire-vm');

function copyFixture(t) {
  const vm = boot(t);
  vm.run(`
    clipboardCalls=0
    CopyToClipboard=function() clipboardCalls=clipboardCalls+1; error("restricted") end
    AzerMind.ShowCopy("initial preview")
    AzerMindCopy:Hide()
    AzerMindCopyBox.HighlightText=function(_,start,finish)
      selection=start==0 and finish==0 and "none" or "all"
    end
    function FindButton(frame, label)
      for _,button in ipairs(frame.children) do
        if button:GetText()==label and button.scripts.OnClick then
          return button
        end
      end
      error("Missing button: "..label)
    end
    function ClickButton(frame,label)
      local b=FindButton(frame,label)
      assert(b:IsEnabled(),label.." disabled")
      b.scripts.OnClick(b)
    end
    function ClosePreview()
      AzerMindCopy.closeButton.scripts.OnClick(AzerMindCopy.closeButton)
      assert(not AzerMindCopy:IsShown() and not AzerMindCopyBox:HasFocus())
    end
    function AssertManualCopy(expected)
      assert(AzerMindCopy:IsShown() and AzerMindCopyBox:HasFocus(), "copy dialog not focused")
      assert(AzerMindCopyBox:GetText()==expected, "incorrect copy text")
      assert(selection=="all", "text not selected")
      assert(clipboardCalls==0, "addon called the restricted clipboard API")
      ClosePreview()
    end
  `);
  return vm;
}

test('chat copy actions copy the chosen text and inspecting an attachment preserves the clipboard', t => {
  const vm = copyFixture(t);
  vm.run(`
    local attachment="[Items]\\nEquipped: [Ring] ×1\\n[/Items]\\n\\nCompare"
    AzerMindDB.chats[1].history={{role="user",text=attachment},{role="assistant",text="Use the ring"}}
    AzerMind.Render()
    local bubble=AzerMindContent.children[1]
    bubble.copy.scripts.OnClick(bubble.copy)
    AssertManualCopy(bubble.copyText)
    bubble.attachment.scripts.OnClick(bubble.attachment)
    assert(AzerMindCopy:IsShown() and AzerMindCopyBox:GetText():find("Equipped",1,true))
    assert(selection=="none" and clipboardCalls==0)
    ClosePreview()
    SlashCmdList.AZERMIND("copy")
    AssertManualCopy("Use the ring")
  `);
});

test('catalog and entity menus copy records, entity names and source URLs', t => {
  const vm = copyFixture(t);
  vm.run(`
    local db={npcs={[17]={name="Quest giver"}},items={[279391]={name="Taurajo Headband",npcDrops={17}},[101]={name="No sources"}},quests={}}
    for id=18,26 do db.npcs[id]={name="Vendor "..id} end
    AzerMind.LoadCatalog=function() return db end
    GetCursorPosition=function() return 200,200 end
    UIParent.GetEffectiveScale=function() return 1 end
    AzerMind.ShowSourceBrowser()
    local browser=AzerMindEntityBrowser
    assert(not FindButton(browser,"Copy URL"):IsEnabled())
    browser.search:SetText("Vendor")
    browser.search.scripts.OnTextChanged(browser.search)
    ClickButton(browser,"Copy")
    local copied=AzerMindCopyBox:GetText()
    assert(copied:find("Vendor 18 #18",1,true) and copied:find("Vendor 26 #26",1,true))
    assert(not copied:find("Quest giver",1,true))
    AssertManualCopy(copied)
    AzerMind.ShowSourceBrowser("item",279391)
    ClickButton(browser,"Copy URL")
    AssertManualCopy("https://www.wowhead.com/forever/item=279391")
    AzerMind.ShowSourceBrowser("item",101)
    assert(not FindButton(browser,"Copy"):IsEnabled())
    ClickButton(browser,"Copy URL")
    AssertManualCopy("https://www.wowhead.com/forever/item=101")
    local function OpenMenu()
      AzerMind.ShowEntityMenu("item",279391,"item:279391","[Taurajo Headband]")
    end
    OpenMenu()
    ClickButton(AzerMindEntityMenu,"Copy name")
    AssertManualCopy("Taurajo Headband")
    OpenMenu()
    ClickButton(AzerMindEntityMenu,"Copy Wowhead URL")
    AssertManualCopy("https://www.wowhead.com/forever/item=279391")
    local frame=CreateFrame("ScrollingMessageFrame",nil,browser)
    AzerMind.SetupLinks(frame)
    frame.sources={"Source A","Source B"}
    frame.scripts.OnHyperlinkClick(frame,"azermindsources:1","","LeftButton")
    AssertManualCopy("Source A\\nSource B")
  `);
});

test('instance details open a manual copy dialog above the panel and a readable preview', t => {
  const vm = copyFixture(t);
  vm.run(`
    local record={id=53,name="Example Dungeon",type="Dungeon",location="Coast",level="20-30",source="Local snapshot",bosses={}}
    AzerMind.ShowInstanceDetails(record)
    local panel=AzerMindInstanceDetails
    local summary=AzerMind.InstanceDetails(record)
    panel:SetFrameLevel(600)
    panel.info.scripts.OnClick(panel.info)
    assert(AzerMindCopyBox:GetText():find("Local snapshot",1,true))
    assert(AzerMindCopy:GetFrameLevel()>panel:GetFrameLevel())
    assert(selection=="none" and AzerMindCopyBox:HasFocus())
    local previewText=AzerMindCopyBox:GetText()
    ClickButton(AzerMindCopy,"Select all")
    AssertManualCopy(previewText)
    panel.copy.scripts.OnClick(panel.copy)
    assert(AzerMindCopy:GetFrameLevel()>panel:GetFrameLevel())
    AssertManualCopy(summary)
    assert(panel:IsShown())
  `);
});

test('credits select the text for manual copy and character context opens in reading mode', t => {
  const vm = copyFixture(t);
  vm.run(`
    AzerMind.ShowCreditsSettings()
    local credits=AzerMindCreditsSettings
    ClickButton(credits,"Copy credits")
    AssertManualCopy(credits.creditText)
    CopyToClipboard=nil
    ClickButton(credits,"Copy credits")
    AssertManualCopy(credits.creditText)
    AzerMind.ShowContextSettings()
    ClickButton(AzerMindContextSettings,"Preview")
    assert(AzerMindCopy:IsShown() and selection=="none" and clipboardCalls==0)
    ClosePreview()
  `);
});

test('inventory attachments become inspectable cards while saved context and copy remain intact',t=>{
  const vm=boot(t);
  const original='--- Selected inventory items ---\nInventory snapshot: 2026-11-11 20:21. Only Equipped entries are worn.\nBank: |cffa335ee|Hitem:6265|h[Soul Shard]|h|r ×4 (bank snapshot: yesterday)\n--- End selected inventory items ---\n\nWhat is it for?';
  vm.run(`ORIGINAL=${JSON.stringify(original)}; AzerMindDB.chats[1].history={{role="user",text=ORIGINAL}}; AzerMind.Render(); B=AzerMindContent.children[1]`);
  assert.equal(vm.value('B.body:GetText()'),'What is it for?');
  assert.equal(vm.value('B.attachment:GetText()'),'Soul Shard ×4 · Bank');
  assert.equal(vm.value('B.attachment:IsShown()'),'true');
  assert.equal(vm.value('AzerMindDB.chats[1].history[1].text'),original);
  assert.match(vm.value('B.copyText'),/Inventory snapshot:/);
  vm.run('B.attachment.scripts.OnClick(B.attachment)');
  assert.match(vm.value('AzerMindCopyBox:GetText()'),/Soul Shard/);
  vm.run('AzerMindDB.chats[1].history={{role="assistant",text="Normal response"}}; AzerMind.Render()');
  assert.equal(vm.value('B.attachment:IsShown()'),'false');
});
test('compact item attachments and legacy snapshots share one presentation without losing context',t=>{
  const vm=boot(t);
  const text='[Items]\nEquipped: [Ring] ×1\n[/Items]\n\n--- Selected inventory items ---\nBank: [Shard] ×4 (bank snapshot: yesterday)\n--- End selected inventory items ---\n\nHelp me';
  vm.run(`COMPACT=${JSON.stringify(text)}; V,CARD=AzerMind.PresentMessage('user',COMPACT)`);
  assert.equal(vm.value('V'),'Help me');
  assert.equal(vm.num('CARD.count'),2);
  assert.match(vm.value('CARD.full'),/bank snapshot: yesterday/);
  assert.equal(vm.value("AzerMind.PresentMessage('assistant',COMPACT)"),text);
  assert.equal(vm.value("AzerMind.PresentMessage('user','[Items]\\nEquipped: [Ring] ×1')"),'[Items]\nEquipped: [Ring] ×1');
});
test('incomplete snapshots and assistant-quoted markers are not silently hidden',t=>{
  const vm=boot(t);
  for(const role of ['user','assistant']) {
    const text='--- Selected inventory items ---\nBank: [Soul Shard] ×4';
    assert.equal(vm.value(`AzerMind.PresentMessage(${JSON.stringify(role)},${JSON.stringify(text)})`),text);
  }
});
test('skinned chat controls keep draft, conversation selection, menu and minimize/restore behavior',t=>{
  const vm=boot(t);
  vm.run(`
    AzerMindInput:SetText("My draft")
    FIRST=AzerMindDB.activeChat
    AzerMind.NewChat(); SECOND=AzerMindDB.activeChat
    FIRST_ROW=AzerMindConversationScroll:GetScrollChild().children[1]
    FIRST_ROW.scripts.OnClick(FIRST_ROW,"LeftButton")
  `);
  assert.equal(vm.value('AzerMindDB.activeChat'),vm.value('FIRST'));
  assert.equal(vm.value('FIRST_ROW.grimoireFrame.name'),'conversation-selection');
  vm.run('FIRST_ROW.menu.scripts.OnClick(FIRST_ROW.menu)');
  assert.equal(vm.value('AzerMindChatMenu:IsShown()'),'true');
  vm.run('FIRST_ROW.menu.scripts.OnClick(FIRST_ROW.menu)');
  assert.equal(vm.value('AzerMindChatMenu:IsShown()'),'false');
  vm.run('AzerMindInput:SetText("Keep draft"); AzerMind.Minimize(true)');
  assert.equal(vm.value('AzerMindMini:IsShown()'),'true');
  vm.run('AzerMind.Minimize(false)');
  assert.equal(vm.value('AzerMindInput:GetText()'),'Keep draft');
  assert.equal(vm.value('AzerMindFrame:IsShown()'),'true');
  assert.equal(vm.value('AzerMindInput:HasFocus()'),'true');
});
