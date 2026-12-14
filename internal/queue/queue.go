// Package queue persists unsent events across outages and restarts.
package queue

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/Hondraz/VERSE-Connect/internal/parser"
)

const MaxEvents = 5000

type Queue struct {
	mu     sync.Mutex
	path   string
	events []parser.Event
	seen   map[string]bool
}

func Open(dir string) (*Queue, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	q := &Queue{path: filepath.Join(dir, "queue.json"), seen: map[string]bool{}}
	if data, err := os.ReadFile(q.path); err == nil {
		_ = json.Unmarshal(data, &q.events)
		for _, e := range q.events {
			q.seen[e.ID] = true
		}
	}
	return q, nil
}

func (q *Queue) saveLocked() error {
	data, err := json.Marshal(q.events)
	if err != nil {
		return err
	}
	tmp := q.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, q.path)
}

// Add appends new events, skipping duplicates by id.
func (q *Queue) Add(events []parser.Event) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	added := 0
	for _, e := range events {
		if q.seen[e.ID] {
			continue
		}
		q.seen[e.ID] = true
		q.events = append(q.events, e)
		added++
	}
	if len(q.events) > MaxEvents {
		q.events = append([]parser.Event(nil), q.events[len(q.events)-MaxEvents:]...)
		// Keep the dedup index bounded too: without this it grew
		// by one entry per event ever seen during a long initial
		// Game.log scan.
		q.seen = make(map[string]bool, len(q.events))
		for _, e := range q.events {
			q.seen[e.ID] = true
		}
	}
	if added > 0 {
		_ = q.saveLocked()
	}
	return added
}

func (q *Queue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.events)
}

// Peek returns up to n oldest events without removing them.
func (q *Queue) Peek(n int) []parser.Event {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.events) < n {
		n = len(q.events)
	}
	return append([]parser.Event(nil), q.events[:n]...)
}

// Drop removes the first n events after successful delivery.
func (q *Queue) Drop(n int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if n > len(q.events) {
		n = len(q.events)
	}
	q.events = q.events[n:]
	_ = q.saveLocked()
}
