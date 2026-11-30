package catalogupdate

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root, file, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}
func fixtureAddon(t *testing.T, source string) string {
	t.Helper()
	dest := t.TempDir()
	for _, file := range []string{"AzerMind/AzerMind.toc", "AzerMind/InstancesData.json"} {
		b, e := os.ReadFile(filepath.Join(source, filepath.FromSlash(file)))
		if e != nil {
			t.Fatal(e)
		}
		write(t, dest, file, string(b))
	}
	return dest
}
func releaseZip(t *testing.T, source string) (string, string) {
	t.Helper()
	name := filepath.Join(t.TempDir(), "release.zip")
	f, e := os.Create(name)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.New()
	z := zip.NewWriter(io.MultiWriter(f, h))
	for _, pack := range packs {
		e = filepath.WalkDir(filepath.Join(source, pack), func(path string, d fs.DirEntry, e error) error {
			if e != nil || d.IsDir() {
				return e
			}
			name, e := filepath.Rel(source, path)
			if e != nil {
				return e
			}
			w, e := z.CreateHeader(&zip.FileHeader{Name: filepath.ToSlash(name), Method: zip.Store})
			if e != nil {
				return e
			}
			in, e := os.Open(path)
			if e != nil {
				return e
			}
			_, e = io.Copy(w, in)
			in.Close()
			return e
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	// The catalog updater ignores the rest of the addon release.
	w, e := z.Create("AzerMind/Inbox.lua")
	if e != nil {
		t.Fatal(e)
	}
	fmt.Fprint(w, "release inbox")
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	return name, fmt.Sprintf("%x", h.Sum(nil))
}
func idOf(t *testing.T, root string) string {
	t.Helper()
	id, e := tree(root, "")
	if e != nil {
		t.Fatal(e)
	}
	return id
}

func TestRealCatalogUpdateAndRollback(t *testing.T) {
	src := filepath.Join("..", "..", "..", "addon")
	addons := fixtureAddon(t, src)
	write(t, addons, "AzerMind/Inbox.lua", "private")
	write(t, addons, "AzerMind_Data/old.json", "local installation")
	write(t, addons, "AzerMind_Data_World/npcs-1.lua", "legacy version")
	oldID := idOf(t, addons)
	zip, digest := releaseZip(t, src)
	if e := Run("update", addons, zip, strings.Repeat("0", 64)); e == nil {
		t.Fatal("bad digest accepted")
	}
	if idOf(t, addons) != oldID {
		t.Fatal("invalid archive changed live packs")
	}
	if e := Run("update", addons, zip, digest); e != nil {
		t.Fatal(e)
	}
	if got, want := idOf(t, addons), idOf(t, src); got != want {
		t.Fatalf("installed %s, expected complete %s", got, want)
	}
	if e := Run("update", addons, zip, digest); e != nil {
		t.Fatal(e)
	}
	if e := Run("rollback", addons, "", ""); e != nil {
		t.Fatal(e)
	}
	if idOf(t, addons) != oldID {
		t.Fatal("rollback did not restore original catalog")
	}
	if b, _ := os.ReadFile(filepath.Join(addons, "AzerMind", "Inbox.lua")); string(b) != "private" {
		t.Fatal("unrelated inbox changed")
	}
	m, e := openManager(addons)
	if e != nil {
		t.Fatal(e)
	}
	s, e := m.load()
	if e != nil {
		t.Fatal(e)
	}
	dir := filepath.Join(m.versions, s.Previous)
	if e = os.Remove(filepath.Join(dir, "AzerMind_Data", "itemIndex-1.lua")); e != nil {
		t.Fatal(e)
	}
	if e = validate(dir, addons); e == nil {
		t.Fatal("missing referenced chunk accepted")
	}
	if e = Run("rollback", addons, "", ""); e == nil || idOf(t, addons) != oldID {
		t.Fatal("corrupt rollback target modified live catalog")
	}
}

func TestRecoverInterruptedMultiPackSwap(t *testing.T) {
	addons := t.TempDir()
	write(t, addons, "AzerMind/AzerMind.toc", "## Interface: 16001")
	for _, p := range packs {
		write(t, addons, p+"/data.txt", "original")
	}
	m, e := openManager(addons)
	if e != nil {
		t.Fatal(e)
	}
	before, e := m.snapshot(addons)
	if e != nil {
		t.Fatal(e)
	}
	if e = m.save(state{Schema: 1, Current: before, Pending: true}); e != nil {
		t.Fatal(e)
	}
	// Reproduce interruption after the first replacement and after removing
	// the next live directory but before moving its replacement into place.
	write(t, addons, packs[0]+"/data.txt", "updated")
	if e = os.Rename(filepath.Join(addons, packs[1]), filepath.Join(m.store, "interrupted-old")); e != nil {
		t.Fatal(e)
	}
	if e = Run("recover", addons, "", ""); e != nil {
		t.Fatal(e)
	}
	if idOf(t, addons) != before {
		t.Fatal("recovery left mixed generations")
	}
	if e = Run("recover", addons, "", ""); e != nil {
		t.Fatal(e)
	}
	s, e := m.load()
	if e != nil || s.Pending {
		t.Fatalf("pending journal after recovery: %v %v", s, e)
	}
}
