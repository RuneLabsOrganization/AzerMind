package protocol

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

type RoutePoint struct {
	Map   int     `json:"m"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Label string  `json:"label"`
	Kind  string  `json:"kind"`
}
type RouteLayer struct {
	Title   string       `json:"title"`
	Ordered bool         `json:"ordered"`
	Loop    bool         `json:"loop"`
	Points  []RoutePoint `json:"points"`
	Updated int64        `json:"t"`
}
type RouteMap struct {
	Epoch   string                `json:"epoch"`
	Version int                   `json:"version"`
	Layers  map[string]RouteLayer `json:"layers"`
}

var mapBlocks = regexp.MustCompile("(?s)```wowmap[^\n]*\n(.*?)```")
var validLayer = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,32}$`)
var validKind = regexp.MustCompile(`^(ore|herb|quest|turnin|kill|loot|object|explore|npc|trainer|vendor|dungeon|flight|poi)$`)

func plainLabel(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if r == '|' || unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	chars := []rune(strings.Join(strings.Fields(s), " "))
	if len(chars) > n {
		chars = chars[:n]
	}
	return string(chars)
}

// RouteCommands accepts a JSON object, array or JSONL and strips map blocks
// from visible chat. Malformed rows never cause valid siblings to be applied twice.
func RouteCommands(text, file string) (string, []json.RawMessage, int) {
	var commands []json.RawMessage
	invalid := 0
	parse := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		if json.Valid([]byte(raw)) {
			if raw[0] == '[' {
				var rows []json.RawMessage
				_ = json.Unmarshal([]byte(raw), &rows)
				commands = append(commands, rows...)
			} else {
				commands = append(commands, json.RawMessage(raw))
			}
			return
		}
		scan := bufio.NewScanner(strings.NewReader(raw))
		scan.Buffer(make([]byte, 4096), 1<<20)
		for scan.Scan() {
			line := strings.TrimSpace(scan.Text())
			if line == "" {
				continue
			}
			if !json.Valid([]byte(line)) {
				invalid++
				continue
			}
			commands = append(commands, json.RawMessage(line))
		}
		if scan.Err() != nil {
			invalid++
		}
	}
	parse(file)
	text = mapBlocks.ReplaceAllStringFunc(text, func(block string) string { parse(mapBlocks.FindStringSubmatch(block)[1]); return "" })
	return strings.TrimSpace(text), commands, invalid
}

// UpdatedRoutes builds a fresh snapshot so concurrent slot writes can safely
// keep the previous version. Match the Node limits and its saved JSON schema.
func UpdatedRoutes(previous *RouteMap, commands []json.RawMessage, now time.Time) (*RouteMap, int, bool) {
	next := &RouteMap{Epoch: fmt.Sprintf("%x", now.UnixNano()), Layers: map[string]RouteLayer{}}
	if previous != nil {
		next.Epoch = previous.Epoch
		next.Version = previous.Version
		for k, v := range previous.Layers {
			next.Layers[k] = v
		}
	}
	changed := false
	invalid := 0
	for _, raw := range commands {
		var cmd struct {
			Op, Layer, Title string
			Ordered, Loop    bool
			Points           []json.RawMessage
		}
		if json.Unmarshal(raw, &cmd) != nil {
			invalid++
			continue
		}
		if cmd.Op == "clearall" {
			if len(next.Layers) > 0 {
				clear(next.Layers)
				changed = true
			}
			continue
		}
		if !validLayer.MatchString(cmd.Layer) {
			invalid++
			continue
		}
		switch cmd.Op {
		case "clear":
			if _, ok := next.Layers[cmd.Layer]; ok {
				delete(next.Layers, cmd.Layer)
				changed = true
			}
		case "set":
			title := cmd.Title
			if title == "" {
				title = cmd.Layer
			}
			layer := RouteLayer{Title: plainLabel(title, 80), Ordered: cmd.Ordered, Loop: cmd.Loop, Updated: now.UnixMilli()}
			for i, row := range cmd.Points {
				if i == 400 {
					invalid++
					break
				}
				var p struct {
					M           int
					X, Y        *float64
					Label, Kind string
				}
				if json.Unmarshal(row, &p) != nil || p.M <= 0 || p.M > 99999 || p.X == nil || p.Y == nil {
					invalid++
					continue
				}
				clamp := func(v float64) float64 { return math.Round(math.Min(100, math.Max(0, v))*100) / 100 }
				if !validKind.MatchString(p.Kind) {
					p.Kind = "poi"
				}
				layer.Points = append(layer.Points, RoutePoint{p.M, clamp(*p.X), clamp(*p.Y), plainLabel(p.Label, 80), p.Kind})
			}
			if len(layer.Points) == 0 {
				invalid++
				continue
			}
			next.Layers[cmd.Layer] = layer
			changed = true
		default:
			invalid++
		}
	}
	if !changed {
		return previous, invalid, false
	}
	var names []string
	total := 0
	for k, v := range next.Layers {
		names = append(names, k)
		total += len(v.Points)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := next.Layers[names[i]].Updated, next.Layers[names[j]].Updated
		if a == b {
			return names[i] < names[j]
		}
		return a < b
	})
	for len(names) > 12 || total > 1500 {
		k := names[0]
		total -= len(next.Layers[k].Points)
		delete(next.Layers, k)
		names = names[1:]
	}
	next.Version++
	return next, invalid, true
}

func (m *RouteMap) writeLua(b *strings.Builder) {
	if m == nil {
		return
	}
	fmt.Fprintf(b, "\tmap = { epoch = %s, version = %d, layers = {\n", LuaStr(m.Epoch), m.Version)
	names := make([]string, 0, len(m.Layers))
	for name := range m.Layers {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		l := m.Layers[name]
		fmt.Fprintf(b, "{ name = %s, title = %s, ordered = %t, loop = %t, points = {", LuaStr(name), LuaStr(l.Title), l.Ordered, l.Loop)
		for _, p := range l.Points {
			fmt.Fprintf(b, "{%d,%g,%g,%s,%s},", p.Map, p.X, p.Y, LuaStr(p.Label), LuaStr(p.Kind))
		}
		b.WriteString("} },\n")
	}
	b.WriteString("} },\n")
}

// Small maps can ride on provider progress. Defer larger maps to hello/final
// replies so a streaming provider cannot rewrite megabytes per update.
func (m *RouteMap) FitsProgress() bool {
	if m == nil {
		return true
	}
	var size int
	for name, layer := range m.Layers {
		size += 100 + len(name) + len(layer.Title)
		for _, point := range layer.Points {
			size += 48 + len(point.Label) + len(point.Kind)
			if size > 20000 {
				return false
			}
		}
	}
	return true
}
