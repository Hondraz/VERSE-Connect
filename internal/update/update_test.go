package update

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	if CompareVersions("1.2.2", "1.2.1") != 1 || CompareVersions("1.2.1", "1.2.1") != 0 ||
		CompareVersions("1.2.0", "1.2.1") != -1 {
		t.Error("version compare wrong")
	}
}

func TestSignAndVerifyReleaseZIP(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "VERSE-Connect.exe")
	if err := os.WriteFile(exe, append([]byte("MZ"), make([]byte, 1024)...), 0o755); err != nil {
		t.Fatal(err)
	}
	zipData, fp, err := SignReleaseZIP(exe, "1.2.2", filepath.Join(dir, "key.pem"))
	if err != nil {
		t.Fatal(err)
	}
	m, outExe, fp2, err := VerifyReleaseZIP(zipData)
	if err != nil {
		t.Fatal(err)
	}
	if m.Version != "1.2.2" || len(outExe) != 1026 || fp != fp2 {
		t.Errorf("verify mismatch: %+v fp %s vs %s", m, fp, fp2)
	}
	// Tampered package must fail.
	zipData[len(zipData)-50] ^= 0xff
	if _, _, _, err := VerifyReleaseZIP(zipData); err == nil {
		t.Error("tampered zip accepted")
	}
}
