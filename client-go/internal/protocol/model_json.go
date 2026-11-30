package protocol

import "encoding/json"

// Both Go and Node accept a simple model ID or provider-specific metadata.
func (m *Model) UnmarshalJSON(b []byte) error {
	var id string
	unknown := false
	if json.Unmarshal(b, &id) == nil {
		*m = Model{Model: id, Name: id, EffortsKnown: &unknown}
		return nil
	}
	var row struct {
		Model, ID, Slug, Name string
		DisplayName           string `json:"display_name"`
		EffortsKnown          *bool  `json:"effortsKnown"`
		Efforts               []json.RawMessage
		Levels                []json.RawMessage `json:"supported_reasoning_levels"`
		Reasoning             []json.RawMessage `json:"reasoning_efforts"`
		Capabilities          struct {
			Efforts []json.RawMessage `json:"reasoning_effort"`
		}
	}
	if err := json.Unmarshal(b, &row); err != nil {
		return err
	}
	id = row.Model
	if id == "" {
		id = row.ID
	}
	if id == "" {
		id = row.Slug
	}
	name := row.Name
	if name == "" {
		name = row.DisplayName
	}
	if name == "" {
		name = id
	}
	levels := row.Efforts
	if levels == nil {
		levels = row.Levels
	}
	if levels == nil {
		levels = row.Reasoning
	}
	if levels == nil {
		levels = row.Capabilities.Efforts
	}
	known := levels != nil && (row.EffortsKnown == nil || *row.EffortsKnown)
	*m = Model{Model: id, Name: name, EffortsKnown: &known}
	for _, raw := range levels {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			var object struct{ Effort, ID, Value string }
			if json.Unmarshal(raw, &object) != nil {
				continue
			}
			s = object.Effort
			if s == "" {
				s = object.ID
			}
			if s == "" {
				s = object.Value
			}
		}
		if s != "" {
			m.Efforts = append(m.Efforts, s)
		}
	}
	return nil
}
