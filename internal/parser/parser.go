// Package parser extracts VERSE Connect events from Star Citizen Game.log lines.
package parser

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Event is one observation sent to a VERSE-TRADE server.
// Kinds match the server protocol: location, quantum_target,
// quantum_arrival, ship, buy_request, sell_request, trade_error,
// mission_end, mission_accept.
type Event struct {
	ID       string  `json:"id"`
	Kind     string  `json:"kind"`
	Time     string  `json:"time"`
	Code     string  `json:"code,omitempty"`
	Resource string  `json:"resource,omitempty"` // commodity GUID for buy/sell
	SCU      float64 `json:"scu,omitempty"`
	Amount   float64 `json:"amount,omitempty"` // total price in aUEC
	Auto     bool    `json:"auto,omitempty"`
}

var (
	tsRe = regexp.MustCompile(`^<(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z)>`)
	// Ship entity names are MAKER_Model[_Variant]_<instance id>, e.g.
	// DRAK_Ironclad_123456789 or AEGS_Avenger_Titan_3687285654515.
	// The model may span several underscore words; matching only one
	// word missed every multi-word ship (Avenger Titan, Cutlass Black,
	// Hull B, ...) and left a stale single-word ship on screen.
	// Makers are whitelisted so components/items do not pose as ships.
	shipRe    = regexp.MustCompile(`\b((?:AEGS|ANVL|ARGO|BANU|CNOU|CRUS|DRAK|ESPR|GATAC|KRIG|MISC|MRAI|ORIG|RSI|TMBL|VNCL|XIAN)(?:_[A-Za-z0-9]+)+)_\d{6,}\b`)
	locRe     = regexp.MustCompile(`\b(LOC_[A-Za-z0-9_-]+|RR_[A-Z]+_[A-Za-z0-9]+|rs_ext_[a-z0-9_-]+|Stanton\d[a-z]?_[A-Za-z]+|Pyro\d_[A-Za-z]+|Nyx_[A-Za-z]+|ObjectContainer_[A-Za-z]+_City)\b`)
	targetRe  = regexp.MustCompile(`selected point ([A-Za-z0-9_-]+) as their destination`)
	routeRe   = regexp.MustCompile(`route to destination ([A-Za-z0-9_-]+)`)
	fieldRe   = regexp.MustCompile(`(\w+)\[([^\]]*)\]`)
	uuidRe    = regexp.MustCompile(`^[a-fA-F0-9-]{36}$`)
	missionRe = regexp.MustCompile(`(?i)mission (accepted|complete|completed|failed|ended)`)
)

// fields returns key[value] pairs from a log line.
func fields(line string) map[string]string {
	out := map[string]string{}
	for _, m := range fieldRe.FindAllStringSubmatch(line, -1) {
		out[m[1]] = m[2]
	}
	return out
}

func num(s string) float64 {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "cSCU"))
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

