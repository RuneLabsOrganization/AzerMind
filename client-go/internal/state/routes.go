package state

import (
	"encoding/json"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
	"time"
)

func (s *Store) ApplyRoutes(commands []json.RawMessage, now time.Time) (*protocol.RouteMap, int, bool, error) {
	s.Lock()
	defer s.Unlock()
	previous := s.Map
	next, invalid, changed := protocol.UpdatedRoutes(previous, commands, now)
	if !changed {
		return previous, invalid, false, nil
	}
	s.Map = next
	if err := s.saveLocked(); err != nil {
		s.Map = previous
		return previous, invalid, false, err
	}
	return next, invalid, true, nil
}
