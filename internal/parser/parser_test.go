package parser

import (
	"os"
	"strings"
	"testing"
)

func TestBuySellCommodity(t *testing.T) {
	data, err := os.ReadFile("../../testdata/sample.log")
	if err != nil {
		t.Fatal(err)
	}
	var events []Event
	for _, line := range strings.Split(string(data), "\n") {
		events = append(events, ParseLine(line)...)
	}
	var buy, sell, ship, target *Event
	var locations []string
	for i := range events {
		switch events[i].Kind {
		case "buy_request":
			buy = &events[i]
		case "sell_request":
			sell = &events[i]
		case "ship":
			ship = &events[i]
		case "quantum_target":
			target = &events[i]
		case "location":
			locations = append(locations, events[i].Code)
		}
	}
	if buy == nil || sell == nil || ship == nil || target == nil {
		t.Fatalf("missing events: %+v", events)
	}
	// Commodity GUID, quantity in SCU and total price must survive.
	if buy.Resource != "11111111-2222-3333-4444-555555555555" || buy.SCU != 2160 || buy.Amount != 1684704 {
		t.Errorf("buy parsed wrong: %+v", buy)
	}
	if sell.Resource != buy.Resource || sell.SCU != 2160 || sell.Amount != 2095200 {
		t.Errorf("sell parsed wrong: %+v", sell)
	}
	if ship.Code != "DRAK_Ironclad" {
		t.Errorf("ship = %q", ship.Code)
	}
	if target.Code != "LOC_rs_ext_stan-terra_jp1" {
		t.Errorf("target = %q", target.Code)
	}
	// Location evidence comes from inventory lines in a real Game.log.
	if len(locations) != 2 || locations[0] != "RR_CRU_LEO" || locations[1] != "RR_MIC_L5" {
		t.Errorf("locations = %v", locations)
	}
	for _, e := range events {
		if len(e.ID) != 64 {
			t.Errorf("event id not sha256 hex: %+v", e)
		}
	}
}

func TestDeduper(t *testing.T) {
	d := NewDeduper()
	line := "<2026-01-01T10:00:00.000Z> x DRAK_Ironclad_123456789[1] y"
	first := d.Filter(ParseLine(line))
	second := d.Filter(ParseLine(line))
	if len(first) != 1 || len(second) != 0 {
		t.Errorf("dedup failed: %d then %d", len(first), len(second))
	}
}

// TestRealLog runs only when VERSE_CONNECT_REAL_LOG points at a real
// Game.log; the file itself is never committed.
func TestRealLog(t *testing.T) {
	path := os.Getenv("VERSE_CONNECT_REAL_LOG")
	if path == "" {
		t.Skip("no real log configured")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	d := NewDeduper()
	for _, line := range strings.Split(string(data), "\n") {
		for _, e := range d.Filter(ParseLine(line)) {
			counts[e.Kind]++
			if (e.Kind == "buy_request" || e.Kind == "sell_request") &&
				(e.Resource == "" || e.SCU <= 0 || e.Amount <= 0) {
				t.Errorf("trade without commodity/qty/price: %+v", e)
			}
		}
	}
	t.Logf("event counts: %v", counts)
	if counts["ship"] == 0 {
		t.Error("ship not recognized in real log")
	}
	if counts["buy_request"]+counts["sell_request"] == 0 {
		t.Error("no commodity trade recognized in real log")
	}
	if counts["location"] == 0 {
		t.Error("no location recognized in real log")
	}
}