// isNumericCode reports a bare numeric id (e.g. a quantum target
// 990401326013). It names nothing a human or the server can match,
// so it must never be shown as a location or stored as a target.
func isNumericCode(code string) bool {
	if code == "" {
		return true
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// cleanShipCode strips AI/template suffixes from a ship class name,
// e.g. AEGS_Avenger_Titan_PU_AI_CRIM -> AEGS_Avenger_Titan.
func cleanShipCode(code string) string {
	parts := strings.Split(code, "_")
	suffix := map[string]bool{"PU": true, "AI": true, "CRIM": true,
		"CIV": true, "FF": true, "Template": true}
	for len(parts) > 2 && suffix[parts[len(parts)-1]] {
		parts = parts[:len(parts)-1]
	}
	return strings.Join(parts, "_")
}

func makeEvent(kind, line string, ts time.Time) Event {
	sum := sha256.Sum256([]byte(kind + "\n" + line))
	return Event{ID: hex.EncodeToString(sum[:]), Kind: kind, Time: ts.UTC().Format(time.RFC3339Nano)}
}

// ParseLine parses one Game.log line. It returns nil when the line
// carries no event VERSE cares about. Commodity trades are the core:
// buy/sell requests carry the commodity GUID, quantity and total price.
func ParseLine(line string) []Event {
	m := tsRe.FindStringSubmatch(line)
	if m == nil {
		return nil
	}
	ts, err := time.Parse(time.RFC3339Nano, m[1])
	if err != nil {
		return nil
	}
	var out []Event

	switch {
	case strings.Contains(line, "SendCommodityBuyRequest"):
		f := fields(line)
		// quantity is in centi-SCU, price is the total in aUEC.
		e := makeEvent("buy_request", line, ts)
		e.Resource, e.SCU, e.Amount = f["resourceGUID"], num(f["quantity"])/100, num(f["price"])
		e.Auto = f["autoLoading"] == "1"
		if uuidRe.MatchString(e.Resource) && e.SCU > 0 {
			out = append(out, e)
		}
	case strings.Contains(line, "SendCommoditySellRequest"):
		f := fields(line)
		// quantity is in SCU, amount is the total in aUEC.
		e := makeEvent("sell_request", line, ts)
		e.Resource, e.SCU, e.Amount = f["resourceGUID"], num(f["quantity"]), num(f["amount"])
		e.Auto = f["autoLoading"] == "1"
		if uuidRe.MatchString(e.Resource) && e.SCU > 0 {
			out = append(out, e)
		}
	case strings.Contains(line, "Player Selected Quantum Target"):
		if t := targetRe.FindStringSubmatch(line); t != nil && !isNumericCode(t[1]) {
			e := makeEvent("quantum_target", line, ts)
			e.Code = t[1]
			out = append(out, e)
		}
	case strings.Contains(line, "<Calculate Route>"):
		if t := routeRe.FindStringSubmatch(line); t != nil && !isNumericCode(t[1]) {
			e := makeEvent("quantum_target", line, ts)
			e.Code = t[1]
			out = append(out, e)
		}
	case strings.Contains(line, "QuantumTravel") && strings.Contains(line, "Arrived"):
		e := makeEvent("quantum_arrival", line, ts)
		if loc := locRe.FindString(line); loc != "" {
			e.Code = loc
		}
		out = append(out, e)
	case strings.Contains(line, "ShopFlowResponse") && strings.Contains(strings.ToLower(line), "error"):
		out = append(out, makeEvent("trade_error", line, ts))
	default:
		if mm := missionRe.FindStringSubmatch(line); mm != nil {
			kind := "mission_end"
			if strings.EqualFold(mm[1], "accepted") {
				kind = "mission_accept"
			}
			out = append(out, makeEvent(kind, line, ts))
		}
	}

	// Ship and location codes ride along on many lines; report changes.
	if s := shipRe.FindStringSubmatch(line); s != nil {
		e := makeEvent("ship", line, ts)
		e.Code = cleanShipCode(s[1])
		out = append(out, e)
	}
	// Real Game.log carries the station code in inventory lines, e.g.
	// <RequestLocationInventory> Player[...] requested inventory for
	// Location[RR_MIC_L5]. "Update Inventory Location" only has numeric
	// ids, so the inventory request lines are the location evidence.
	lower := strings.ToLower(line)
	if strings.Contains(line, "Selecting location") || strings.Contains(line, "Update Inventory Location") ||
		strings.Contains(line, "RequestLocationInventory") || strings.Contains(line, "Show Location Inventory") ||
		strings.Contains(lower, "location inventory") || strings.Contains(lower, "requested inventory for location") {
		if loc := locRe.FindString(line); loc != "" {
			e := makeEvent("location", line, ts)
			e.Code = loc
			out = append(out, e)
		}
	}
	return out
}

// Deduper suppresses repeated ship/location codes, keeping state changes.
type Deduper struct{ last map[string]string }

func NewDeduper() *Deduper { return &Deduper{last: map[string]string{}} }

// Filter drops ship/location/quantum_target events whose code is unchanged.
func (d *Deduper) Filter(events []Event) []Event {
	var out []Event
	for _, e := range events {
		if e.Code != "" && (e.Kind == "ship" || e.Kind == "location" || e.Kind == "quantum_target") {
			if d.last[e.Kind] == e.Code {
				continue
			}
			d.last[e.Kind] = e.Code
		}
		out = append(out, e)
	}
	return out
}
