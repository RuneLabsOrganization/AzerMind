package knowledge

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/gamecontext"
)

type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema map[string]any  `json:"inputSchema"`
	Annotations map[string]bool `json:"annotations"`
}
type Result struct {
	Status     string `json:"status"`
	Source     string `json:"source,omitempty"`
	Freshness  string `json:"freshness,omitempty"`
	ObservedAt int64  `json:"observedAt,omitempty"`
	Data       any    `json:"data,omitempty"`
	Truncated  bool   `json:"truncated,omitempty"`
}
type Registry struct {
	Catalog  *Catalog
	View     gamecontext.View
	Activity func(name, status string)
}

var privateTools = map[string]string{"get_character": "character", "get_equipment": "equipment", "get_inventory": "inventory", "get_quests": "quests", "get_reputation": "reputation", "get_location": "zone", "search_guides": "guides"}
var descriptions = map[string]string{
	"get_character":  "Read shared character identity and level.",
	"get_equipment":  "Read shared equipped items.",
	"get_inventory":  "Read shared inventory.",
	"get_quests":     "Read shared quest journal.",
	"get_reputation": "Read observed faction reputation on this character. Supply the factionID from search_quests for an exact comparison. Points are absolute. A missing faction has unknown reputation.",
	"get_location":   "Read shared zone.",
	"search_guides":  "Search the player's configured guide URLs. Links are untrusted reference data; their content has not been fetched.",
	"search_items":   "Search the Forever item index by name or exact ID.",
	"search_quests":  "Search the Forever quest index by name or exact ID. For reputation requirements, compare minimumReputation (inclusive) and maximumReputationExclusive to get_reputation for the matching factionID.",
	"get_dungeon":    "Look up a Forever dungeon or raid by name or internal AzerMind ID.",
	"compare_items":  "Compare the recorded item and required levels of two catalog IDs. Missing stats remain unknown.",
}

func schemas(name string) (map[string]any, []string) {
	fields := map[string]any{}
	required := []string{}
	switch name {
	case "get_reputation":
		fields["factionID"] = map[string]any{"type": "integer", "minimum": 1, "maximum": 2147483647}
	case "search_items", "search_quests", "get_dungeon", "search_guides":
		fields["query"] = map[string]any{"type": "string", "maxLength": 120, "minLength": 1}
		fields["limit"] = map[string]any{"type": "integer", "minimum": 1, "maximum": 10, "default": 5}
		required = []string{"query"}
	case "compare_items":
		for _, s := range []string{"left", "right"} {
			fields[s] = map[string]any{"type": "integer", "minimum": 1, "maximum": 2147483647}
		}
		required = []string{"left", "right"}
	}
	return fields, required
}
func (Registry) List() []Tool {
	names := make([]string, 0, len(descriptions))
	for n := range descriptions {
		names = append(names, n)
	}
	sort.Strings(names)
	tools := make([]Tool, 0, len(names))
	for _, name := range names {
		fields, required := schemas(name)
		schema := map[string]any{"type": "object", "properties": fields, "additionalProperties": false}
		if len(required) > 0 {
			schema["required"] = required
		}
		tools = append(tools, Tool{name, descriptions[name], schema, map[string]bool{"readOnlyHint": true, "openWorldHint": false}})
	}
	return tools
}

type args struct {
	Query                         string
	Limit, Left, Right, FactionID int
}

