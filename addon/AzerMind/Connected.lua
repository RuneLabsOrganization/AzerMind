-- Optional integrations are queried only from a player action or an open tooltip.
local function Read(fn, ...)
    if type(fn) ~= "function" then return end
    local ok, a, b = pcall(fn, ...)
    if ok then return a, b end
end

local function ValidID(value)
    return type(value) == "number" and value >= 1 and value <= 2147483647 and value == math.floor(value)
end

local function PreviewText(text, limit)
    if #text <= limit then return text end
    local nextByte = limit + 1
    while nextByte > 1 and text:byte(nextByte) >= 128 and text:byte(nextByte) < 192 do
        nextByte = nextByte - 1
    end
    return text:sub(1, nextByte - 1)
end

function AzerMind.SyndicatorItemSummary(id)
    local api = Syndicator and Syndicator.API
    if type(api) ~= "table" or not ValidID(id) then return end
    local info = Read(api.GetInventoryInfoByItemID, id, true, true)
    local current = Read(api.GetCurrentCharacter)
    if type(info) ~= "table" or type(info.characters) ~= "table" or type(current) ~= "string" then return end
    for _, entry in ipairs(info.characters) do
        if type(entry) == "table" and type(entry.character) == "string" and type(entry.realmNormalized) == "string" then
            local fullName = entry.character .. "-" .. entry.realmNormalized
            if fullName == current and (entry.bags == 0 or ValidID(entry.bags)) and (entry.bank == 0 or ValidID(entry.bank)) then
                return ("Syndicator (last recorded, age unknown): bags %d, bank %d"):format(entry.bags, entry.bank)
            end
        end
    end
end

function AzerMind.AtlasLootDropRate(npcID, itemID)
    local api = AtlasLoot and AtlasLoot.Data and AtlasLoot.Data.Droprate
    if type(api) ~= "table" or not ValidID(npcID) or not ValidID(itemID) then return end
    local value = Read(api.GetData, api, npcID, itemID)
    local rate = tonumber(value)
    if type(rate) == "number" and rate > 0 and rate <= 100 then
        return ("AtlasLootClassic table: %g%% drop rate (snapshot, age unknown)"):format(rate)
    end
end

local tomtomMarks = {}

function AzerMind.RemoveTomTomMark(id)
    local mark = tomtomMarks[id]
    tomtomMarks[id] = nil
    if mark and TomTom then Read(TomTom.RemoveWaypoint, TomTom, mark) end
end

function AzerMind.SetTomTomMark(id, title, point)
    if not TomTom then return end
    AzerMind.RemoveTomTomMark(id)
    local mark = Read(TomTom.AddWaypoint, TomTom, point[1], point[2] / 100, point[3] / 100, {
        title = "AzerMind #" .. id .. " - " .. title, from = "AzerMind", persistent = false, silent = true,
    })
    -- AddWaypoint can return an existing user's pin at the same location.
    if type(mark) == "table" and mark.from == "AzerMind" then tomtomMarks[id] = mark end
end

local cursorCategories = { item = "inventory", spell = "spells", quest = "quests", npc = "quests" }
local function Allowed(kind)
    local options, enabled = AzerMind.ContextSettings()
    if not enabled then return false end
    if kind == "item" then return AzerMind.InventoryContextMode() ~= "off" end
    return options[cursorCategories[kind]] == true
end

local function CursorEntity()
    local tip = GameTooltip
    if tip and Read(tip.IsShown, tip) then
        local itemName, itemLink = Read(tip.GetItem, tip)
        local id = type(itemLink) == "string" and tonumber(itemLink:match("item:(%d+)"))
        if ValidID(id) then return "item", id, itemName end
        local spellName, spellID = Read(tip.GetSpell, tip)
        if ValidID(spellID) then return "spell", spellID, spellName end
        local owner = Read(tip.GetOwner, tip)
        if owner and type(owner.quest) == "table" and ValidID(owner.questId) then
            return "quest", owner.questId, owner.quest.title
        end
        local data = Read(tip.GetTooltipData, tip)
        if type(data) == "table" and Enum and Enum.TooltipDataType and Enum.TooltipDataType.Quest
            and data.type == Enum.TooltipDataType.Quest and ValidID(data.id) then
            return "quest", data.id, Read(C_QuestLog and C_QuestLog.GetTitleForQuestID, data.id)
        end
    end
    local guid = Read(UnitGUID, "mouseover")
    local id = type(guid) == "string" and tonumber(guid:match("^Creature%-%d+%-%d+%-%d+%-%d+%-(%d+)%-"))
    if ValidID(id) then return "npc", id, Read(UnitName, "mouseover"), guid end
