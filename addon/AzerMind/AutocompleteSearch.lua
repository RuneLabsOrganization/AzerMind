-- Local suggestions for the composer. Opening the menu only reads character
-- data; a typed search can additionally load the catalog's small name indices.
local LIMIT = 6
local priorities = {Tracked=1, Equipped=1, Active=2, ["In bags"]=2, Catalog=3}
local owned = {}
local catalogSearch = {}

local function Read(fn, ...)
	if type(fn) ~= "function" then return end
	local ok, value = pcall(fn, ...)
	if ok then return value end
end

local function QuestRows()
	local api = C_QuestLog or {}
	local watched = {}
	local count = Read(api.GetNumQuestWatches or GetNumQuestWatches) or 0
	for i = 1, count do
		local id = Read(api.GetQuestIDForQuestWatchIndex, i)
		if not id then
			local index = Read(GetQuestIndexForWatch, i)
			if index and GetQuestLogTitle then id = select(8, GetQuestLogTitle(index)) end
		end
		if id then watched[id] = true end
	end
	local rows = {}
	for _, q in ipairs(AzerMind.ActiveQuests()) do
		local tracked = watched[q.id] or Read(api.GetQuestWatchType, q.id) ~= nil
		rows[#rows+1] = {kind="quest", id=q.id, name=q.title, source=tracked and "Tracked" or "Active"}
		watched[q.id] = nil
	end
	-- Collapsed headers can hide quests from the indexed log without
	-- removing them from the watch list.
	for id in pairs(watched) do
		local title = Read(api.GetTitleForQuestID, id)
		if title and title ~= "" then rows[#rows+1] = {kind="quest", id=id, name=title, source="Tracked"} end
	end
	return rows
end

local function ItemRows()
	local rows, byPayload = {}, {}
	for _, item in ipairs(AzerMind.OwnedItems()) do
		if item.location == "Equipped" or item.location == "Bags" then
			local payload, label = item.link:match("|H(item:[^|]+)|h%[(.-)%]|h")
			if item.id and payload then
				local row = byPayload[payload]
				if not row then
					row = {kind="item", id=item.id, name=label, link=item.link, source="In bags"}
					byPayload[payload] = row
					rows[#rows+1] = row
				end
				if item.location == "Equipped" then row.source = "Equipped" end
			end
		end
	end
	return rows
end

local events = CreateFrame("Frame")
local invalidates = {
	PLAYER_EQUIPMENT_CHANGED="item", BAG_UPDATE="item", GET_ITEM_INFO_RECEIVED="item",
	QUEST_LOG_UPDATE="quest", QUEST_WATCH_LIST_CHANGED="quest", QUEST_DATA_LOAD_RESULT="quest",
}
for event in pairs(invalidates) do pcall(events.RegisterEvent, events, event) end
events:RegisterEvent("PLAYER_ENTERING_WORLD")
events:SetScript("OnEvent", function(_, event)
	if event == "PLAYER_ENTERING_WORLD" then owned = {} else owned[invalidates[event]] = nil end
end)

-- Keep at most six ranked rows, avoiding an allocation for every catalog hit.
-- Exact names win first, then the character's own entries, then prefix matches.
local function ComesBefore(rank, folded, kind, id, link, other)
	if rank ~= other.rank then return rank < other.rank end
	if folded ~= other.folded then return folded < other.folded end
	if kind ~= other.kind then return kind < other.kind end
	if id ~= other.id then return id < other.id end
	return (link or "") < (other.link or "")
end

local function Offer(best, kind, id, name, source, link, folded, query, position)
	local rank = (folded == query and 0 or 100) + (source == "Catalog" and 40 or 0)
		+ (position == 1 and 0 or 10) + priorities[source]
	local i = #best
	while i > 0 and ComesBefore(rank, folded, kind, id, link, best[i]) do
		i = i - 1
	end
	if i < LIMIT then
		if #best == LIMIT then best[LIMIT] = nil end
		table.insert(best, i+1, {kind=kind, id=id, name=name, source=source, link=link, folded=folded, rank=rank})
	end
end

-- Retain the prior query's matches while the player types a longer term.
-- The source maps are the existing lightweight Lua tables; no detail module,
-- tooltips, item API lookups or full catalog sort are needed for this scan.
local function SearchCatalog(kind, index, query, best, ownedIDs)
	if not index then return end
	local cache = catalogSearch[kind]
	if not cache or cache.index ~= index then
		cache = {index=index, names={}}
		catalogSearch[kind] = cache
	end
	local previous = cache.query and query:sub(1, #cache.query) == cache.query and cache.matches
	local matches = {}
	for id, row in pairs(previous or index) do
		local folded = cache.names[id]
		if not folded and type(row.name) == "string" then
			folded = row.name:lower()
			cache.names[id] = folded
		end
		local position = folded and folded:find(query, 1, true)
		if position then
			matches[id] = row
			if not ownedIDs[id] then Offer(best, kind, id, row.name, "Catalog", nil, folded, query, position) end
		end
	end
	cache.query, cache.matches = query, matches
end

function AzerMind.AutocompleteSearch(kind, query)
	query = (query or ""):match("^%s*(.-)%s*$"):lower()
	local best, groups = {}, {}
	local db = query ~= "" and AzerMind.LoadCatalog()
	for _, entity in ipairs({"quest", "item"}) do
		if not kind or entity == kind then
			if not owned[entity] then owned[entity] = entity == "quest" and QuestRows() or ItemRows() end
			-- On a bare slash reserve space for both kinds before filling spare rows.
			local target = query == "" and not kind and {} or best
			groups[entity] = target
			local ownedIDs = {}
			for _, row in ipairs(owned[entity]) do
				local folded = row.name:lower()
				local position = folded:find(query, 1, true)
				if position then
					ownedIDs[row.id] = true
					Offer(target, entity, row.id, row.name, row.source, row.link, folded, query, position)
				end
			end
			if db then
				local index
				if entity == "quest" then index = db.questIndex or db.quests else index = db.itemIndex or db.items end
				SearchCatalog(entity, index, query, best, ownedIDs)
			end
		end
	end
	if query == "" and not kind then
		local qi, ii = 1, 1
		while #best < LIMIT do
			local quest, item = groups.quest[qi], groups.item[ii]
			if not quest and not item then break end
			if quest and (not item or quest.rank < item.rank or (quest.rank == item.rank and qi <= ii)) then
				best[#best+1], qi = quest, qi+1
			else
				best[#best+1], ii = item, ii+1
			end
		end
	end
	for _, row in ipairs(best) do
		row.link = row.link or AzerMind.EntityLink(row.kind, row.id, row.name)
		row.folded, row.rank = nil, nil
	end
	return best
end
