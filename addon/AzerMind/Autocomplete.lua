-- Match only the fragment immediately before the edit cursor. WoW's
-- GetCursorPosition/SetCursorPosition and Lua string offsets count bytes.
local function Reserved(word)
	if word == "item" or word == "quest" then return false end
	return word == "tool" or word == "ai" or word == "azermind"
		or (AzerMind.IsKnownSubcommand and AzerMind.IsKnownSubcommand(word))
		or (hash_SlashCmdList and hash_SlashCmdList["/" .. word:upper()])
end

function AzerMind.AutocompleteToken(text, cursor)
	if type(cursor) ~= "number" or cursor < 1 or cursor > #text then return end
	local prefix = text:sub(1, cursor)
	local slash = prefix:match("^.*()/")
	if not slash or (slash > 1 and not prefix:sub(slash - 1, slash - 1):match("[%s%(]")) then return end
	local linkStart = prefix:match("^.*()|H")
	if linkStart then
		local labelStart = text:find("|h", linkStart + 2, true)
		local labelEnd = labelStart and text:find("|h", labelStart + 2, true)
		if not labelEnd or slash < labelEnd + 2 then return end
	end
	local command = text:match("^%s*/([^%s/]+)")
	if command and Reserved(command:lower()) then return end
	local query = prefix:sub(slash + 1)
	if query:find("[%c|\\/]") or query:match("^%s") then return end
	-- Ignore path components, markup and URLs even with the cursor parked
	-- before their next slash. Adjacent letters after the cursor are draft text.
	if text:sub(cursor + 1, cursor + 1) == "/" then return end
	local head, rest = query:match("^(%S+)%s*(.*)$")
	head = head and head:lower()
	if head == "quest" or head == "item" then return slash, head, rest end
	if head and Reserved(head) then return end
	return slash, nil, query
end

