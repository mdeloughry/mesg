package hub

import (
	"context"
	"fmt"
	"sync"

	"app/protocol"
)

// MemoryStore is an in-process Store for tests.
type MemoryStore struct {
	mu       sync.Mutex
	channels map[string][]protocol.Message
}

func (s *MemoryStore) Head(_ context.Context, channel string) (int64, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ms := s.channels[channel]
	if len(ms) == 0 {
		return 0, 0, nil
	}
	last := ms[len(ms)-1]

	return last.Seq, last.Time, nil
}

func (s *MemoryStore) Append(_ context.Context, m protocol.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.channels == nil {
		s.channels = map[string][]protocol.Message{}
	}
	if want := int64(len(s.channels[m.Channel])) + 1; m.Seq != want {
		return fmt.Errorf("seq %d is taken or out of order, want %d", m.Seq, want)
	}
	s.channels[m.Channel] = append(s.channels[m.Channel], m)

	return nil
}

func (s *MemoryStore) After(_ context.Context, channel string, seq int64, limit int) ([]protocol.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ms := s.channels[channel]
	start := min(max(seq, 0), int64(len(ms)))
	end := min(start+int64(limit), int64(len(ms)))

	return append([]protocol.Message(nil), ms[start:end]...), nil
}

func (s *MemoryStore) Latest(_ context.Context, channel string, limit int) ([]protocol.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ms := s.channels[channel]

	return append([]protocol.Message(nil), ms[max(len(ms)-limit, 0):]...), nil
}