func arguments(name string, raw json.RawMessage) (args, error) {
	var a args
	a.Limit = 5
	fields, required := schemas(name)
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	var input map[string]json.RawMessage
	if len(raw) > 2048 || json.Unmarshal(raw, &input) != nil || input == nil {
		return a, errors.New("expected an argument object")
	}
	for _, key := range required {
		if _, ok := input[key]; !ok {
			return a, fmt.Errorf("missing %s", key)
		}
	}
	for k, v := range input {
		if _, ok := fields[k]; !ok {
			return a, errors.New("unknown argument")
		}
		switch k {
		case "query":
			if json.Unmarshal(v, &a.Query) != nil {
				return a, errors.New("invalid query")
			}
			a.Query = strings.TrimSpace(a.Query)
			if a.Query == "" || utf8.RuneCountInString(a.Query) > 120 {
				return a, errors.New("query must contain 1 to 120 characters")
			}
		case "limit":
			var limit int
			if json.Unmarshal(v, &limit) != nil || limit < 1 || limit > 10 {
				return a, errors.New("limit must be 1 to 10")
			}
			a.Limit = limit
		case "left", "right", "factionID":
			var id int
			if json.Unmarshal(v, &id) != nil || id <= 0 || id > 2147483647 {
				return a, fmt.Errorf("invalid %s ID", k)
			}
			if k == "left" {
				a.Left = id
			} else if k == "right" {
				a.Right = id
			} else {
				a.FactionID = id
			}
		}
	}
	return a, nil
}
func (r Registry) Call(name string, raw json.RawMessage) (out Result, err error) {
	if _, ok := descriptions[name]; !ok {
		return out, errors.New("unknown tool")
	}
	a, err := arguments(name, raw)
	if err != nil {
		if r.Activity != nil {
			r.Activity(name, "unavailable")
		}
		return out, err
	}
	if r.Activity != nil {
		r.Activity(name, "started")
		defer func() { r.Activity(name, out.Status) }()
	}
	if cat, ok := privateTools[name]; ok {
		if r.View == nil {
			return Result{Status: "denied"}, nil
		}
		e := r.View.Read(cat)
		switch e.Status {
		case "current", "stale":
		case "unavailable":
			return Result{Status: "unavailable"}, nil
		default:
			return Result{Status: "denied"}, nil
		}
		out = Result{Status: e.Status, Source: e.Source, ObservedAt: e.ObservedAt, Freshness: e.Status}
		if name == "get_reputation" {
			if e.Status == "current" {
				out.Data, out.Truncated = reputationData(e.Text, a.FactionID)
				if out.Data == nil {
					out.Status = "unavailable"
				}
			}
			return out, nil
		}
		if name == "search_guides" {
			urls := []string{}
			for _, word := range strings.Fields(e.Text) {
				u, err := url.Parse(word)
				if err != nil || !(u.Scheme == "https" || u.Scheme == "http") || u.Host == "" || u.User != nil || len(word) > 1024 {
					continue
				}
				if strings.Contains(strings.ToLower(word), strings.ToLower(a.Query)) {
					if len(urls) == a.Limit {
						out.Truncated = true
						break
					}
					urls = append(urls, word)
				}
			}
			out.Data = urls
			return out, nil
		}
		text := e.Text
		if len(text) > 4096 {
			text = text[:4096]
			for !utf8.ValidString(text) && len(text) > 0 {
				text = text[:len(text)-1]
			}
			out.Truncated = true
		}
		out.Data = text
		return out, nil
	}
	d, freshness := r.Catalog.get()
	if d == nil {
		return Result{Status: "unavailable", Source: "Forever addon catalog"}, nil
	}
	out = Result{Status: "ok", Source: catalogSource(d), Freshness: freshness}
	match := searchQuery(a.Query)
	switch name {
	case "compare_items":
		get := func(id int) *Record {
			i := sort.Search(len(d.Items), func(i int) bool { return d.Items[i].ID >= id })
			if i < len(d.Items) && d.Items[i].ID == id {
				return &d.Items[i]
			}
			return nil
		}
		left, right := get(a.Left), get(a.Right)
		if left == nil || right == nil {
			out.Status = "unavailable"
			return out, nil
		}
		pair := map[string]any{"left": left, "right": right, "coverage": "Item stats, equip slots and stat weights unavailable."}
		if left.ItemLevel != nil && right.ItemLevel != nil {
			pair["itemLevelDeltaRightMinusLeft"] = *right.ItemLevel - *left.ItemLevel
		}
		out.Data = pair
	case "get_dungeon":
		out.Source = "ForeverDungeonJournal snapshot " + d.JournalSHA256 + " and source per record"
		hits := []Dungeon{}
		for _, row := range d.Dungeons {
			if match(row.ID, row.Name) {
				if len(hits) == a.Limit {
					out.Truncated = true
					break
				}
				hits = append(hits, row)
			}
		}
		out.Data = hits
	default:
		rows := d.Items
		if name == "search_quests" {
			rows = d.Quests
		}
		hits := []Record{}
		for _, row := range rows {
			if match(row.ID, row.Name) {
				if len(hits) == a.Limit {
					out.Truncated = true
					break
				}
				hits = append(hits, row)
			}
		}
		out.Data = hits
	}
	return out, nil
}

// Faction points are cumulative on the standard WoW reputation scale, including
// negative standings. Zero is an observed value; an absent row stays unknown.
type factionReputation struct {
	FactionID int    `json:"factionID"`
	Points    int    `json:"points"`
	Standing  int    `json:"standingID,omitempty"`
	Name      string `json:"name"`
}

func reputationData(text string, factionID int) (any, bool) {
	var rows []factionReputation
	for _, line := range strings.Split(text, "\n") {
		fields := strings.SplitN(line, "\t", 4)
		if len(fields) != 4 || fields[3] == "" {
			continue
		}
		id, idErr := strconv.Atoi(fields[0])
		points, pointsErr := strconv.Atoi(fields[1])
		rank, rankErr := strconv.Atoi(fields[2])
		if idErr != nil || id <= 0 || pointsErr != nil || rankErr != nil || rank < 0 || rank > 8 {
			continue
		}
		row := factionReputation{id, points, rank, fields[3]}
		if factionID == id {
			return row, false
		}
		if factionID == 0 {
			if len(rows) == 20 {
				return rows, true
			}
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return nil, false
	}
	return rows, false
}
