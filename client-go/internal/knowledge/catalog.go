package knowledge

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
)

const maxPacked = 4 << 20
const maxData = 24 << 20
const IndexName = "Knowledge.json.gz"

type Record struct {
	ID                         int                    `json:"id"`
	Name                       string                 `json:"name"`
	RequiredLevel              *int                   `json:"requiredLevel,omitempty"`
	ItemLevel                  *int                   `json:"itemLevel,omitempty"`
	ClassID                    *int                   `json:"classID,omitempty"`
	SubclassID                 *int                   `json:"subclassID,omitempty"`
	Level                      *int                   `json:"level,omitempty"`
	ZoneID                     *int                   `json:"zoneID,omitempty"`
	MinimumReputation          *ReputationRequirement `json:"minimumReputation,omitempty"`
	MaximumReputationExclusive *ReputationRequirement `json:"maximumReputationExclusive,omitempty"`
}
type ReputationRequirement struct {
	FactionID   int    `json:"factionID"`
	Points      int    `json:"points"`
	FactionName string `json:"factionName,omitempty"`
}
type Dungeon struct {
	ID       int      `json:"id"`
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Level    string   `json:"level"`
	Location string   `json:"location"`
	Source   string   `json:"source"`
	Status   string   `json:"status,omitempty"`
	Bosses   []string `json:"bosses"`
}
type manifest struct {
	Schema, Layout                          int
	Flavor, Version, Source, Commit, SHA256 string
	Counts                                  struct{ Items, Quests int }
	raw                                     json.RawMessage
}

func (m *manifest) UnmarshalJSON(b []byte) error {
	type plain manifest
	if err := json.Unmarshal(b, (*plain)(m)); err != nil {
		return err
	}
	m.raw = append(m.raw[:0], b...)
	return nil
}

type catalogData struct {
	Manifest      manifest
	JournalSHA256 string
	Items, Quests []Record
	Dungeons      []Dungeon
}
type Catalog struct {
	UsePrevious  bool
	once         sync.Once
	file, backup string
	data         *catalogData
	recovered    bool
}

func Open(addonDir, cacheDir string) *Catalog {
	return &Catalog{file: filepath.Join(addonDir, "AzerMind_Data", IndexName), backup: filepath.Join(cacheDir, "last-good-"+IndexName)}
}
func boundedRead(reader io.Reader, max int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, max+1))
	if int64(len(data)) > max {
		return nil, errors.New("size limit exceeded")
	}
	return data, err
}
func decodeCatalog(packed []byte) (*catalogData, error) {
	r, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	raw, err := boundedRead(r, maxData)
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Schema int
		SHA256 string
		Data   json.RawMessage
	}
	if err = json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(envelope.Data)
	if envelope.Schema != 1 || hex.EncodeToString(sum[:]) != envelope.SHA256 {
		return nil, errors.New("invalid catalog digest or schema")
	}
	var d catalogData
	if err = json.Unmarshal(envelope.Data, &d); err != nil {
		return nil, err
	}
	m := d.Manifest
	if m.Schema != 1 || m.Layout != 2 || m.Flavor != "Forever" || m.Source != "QuestieDB" || m.Version == "" || len(m.SHA256) != 64 || len(d.JournalSHA256) != 64 || len(d.Items) != m.Counts.Items || len(d.Quests) != m.Counts.Quests || len(d.Items) == 0 || len(d.Quests) == 0 || len(d.Dungeons) == 0 {
		return nil, errors.New("incompatible catalog")
	}
	for _, rows := range [][]Record{d.Items, d.Quests} {
		prev := 0
		for _, r := range rows {
			if r.ID <= prev || r.Name == "" || len(r.Name) > 512 {
				return nil, errors.New("invalid or unordered catalog row")
			}
			prev = r.ID
		}
	}
	for _, dungeon := range d.Dungeons {
		if dungeon.ID <= 0 || len(dungeon.Name) > 512 || dungeon.Name == "" || len(dungeon.Bosses) > 100 {
			return nil, errors.New("invalid dungeon")
		}
	}
	return &d, nil
}
func readCatalog(file string) (*catalogData, []byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	b, err := boundedRead(f, maxPacked)
	if err != nil {
		return nil, nil, err
	}
	d, err := decodeCatalog(b)
	return d, b, err
}

// CheckIndex verifies staged knowledge data against both addon data sources
// before installation. Validation does not populate or modify the live cache.
func CheckIndex(file, manifestFile, journalFile string) error {
	d, _, err := readCatalog(file)
	if err != nil {
		return err
	}
	readJSON := func(file string, limit int64, v any) error {
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		raw, err := boundedRead(f, limit)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, v)
	}
	var standalone, embedded map[string]any
	if err = readJSON(manifestFile, 256<<10, &standalone); err != nil {
		return err
	}
	if err = json.Unmarshal(d.Manifest.raw, &embedded); err != nil {
		return err
	}
	if !reflect.DeepEqual(standalone, embedded) {
		return errors.New("knowledge index and Lua catalog manifests differ")
	}
	var journal struct{ SourceSHA256 string }
	if err = readJSON(journalFile, 8<<20, &journal); err != nil {
		return err
	}
	if journal.SourceSHA256 != d.JournalSHA256 {
		return errors.New("knowledge index requires a matching instance journal")
	}
	return nil
}
func (c *Catalog) load() {
	previous := filepath.Join(filepath.Dir(c.backup), "previous-"+IndexName)
	if c.UsePrevious {
		c.data, _, _ = readCatalog(previous)
		c.recovered = true
		return
	}
	d, b, err := readCatalog(c.file)
	if err != nil {
		c.data, _, _ = readCatalog(c.backup)
		if c.data == nil {
			c.data, _, _ = readCatalog(previous)
		}
		c.recovered = c.data != nil
		return
	}
	c.data = d
	// Preserve a validated local fallback if the next addon update is partial or corrupt.
	current, err := os.Open(c.backup)
	if err == nil {
		old, _ := boundedRead(current, maxPacked)
		current.Close()
		if bytes.Equal(b, old) {
			return
		}
		if _, err := decodeCatalog(old); err == nil {
			if err = saveIndex(previous, old); err != nil {
				return
			}
		}
	}
	_ = saveIndex(c.backup, b)
}
func saveIndex(file string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(file), ".knowledge-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}
func (c *Catalog) get() (*catalogData, string) {
	if c == nil {
		return nil, "unavailable"
	}
	c.once.Do(c.load)
	if c.recovered {
		return c.data, "previous verified snapshot"
	}
	return c.data, "bundled snapshot"
}
func catalogSource(d *catalogData) string {
	return fmt.Sprintf("%s %s (%s), Forever", d.Manifest.Source, d.Manifest.Version, d.Manifest.Commit)
}
func searchQuery(query string) func(int, string) bool {
	if exact, err := strconv.Atoi(query); err == nil {
		return func(id int, _ string) bool { return id == exact }
	}
	needle := strings.ToLower(query)
	return func(_ int, name string) bool { return strings.Contains(strings.ToLower(name), needle) }
}
