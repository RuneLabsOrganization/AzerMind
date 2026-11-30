-- Per-character session XP. PLAYER_ENTERING_WORLD distinguishes login from /reload.
local XP = {}
AzerMind.SessionXP = XP
local state, label
local root = "Interface\\AddOns\\AzerMind\\Art\\Grimoire\\"

local function Snapshot()
    state.xp = UnitXP("player") or 0
    state.max = UnitXPMax("player") or 0
    state.level = UnitLevel("player") or 0
end

function XP.Refresh()
    if label then
        label:SetText("XP Gained: " .. BreakUpLargeNumbers(state and state.total or 0))
        label:SetWidth(label:GetStringWidth() + 2)
    end
end

function XP.Reset()
    if not state then return end
    state.total = 0
    Snapshot()
    XP.Refresh()
end

function XP.Sample()
    if not state then return end
    local current, level = UnitXP("player") or 0, UnitLevel("player") or 0
    local gain = current - state.xp
    -- The old level's maximum must be retained until the XP update arrives.
    if level > state.level or current < state.xp then gain = gain + state.max end
    state.total = state.total + math.max(0, gain)
    Snapshot()
    XP.Refresh()
end

function XP.Attach(parent, inset)
    local row = CreateFrame("Frame", "AzerMindSessionXP", parent)
    row:SetSize(256, 24)
    row:SetPoint("TOPLEFT", parent, "TOPLEFT", inset, -65)
    local crystal = row:CreateTexture(nil, "ARTWORK")
    crystal:SetSize(24, 24); crystal:SetPoint("LEFT")
    crystal:SetTexture(root .. "session-xp.tga")
    label = row:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
    label:SetPoint("LEFT", crystal, "RIGHT", 4, 0)
    label:SetJustifyH("LEFT"); label:SetWordWrap(false)
    row.value = label
    local info = CreateFrame("Button", "AzerMindSessionXPInfo", row)
    info:SetSize(22, 22); info:SetPoint("LEFT", label, "RIGHT", 2, 0)
    info:SetNormalTexture(root .. "session-info.tga")
    info:SetScript("OnEnter", function(self)
        GameTooltip:SetOwner(self, "ANCHOR_BOTTOM")
        GameTooltip:SetText("Session XP")
        GameTooltip:AddLine("Total XP gained this session, since login or the last counter reset. /reload keeps the counter.", 0.91, 0.87, 0.78, true)
        GameTooltip:Show()
    end)
    info:SetScript("OnLeave", function() GameTooltip:Hide() end)
    local more = CreateFrame("Button", "AzerMindSessionXPActions", row)
    more:SetSize(24, 24); more:SetPoint("LEFT", info, "RIGHT", 2, 0)
    more:SetNormalFontObject("GameFontNormal")
    more:SetText("...")
    local menu = CreateFrame("Frame", "AzerMindSessionXPMenu", row, "BackdropTemplate")
    menu:SetSize(190, 44); menu:SetPoint("TOPRIGHT", more, "BOTTOMRIGHT", 0, -2)
    menu:SetFrameStrata("TOOLTIP"); menu:EnableMouse(true)
    menu:SetBackdrop({bgFile="Interface\\ChatFrame\\ChatFrameBackground", edgeFile="Interface\\Tooltips\\UI-Tooltip-Border", edgeSize=12})
    menu:SetBackdropColor(0.085, 0.075, 0.058, 1)
    if AzerMindTheme and AzerMindTheme.grimoire then
        AzerMindTheme.Material(menu, "leather"); AzerMindTheme.Panel(menu, "frame-popup", 8)
    end
    local reset = CreateFrame("Button", "AzerMindSessionXPReset", menu)
    reset:SetPoint("TOPLEFT", 10, -10); reset:SetPoint("BOTTOMRIGHT", -10, 10)
    local icon = reset:CreateTexture(nil, "ARTWORK")
    icon:SetSize(22, 22); icon:SetPoint("LEFT"); icon:SetTexture(root .. "session-reset.tga")
    local caption = reset:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
    caption:SetPoint("LEFT", icon, "RIGHT", 6, 0); caption:SetText("Reset session XP")
    reset:SetHighlightTexture("Interface\\QuestFrame\\UI-QuestTitleHighlight", "ADD")
    reset:SetScript("OnClick", function() XP.Reset(); menu:Hide() end)
    more:SetScript("OnClick", function() menu:SetShown(not menu:IsShown()) end)
    if AzerMindTheme then AzerMindTheme.Tooltip(more, "Session XP actions", "Reset the session XP counter.") end
    menu:SetScript("OnUpdate", function(self, dt)
        if self:IsMouseOver() or more:IsMouseOver() then self.away = 0
        else self.away = (self.away or 0) + dt; if self.away > 0.5 then self:Hide() end end
    end)
    menu:SetScript("OnHide", function(self) self.away = 0 end)
    row:SetScript("OnHide", function() menu:Hide() end)
    menu:Hide()
    XP.Refresh()
end

local events = CreateFrame("Frame")
events:RegisterEvent("PLAYER_LOGIN")
events:RegisterEvent("PLAYER_ENTERING_WORLD")
events:RegisterEvent("PLAYER_XP_UPDATE")
events:SetScript("OnEvent", function(_, event, arg1)
    if event == "PLAYER_LOGIN" then
        AzerMindDB.sessionXP = AzerMindDB.sessionXP or {}
        local key = UnitGUID("player") or (GetRealmName() .. ":" .. UnitName("player"))
        state = AzerMindDB.sessionXP[key] or {total=0}
        AzerMindDB.sessionXP[key] = state
        Snapshot(); XP.Refresh()
    elseif event == "PLAYER_ENTERING_WORLD" then
        if arg1 then XP.Reset() end
    elseif event == "PLAYER_XP_UPDATE" and arg1 == "player" then
        XP.Sample()
    end
end)
