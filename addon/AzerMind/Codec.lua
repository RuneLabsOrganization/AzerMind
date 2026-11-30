-- AzerMind pixel codec. Pure Lua, no WoW APIs, so it can be tested outside the game.
--
-- A message is a byte stream:
--   [0xC7 0x1A] [id hi, id lo] [len hi, len lo] [payload: len bytes] [fletcher s1, s2]
-- The checksum covers id..payload. The bytes are packed MSB-first into 3-bit cells;
-- each cell is drawn as one square whose R, G and B channels are each fully on or
-- off (bit 2 = R, bit 1 = G, bit 0 = B). Pure primaries survive any gamma/contrast
-- setting, unlike intermediate levels. bridge/capture.ps1 decodes it.

AzerMind_Codec = {}
local C = AzerMind_Codec

C.MAGIC1, C.MAGIC2 = 0xC7, 0x1A
C.BITS = 3
C.MAX_PAYLOAD = 6400

-- Long records rotate in 1100-byte pieces. Peers without the advertised
-- checksum capability continue to use the original six-field F1 envelope.
C.FRAGMENT_BYTES = 1100
function C.RecordChecksum(record)
	local a, b = 1, 0
	for i = 1, #record do
		a = (a + record:byte(i)) % 65521
		b = (b + a) % 65521
	end
	return string.format("%04x%04x", b, a)
end

function C.Fragment(session, id, record, part, checksum)
	local size, sep = C.FRAGMENT_BYTES, "\31"
	local count = math.ceil(#record / size)
	local bytes = record:sub((part - 1) * size + 1, part * size)
	local hex = bytes:gsub(".", function(c) return string.format("%02x", c:byte()) end)
	if checksum then
		return table.concat({ "F2", session, id, part .. "/" .. count .. "/" .. checksum, hex }, sep)
	end
	return table.concat({ "F1", session, id, part, count, hex }, sep)
end

function C.SupportsChecksum(protocol)
	return type(protocol) == "table" and protocol.version == 2 and protocol.fragmentChecksum == "adler32"
end

function C.Fletcher16(bytes, from, to)
	local s1, s2 = 0, 0
	for i = from, to do
		s1 = (s1 + bytes[i]) % 255
		s2 = (s2 + s1) % 255
	end
	return s1, s2
end

-- Returns an array of cell values (0..63) and the number of bytes encoded.
function C.Encode(id, payload)
	local len = #payload
	local bytes = {
		C.MAGIC1, C.MAGIC2,
		math.floor(id / 256) % 256, id % 256,
		math.floor(len / 256) % 256, len % 256,
	}
	for i = 1, len do
		bytes[#bytes + 1] = payload:byte(i)
	end
	local s1, s2 = C.Fletcher16(bytes, 3, 6 + len)
	bytes[#bytes + 1] = s1
	bytes[#bytes + 1] = s2

	local BITS = C.BITS
	local base = 2 ^ BITS
	local cells = {}
	local acc, nbits = 0, 0
	for i = 1, #bytes do
		acc = acc * 256 + bytes[i]
		nbits = nbits + 8
		while nbits >= BITS do
			local shift = nbits - BITS
			cells[#cells + 1] = math.floor(acc / 2 ^ shift) % base
			nbits = shift
			acc = acc % 2 ^ nbits
		end
	end
	if nbits > 0 then
		cells[#cells + 1] = (acc * 2 ^ (BITS - nbits)) % base
	end
	return cells, #bytes
end

-- Profile 2 calibrates dark foreground colors from the same magic header.
function C.CellColor(v, compact)
	local r = math.floor(v / 4) % 2
	local g = math.floor(v / 2) % 2
	local b = v % 2
	if compact then return (8 + r * 80) / 255, (8 + g * 80) / 255, (8 + b * 80) / 255 end
	return r, g, b
end
