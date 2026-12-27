package gui

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/yetone/magpie/internal/lazyre"
	"github.com/yetone/magpie/internal/netproxy"
	"github.com/yetone/magpie/internal/plugin"
)

const referenceLimit = 64 << 20
const manifestLimit = 256 << 10
const referenceFile = "reference.bin"

var referencePart = lazyre.New(`^shared_detector\.bin\.[a-f0-9]{16}\.[0-9]{1,2}\.zst$`)
var referenceSources = map[string]string{
	"primary": "https://lm.ikale.io/data/",
	"mirror":  "https://cdn.jsdmirror.com/npm/lmfpd-data@latest/",
}

type detectorFile struct {
	Parts  []string `json:"parts"`
	Bytes  int64    `json:"bytes"`
	SHA256 string   `json:"sha256"`
}

type referenceManifest struct {
	Schema         string                  `json:"schema"`
	DetectorSchema string                  `json:"detector_schema"`
	BuiltAt        string                  `json:"built_at"`
	Models         []json.RawMessage       `json:"models"`
	Files          map[string]detectorFile `json:"files"`
}

type referenceRelease struct {
	digest [32]byte
	file   detectorFile
}

var referenceCatalog = struct {
	sync.RWMutex
	sources map[string]referenceRelease
}{sources: make(map[string]referenceRelease)}

var referenceStorageMu sync.RWMutex

func parseReferenceManifest(raw []byte) (referenceRelease, error) {
	var m referenceManifest
	if len(raw) > manifestLimit || json.Unmarshal(raw, &m) != nil || m.Schema != "lmfpd-data-v1" || m.DetectorSchema != "shared-detector-v2" || m.BuiltAt == "" || len(m.Models) == 0 {
		return referenceRelease{}, errors.New("unsupported reference manifest")
	}
	file := m.Files["shared_detector.bin"]
	digest, err := hex.DecodeString(file.SHA256)
	if err != nil || len(digest) != sha256.Size || file.Bytes < 1 || file.Bytes > referenceLimit || len(file.Parts) == 0 || len(file.Parts) > 32 {
		return referenceRelease{}, errors.New("invalid detector metadata")
	}
	for _, part := range file.Parts {
		if !referencePart.MatchString(part) {
			return referenceRelease{}, errors.New("invalid detector part")
		}
	}
	return referenceRelease{sha256.Sum256(raw), file}, nil
}

func referenceNetworkError(err error) string {
	var dns *net.DNSError
	var certificate *tls.CertificateVerificationError
	var network net.Error
	switch {
	case errors.As(err, &certificate):
		return "TLS certificate verification failed"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return "download timed out"
	case errors.As(err, &dns):
		return "DNS lookup failed"
	case errors.Is(err, context.Canceled):
		return "download cancelled"
	default:
		return "network connection failed"
	}
}

