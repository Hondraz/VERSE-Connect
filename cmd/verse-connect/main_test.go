package main

import (
	"sync"
	"testing"
	"time"
)

// The GUI refresh must never block on the state lock, otherwise a
// busy background goroutine freezes the whole window.
func TestTryGetDoesNotBlock(t *testing.T) {
	s := State{mu: &sync.Mutex{}, Ship: "Ironclad"}
	if st, ok := s.tryGet(); !ok || st.Ship != "Ironclad" {
		t.Fatalf("tryGet=%+v ok=%v", st, ok)
	}
	s.mu.Lock()
	done := make(chan bool, 1)
	go func() {
		_, ok := s.tryGet()
		done <- ok
	}()
	select {
	case ok := <-done:
		if ok {
			t.Fatal("tryGet succeeded while lock held")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("tryGet blocked on held lock")
	}
	s.mu.Unlock()
}
