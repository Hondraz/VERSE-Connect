// Package names maps internal Game.log codes to human names.
// Mappings mirror VERSE-TRADE's autopilot location aliases (verified
// against UEX terminal names), expanded to full station names, e.g.
// RR_MIC_L5 -> "MIC-L5 · Modern Icarus Station".
package names

import "strings"

var locations = map[string]string{}

func norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func alias(name string, codes ...string) {
	for _, c := range append([]string{name}, codes...) {
		locations[norm(c)] = name
	}
}

func init() {
	// Low-orbit stations.
	alias("Baijini Point", "RR_ARC_LEO", "rs_ext_arc-leo1", "LOC_rs_ext_arc-leo1")
	alias("Everus Harbor", "RR_HUR_LEO", "rs_ext_hur-leo1", "LOC_rs_ext_hur-leo1")
	alias("Port Tressler", "RR_MIC_LEO", "rs_ext_mic-leo1", "LOC_rs_ext_mic-leo1")
	alias("Seraphim Station", "RR_CRU_LEO", "rs_ext_cru-leo1", "LOC_rs_ext_cru-leo1", "Seraphim")

	// Lagrange stations: planet, system number, station names L1..L5.
	type lagrange struct {
		planet string
		number string
		names  [5]string
	}
	for _, l := range []lagrange{
		{"HUR", "1", [5]string{"Green Glade", "Faithful Dream", "Thundering Express", "Melodic Fields", "High Course"}},
		{"CRU", "2", [5]string{"Ambitious Dream", "", "", "Shallow Fields", "Beautiful Glen"}},
		{"ARC", "3", [5]string{"Wide Forest", "Lively Pathway", "Modern Express", "Faint Glen", "Yellow Core"}},
		{"MIC", "4", [5]string{"Shallow Frontier", "Long Forest", "Endless Odyssey", "Red Crossroads", "Modern Icarus"}},
	} {
		for i, name := range l.names {
			if name == "" {
				continue
			}
			n := string(rune('1' + i))
			full := l.planet + "-L" + n + " · " + name + " Station"
			alias(full, name, name+" Station",
				l.planet+"-L"+n, l.planet+"-L"+n+" "+name+" Station",
				"RR_"+l.planet+"_L"+n,
				"LOC_RR_S"+l.number+"_L"+n,
				"LOC_rs_ext_"+strings.ToLower(l.planet)+"-l00"+n,
				"rs_ext_"+strings.ToLower(l.planet)+"-l00"+n)
		}
	}

	alias("Lorville", "Stanton1_Lorville", "ObjectContainer_Lorville_City")
	alias("Orison", "Stanton2_Orison", "Orison_LOC")
	alias("Area18", "Stanton3_Area18", "Area18_City_objectContainer")
	alias("New Babbage", "Stanton4_NewBabbage", "NewBabbage_LOC")
	alias("HDMS-Hahn", "Stanton1c_HurdynMining_HDMSHahn")
	alias("Terra Gateway (Stanton)", "RR_JP_StantonTerra", "LOC_rs_ext_stan-terra_jp1", "Terra Gateway")
	alias("Pyro Gateway (Stanton)", "RR_JP_StantonPyro", "LOC_rs_ext_stan-pyro_jp1", "Pyro Gateway")
	alias("Magnus Gateway (Stanton)", "RR_JP_StantonMagnus", "LOC_rs_ext_stan-magnus_jp1", "Magnus Gateway")
	alias("Stanton Gateway (Pyro)", "RR_JP_PyroStanton", "rs_ext_pyro-stan_jp1")
	alias("Patch City", "Patch City Station", "RR_P3_L3", "rs_ext_pyro3_l3")
	alias("Levski", "Nyx_Levski", "Levski_LOC", "LOC_Levski")
	alias("Grim HEX", "RR_PYR_LEO", "GrimHEX", "Grim_HEX", "LOC_GrimHEX")
	alias("Ruin Station", "RuinStation", "RR_Ruin", "LOC_RuinStation")
	alias("Orbituary", "OrbituaryStation", "LOC_Orbituary")
	// Pyro stations.
	alias("Checkmate Station", "Checkmate", "RR_P1_L1", "rs_ext_pyro1_l1")
	alias("Gaslight Station", "Gaslight", "RR_P2_L1", "rs_ext_pyro2_l1")
	alias("Rat's Nest", "RatsNest", "RR_P2_L2", "rs_ext_pyro2_l2")
	alias("Endgame Station", "Endgame", "RR_P3_L1", "rs_ext_pyro3_l1")
	alias("Starlight Service Station", "Starlight", "RR_P3_L2", "rs_ext_pyro3_l2")
	alias("Rod's Fuel 'N Supplies", "RodsFuel", "RR_P4_L1", "rs_ext_pyro4_l1")
	alias("Dudley & Daughters", "DudleyDaughters", "RR_P5_L1", "rs_ext_pyro5_l1")
	alias("Megumi Refueling", "Megumi", "RR_P6_L1", "rs_ext_pyro6_l1")
	alias("Nyx Gateway (Stanton)", "RR_JP_StantonNyx", "LOC_rs_ext_stan-nyx_jp1", "Nyx Gateway")
	alias("Stanton Gateway (Nyx)", "RR_JP_NyxStanton", "rs_ext_nyx-stan_jp1", "LOC_rs_ext_nyx-stan_jp1")
	alias("Nyx Gateway (Pyro)", "RR_JP_PyroNyx", "rs_ext_pyro-nyx_jp1", "LOC_rs_ext_pyro-nyx_jp1")
	alias("Pyro Gateway (Nyx)", "RR_JP_NyxPyro", "rs_ext_nyx-pyro_jp1", "LOC_rs_ext_nyx-pyro_jp1")
	// Nyx I service stations (UEX terminal names).
	for _, greek := range []string{"Alpha", "Delta", "Lambda", "Theta"} {
		alias("People's Service Station "+greek,
			"PeoplesServiceStation"+greek, "LOC_PeoplesServiceStation"+greek)
	}
}

