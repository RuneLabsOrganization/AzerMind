-- Opt-in timings from the player's actual transport. All UI and provider
-- time between Send and the terminal reply belongs to the final interval.
local B = {}
AzerMind.Bench = B
local MAX_REQUESTS, FPS_WINDOW, MAX_SECONDS = 256, 600, 7200
local stripKinds = {"request", "context", "connection", "control", "other"}
-- Active intervals are local to this UI instance. Only completed durations
-- belong in SavedVariables: a loading screen is not visible strip time.
local visibleSince = {}

local function Finite(value)
    return type(value) == "number" and value >= 0 and value < math.huge
end

local function StripTime(row, id, now)
    local open = visibleSince[id]
    return (row.stripMs or 0) + (open and math.max(0, now - open) * 1000 or 0)
end

-- ids is the complete membership of the newly painted frame. Redrawing an
-- unchanged record or advancing to its next fragment keeps its interval open.
function B.Strip(ids, visible, pixelArea, kinds)
    local s = B.active
    if not s then return end
    local now, present = GetTime(), {}
    for _, id in ipairs(visible and ids or {}) do
        if not present[id] then
            present[id] = true
            local row = s.rows[id]
            if not visibleSince[id] then
                visibleSince[id] = now
                local kind = row and "request" or (kinds and kinds[id])
                if kind ~= "request" and kind ~= "connection" and kind ~= "context" and kind ~= "control" then kind = "other" end
                s.stripStarts = s.stripStarts or {}
                s.stripStarts[kind] = (s.stripStarts[kind] or 0) + 1
                if row then row.stripPulses = (row.stripPulses or 0) + 1 end
            end
            if row and Finite(pixelArea) then row.stripArea = math.max(row.stripArea or 0, pixelArea) end
        end
    end
    for id in pairs(visibleSince) do
        if not present[id] then
            local row = s.rows[id]
            if row then row.stripMs = StripTime(row, id, now) end
            visibleSince[id] = nil
        end
    end
end

function B.Slot()
    if B.active then B.active.slots = (B.active.slots or 0) + 1 end
end

local close = CreateFrame("Frame")
close:RegisterEvent("PLAYER_LOGOUT")
close:SetScript("OnEvent", function() B.Strip(nil, false) end)

local function AddonMemory()
    -- Read the client's existing sample. Forcing a scan of all addons would
    -- introduce work into the very measurement being collected.
    local get = GetAddOnMemoryUsage or (C_AddOns and C_AddOns.GetAddOnMemoryUsage)
    if type(get) ~= "function" then return end
    local ok, kib = pcall(get, "AzerMind")
    if ok and type(kib) == "number" and kib >= 0 and kib < math.huge then return kib end
end

