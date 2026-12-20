package names

import "testing"

func TestLocation(t *testing.T) {
	cases := map[string]string{
		"RR_MIC_L5":                 "MIC-L5 · Modern Icarus Station",
		"LOC_RR_S4_L5":              "MIC-L5 · Modern Icarus Station",
		"RR_CRU_LEO":                "Seraphim Station",
		"Stanton4_NewBabbage":       "New Babbage",
		"LOC_rs_ext_stan-terra_jp1": "Terra Gateway (Stanton)",
		"RR_P3_L3":                  "Patch City",
	}
	for code, want := range cases {
		if got := Location(code); got != want {
			t.Errorf("Location(%q) = %q, want %q", code, got, want)
		}
	}
	if got := Location("LOC_Some_New_Place"); got != "Some New Place" {
		t.Errorf("unknown code not readable: %q", got)
	}
	if Ship("DRAK_Ironclad") != "Drake Ironclad" {
		t.Error("ship name wrong")
	}
}

func TestShipAndLocationRegression(t *testing.T) {
	if got := Ship("AEGS_Avenger_Titan"); got != "Aegis Avenger Titan" {
		t.Errorf("Ship Titan = %q", got)
	}
	if got := Ship("MISC_Hull_B"); got != "MISC Hull B" {
		t.Errorf("Ship Hull B = %q", got)
	}
	for _, code := range []string{"RR_ARC_L3", "LOC_RR_S3_L3", "rs_ext_arc-l003",
		"LOC_rs_ext_arc-l003", "ARC-L3", "ARC-L3 Modern Express Station"} {
		if got := Location(code); got != "ARC-L3 · Modern Express Station" {
			t.Errorf("Location(%q) = %q", code, got)
		}
	}
	if got := Location("990401326013"); got != "" {
		t.Errorf("numeric location must be empty, got %q", got)
	}
	if got := Location(""); got != "" {
		t.Errorf("empty location must be empty, got %q", got)
	}
}