end

local function Notice(message)
    print("|cff8fc9df[AzerMind]|r " .. message)
end

local function ConsentHint(kind)
    return "Enable " .. cursorCategories[kind] .. " in context settings to share the " .. kind .. " under the cursor."
end

function AzerMind.AskCursor()
    local kind, id, name, guid = CursorEntity()
    if not kind then Notice("Hover an item, spell, quest or NPC first."); return false end
    if not Allowed(kind) then Notice(ConsentHint(kind)); return false end
    local chat = AzerMind.SettingsState()
    if not chat then return false end
    name = type(name) == "string" and PreviewText(name:gsub("[|%[%]%c]", " "), 120) or (kind .. " #" .. id)
    local draft = ("Cursor %s: [[%s:%d:%s]]"):format(kind, kind, id, name)
    if guid and Questie and Questie.API and Questie.API.isReady then
        local icon = Read(Questie.API.GetQuestObjectiveIconForUnit, guid)
        if type(icon) == "string" and icon ~= "" then draft = draft .. " (Questie currently marks this NPC as a quest objective.)" end
    end
    AzerMind.Toggle(true)
    return AzerMind.AppendQuestDraft("What should I know about this " .. kind .. " in WoW Forever?\n" .. draft, chat.id)
end

-- A staged draft can survive a reconnect or a reload after consent changes.
function AzerMind.CursorDraftIssue(text)
    for kind in ("\n" .. text):gmatch("\nCursor (%a+): %[%[") do
        if cursorCategories[kind] and not Allowed(kind) then return ConsentHint(kind) .. " Or remove its Cursor line." end
    end
end

local toolLabels = {
    get_character = "Checking character", get_equipment = "Checking gear", get_inventory = "Checking inventory",
    get_quests = "Checking quest log", get_location = "Checking location", search_items = "Looking up items",
    search_quests = "Looking up quests", get_dungeon = "Looking up dungeon", compare_items = "Comparing items",
    search_guides = "Checking guides", get_reputation = "Checking reputation",
}

function AzerMind.ToolActivityLabel(line)
    local action, server, name = line:match("^(tool[%a ]*): ([%w_-]+)%.([%w_]+)$")
    if not name then name = line:match("^mcp__azermind__([%w_]+)$"); server = "azermind"; action = "tool" end
    if not name then return end
    if action == "tool failed" then return "Tool call failed" end
    if action == "tool finished" then return "Tool call finished" end
    if action == "tool cancelled" then return "Tool call stopped" end
    if action == "tool" then return (server == "azermind" and toolLabels[name]) or "Using a tool" end
end

function AzerMind.SearchChatHistory(chat, term)
    local options = {}
    for i = #chat.history, 1, -1 do
        local entry = chat.history[i]
        local message = AzerMind.CopyMessage(entry.role, entry.text)
        if message ~= "" then
            options[#options + 1] = {
                key = tostring(i), label = entry.role .. " - " .. PreviewText(message:gsub("%s+", " "), 140):gsub("|", "||"),
                searchText = (entry.role .. " " .. message):lower(), message = message,
            }
        end
    end
    if #options == 0 then Notice("This chat has no messages yet."); return end
    AzerMind.Toggle(true)
    AzerMindTheme.ShowChoiceMenu(AzerMindFrame, options, nil, function(option)
        AzerMind.ShowCopy(option.message, "Chat history", AzerMindFrame)
    end, "Find a message in this chat", term)
end
