package client

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Hondraz/VERSE-Connect/internal/parser"
	"github.com/Hondraz/VERSE-Connect/internal/queue"
)

// Mock VERSE-TRADE server implementing the Connect ingest protocol.
func TestPairingAndQueueFlush(t *testing.T) {
	var gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/connect/events" {
			w.WriteHeader(404)
			return
		}
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		if gotAuth != "Bearer test-token" {
			w.WriteHeader(401)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "received": 1,
			"mission": map[string]any{"name": "Trading · Example", "phase": "Prodej", "paused": false},
			"last":    map[string]string{"ship": "DRAK_Ironclad", "location": "MIC-L5"},
		})
	}))
	defer srv.Close()

	q, err := queue.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ev := parser.Event{ID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Kind: "sell_request", Time: "2026-01-01T11:00:00Z",
		Resource: "11111111-2222-3333-4444-555555555555", SCU: 2160, Amount: 2095200, Auto: true}
	q.Add([]parser.Event{ev, ev}) // duplicate must be dropped
	if q.Len() != 1 {
		t.Fatalf("queue len = %d", q.Len())
	}

	cl := New(srv.URL, "wrong")
	if _, err := cl.Send(q.Peek(100), true, true); err == nil {
		t.Fatal("expected 401 for wrong token")
	}
	if q.Len() != 1 {
		t.Fatal("queue must keep events while server rejects/offline")
	}

	cl = New(srv.URL, "test-token")
	resp, err := cl.Send(q.Peek(100), true, true)
	if err != nil {
		t.Fatal(err)
	}
	q.Drop(1)
	if q.Len() != 0 || resp.Mission == nil || resp.Mission.Phase != "Prodej" {
		t.Errorf("flush failed: len=%d resp=%+v", q.Len(), resp)
	}
	events := gotBody["events"].([]any)
	sent := events[0].(map[string]any)
	if sent["resource"] != ev.Resource || sent["scu"].(float64) != 2160 || sent["amount"].(float64) != 2095200 {
		t.Errorf("commodity/qty/price not sent: %v", sent)
	}
	if gotBody["version"] != Version || gotBody["game_running"] != true || gotBody["log_ok"] != true {
		t.Errorf("heartbeat fields missing: %v", gotBody)
	}
}