local function Distribution(label, values, unit, low)
    if #values == 0 then return label .. " (n=0): unavailable" end
    table.sort(values)
    local function percentile(p) return values[math.ceil(#values * p)] end
    local middle = ("%s (n=%d): p50 %.1f%s, p95 %.1f%s"):format(label, #values, percentile(0.5), unit, percentile(0.95), unit)
    return low and (middle .. (", p5 %.1f%s"):format(percentile(0.05), unit)) or middle
end

local function Report(s, reason)
    local version, build = GetBuildInfo()
    local now = GetTime()
    local lines = {"AzerMind benchmark (" .. reason .. ")",
        "Client " .. tostring(version) .. " build " .. tostring(build),
        ("Elapsed %.1f s"):format(math.max(0, GetTime() - s.start)),
        ("Tracked %d user requests; excluded beyond %d: %d"):format(s.count, MAX_REQUESTS, s.excluded)}
    for _, mode in ipairs({"pixel", "reload"}) do
        local ack, latency, bytes, contextBytes = {}, {}, {}, {}
        local provider, remainder = {}, {}
        local upload, processing, delivery = {}, {}, {}
        local ackPreparation, publication, publishedToRead = {}, {}, {}
        local exposure, area, pulses = {}, {}, {}
        local receiptAcks, signalAcks = 0, 0
        local reads = {signal=0, schedule=0, manual=0, inbox=0, receipt=0, other=0}
        local done, failed, cancelled, missing, missingAck = 0, 0, 0, 0, 0
        for id, row in pairs(s.rows) do
            if row.mode == mode then
                bytes[#bytes+1] = row.bytes
                contextBytes[#contextBytes+1] = row.contextBytes
                if row.ack then ack[#ack+1] = row.ack else missingAck = missingAck + 1 end
                if row.ackSource == "receipt" then receiptAcks = receiptAcks + 1
                elseif row.ackSource == "signal" then signalAcks = signalAcks + 1 end
                if row.ackPreparationMs then ackPreparation[#ackPreparation+1] = row.ackPreparationMs end
                if row.stripMs then
                    exposure[#exposure+1] = StripTime(row, id, now)
                    area[#area+1] = row.stripArea or 0
                    pulses[#pulses+1] = row.stripPulses or 0
                end
                if row.outcome == "done" then done = done + 1
                elseif row.outcome == "error" then failed = failed + 1
                elseif row.outcome == "cancel" then cancelled = cancelled + 1
                else missing = missing + 1 end
                if row.final then latency[#latency+1] = row.final end
                if row.readPath then reads[row.readPath] = reads[row.readPath] + 1 end
                if row.uploadMs then
                    upload[#upload+1] = row.uploadMs
                    processing[#processing+1] = row.processingMs
                    delivery[#delivery+1] = row.final - row.uploadMs - row.processingMs
                    if row.publicationMs then
                        publication[#publication+1] = row.publicationMs
                        publishedToRead[#publishedToRead+1] = math.max(0, delivery[#delivery] - row.publicationMs)
                    end
                end
                if row.provider then
                    provider[#provider+1] = row.provider
                    remainder[#remainder+1] = row.final - row.provider
                end
            end
        end
        if #bytes > 0 then
            lines[#lines+1] = ("%s: done %d, errors %d, cancelled %d, no terminal yet %d, no explicit ACK %d")
                :format(mode, done, failed, cancelled, missing, missingAck)
            lines[#lines+1] = Distribution("Send to explicit ACK", ack, " ms")
            lines[#lines+1] = ("First explicit ACK via receipt %d, legacy signal %d"):format(receiptAcks, signalAcks)
            if #ackPreparation > 0 then lines[#lines+1] = Distribution("Decode to ACK publication start", ackPreparation, " ms") end
            lines[#lines+1] = Distribution("Send to final (includes provider and polling)", latency, " ms")
            lines[#lines+1] = Distribution("Provider turnaround (paired replies)", provider, " ms")
            lines[#lines+1] = Distribution("Addon, queue, bridge and polling (paired residual)", remainder, " ms")
            lines[#lines+1] = Distribution("Send to decoded request (estimate)", upload, " ms")
            lines[#lines+1] = Distribution("Decoded request to reply ready (includes provider)", processing, " ms")
            lines[#lines+1] = Distribution("Reply ready to addon read (estimate, includes publishing)", delivery, " ms")
            if #publication > 0 then
                lines[#lines+1] = Distribution("Reply ready to slot/inbox write start", publication, " ms")
                lines[#lines+1] = Distribution("Slot/inbox write start to addon read (estimate)", publishedToRead, " ms")
            end
            lines[#lines+1] = ("Terminal read via signal %d, schedule %d, manual %d, reload inbox %d, other %d, receipt probe %d")
                :format(reads.signal, reads.schedule, reads.manual, reads.inbox, reads.other, reads.receipt)
            lines[#lines+1] = Distribution("Question payload", bytes, " B")
            lines[#lines+1] = Distribution("Context payload", contextBytes, " B")
            if mode == "pixel" then
                lines[#lines+1] = Distribution("Strip visible per request (all pulses)", exposure, " ms")
                lines[#lines+1] = Distribution("Largest painted frame per request", area, " px^2")
                lines[#lines+1] = Distribution("Visible pulses per request", pulses, "")
            end
        end
    end
    if s.stripStarts then
        local counts = {}
        for _, kind in ipairs(stripKinds) do counts[#counts+1] = kind .. " " .. (s.stripStarts[kind] or 0) end
        lines[#lines+1] = "Strip appearances by record: " .. table.concat(counts, ", ")
    end
    if s.slots then lines[#lines+1] = "Reply slots consumed: " .. s.slots end
    lines[#lines+1] = ("Retries %d; repeated terminal records observed in snapshots %d; arrivals after cancellation %d; pixel fallback triggered %d")
        :format(s.retries, s.replays, s.late, s.fallbacks)
    for _, name in ipairs({"idle","busy"}) do
        local samples = {}
        for i, value in ipairs(s.fps[name]) do samples[i] = value end
        lines[#lines+1] = Distribution("FPS " .. name .. " (latest window)", samples, "", true)
    end
    local memory = AddonMemory()
    if s.memory and memory then
        lines[#lines+1] = ("AzerMind memory, cached client samples: %.0f KiB at start, %.0f KiB now"):format(s.memory, memory)
    end
    return table.concat(lines, "\n")
end

local function Index(value, maximum)
    return Finite(value) and value >= 1 and value <= maximum and value == math.floor(value)
end

local function ValidRun(s)
    if s.memory ~= nil and not Finite(s.memory) then return false end
    for _, key in ipairs({"start", "last", "wall"}) do
        if not Finite(s[key]) then return false end
    end
    for _, key in ipairs({"count", "excluded", "retries", "replays", "late", "fallbacks"}) do
        if s[key] ~= 0 and not Index(s[key], 2147483647) then return false end
    end
    if type(s.rows) ~= "table" or type(s.fps) ~= "table" or type(s.nextFPS) ~= "table" then return false end
    if s.slots ~= nil and not Finite(s.slots) then return false end
    if s.stripStarts ~= nil then
        if type(s.stripStarts) ~= "table" then return false end
        for _, kind in ipairs(stripKinds) do
            if s.stripStarts[kind] ~= nil and not Finite(s.stripStarts[kind]) then return false end
        end
    end
    local count = 0
    for id, row in pairs(s.rows) do
        count = count + 1
        if count > MAX_REQUESTS or not Index(id, 2147483647) or type(row) ~= "table" or type(row.chat) ~= "string"
            or (row.mode ~= "pixel" and row.mode ~= "reload") or not Finite(row.sent)
            or not Finite(row.bytes) or not Finite(row.contextBytes)
            or (row.ack ~= nil and not Finite(row.ack)) or (row.final ~= nil and not Finite(row.final))
            or (row.provider ~= nil and (not Finite(row.provider) or not row.final or row.provider > row.final))
            or (row.sentWall ~= nil and not Finite(row.sentWall))
            or ((row.uploadMs ~= nil or row.processingMs ~= nil) and
                (not Finite(row.uploadMs) or not Finite(row.processingMs) or not row.final or row.uploadMs + row.processingMs > row.final))
            or (row.readPath ~= nil and row.readPath ~= "signal" and row.readPath ~= "schedule" and
                row.readPath ~= "manual" and row.readPath ~= "inbox" and row.readPath ~= "receipt" and row.readPath ~= "other")
            or (row.outcome ~= nil and row.outcome ~= "done" and row.outcome ~= "error" and row.outcome ~= "cancel") then return false end
        for _, key in ipairs({"stripMs", "stripArea", "stripPulses", "ackPreparationMs", "publicationMs"}) do
            if row[key] ~= nil and not Finite(row[key]) then return false end
        end
    end
    for _, name in ipairs({"idle","busy"}) do
        if type(s.fps[name]) ~= "table" or not Index(s.nextFPS[name], FPS_WINDOW) then return false end
        for index, sample in pairs(s.fps[name]) do
            if not Index(index, FPS_WINDOW) or not Finite(sample) then return false end
        end
    end
    return count == s.count
end

local function Stop(reason)
    local report = Report(B.active, reason)
    B.active = nil
    visibleSince = {}
    -- Retain only the printable aggregate once stopped.
    AzerMindDB.benchmark = {version=1, report=report}
    return report
end

function B.Resume()
    local s = AzerMindDB.benchmark
    B.active = nil
    visibleSince = {}
    if s == nil then return end
    if type(s) ~= "table" or s.version ~= 1 then AzerMindDB.benchmark = nil; return end
    if type(s.report) == "string" and #s.report <= 8192 and s.report:match("^AzerMind benchmark %(") then return end
    if s.report ~= nil or not ValidRun(s) then
        AzerMindDB.benchmark = nil
        return
    end
    B.active = s
    local now = GetTime()
    if s.session ~= AzerMindDB.session or s.scope ~= AzerMindDB.contextScope or now < s.last
        or now < s.start or now - s.start >= MAX_SECONDS or time() - s.wall >= MAX_SECONDS then
        Stop("previous measurement expired")
    end
end

function B.Command(command)
    if command == "start" then
        if B.active then print("[AzerMind] Benchmark already recording."); return end
        local now = GetTime()
        B.active = {version=1, session=AzerMindDB.session, scope=AzerMindDB.contextScope, start=now, last=now, wall=time(),
            rows={}, count=0, excluded=0, retries=0, replays=0, late=0, fallbacks=0, stripStarts={}, slots=0,
            memory=AddonMemory(), fps={idle={}, busy={}}, nextFPS={idle=1, busy=1}}
        AzerMindDB.benchmark = B.active
        print("[AzerMind] Recording manual requests for up to two hours. Use /azermind bench stop for the report.")
        return
    end
    local report
    if B.active then
        report = command == "stop" and Stop("stopped") or Report(B.active, "recording")
    elseif AzerMindDB.benchmark then report = AzerMindDB.benchmark.report end
    if report and command == "stop" then AzerMind.CopyText(report, "Benchmark report")
    elseif report then AzerMind.ShowCopy(report, "Benchmark report")
    else print("[AzerMind] Use /azermind bench start to begin a measurement.") end
end

function B.Tick(now, busy)
    local s = B.active
    if now < s.last or now - s.start >= MAX_SECONDS or time() - s.wall >= MAX_SECONDS then Stop("measurement expired"); return end
    if now - s.last < 1 then return end
    s.last = now
    local fps = GetFramerate and GetFramerate()
    if type(fps) ~= "number" or fps ~= fps or fps <= 0 or fps == math.huge then return end
    local name = busy and "busy" or "idle"
    local index = s.nextFPS[name]
    s.fps[name][index] = fps
    s.nextFPS[name] = index % FPS_WINDOW + 1
end

function B.Sent(id, chat, mode, bytes, contextBytes)
    local s = B.active
    if s.rows[id] then return end
    if s.count >= MAX_REQUESTS then s.excluded = s.excluded + 1; return end
    s.count = s.count + 1
    s.rows[id] = {chat=chat, mode=mode, sent=GetTime(), sentWall=time(), bytes=bytes, contextBytes=contextBytes,
        stripMs=mode == "pixel" and 0 or nil}
end

-- WoW supplies local epoch seconds, while elapsed time is monotonic. Intersect
-- both one-second windows and require the bridge events to lie within the turn.
-- The midpoint estimates either cross-process edge to within half a second.
local function RecordStages(row, reply)
    if not row.sentWall or not reply then return end
    local received, ready = reply.receivedAtMs, reply.readyAtMs
    if not Finite(received) or not Finite(ready) or ready < received then return end
    local duration = ready - received
    if duration > row.final or (row.provider and row.provider > duration + 1) then return end
    local startSecond, endSecond = row.sentWall * 1000.0, time() * 1000.0
    local low = math.max(startSecond, endSecond - row.final, ready - row.final)
    local high = math.min(startSecond + 1000, endSecond + 1000 - row.final, received)
    if low > high then return end
    local published = reply.publishedAtMs
    if Finite(published) and published >= ready and published - row.final <= high then
        low = math.max(low, published - row.final)
        row.publicationMs = published - ready
    end
    row.uploadMs = math.min(row.final - duration, math.max(0, received - (low + high) / 2))
    row.processingMs = duration
end

function B.Event(id, chat, event, providerMs, reply, readPath)
    local s = B.active
    local row = s.rows[id]
    if not row or row.chat ~= chat then return end
    if row.outcome then
        if event == "done" or event == "error" then
            if row.outcome == "cancel" then s.late = s.late + 1 else s.replays = s.replays + 1 end
        end
        return
    end
    local elapsed = (GetTime() - row.sent) * 1000
    if elapsed < 0 then Stop("clock reset"); return end
    if event == "ack" then
        if not row.ack then
            row.ack = elapsed
            row.ackSource = reply and "receipt" or "signal"
            if reply and Finite(reply.receivedAtMs) and Finite(reply.ackReadyAtMs) then
                local duration = reply.ackReadyAtMs - reply.receivedAtMs
                if duration >= 0 and duration <= elapsed then row.ackPreparationMs = duration end
            end
        end
    elseif event == "retry" then s.retries = s.retries + 1
    elseif event == "fallback" then s.fallbacks = s.fallbacks + 1
    elseif event == "cancel" then row.outcome = event
    elseif event == "done" or event == "error" then
        row.outcome, row.final = event, elapsed
        if Finite(providerMs) and providerMs <= elapsed then row.provider = providerMs end
        if readPath == "signal" or readPath == "schedule" or readPath == "manual" or readPath == "inbox" or readPath == "receipt" then
            row.readPath = readPath
        else row.readPath = "other" end
        RecordStages(row, reply)
    end
end
