package catalogupdate

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/knowledge"
)

type toc struct {
	interfaceID, version string
	files                []string
}

func readTOC(name string) (toc, error) {
	var t toc
	f, err := os.Open(name)
	if err != nil {
		return t, err
	}
	defer f.Close()
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scan.Text(), "\uFEFF"))
		switch {
		case strings.HasPrefix(line, "## Interface:"):
			t.interfaceID = strings.TrimSpace(strings.TrimPrefix(line, "## Interface:"))
		case strings.HasPrefix(line, "## Version:"):
			t.version = strings.TrimSpace(strings.TrimPrefix(line, "## Version:"))
		case line != "" && !strings.HasPrefix(line, "#"):
			t.files = append(t.files, line)
		}
	}
	return t, scan.Err()
}

var chunkName = regexp.MustCompile(`^([a-zA-Z]+)-([1-9][0-9]*)\.lua$`)

func countRows(path, kind string, ids map[int]bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 4096), maxFile)
	prefix := "AzerMindCatalog." + kind + "["
	for s.Scan() {
		line := s.Text()
		if strings.HasPrefix(line, "--") || line == "" {
			continue
		}
		number, _, ok := strings.Cut(strings.TrimPrefix(line, prefix), "]={")
		id, err := strconv.Atoi(number)
		if !ok || !strings.HasPrefix(line, prefix) || err != nil || id < 1 || ids[id] {
			return fmt.Errorf("unexpected or duplicate record in %s", filepath.Base(path))
		}
		ids[id] = true
	}
	return s.Err()
}

func validate(root, addons string) error {
	mainDir := filepath.Join(addons, "AzerMind")
	main, err := readTOC(filepath.Join(mainDir, "AzerMind.toc"))
	if err != nil || main.interfaceID == "" {
		return fmt.Errorf("AzerMind addon interface missing")
	}
	data := filepath.Join(root, packs[0])
	manifestFile := filepath.Join(data, "manifest.json")
	if err := knowledge.CheckIndex(filepath.Join(data, knowledge.IndexName), manifestFile, filepath.Join(mainDir, "InstancesData.json")); err != nil {
		return fmt.Errorf("incompatible knowledge index or installed journal: %w", err)
	}
	b, err := os.ReadFile(manifestFile)
	if err != nil {
		return err
	}
	var manifest struct {
		Version, SHA256 string
		Counts          map[string]int
	}
	if err = json.Unmarshal(b, &manifest); err != nil {
		return err
	}
	for _, name := range []string{"NOTICE.md", "SOURCE-LICENSE.md", "SOURCE-gpl-3.0.md"} {
		if st, err := os.Stat(filepath.Join(data, name)); err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			return fmt.Errorf("missing catalog attribution %s", name)
		}
	}
	bootstrap, err := os.ReadFile(filepath.Join(data, "Catalog.lua"))
	if err != nil || !strings.Contains(string(bootstrap), `["version"]="`+manifest.Version+`"`) || !strings.Contains(string(bootstrap), `["sha256"]="`+manifest.SHA256+`"`) {
		return fmt.Errorf("Lua and JSON manifest mismatch")
	}
	categories := [][]string{{"itemIndex", "questIndex"}, {"items"}, {"quests"}, {"npcs", "objects"}}
	for i, pack := range packs {
		dir := filepath.Join(root, pack)
		t, err := readTOC(filepath.Join(dir, pack+".toc"))
		if err != nil || len(t.files) < 2 || t.version != manifest.Version || t.interfaceID != main.interfaceID {
			return fmt.Errorf("incompatible or missing %s TOC", pack)
		}
		files := t.files
		if i == 0 {
			if files[0] != "Catalog.lua" {
				return fmt.Errorf("missing catalog initialization")
			}
			files = files[1:]
		} else {
			if files[len(files)-1] != "Ready.lua" {
				return fmt.Errorf("missing catalog completion marker")
			}
			ready, err := os.ReadFile(filepath.Join(dir, "Ready.lua"))
			if err != nil || strings.TrimSpace(string(ready)) != "AzerMindCatalog.loaded."+strings.TrimPrefix(pack, "AzerMind_Data_")+"=true" {
				return fmt.Errorf("invalid completion marker for %s", pack)
			}
			files = files[:len(files)-1]
		}
		counts := map[string]int{}
		records := map[string]map[int]bool{}
		for _, kind := range categories[i] {
			records[kind] = map[int]bool{}
		}
		for _, file := range files {
			m := chunkName.FindStringSubmatch(file)
			if m == nil || records[m[1]] == nil {
				return fmt.Errorf("unsupported chunk in %s", pack)
			}
			index, err := strconv.Atoi(m[2])
			if err != nil || index != counts[m[1]]+1 {
				return fmt.Errorf("missing or unordered chunk in %s", pack)
			}
			counts[m[1]] = index
			if err = countRows(filepath.Join(dir, file), m[1], records[m[1]]); err != nil {
				return err
			}
		}
		for kind, ids := range records {
			key := kind
			if kind == "itemIndex" {
				key = "items"
			} else if kind == "questIndex" {
				key = "quests"
			}
			if counts[kind] == 0 || len(ids) != manifest.Counts[key] {
				return fmt.Errorf("incomplete %s catalog", kind)
			}
		}
	}
	return nil
}