function AzerMind.AttachAutocomplete(input, anchor)
	if input.autocomplete then return end
	local menu = CreateFrame("Frame", "AzerMindAutocomplete", anchor, "BackdropTemplate")
	input.autocomplete = menu
	menu:SetPoint("BOTTOMLEFT", anchor, "TOPLEFT", 0, 4)
	menu:SetPoint("BOTTOMRIGHT", anchor, "TOPRIGHT", 0, 4)
	menu:SetFrameStrata("DIALOG")
	menu:SetFrameLevel(anchor:GetFrameLevel() + 24)
	menu:EnableMouse(true)
	if AzerMindTheme then
		AzerMindTheme.Panel(menu, "frame-popup", 16)
		AzerMindTheme.Material(menu, "leather")
	end
	menu.rows = {}
	menu:Hide()

	local hint = menu:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
	hint:SetPoint("BOTTOMLEFT", menu, "BOTTOMLEFT", 14, 9)
	if anchor.hint then
		menu:HookScript("OnShow", function() anchor.hint:Hide() end)
		menu:HookScript("OnHide", function() anchor.hint:Show() end)
	end
	local revision, updating, queued = 0, false, false
	local drawnText, drawnCursor, dismissedText, dismissedCursor
	local rowHeight = 28

	local function Close()
		revision = revision + 1
		queued = false
		menu:Hide()
		drawnText, drawnCursor = nil, nil
	end

	local function Select(index)
		menu.selected = index
		for i, row in ipairs(menu.rows) do
			row.mark:SetShown(i == index)
			row.indicator:SetShown(i == index)
		end
	end

	local function Accept(index, mouse)
		local row = menu.rows[index]
		local text = input:GetText()
		if not menu:IsShown() or not row or not row.entry or text ~= drawnText then return end
		-- A button mouse-down can blur the edit box and reset its caret before
		-- the click is delivered. The displayed row belongs to the drawn token.
		local cursor = mouse and not input:HasFocus() and drawnCursor or input:GetCursorPosition()
		if cursor ~= drawnCursor then return end
		local first = AzerMind.AutocompleteToken(text, cursor)
		if not first then return end
		local left, right = text:sub(1, first - 1), text:sub(cursor + 1)
		local spacer = (right == "" or not right:match("^[%s%p]")) and " " or ""
		local link = row.entry.link
		if AzerMindTheme and AzerMindTheme.grimoire then link = AzerMindTheme.PaperText(link) end
		local inserted = link .. spacer
		updating = true
		Close()
		input:SetFocus()
		input:SetText(left .. inserted .. right)
		input:SetCursorPosition(#left + #inserted)
		updating = false
		return true
	end

	local function Row(index)
		local row = CreateFrame("Button", nil, menu)
		row:SetPoint("TOPLEFT", menu, "TOPLEFT", 8, -8 - (index - 1) * rowHeight)
		row:SetPoint("TOPRIGHT", menu, "TOPRIGHT", -8, -8 - (index - 1) * rowHeight)
		row:SetHeight(rowHeight)
		row.mark = row:CreateTexture(nil, "BACKGROUND")
		row.mark:SetAllPoints()
		row.mark:SetColorTexture(0.65, 0.41, 0.14, 0.48)
		row.indicator = row:CreateTexture(nil, "ARTWORK")
		row.indicator:SetPoint("TOPLEFT", row, "TOPLEFT", 0, -2)
		row.indicator:SetPoint("BOTTOMLEFT", row, "BOTTOMLEFT", 0, 2)
		row.indicator:SetWidth(3)
		row.indicator:SetColorTexture(1, 0.85, 0.48, 1)
		row.origin = row:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
		row.origin:SetPoint("RIGHT", row, "RIGHT", -8, 0)
		row.nameLabel = row:CreateFontString(nil, "OVERLAY", "GameFontNormal")
		row.nameLabel:SetPoint("LEFT", row, "LEFT", 8, 0)
		row.nameLabel:SetPoint("RIGHT", row.origin, "LEFT", -8, 0)
		row.nameLabel:SetJustifyH("LEFT")
		row.nameLabel:SetWordWrap(false)
		row.nameLabel:SetTextColor(1, 0.96, 0.87)
		row:SetScript("OnEnter", function() Select(index) end)
		row:EnableMouse(true)
		row:RegisterForClicks("LeftButtonDown")
		row:SetScript("OnClick", function(_, button)
			if button == "LeftButton" then Accept(index, true) end
		end)
		menu.rows[index] = row
		return row
	end

	local function Refresh()
		local text, cursor = input:GetText(), input:GetCursorPosition()
		if not input:HasFocus() or (text == dismissedText and cursor == dismissedCursor) then Close(); return end
		if text == drawnText and cursor == drawnCursor then return end
		local first, kind, query = AzerMind.AutocompleteToken(text, cursor)
		if not first then Close(); return end
		local matches = AzerMind.AutocompleteSearch(kind, query)
		drawnText, drawnCursor = text, cursor
		for i, entry in ipairs(matches) do
			local row = menu.rows[i] or Row(i)
			row.entry = entry
			row.nameLabel:SetText(entry.name)
			row.origin:SetText((entry.kind == "item" and "Item" or "Quest") .. " · " .. entry.source)
			row:Show()
		end
		for i = #matches + 1, #menu.rows do
			menu.rows[i].entry = nil
			menu.rows[i]:Hide()
		end
		menu.count = #matches
		Select(1)
		hint:SetText(#matches > 0 and "Enter or Tab to insert  ·  Esc to close" or "No matching items or quests  ·  Esc to close")
		menu:SetHeight(33 + #matches * rowHeight)
		menu:Show()
	end

	local function Schedule()
		if updating or not input:HasFocus() then return end
		local text, cursor = input:GetText(), input:GetCursorPosition()
		if dismissedText == text and dismissedCursor == cursor then return end
		dismissedText, dismissedCursor = nil, nil
		if text == drawnText and cursor == drawnCursor then return end
		if not AzerMind.AutocompleteToken(text, cursor) then Close(); return end
		if menu:IsShown() then Close() end
		-- Refresh reads the latest edit state. An already queued lookup must
		-- run even if layout sends another cursor notification every frame.
		if queued then return end
		revision = revision + 1
		local ticket = revision
		queued = true
		C_Timer.After(0.08, function()
			if revision ~= ticket then return end
			queued = false
			Refresh()
		end)
	end
	input:HookScript("OnTextChanged", Schedule)
	-- A multiline EditBox can also move its native caret for vertical arrows.
	-- Defer the cursor-only refresh so the row navigation can retain the token.
	local arrowCursor
	input:HookScript("OnCursorChanged", function()
		if not updating and input:HasFocus() then
			if arrowCursor and menu:IsShown() and input:GetText() == drawnText then
				if input:GetCursorPosition() ~= arrowCursor then input:SetCursorPosition(arrowCursor) end
			elseif not queued and (input:GetText() ~= drawnText or input:GetCursorPosition() ~= drawnCursor) then
				C_Timer.After(0, Schedule)
			end
		end
	end)
	input:HookScript("OnEditFocusGained", Schedule)
	input:HookScript("OnEditFocusLost", function()
		-- Give a click on a result this input dispatch to complete. A click
		-- elsewhere still dismisses the list without reclaiming its focus.
		C_Timer.After(0, function() if not input:HasFocus() then Close() end end)
	end)
	input:HookScript("OnHide", Close)
	local escape = input:GetScript("OnEscapePressed")
	input:SetScript("OnEscapePressed", function(self)
		if menu:IsShown() or queued then
			local text, cursor = self:GetText(), self:GetCursorPosition()
			if text ~= dismissedText or cursor ~= dismissedCursor then
				dismissedText, dismissedCursor = text, cursor
				Close()
				return
			end
		end
		if escape then escape(self) end
	end)
	local arrow = input:GetScript("OnArrowPressed")
	local previousAltArrowMode
	menu:HookScript("OnShow", function()
		previousAltArrowMode = input:GetAltArrowKeyMode()
		if previousAltArrowMode then input:SetAltArrowKeyMode(false) end
	end)
	local lastDirection, lastSource, lastFrame
	menu:HookScript("OnHide", function()
		if previousAltArrowMode then input:SetAltArrowKeyMode(true) end
		previousAltArrowMode, arrowCursor, lastSource = nil, nil, nil
	end)
	local function Navigate(self, key, source)
		local direction = key and key:upper()
		if direction ~= "UP" and direction ~= "DOWN" then return end
		if not self:HasFocus() or not menu:IsShown() or menu.count == 0 then return end
		-- The client can emit either or both scripts for one vertical arrow.
		-- Repeated keydowns from holding the key should still advance the list.
		local frame = GetTime()
		if lastFrame == frame and lastDirection == direction and lastSource and lastSource ~= source then
			lastSource = nil
			return true
		end
		lastFrame, lastDirection, lastSource = frame, direction, source
		arrowCursor = drawnCursor
		if self:GetCursorPosition() ~= arrowCursor then self:SetCursorPosition(arrowCursor) end
		Select(math.max(1, math.min(menu.count, menu.selected + (direction == "UP" and -1 or 1))))
		C_Timer.After(0, function() arrowCursor = nil end)
		return true
	end
	input:HookScript("OnKeyDown", function(self, key)
		Navigate(self, key, "keydown")
	end)
	input:SetScript("OnArrowPressed", function(self, key)
		if not Navigate(self, key, "arrow") and arrow then arrow(self, key) end
	end)
	local tab = input:GetScript("OnTabPressed")
	input:SetScript("OnTabPressed", function(self)
		Refresh()
		if menu:IsShown() and Accept(menu.selected) then return end
		if tab then tab(self) end
	end)
	local enter = input:GetScript("OnEnterPressed")
	input:SetScript("OnEnterPressed", function(self)
		if not (IsShiftKeyDown and IsShiftKeyDown()) then
			Refresh()
			if menu:IsShown() then
				Accept(menu.selected)
				return
			end
		end
		if enter then enter(self) end
	end)
end
