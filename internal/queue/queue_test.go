package queue

import (
	"fmt"
	"testing"

	"github.com/Hondraz/VERSE-Connect/internal/parser"
)

func ev(id string) parser.Event { return parser.Event{ID: id, Kind: "ship"} }

func TestAddBatchDedupAndPersist(t *testing.T) {
	dir := t.TempDir()
	q, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if added := q.Add([]parser.Event{ev("a"), ev("b"), ev("a")}); added != 2 {
		t.Fatalf("added=%d want 2", added)
	}
	if q.Len() != 2 || len(q.Peek(10)) != 2 {
		t.Fatalf("len=%d peek=%d", q.Len(), len(q.Peek(10)))
	}
	q2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if q2.Len() != 2 {
		t.Fatalf("persisted len=%d want 2", q2.Len())
	}
	q2.Drop(1)
	if q2.Len() != 1 || q2.Peek(1)[0].ID != "b" {
		t.Fatalf("after drop len=%d peek=%v", q2.Len(), q2.Peek(1))
	}
}

func TestCapBoundsEventsAndSeen(t *testing.T) {
	q, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	batch := make([]parser.Event, 0, MaxEvents+500)
	for i := 0; i < MaxEvents+500; i++ {
		batch = append(batch, ev(fmt.Sprint(i)))
	}
	q.Add(batch)
	if q.Len() != MaxEvents {
		t.Fatalf("len=%d want %d", q.Len(), MaxEvents)
	}
	if len(q.seen) != MaxEvents {
		t.Fatalf("seen=%d want %d (dedup index must stay bounded)", len(q.seen), MaxEvents)
	}
	if q.Peek(1)[0].ID != "500" {
		t.Fatalf("oldest kept=%s want 500", q.Peek(1)[0].ID)
	}
}
