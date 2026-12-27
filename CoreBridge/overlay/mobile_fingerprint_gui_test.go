package gui

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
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

func fingerprintTestSnapshot(t *testing.T, value byte) []byte {
	t.Helper()
	bank := bytes.Repeat([]byte{value}, 64)
	digest := sha256.Sum256(bank)
	manifest, err := json.Marshal(referenceManifest{Schema: "lmfpd-data-v1", DetectorSchema: "shared-detector-v2", BuiltAt: fmt.Sprintf("2026-12-21T00:00:%02dZ", value), Models: []json.RawMessage{json.RawMessage(`{"id":"fixture"}`)}, Files: map[string]detectorFile{"shared_detector.bin": {Parts: []string{"shared_detector.bin.0123456789abcdef.0.zst"}, Bytes: int64(len(bank)), SHA256: hex.EncodeToString(digest[:])}}})
	if err != nil {
		t.Fatal(err)
	}
	var header [4]byte
	binary.LittleEndian.PutUint32(header[:], uint32(len(manifest)))
	return append(append(append([]byte{}, header[:]...), manifest...), bank...)
}

func TestMobileMarketPageFingerprintReferenceAtomicConcurrent(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	old := fingerprintTestSnapshot(t, 'a')
	next := fingerprintTestSnapshot(t, 'b')
	if err := writeReference(root, old); err != nil {
		t.Fatal(err)
	}
	const writers, writesPerWriter, readers, readsPerReader = 12, 20, 12, 40
	group := sync.WaitGroup{}
	errs := make(chan error, writers*writesPerWriter+readers*readsPerReader)
	for i := 0; i < writers; i++ {
		data := old
		if i%2 == 0 {
			data = next
		}
		group.Add(1)
		go func() {
			defer group.Done()
			for j := 0; j < writesPerWriter; j++ {
				if err := writeReference(root, data); err != nil {
					errs <- err
				}
			}
		}()
	}
	for i := 0; i < readers; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for j := 0; j < readsPerReader; j++ {
				file, _, err := openReference(root)
				if err != nil {
					errs <- err
					continue
				}
				data, readErr := io.ReadAll(file)
				closeErr := file.Close()
				if err := errors.Join(readErr, closeErr, validateReferenceSnapshot(data, false)); err != nil {
					errs <- err
				}
			}
		}()
	}
	group.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	file, _, err := openReference(root)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(file)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := validateReferenceSnapshot(data, false); err != nil {
		t.Fatal(err)
	}
}