// Location returns the human name for an internal location code.
// Unknown codes are made readable instead of shown raw.
func Location(code string) string {
	// A bare numeric id is not a place name; callers keep the last
	// known location instead of showing the number.
	if code == "" || norm(code) == code && isAllDigits(code) {
		return ""
	}
	if name, ok := locations[norm(code)]; ok {
		return name
	}
	s := code
	for _, prefix := range []string{"LOC_", "RR_", "rs_ext_"} {
		s = strings.TrimPrefix(s, prefix)
	}
	s = strings.NewReplacer("_", " ", "-", " ").Replace(s)
	words := strings.Fields(s)
	for i, w := range words {
		if len(w) > 2 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	if len(words) == 0 {
		return code
	}
	return strings.Join(words, " ")
}

func isAllDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// Ship turns DRAK_Ironclad / AEGS_Avenger_Titan into
// "Drake Ironclad" / "Aegis Avenger Titan" style display text.
func Ship(code string) string {
	parts := strings.Split(code, "_")
	if len(parts) < 2 {
		return code
	}
	makers := map[string]string{
		"DRAK": "Drake", "RSI": "RSI", "MISC": "MISC", "AEGS": "Aegis",
		"ANVL": "Anvil", "ARGO": "Argo", "CRUS": "Crusader", "ORIG": "Origin",
		"CNOU": "Consolidated Outland", "BANU": "Banu", "ESPR": "Esperia",
		"KRIG": "Kruger", "GATAC": "Gatac", "MRAI": "Mirai",
		"TMBL": "Tumbril", "VNCL": "Vanduul", "XIAN": "Xi'an",
	}
	maker := makers[parts[0]]
	if maker == "" {
		maker = parts[0]
	}
	return maker + " " + strings.Join(parts[1:], " ")
}

// EventKind is the human (Czech) label for an event kind.
func EventKind(kind string) string {
	switch kind {
	case "location":
		return "Lokalita"
	case "quantum_target":
		return "Cíl skoku"
	case "quantum_arrival":
		return "Dokončení skoku"
	case "ship":
		return "Loď"
	case "buy_request":
		return "Nákup komodity"
	case "sell_request":
		return "Prodej komodity"
	case "trade_error":
		return "Chyba obchodu"
	case "mission_accept":
		return "Přijetí kontraktu"
	case "mission_end":
		return "Ukončení kontraktu"
	}
	return kind
}