func mobileReferenceFetch(w http.ResponseWriter, r *http.Request, endpoint string, client *http.Client) {
	span := iosBeginDiagnostic("reference_download")
	source, path, _ := strings.Cut(endpoint, "/")
	base := referenceSources[source]
	if base == "" || r.Method != "GET" || r.URL.RawQuery != "" {
		span.finish("invalid_response", http.StatusNotFound)
		http.NotFound(w, r)
		return
	}
	limit := int64(manifestLimit)
	if path != "bundle.json" {
		part, ok := strings.CutPrefix(path, "chunks/")
		referenceCatalog.RLock()
		release := referenceCatalog.sources[source]
		referenceCatalog.RUnlock()
		found := false
		for _, name := range release.file.Parts {
			if part == name {
				found = true
				break
			}
		}
		if !ok || !referencePart.MatchString(part) || !found {
			http.NotFound(w, r)
			return
		}
		limit = min(release.file.Bytes, 8<<20)
	}
	req, err := http.NewRequestWithContext(netproxy.Downloads(r.Context()), "GET", base+path, nil)
	if err != nil {
		span.finish("invalid_response", http.StatusInternalServerError)
		http.Error(w, "invalid data source", 500)
		return
	}
	resp, err := client.Do(req)
	if err != nil {
		span.finish(iosReferenceFailure(err), 0)
		http.Error(w, referenceNetworkError(err), 502)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		span.finish("http_status", resp.StatusCode)
		http.Error(w, fmt.Sprintf("source returned HTTP %d", resp.StatusCode), 502)
		return
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		span.finish(iosReferenceFailure(err), resp.StatusCode)
		http.Error(w, "incomplete or oversized reference data", 502)
		return
	}
	if int64(len(data)) > limit {
		span.finish("invalid_response", resp.StatusCode)
		http.Error(w, "incomplete or oversized reference data", 502)
		return
	}
	if len(data) == 0 {
		span.finish("empty_response", resp.StatusCode)
		http.Error(w, "incomplete or oversized reference data", 502)
		return
	}
	if path == "bundle.json" {
		release, err := parseReferenceManifest(data)
		if err != nil {
			span.finish("invalid_response", resp.StatusCode)
			http.Error(w, err.Error(), 502)
			return
		}
		referenceCatalog.Lock()
		referenceCatalog.sources[source] = release
		referenceCatalog.Unlock()
		w.Header().Set("Content-Type", "application/json")
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	span.finish("completed", resp.StatusCode)
	w.Write(data)
}

func validateReferenceSnapshot(raw []byte, downloaded bool) error {
	if len(raw) < 5 || len(raw) > referenceLimit {
		return errors.New("invalid reference snapshot size")
	}
	n := int64(binary.LittleEndian.Uint32(raw[:4]))
	if n < 1 || n > manifestLimit || n+4 >= int64(len(raw)) {
		return errors.New("invalid reference snapshot header")
	}
	release, err := parseReferenceManifest(raw[4 : 4+n])
	if err != nil {
		return err
	}
	if downloaded {
		observed := false
		referenceCatalog.RLock()
		for _, source := range referenceCatalog.sources {
			if source.digest == release.digest {
				observed = true
				break
			}
		}
		referenceCatalog.RUnlock()
		if !observed {
			return errors.New("snapshot manifest was not downloaded from a public source")
		}
	}
	digest := sha256.Sum256(raw[4+n:])
	if hex.EncodeToString(digest[:]) != release.file.SHA256 {
		return errors.New("reference detector checksum mismatch")
	}
	return nil
}

func openReference(root *os.Root) (*os.File, os.FileInfo, error) {
	referenceStorageMu.RLock()
	defer referenceStorageMu.RUnlock()
	return openReferenceLocked(root)
}

func openReferenceLocked(root *os.Root) (*os.File, os.FileInfo, error) {
	info, err := root.Lstat(referenceFile)
	if err != nil {
		return nil, nil, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !info.Mode().IsRegular() || !ok || st.Nlink != 1 || info.Size() < 5 || info.Size() > referenceLimit {
		return nil, nil, syscall.EACCES
	}
	file, err := root.OpenFile(referenceFile, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	actual, err := file.Stat()
	if err != nil || !os.SameFile(actual, info) {
		file.Close()
		return nil, nil, syscall.EACCES
	}
	return file, info, nil
}

func writeReference(root *os.Root, raw []byte) error {
	referenceStorageMu.Lock()
	defer referenceStorageMu.Unlock()
	if file, _, err := openReferenceLocked(root); err == nil {
		file.Close()
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	tmp := ".reference-" + uuid.NewString()
	file, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, err = file.Write(raw)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return root.Rename(tmp, referenceFile)
}

func mobileReferenceCache(w http.ResponseWriter, r *http.Request, bundle string) {
	w, finishDiagnostic := iosTrackRuntimeResponse(w, "reference_storage")
	defer finishDiagnostic()
	var raw []byte
	var info os.FileInfo
	if r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case "OPTIONS":
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Magpie-Page")
		w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PATCH")
		w.WriteHeader(http.StatusNoContent)
		return
	case "POST":
		if r.Header.Get("X-Magpie-Page") != "fingerprint" {
			http.Error(w, "forbidden", 403)
			return
		}
		var err error
		raw, err = io.ReadAll(http.MaxBytesReader(w, r.Body, referenceLimit))
		if err != nil {
			http.Error(w, "invalid or oversized reference snapshot", 413)
			return
		}
		if err := validateReferenceSnapshot(raw, true); err != nil {
			http.Error(w, err.Error(), 422)
			return
		}
	case "GET", "HEAD", "PATCH":
		if r.Method == "PATCH" && r.Header.Get("X-Magpie-Page") != "fingerprint" {
			http.Error(w, "forbidden", 403)
			return
		}
	default:
		http.Error(w, "method not allowed", 405)
		return
	}
	err := plugin.IOSWithFingerprintData(bundle, func(root *os.Root) error {
		if r.Method == "POST" {
			return writeReference(root, raw)
		}
		if r.Method == "PATCH" {
			file, _, err := openReference(root)
			if err != nil {
				return err
			}
			file.Close()
			return root.Chtimes(referenceFile, time.Now(), time.Now())
		}
		file, observed, err := openReference(root)
		if err != nil {
			return err
		}
		defer file.Close()
		info = observed
		if r.Method == "HEAD" {
			return nil
		}
		raw, err = io.ReadAll(io.LimitReader(file, referenceLimit+1))
		if err != nil {
			return err
		}
		return validateReferenceSnapshot(raw, false)
	})
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "reference cache unavailable: check storage or download again", 500)
		return
	}
	if r.Method == "POST" || r.Method == "PATCH" {
		w.WriteHeader(204)
		return
	}
	w.Header().Set("Access-Control-Expose-Headers", "X-Magpie-Modified, Content-Length")
	w.Header().Set("X-Magpie-Modified", strconv.FormatInt(info.ModTime().UnixMilli(), 10))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	if r.Method == "GET" {
		w.Write(raw)
	}
}

func mobileReference(w http.ResponseWriter, r *http.Request, root, endpoint string) {
	if !plugin.IOSFingerprintVerified(root) {
		http.NotFound(w, r)
		return
	}
	if endpoint == "cache" {
		mobileReferenceCache(w, r, root)
		return
	}
	client := &http.Client{Transport: http.DefaultClient.Transport, Timeout: 120 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	mobileReferenceFetch(w, r, endpoint, client)
}

type mobilePageDataRequest struct {
	Operation   string `json:"operation"`
	Path        string `json:"path"`
	Destination string `json:"destination"`
	Data        string `json:"data"`
}

func mobileReferenceFiles(w http.ResponseWriter, r *http.Request, root string) {
	w, finishDiagnostic := iosTrackRuntimeResponse(w, "reference_storage")
	defer finishDiagnostic()
	if r.Method == "OPTIONS" && r.URL.RawQuery == "" {
		w.Header().Set("Access-Control-Allow-Methods", "POST")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Magpie-Page")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost || r.URL.RawQuery != "" || r.Header.Get("X-Magpie-Page") != "storage" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var request mobilePageDataRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 24<<20)).Decode(&request); err != nil {
		http.Error(w, "invalid plugin data request", http.StatusBadRequest)
		return
	}
	var data []byte
	if request.Data != "" {
		decoded, err := base64.StdEncoding.DecodeString(request.Data)
		if err != nil || len(decoded) > 16<<20 {
			http.Error(w, "invalid plugin data size", http.StatusRequestEntityTooLarge)
			return
		}
		data = decoded
	}
	value, err := plugin.IOSPageDataIO(root, request.Operation, request.Path, request.Destination, data)
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, os.ErrNotExist):
			status = http.StatusNotFound
		case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
			status = http.StatusForbidden
		case errors.Is(err, syscall.EFBIG):
			status = http.StatusRequestEntityTooLarge
		case errors.Is(err, syscall.EINVAL):
			status = http.StatusBadRequest
		}
		http.Error(w, err.Error(), status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"value": value})
}
