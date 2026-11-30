-- Character identity stays local. Only the opaque scope crosses the wire.
local keys = {"game","character","zone","position","progress","reputation","quests","talents","professions","skills","spells","equipment","inventory","group","guides"}
-- Explicit, question-scoped evidence gets budget before bulky automatic lists.
local incrementalKeys = {"evidence", unpack(keys)}
local previous, revision, dirty, nextUpdate, boundScope
local observed, pending, bases, invalid = {}, {}, {}, {}
local currentDB, currentCharacter
local MAX_CHARACTERS, MAX_PENDING, REFRESH_SECONDS = 16, 24, 300

local function FactionRecord(modern, classic, key, byID)
	local id, name, points, standing, header, headerWithRep
	if type(modern) == "function" then
		local ok, row = pcall(modern, key)
		if ok and type(row) == "table" then
			id, name, points, standing = row.factionID, row.name, row.currentStanding, row.reaction
			header, headerWithRep = row.isHeader, row.isHeaderWithRep
		end
	end
	if not name and type(classic) == "function" then
		local ok, faction, _, reaction, _, _, value, _, _, isHeader, _, hasRep, _, _, factionID = pcall(classic, key)
		if ok then
			id, name, points, standing = factionID, faction, value, reaction
			header, headerWithRep = isHeader, hasRep
		end
	end
	if byID then
		if id and id ~= key then return end
		id = key
	end
	if type(id) ~= "number" or id <= 0 or type(points) ~= "number" or
		type(name) ~= "string" or name == "" or (header and not headerWithRep) then return end
	return {id=id, name=name:gsub("[%c]", " "), points=points, standing=tonumber(standing) or 0}
end

function AzerMind.ReputationByFactionID(id)
	if type(id) ~= "number" or id <= 0 then return end
	return FactionRecord(C_Reputation and C_Reputation.GetFactionDataByID, GetFactionInfoByID, id, true)
end

