// Package update implements two update channels:
//
//  1. GitHub Releases (default): the client reads the latest release,
//     downloads VERSE-Connect.exe plus its .sha256, verifies the
//     checksum and installs through the update helper.
//  2. Signed release ZIP (server protocol, updates.py): a ZIP with
//     manifest.json, manifest.sig, VERSE-Connect.exe and public.xml,
//     RSA PKCS#1 v1.5 + SHA-256 signature over the manifest, pinned
//     public-key fingerprint. The "Podepsat release ZIP" button
//     produces such a package for upload to a VERSE-TRADE server.
package update

import (
	"archive/zip"
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"encoding/xml"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const GitHubRepo = "Hondraz/VERSE-Connect"

type Manifest struct {
	Version string `json:"version"`
	File    string `json:"file"`
	Size    int    `json:"size"`
	SHA256  string `json:"sha256"`
	Notes   string `json:"notes,omitempty"`
}

// CompareVersions returns -1, 0 or 1 for dotted numeric versions.
func CompareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// --- GitHub Releases channel ---

type Release struct {
	Tag     string `json:"tag_name"`
	Version string
	ExeURL  string
	ShaURL  string
	Notes   string `json:"body"`
}

func CheckGitHub(current string) (*Release, error) {
	req, _ := http.NewRequest(http.MethodGet,
		"https://api.github.com/repos/"+GitHubRepo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub HTTP %d", res.StatusCode)
	}
	var raw struct {
		Tag    string `json:"tag_name"`
		Body   string `json:"body"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&raw); err != nil {
		return nil, err
	}
	rel := &Release{Tag: raw.Tag, Version: strings.TrimPrefix(raw.Tag, "v"), Notes: raw.Body}
	for _, a := range raw.Assets {
		switch a.Name {
		case "VERSE-Connect.exe":
			rel.ExeURL = a.URL
		case "VERSE-Connect.exe.sha256":
			rel.ShaURL = a.URL
		}
	}
	if rel.ExeURL == "" || rel.ShaURL == "" {
		return nil, fmt.Errorf("release %s has no exe/checksum assets", rel.Tag)
	}
	if CompareVersions(rel.Version, current) <= 0 {
		return nil, nil // up to date
	}
	return rel, nil
}

func download(url string, limit int64) ([]byte, error) {
	res, err := (&http.Client{Timeout: 120 * time.Second}).Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download HTTP %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, limit))
}

// DownloadVerified fetches the exe and checks its SHA-256.
func (r *Release) DownloadVerified() ([]byte, error) {
	shaData, err := download(r.ShaURL, 4096)
	if err != nil {
		return nil, err
	}
	want := strings.Fields(string(shaData))
	if len(want) == 0 {
		return nil, fmt.Errorf("empty checksum file")
	}
	exe, err := download(r.ExeURL, 64<<20)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(exe)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), want[0]) {
		return nil, fmt.Errorf("checksum mismatch, update rejected")
	}
	if !bytes.HasPrefix(exe, []byte("MZ")) {
		return nil, fmt.Errorf("downloaded file is not a Windows executable")
	}
	return exe, nil
}

// --- Signed ZIP channel (server protocol) ---

type rsaKeyValue struct {
	XMLName  xml.Name `xml:"RSAKeyValue"`
	Modulus  string   `xml:"Modulus"`
	Exponent string   `xml:"Exponent"`
}

func publicXML(pub *rsa.PublicKey) []byte {
	n := pub.N.Bytes()
	e := []byte{byte(pub.E >> 16), byte(pub.E >> 8), byte(pub.E)}
	out, _ := xml.Marshal(rsaKeyValue{
		Modulus:  base64.StdEncoding.EncodeToString(n),
		Exponent: base64.StdEncoding.EncodeToString(e),
	})
	return out
}

// Fingerprint is the SHA-256 of the modulus, as pinned by the server.
func Fingerprint(pub *rsa.PublicKey) string {
	sum := sha256.Sum256(pub.N.Bytes())
	return hex.EncodeToString(sum[:])
}

// SignReleaseZIP builds a signed update package from an exe and a
// PEM private key (generated into keyPath when missing).
func SignReleaseZIP(exePath, version, keyPath string) ([]byte, string, error) {
	exe, err := os.ReadFile(exePath)
	if err != nil {
		return nil, "", err
	}
	key, err := loadOrCreateKey(keyPath)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(exe)
	manifest, _ := json.Marshal(Manifest{
		Version: version, File: "VERSE-Connect.exe",
		Size: len(exe), SHA256: hex.EncodeToString(sum[:]),
	})
	digest := sha256.Sum256(manifest)
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return nil, "", err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range map[string][]byte{
		"manifest.json":     manifest,
		"manifest.sig":      []byte(base64.StdEncoding.EncodeToString(sig)),
		"VERSE-Connect.exe": exe,
		"public.xml":        publicXML(&key.PublicKey),
	} {
		w, err := zw.Create(name)
		if err != nil {
			return nil, "", err
		}
		if _, err := w.Write(data); err != nil {
			return nil, "", err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), Fingerprint(&key.PublicKey), nil
}

func loadOrCreateKey(path string) (*rsa.PrivateKey, error) {
	if data, err := os.ReadFile(path); err == nil {
		block, _ := pem.Decode(data)
		if block == nil {
			return nil, fmt.Errorf("invalid key file")
		}
		return x509.ParsePKCS1PrivateKey(block.Bytes)
	}
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	pemData := pem.EncodeToMemory(&pem.Block{
		Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key),
	})
	return key, os.WriteFile(path, pemData, 0o600)
}

// VerifyReleaseZIP checks structure, manifest, checksum and signature.
// It returns the manifest and the public-key fingerprint to pin.
func VerifyReleaseZIP(raw []byte) (*Manifest, []byte, string, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, nil, "", err
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, nil, "", err
		}
		data, err := io.ReadAll(io.LimitReader(rc, 64<<20))
		rc.Close()
		if err != nil {
			return nil, nil, "", err
		}
		files[f.Name] = data
	}
	for _, name := range []string{"manifest.json", "manifest.sig", "VERSE-Connect.exe", "public.xml"} {
		if _, ok := files[name]; !ok {
			return nil, nil, "", fmt.Errorf("missing %s", name)
		}
	}
	var m Manifest
	if err := json.Unmarshal(files["manifest.json"], &m); err != nil {
		return nil, nil, "", err
	}
	exe := files["VERSE-Connect.exe"]
	sum := sha256.Sum256(exe)
	if m.File != "VERSE-Connect.exe" || m.Size != len(exe) ||
		!strings.EqualFold(m.SHA256, hex.EncodeToString(sum[:])) ||
		!bytes.HasPrefix(exe, []byte("MZ")) {
		return nil, nil, "", fmt.Errorf("invalid manifest or exe")
	}
	var kv rsaKeyValue
	if err := xml.Unmarshal(files["public.xml"], &kv); err != nil {
		return nil, nil, "", err
	}
	nBytes, err := base64.StdEncoding.DecodeString(kv.Modulus)
	if err != nil {
		return nil, nil, "", err
	}
	eBytes, err := base64.StdEncoding.DecodeString(kv.Exponent)
	if err != nil {
		return nil, nil, "", err
	}
	e := 0
	for _, b := range eBytes {
		e = e<<8 | int(b)
	}
	pub := &rsa.PublicKey{E: e}
	pub.N = new(big.Int).SetBytes(nBytes)
	if pub.N.BitLen() < 2048 || e != 65537 {
		return nil, nil, "", fmt.Errorf("invalid public key")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(files["manifest.sig"])))
	if err != nil {
		return nil, nil, "", err
	}
	digest := sha256.Sum256(files["manifest.json"])
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig); err != nil {
		return nil, nil, "", fmt.Errorf("signature verification failed")
	}
	return &m, exe, Fingerprint(pub), nil
}
