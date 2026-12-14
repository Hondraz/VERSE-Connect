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
