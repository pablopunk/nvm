package dictation

import (
	"encoding/json"
	"sync"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// fakeSettings keeps the declared settings' values, refusing what the host refuses, and records the display text the
// built-in publishes. Like the host's, it takes calls from any goroutine: a dictation learns microphones in the
// background while its run reads the settings.
type fakeSettings struct {
	api.Settings
	mu       sync.Mutex
	values   map[string]json.RawMessage
	displays map[string]string
}

func (s *fakeSettings) Get(id string, into any) error {
	definition, found := declared(id)
	if !found {
		return api.ErrNotFound
	}
	s.mu.Lock()
	value, stored := s.values[id]
	s.mu.Unlock()
	if !stored {
		value = definition.Value
	}
	return json.Unmarshal(value, into)
}

func (s *fakeSettings) Set(id string, value any) error {
	definition, found := declared(id)
	if !found {
		return api.ErrNotFound
	}
	raw, err := json.Marshal(value)
	if err == nil {
		err = definition.CheckValue(raw)
	}
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.values[id] = raw
	s.mu.Unlock()
	return nil
}

func (s *fakeSettings) PublishDisplay(id, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.displays[id] = text
	return nil
}

// choose stores the values as if the user picked them on the settings page.
func (s *fakeSettings) choose(t *testing.T, values map[string]any) {
	t.Helper()
	for id, value := range values {
		if err := s.Set(id, value); err != nil {
			t.Fatalf("choose %s: %v", id, err)
		}
	}
}
