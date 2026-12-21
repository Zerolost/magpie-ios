package gui

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type mobileReferenceRoundTrip func(*http.Request) (*http.Response, error)

func (f mobileReferenceRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMobileMarketPageFingerprintReferenceIntegrity(t *testing.T) {
	bank := []byte("reference detector")
	digest := sha256.Sum256(bank)
	manifest, err := json.Marshal(referenceManifest{Schema: "lmfpd-data-v1", DetectorSchema: "shared-detector-v2", BuiltAt: "2026-12-21T00:00:00Z", Models: []json.RawMessage{json.RawMessage(`{"id":"fixture"}`)}, Files: map[string]detectorFile{"shared_detector.bin": {Parts: []string{"shared_detector.bin.0123456789abcdef.0.zst"}, Bytes: int64(len(bank)), SHA256: hex.EncodeToString(digest[:])}}})
	if err != nil {
		t.Fatal(err)
	}
	var header [4]byte
	header[0], header[1], header[2], header[3] = byte(len(manifest)), byte(len(manifest)>>8), byte(len(manifest)>>16), byte(len(manifest)>>24)
	snapshot := append(append(append([]byte{}, header[:]...), manifest...), bank...)
	if err := validateReferenceSnapshot(snapshot, false); err != nil {
		t.Fatal(err)
	}
	snapshot[len(snapshot)-1] ^= 1
	if err := validateReferenceSnapshot(snapshot, false); err == nil {
		t.Fatal("modified reference detector accepted")
	}
	bad := strings.Replace(string(manifest), "shared_detector.bin.0123456789abcdef.0.zst", "../../invalid", 1)
	if _, err := parseReferenceManifest([]byte(bad)); err == nil {
		t.Fatal("unsafe reference part accepted")
	}
}

func TestMobileMarketPageFingerprintReferenceSourceBounds(t *testing.T) {
	bank := []byte("verified transport body")
	digest := sha256.Sum256(bank)
	manifest, _ := json.Marshal(referenceManifest{Schema: "lmfpd-data-v1", DetectorSchema: "shared-detector-v2", BuiltAt: "2026-12-21T00:00:00Z", Models: []json.RawMessage{json.RawMessage(`{"id":"fixture"}`)}, Files: map[string]detectorFile{"shared_detector.bin": {Parts: []string{"shared_detector.bin.0123456789abcdef.0.zst"}, Bytes: int64(len(bank)), SHA256: hex.EncodeToString(digest[:])}}})
	referenceCatalog.Lock()
	old := referenceCatalog.sources
	referenceCatalog.sources = map[string]referenceRelease{}
	referenceCatalog.Unlock()
	t.Cleanup(func() { referenceCatalog.Lock(); referenceCatalog.sources = old; referenceCatalog.Unlock() })
	client := &http.Client{Transport: mobileReferenceRoundTrip(func(r *http.Request) (*http.Response, error) {
		var body []byte
		switch r.URL.Path {
		case "/data/bundle.json":
			body = manifest
		case "/data/chunks/shared_detector.bin.0123456789abcdef.0.zst":
			body = bank
		default:
			return nil, fmt.Errorf("unexpected URL %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
	})}
	w := httptest.NewRecorder()
	mobileReferenceFetch(w, httptest.NewRequest(http.MethodGet, "https://app.invalid/_reference/primary/bundle.json", nil), "primary/bundle.json", client)
	if w.Code != http.StatusOK {
		t.Fatalf("manifest request: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	mobileReferenceFetch(w, httptest.NewRequest(http.MethodGet, "https://app.invalid/_reference/primary/chunks/shared_detector.bin.0123456789abcdef.0.zst", nil), "primary/chunks/shared_detector.bin.0123456789abcdef.0.zst", client)
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), bank) {
		t.Fatalf("chunk request: %d", w.Code)
	}
	w = httptest.NewRecorder()
	mobileReferenceFetch(w, httptest.NewRequest(http.MethodGet, "https://app.invalid/_reference/primary/chunks/unlisted.zst", nil), "primary/chunks/unlisted.zst", client)
	if w.Code != http.StatusNotFound {
		t.Fatalf("unlisted chunk: %d", w.Code)
	}
}