function AzerMind.FactionReputationContext(wire)
	local rows, seen = {}, {}
	local function Add(row)
		if row and not seen[row.id] then
			rows[#rows+1] = row
			seen[row.id] = true
		end
	end
	-- The visible list can omit collapsed groups. Query catalog factions by
	-- ID as well so the player never has to rearrange their reputation pane.
	local countAPI = C_Reputation and C_Reputation.GetNumFactions or GetNumFactions
	if type(countAPI) == "function" then
		local ok, count = pcall(countAPI)
		if ok and type(count) == "number" then
			for index = 1, count do
				Add(FactionRecord(C_Reputation and C_Reputation.GetFactionDataByIndex, GetFactionInfo, index, false))
			end
		end
	end
	for _, id in ipairs(AzerMind.QuestReputationFactionIDs or {}) do
		if not seen[id] then Add(AzerMind.ReputationByFactionID(id)) end
	end
	if #rows == 0 then return end
	table.sort(rows, function(a, b) return a.id < b.id end)
	local lines = {}
	if not wire then lines[1] = "Faction reputation (absolute points):" end
	for _, row in ipairs(rows) do
		if wire then
			lines[#lines+1] = string.format("%d\t%d\t%d\t%s", row.id, row.points, row.standing, row.name)
		else
			local label = _G["FACTION_STANDING_LABEL" .. row.standing]
			lines[#lines+1] = string.format("%s (#%d): %d%s", row.name, row.id, row.points, label and (" (" .. label .. ")") or "")
		end
	end
	return table.concat(lines, "\n")
end

local function Trim(entries, limit, rank)
	local count, oldest, oldestRank = 0
	for key, entry in pairs(entries) do
		count = count + 1
		local order = entry[rank] or 0
		if not oldest or order < oldestRank then oldest, oldestRank = key, order end
	end
	if count >= limit then entries[oldest] = nil end
end
local function NewScope()
	return string.format("%x%04x%04x", time() % 0xFFFFFF, math.random(0, 65535), math.random(0, 65535))
end

function AzerMind.BindContextCharacter(db)
	local guid = UnitGUID and UnitGUID("player")
	local name, realm = UnitName("player"), GetRealmName and GetRealmName()
	local identity = guid or (name and realm and (realm .. ":" .. name))
	-- Until identity is available, isolate this login from every earlier one.
	local profiles = db.contextProfiles or {}
	db.contextProfiles = profiles
	local profile = identity and profiles[identity]
	if db.contextScope and db.contextCharacter ~= identity then
		for _, chat in ipairs(db.chats) do chat.resetNext = true end
	end
	if not profile then
		local existing = identity and db.contextCharacter == identity and db.contextScope
		profile = { scope = existing or NewScope() }
		if identity then
			Trim(profiles, MAX_CHARACTERS, "used")
			profiles[identity] = profile
		end
	end
	profile.used = db.lastSeq or 0
	currentDB, currentCharacter = db, profile
	db.contextCharacter, db.contextScope = identity, profile.scope
	boundScope, previous, revision = db.contextScope, nil, nil
	observed, invalid, pending, dirty = {}, {}, {}, nil
end

function AzerMind.InvalidateContext()
	previous, revision = nil, nil
	local db = AzerMindDB
	if db then
		db.contextEpoch = (tonumber(db.contextEpoch) or 0) + 1
		for _, profile in pairs(db.contextProfiles or {}) do profile.base = nil end
	end
	if currentCharacter then currentCharacter.base = nil end
	observed, pending, bases, invalid = {}, {}, {}, {}
end

local function LegacyPacket(db, id, kind, budget, allowReputation)
	if not boundScope then AzerMind.BindContextCharacter(db) end
	local options, enabled = AzerMind.ContextSettings()
	local sections = {}
	options.reputation = options.reputation and allowReputation
	if enabled then AzerMind.GameContext(options, nil, sections) end
	local guides = AzerMind.GuideReferences()
	options.inventory = enabled and AzerMind.InventoryContextMode() ~= "off"
	options.guides = guides ~= ""
	if options.guides then sections.guides = guides end

	local full = kind ~= "event" or not previous
	local header = string.format("AMCTX1 %s %s %d %d %d %d\n", full and "F" or "D", boundScope,
		id, full and 0 or revision, time(), db.contextEpoch or 0)
	local parts, size, normalized = {header}, #header, {}
	-- Reserve enough room to express every consented but unavailable category.
	local remainingHeaders = #keys * 26
	for _,key in ipairs(keys) do
		remainingHeaders = remainingHeaders - 26
		if (enabled or key == "guides") and options[key] then
			local value = sections[key] or ""
			local prefix = key .. " " .. #value .. "\n"
			if size + #prefix + #value + remainingHeaders > budget then value, prefix = "", key .. " 0\n" end
			normalized[key] = value
			if full or previous[key] ~= value then
				parts[#parts+1] = prefix .. value
			end
			size = size + #prefix + #value
		end
	end
	if not full and #parts == 1 then return nil end
	if not revision or id > revision then previous, revision = normalized, id end
	return table.concat(parts)
end

-- Hashes in SavedVariables are change detectors for an acknowledged base across
-- UI reloads. Full observations remain in RAM. An epoch and session match are
-- required before considering a checksum; a fresh Go process may reject it.
local function Fingerprint(value)
	local a, b = 0.0, 0.0
	for i = 1, #value do
		local n = value:byte(i)
		a = (a * 257.0 + n + 1) % 2147483647.0
		b = (b * 263.0 + n + 1) % 2147483629.0
	end
	return string.format("%d:%d:%d", #value, a, b)
end

local function Boundary(s, pos)
	local b = s:byte(pos)
	return not b or b < 128 or b >= 192
end

-- Copy matching byte ranges from the confirmed value. An index with a fixed
-- stride keeps work bounded even for long lists containing repeated tooltips.
local function Patch(old, value)
	local stride = 8
	if #old < stride or #value < stride then return nil end
	local index = {}
	for i = 1, #old - stride + 1, stride do
		if Boundary(old, i) then index[old:sub(i, i + stride - 1)] = i end
	end
	local ops, cursor, literal = {}, 1, 1
	local function FlushLiteral(last)
		if last >= literal then
			ops[#ops + 1] = "+" .. (last - literal + 1) .. "\n" .. value:sub(literal, last)
		end
	end
	while cursor + stride - 1 <= #value do
		local from = index[value:sub(cursor, cursor + stride - 1)]
		if from then
			local length = stride
			while from + length <= #old and cursor + length <= #value and
				old:byte(from + length) == value:byte(cursor + length) do length = length + 1 end
			while length > 0 and not Boundary(value, cursor + length) do length = length - 1 end
			if length >= stride then
				-- Recover unaligned bytes immediately before the matched block.
				local back = 0
				while cursor - back > literal and from - back > 1 and old:byte(from-back-1) == value:byte(cursor-back-1) do
					back = back + 1
				end
				while back > 0 and not Boundary(value, cursor - back) do back = back - 1 end
				FlushLiteral(cursor - back - 1)
				ops[#ops + 1] = "=" .. (from - back - 1) .. ":" .. (length + back) .. "\n"
				cursor = cursor + length
				literal = cursor
			else cursor = cursor + 1 end
		else cursor = cursor + 1 end
	end
	FlushLiteral(#value)
	local patch = table.concat(ops)
	if #patch + 1 < #value then return patch end
end

local function ReadObservations(now, force, allowReputation)
	local options, enabled = AzerMind.ContextSettings()
	local bagMode = enabled and AzerMind.InventoryContextMode() or "off"
	local wanted, read, values = {}, false, {}
	options.inventory = bagMode ~= "off"
	options.reputation = options.reputation and allowReputation
	for _, key in ipairs(keys) do
		if key ~= "guides" and enabled and options[key] then
			local old = observed[key]
			if force or invalid[key] or key == "position" or not old or old.incomplete or now - old.at >= REFRESH_SECONDS then
				wanted[key], read = true, true
			end
		else observed[key] = nil end
	end
	if read then
		wanted.identity = wanted.character and options.identity
		AzerMind.GameContext(wanted, wanted.inventory and bagMode or "off", values, 2)
		for _, key in ipairs(keys) do
			if wanted[key] then
				if values._incomplete and values._incomplete[key] then
					-- Unknown slot/API results cannot remove known items or quests.
					observed[key] = observed[key] or {text = "", at = now}
					observed[key].incomplete = true
				else
					observed[key] = {text = values[key] or "", at = now}
				end
			end
		end
	end
	invalid = {}
	local guides = AzerMind.GuideReferences()
	if guides ~= "" then observed.guides = { text = guides, at = now }
	else observed.guides = nil end
	return observed
end

local function Header(mode, id, base, now)
	return string.format("AMCTX2 %s %s %d %d %d %d\n", mode, boundScope, id, base, now, currentDB.contextEpoch or 0)
end

local function FullWire(id, frame)
	local out = {Header("F", id, 0, frame.at)}
	for _, key in ipairs(incrementalKeys) do
		local value = frame.values[key]
		if value ~= nil then out[#out + 1] = key .. " " .. #value .. "\n" .. value end
	end
	return table.concat(out)
end

local function UseFullWire(id, frame)
	frame.wire = FullWire(id, frame)
	for key in pairs(frame.values) do frame.times[key] = frame.at end
end

local function V2Packet(db, id, kind, budget, evidence, allowReputation)
	if not boundScope or currentDB ~= db then AzerMind.BindContextCharacter(db) end
	local frame = pending[id]
	if frame then
		if kind == "repair" then UseFullWire(id, frame) end
		return frame.wire
	end
	local now, epoch = time(), db.contextEpoch or 0
	local base = currentCharacter.base
	if base and (base.session ~= db.session or base.epoch ~= epoch or base.rev >= id) then base = nil end
	local inMemory = bases[boundScope]
	if inMemory and (not base or inMemory.rev ~= base.rev) then inMemory = nil end
	local obs = ReadObservations(now, not base or kind == "repair", allowReputation)
	dirty = nil
	obs.evidence = {text = (evidence or ""):gsub("[%z\30\31]", " "), at = now}
	local full = kind == "repair" or not base
	if base then
		for _, key in ipairs(incrementalKeys) do
			if (obs[key] ~= nil) ~= (base.fingerprints[key] ~= nil) then full = true end
		end
	end
	frame = { values = {}, fingerprints = {}, times = {}, at = now, rev = id, epoch = epoch, session = db.session }
	local out = {Header(full and "F" or "D", id, full and 0 or base.rev, now)}
	local emitted, deltaAt = {}, now
	-- Bound the reconstructed full form too, so a skipped value is explicitly
	-- unavailable and any requested repair of this ID fits the transport.
	local fullSize = #Header("F", id, 0, now)
	local remainingHeaders = #incrementalKeys * 26
	for _, key in ipairs(incrementalKeys) do
		remainingHeaders = remainingHeaders - 26
		local entry = obs[key]
		if entry then
			local value, observedAt = entry.text, entry.at
			if entry.incomplete then
				value = not full and inMemory and inMemory.values[key] or ""
				if value ~= "" then observedAt = base.times[key] end
			end
			local record = key .. " " .. #value .. "\n"
			local tooLarge = fullSize + #record + #value + remainingHeaders > budget
			if tooLarge then
				-- A temporarily oversized collection is not evidence of removals.
				-- Retain the exact last acknowledged revision when there is room.
				local prior = not full and inMemory and inMemory.values[key]
				value = prior or ""
				if value ~= "" then observedAt = base.times[key] end
				record = key .. " " .. #value .. "\n"
				if fullSize + #record + #value + remainingHeaders > budget then
					value, record = "", key .. " 0\n"
				end
			end
			fullSize = fullSize + #record + #value
			-- The protocol carries one timestamp for all values present in the
			-- envelope. A recovery snapshot must not re-date retained evidence.
			if value ~= "" then frame.at = math.min(frame.at, observedAt) end
			local sum
			if value == entry.text then
				entry.hash = entry.hash or Fingerprint(value)
				sum = entry.hash
			else sum = Fingerprint(value) end
			frame.values[key], frame.fingerprints[key] = value, sum
			local unchanged = not full and base.fingerprints[key] == sum and (not inMemory or inMemory.values[key] == value)
			local refreshed = unchanged and not tooLarge and not entry.incomplete and now - (base.times[key] or 0) >= REFRESH_SECONDS and entry.at > (base.times[key] or 0)
			frame.times[key] = unchanged and not refreshed and base.times[key] or now
			if not unchanged or refreshed then
				emitted[key] = true
				if value ~= "" then deltaAt = math.min(deltaAt, observedAt) end
				local patch
				if unchanged and #value > 0 then patch = "=0:" .. #value .. "\n"
				elseif not full and inMemory and inMemory.values[key] then patch = Patch(inMemory.values[key], value) end
				if patch then out[#out + 1] = key .. "@ " .. #patch .. "\n" .. patch
				else out[#out + 1] = record .. value end
			end
		end
	end
	if kind == "event" and not full and #out == 1 then return nil end
	if not full then
		out[1] = Header("D", id, base.rev, deltaAt)
		frame.wire = table.concat(out)
		for key in pairs(emitted) do frame.times[key] = deltaAt end
	end
	if full or #frame.wire > budget then UseFullWire(id, frame) end
	Trim(pending, MAX_PENDING, "rev")
	pending[id] = frame
	return frame.wire
end

function AzerMind.ContextPacket(db, id, kind, budget, schema, evidence, allowReputation)
	if schema == 2 then return V2Packet(db, id, kind, budget, evidence, allowReputation) end
	return LegacyPacket(db, id, kind, budget, allowReputation)
end

function AzerMind.FullContextForOutbox(id)
	local frame = pending[id]
	if frame then return FullWire(id, frame) end
end

function AzerMind.ConfirmContext(id)
	local frame = pending[id]
	if not frame or frame.epoch ~= (currentDB.contextEpoch or 0) or frame.session ~= currentDB.session then return end
	pending[id] = nil
	local base = currentCharacter.base
	if base and base.session == frame.session and base.epoch == frame.epoch and base.rev >= id then return end
	currentCharacter.base = {rev=id, session=frame.session, epoch=frame.epoch, fingerprints=frame.fingerprints, times=frame.times}
	if not bases[boundScope] then Trim(bases, MAX_CHARACTERS, "rev") end
	bases[boundScope] = {rev=id, values=frame.values}
end

-- Re-read at most once per burst. A full request/hello always repairs a missed
-- event, including reloads and bridge restarts. No periodic idle snapshots.
local events = CreateFrame("Frame")
local changes = {
	PLAYER_EQUIPMENT_CHANGED="equipment", BAG_UPDATE_DELAYED="inventory", QUEST_LOG_UPDATE="quests",
	ZONE_CHANGED="zone", ZONE_CHANGED_NEW_AREA="zone", GROUP_ROSTER_UPDATE="group",
	PLAYER_LEVEL_UP="character", SPELLS_CHANGED="spells", PLAYER_TALENT_UPDATE="talents",
	PLAYER_MONEY="progress", PLAYER_XP_UPDATE="progress", SKILL_LINES_CHANGED="skills", UPDATE_FACTION="reputation",
	UNIT_INVENTORY_CHANGED="equipment", GET_ITEM_INFO_RECEIVED="equipment", BAG_UPDATE="inventory",
	ZONE_CHANGED_INDOORS="zone", PLAYER_GUILD_UPDATE="character", GUILD_ROSTER_UPDATE="character",
}
for event in pairs(changes) do pcall(events.RegisterEvent, events, event) end
events:SetScript("OnEvent", function(_,event)
	dirty = dirty or {}
	dirty[changes[event]] = true
	invalid[changes[event]] = true
	if changes[event] == "skills" then invalid.professions = true end
	if event == "GET_ITEM_INFO_RECEIVED" then invalid.inventory = true end
	if event == "PLAYER_LEVEL_UP" then invalid.progress = true end
end)
function AzerMind.FlushContextEvents(now, schema, activeQuery, allowReputation)
	if schema == 2 and not activeQuery then return end
	if not dirty or now < (nextUpdate or 0) then return end
	local pending = dirty
	dirty, nextUpdate = nil, now + 10
	local options, enabled = AzerMind.ContextSettings()
	if not enabled then return end
	options.inventory = AzerMind.InventoryContextMode() ~= "off"
	options.reputation = options.reputation and allowReputation and activeQuery
	for key in pairs(pending) do
		if options[key] or (key == "zone" and options.position) or (key == "skills" and options.professions) then
			AzerMind.SayHello("event")
			return
		end
	end
end
