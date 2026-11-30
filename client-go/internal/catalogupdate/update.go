package catalogupdate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/ownership"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/transport"
)

type state struct {
	Schema            int    `json:"schema"`
	Current           string `json:"current"`
	Previous          string `json:"previous,omitempty"`
	Pending           bool   `json:"pending,omitempty"`
	CurrentValidated  bool   `json:"currentValidated,omitempty"`
	PreviousValidated bool   `json:"previousValidated,omitempty"`
}

type manager struct{ addons, store, versions string }

// Pending is read-only and is safe to check after the bridge owns its lock.
// A new installation has no recovery directory until its first catalog update.
func Pending(addons string) (bool, error) {
	m := manager{store: filepath.Join(addons, ".azermind-catalog")}
	state, err := m.load()
	return state.Pending, err
}

func openManager(addons string) (manager, error) {
	abs, err := filepath.Abs(addons)
	if err != nil {
		return manager{}, err
	}
	if info, err := os.Stat(filepath.Join(abs, "AzerMind", "AzerMind.toc")); err != nil || !info.Mode().IsRegular() {
		return manager{}, fmt.Errorf("missing AzerMind addon")
	}
	store := filepath.Join(abs, ".azermind-catalog")
	m := manager{abs, store, filepath.Join(store, "snapshots")}
	for _, path := range []string{m.store, m.versions} {
		if err = os.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
			return m, err
		}
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() {
			return m, fmt.Errorf("invalid catalog recovery directory")
		}
	}
	return m, nil
}

func (m manager) load() (state, error) {
	b, err := os.ReadFile(filepath.Join(m.store, "state.json"))
	if os.IsNotExist(err) {
		return state{Schema: 1}, nil
	}
	var s state
	if err != nil {
		return s, err
	}
	if err = json.Unmarshal(b, &s); err != nil || s.Schema != 1 || !digestValid(s.Current) || (s.Previous != "" && !digestValid(s.Previous)) {
		return s, fmt.Errorf("invalid catalog recovery journal")
	}
	return s, nil
}
func (m manager) save(s state) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return transport.AtomicWrite(filepath.Join(m.store, "state.json"), b)
}
func (m manager) verify(id string) (string, error) {
	if !digestValid(id) {
		return "", fmt.Errorf("invalid catalog snapshot ID")
	}
	path := filepath.Join(m.versions, id)
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("catalog snapshot is missing")
	}
	got, err := tree(path, "")
	if err != nil {
		return "", err
	}
	if got != id {
		return "", fmt.Errorf("retained catalog snapshot failed integrity check")
	}
	return path, nil
}

func (m manager) snapshot(from string) (string, error) {
	tmp, err := os.MkdirTemp(m.versions, "staging-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp) // tmp is the exclusively created staging folder.
	id, err := tree(from, tmp)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(m.versions, id)
	if _, err = os.Lstat(dest); err == nil {
		_, err = m.verify(id)
		return id, err
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	return id, os.Rename(tmp, dest)
}

// While the client is offline each live pack is exchanged via same-volume
// renames. A journal points to the complete pre-change snapshot throughout.
func (m manager) activate(id string) error {
	src, err := m.verify(id)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(m.store, "switch-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	fresh := filepath.Join(tmp, "next")
	retired := filepath.Join(tmp, "old")
	for _, dir := range []string{fresh, retired} {
		if err = os.Mkdir(dir, 0700); err != nil {
			return err
		}
	}
	checked, err := tree(src, fresh)
	if err != nil {
		return err
	}
	if checked != id {
		return fmt.Errorf("staged catalog verification failed")
	}
	for _, name := range packs {
		live := filepath.Join(m.addons, name)
		if info, err := os.Lstat(live); err == nil {
			if !info.IsDir() {
				return fmt.Errorf("catalog pack changed during update")
			}
			if err = os.Rename(live, filepath.Join(retired, name)); err != nil {
				return err
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		next := filepath.Join(fresh, name)
		if _, err = os.Lstat(next); err == nil {
			if err = os.Rename(next, live); err != nil {
				return err
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (m manager) recover(s *state) error {
	if !s.Pending {
		return nil
	}
	if err := m.activate(s.Current); err != nil {
		return fmt.Errorf("restore pre-update catalog: %w", err)
	}
	s.Pending = false
	return m.save(*s)
}

// Run serializes against both bridges and all catalog operations for the same
// addon directory. WoW itself must be closed while replacing discovered files.
func Run(action, addons, archive, digest string) error {
	if addons == "" {
		return fmt.Errorf("select the installed AddOns directory with --addons")
	}
	lock, err := ownership.Acquire(addons)
	if err != nil {
		return err
	}
	defer lock.Close()
	m, err := openManager(addons)
	if err != nil {
		return err
	}
	s, err := m.load()
	if err != nil {
		return err
	}
	if err = m.recover(&s); err != nil {
		return err
	}
	var next string
	var validated bool
	switch action {
	case "recover":
		return nil
	case "rollback":
		if s.Previous == "" {
			return fmt.Errorf("no previous catalog snapshot")
		}
		next = s.Previous
		path, err := m.verify(next)
		if err != nil {
			return err
		}
		validated = s.PreviousValidated
		if validated {
			if err = validate(path, m.addons); err != nil {
				return err
			}
		}
	case "update":
		tmp, err := os.MkdirTemp(m.store, "candidate-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		if err = extract(archive, digest, tmp); err != nil {
			return err
		}
		if err = validate(tmp, m.addons); err != nil {
			return err
		}
		validated = true
		next, err = m.snapshot(tmp)
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown catalog action")
	}
	before, err := m.snapshot(m.addons)
	if err != nil {
		return err
	}
	if next == before {
		return nil
	}
	s.CurrentValidated = s.CurrentValidated && s.Current == before
	s.Current = before
	s.Pending = true
	if err = m.save(s); err != nil {
		return err
	}
	if err = m.activate(next); err == nil {
		err = m.save(state{Schema: 1, Current: next, Previous: before, CurrentValidated: validated, PreviousValidated: s.CurrentValidated})
	}
	if err != nil {
		if undo := m.recover(&s); undo != nil {
			return errors.Join(err, fmt.Errorf("run catalog recover before launching WoW: %w", undo))
		}
		return err
	}
	return nil
}
