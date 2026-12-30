package gui

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

const bankOld = "2026-12-22T07:32:45.044Z"
const bankNew = "2026-12-30T05:56:00.421Z"

type bankFixture map[string][]byte

func makeBankFixture(t *testing.T, built, id string) bankFixture {
	t.Helper()
	header := fmt.Sprintf(`{"schema":"shared-detector-v2","bank_built_at":%q,"model_ids":[%q],"response_counts":{"$f32":0,"n":1}}`, built, id)
	data := make([]byte, (4+len(header)+3)&^3)
	binary.LittleEndian.PutUint32(data, uint32(len(header)))
	copy(data[4:], header)
	data = append(data, 0, 0, 128, 63)
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithEncoderLevel(zstd.SpeedFastest))
	if err != nil {
		t.Fatal(err)
	}
	packed := enc.EncodeAll(data, nil)
	enc.Close()
	sum := sha256.Sum256(packed)
	prefix := fmt.Sprintf("shared_detector.bin.%x", sum[:8])
	a, b := prefix+".0.zst", prefix+".1.zst"
	manifest := fmt.Sprintf(`{"schema":"lmfpd-data-v1","detector_schema":"shared-detector-v2","built_at":%q,"models":[{"id":%q,"response_count":1}],"files":{"shared_detector.bin":{"bytes":%d,"parts":[%q,%q],"sha256":"%x"}}}`, built, id, len(packed), a, b, sha256.Sum256(data))
	return bankFixture{"bundle.json": []byte(manifest), "chunks/" + a: packed[:10], "chunks/" + b: packed[10:]}
}

func (data bankFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	path := r.URL.String()
	if !strings.HasPrefix(path, nativeBankPrimary) && !strings.HasPrefix(path, nativeBankMirror) {
		return nil, errors.New("unexpected bank origin")
	}
	body, ok := data[strings.TrimPrefix(strings.TrimPrefix(path, nativeBankPrimary), nativeBankMirror)]
	if !ok {
		return nil, errors.New("unexpected bank path")
	}
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body)), ContentLength: -1, Request: r}, nil
}

func TestNativeBankOfflineFallbackAndRepair(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bank")
	ctx := context.Background()
	data := makeBankFixture(t, bankNew, "test")
	var calls []string
	rt := mobileReferenceRoundTrip(func(r *http.Request) (*http.Response, error) {
		url := r.URL.String()
		calls = append(calls, url)
		if r.Method != "GET" || r.URL.User != nil || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Proxy-Authorization") != "" {
			t.Fatalf("unexpected request %s", url)
		}
		if url == nativeBankPrimary+"bundle.json" {
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://other.invalid/"}}, Body: http.NoBody, Request: r}, nil
		}
		if !strings.HasPrefix(url, nativeBankMirror) {
			t.Fatalf("unexpected request %s", url)
		}
		return data.RoundTrip(r)
	})
	if _, _, err := nativeBankAt(ctx, dir, false, rt); err != os.ErrNotExist || len(calls) != 0 {
		t.Fatalf("miss: %v %v", err, calls)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("offline miss wrote to disk")
	}
	first, info, err := nativeBankAt(ctx, dir, true, rt)
	if err != nil || first == nil || first.BuiltAt() != bankNew || info.BuiltAt != bankNew || info.Source != "mirror" || info.Models != 1 || info.Bytes <= 0 || len(calls) != 4 || calls[0] != nativeBankPrimary+"bundle.json" || calls[1] != nativeBankMirror+"bundle.json" {
		t.Fatalf("fallback: %+v %v %v", info, err, calls)
	}
	calls = nil
	second, offline, err := nativeBankAt(ctx, dir, false, rt)
	if err != nil || second == nil || second == first || offline.Source != "cache" || offline.Bytes != info.Bytes || len(calls) != 0 {
		t.Fatalf("offline: %+v %v %v", offline, err, calls)
	}
	for _, damage := range []bool{false, true} {
		if damage {
			if err := os.WriteFile(filepath.Join(dir, "current"), []byte("broken"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := nativeBankAt(ctx, dir, false, rt); err == nil {
				t.Fatal("trusted broken current")
			}
		}
		calls = nil
		d, hit, err := nativeBankAt(ctx, dir, true, rt)
		if err != nil || d == nil || d == second || hit.Source != "cache" || len(calls) != 2 || calls[1] != nativeBankMirror+"bundle.json" {
			t.Fatalf("cached update: %+v %v %v", hit, err, calls)
		}
		if _, _, err := nativeBankAt(ctx, dir, false, rt); err != nil {
			t.Fatal(err)
		}
	}
	active, err := currentBank(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, active.slot, bankBinary)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 1
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := nativeBankAt(ctx, dir, false, rt); err == nil {
		t.Fatal("bad offline digest accepted")
	}
	calls = nil
	if _, _, err := nativeBankAt(ctx, dir, true, rt); err != nil || len(calls) != 4 {
		t.Fatalf("repair: %v %v", err, calls)
	}
}

func TestNativeBankRejectAndPreserve(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	old := makeBankFixture(t, bankOld, "old")
	if _, _, err := nativeBankAt(ctx, dir, true, old); err != nil {
		t.Fatal(err)
	}
	for _, fault := range []string{"path", "duplicate", "bytes", "chunk", "checksum", "metadata", "oversize", "conflict"} {
		bad := makeBankFixture(t, bankNew, "new")
		raw := bad["bundle.json"]
		switch fault {
		case "path":
			bad["bundle.json"] = bytes.Replace(raw, []byte(".0.zst"), []byte("/../.0.zst"), 1)
		case "duplicate":
			bad["bundle.json"] = bytes.Replace(raw, []byte(".1.zst"), []byte(".0.zst"), 1)
		case "bytes":
			bad["bundle.json"] = bytes.Replace(raw, []byte(`"bytes":`), []byte(`"bytes":1`), 1)
		case "chunk":
			for k, v := range bad {
				if strings.HasSuffix(k, ".1.zst") {
					v[0] ^= 1
				}
			}
		case "checksum":
			i := bytes.Index(raw, []byte(`"sha256":"`)) + len(`"sha256":"`)
			if raw[i] == '0' {
				raw[i] = '1'
			} else {
				raw[i] = '0'
			}
		case "metadata":
			bad["bundle.json"] = bytes.Replace(raw, []byte(`"response_count":1`), []byte(`"response_count":2`), 1)
		case "oversize":
			bad["bundle.json"] = append(raw, bytes.Repeat([]byte(" "), manifestLimit)...)
		case "conflict":
			bad = makeBankFixture(t, bankOld, "other")
		}
		if d, _, err := nativeBankAt(ctx, dir, true, bad); err == nil || d != nil {
			t.Fatalf("accepted %s", fault)
		}
		if d, info, err := nativeBankAt(ctx, dir, false, nil); err != nil || d == nil || info.BuiltAt != bankOld {
			t.Fatalf("%s replaced old bank: %v", fault, err)
		}
	}
	newer := makeBankFixture(t, bankNew, "new")
	if _, _, err := nativeBankAt(ctx, dir, true, newer); err != nil {
		t.Fatal(err)
	}
	stale := mobileReferenceRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == nativeBankPrimary+"bundle.json" {
			return nil, errors.New("primary unavailable")
		}
		if r.URL.String() != nativeBankMirror+"bundle.json" {
			t.Fatal("downloaded an older chunk")
		}
		return old.RoundTrip(r)
	})
	if _, _, err := nativeBankAt(ctx, dir, true, stale); err == nil {
		t.Fatal("rollback accepted")
	}
	if d, _, err := nativeBankAt(ctx, dir, false, nil); err != nil || d == nil || d.BuiltAt() != bankNew {
		t.Fatalf("new data lost: %v", err)
	}
}

func TestNativeBankReadWhileUpdatingAndCancel(t *testing.T) {
	dir := t.TempDir()
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	old := makeBankFixture(t, bankOld, "old")
	next := makeBankFixture(t, bankNew, "new")
	if _, _, err := nativeBankAt(ctx, dir, true, old); err != nil {
		t.Fatal(err)
	}
	updating, cancel := context.WithCancel(ctx)
	defer cancel()
	ready := make(chan struct{}, 1)
	result := make(chan error, 1)
	rt := mobileReferenceRoundTrip(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, ".1.zst") {
			ready <- struct{}{}
			<-r.Context().Done()
			return nil, r.Context().Err()
		}
		return next.RoundTrip(r)
	})
	go func() { _, _, err := nativeBankAt(updating, dir, true, rt); result <- err }()
	select {
	case <-ready:
	case err := <-result:
		t.Fatalf("early update exit: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if _, info, err := nativeBankAt(ctx, dir, false, nil); err != nil || info.BuiltAt != bankOld {
		t.Fatalf("blocked local read: %v", err)
	}
	waiting, abort := context.WithCancel(ctx)
	abort()
	if _, _, err := nativeBankAt(waiting, dir, true, next); !errors.Is(err, context.Canceled) {
		t.Fatalf("writer wait: %v", err)
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("update cancellation: %v", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if _, info, err := nativeBankAt(ctx, dir, false, nil); err != nil || info.BuiltAt != bankOld {
		t.Fatalf("cancel replaced bank: %v", err)
	}
}

func TestNativeBankBoundaries(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dir := filepath.Join(root, "bank")
	data := makeBankFixture(t, bankNew, "test")
	client := &http.Client{Transport: mobileReferenceRoundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("unapproved request sent")
		return nil, os.ErrPermission
	})}
	for _, path := range []string{"chunks/../bundle.json", "chunks/%2e%2e/", "bundle.json?query", "//bad.invalid/"} {
		if _, err := bankFetch(ctx, client, nativeBankPrimary, path, io.Discard, 20); err == nil {
			t.Fatalf("accepted %q", path)
		}
	}
	if _, err := bankFetch(ctx, client, "https://other.invalid/", "bundle.json", io.Discard, 20); err == nil {
		t.Fatal("accepted third source")
	}
	if _, err := bankCopy(ctx, io.Discard, strings.NewReader("abc"), 2); err == nil {
		t.Fatal("unbounded output")
	}
	if _, _, err := nativeBankAt(ctx, dir, true, data); err != nil {
		t.Fatal(err)
	}
	active, err := currentBank(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, active.slot, bankBinary)
	target := filepath.Join(root, "outside")
	if err := os.Rename(path, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := nativeBankAt(ctx, dir, false, nil); err == nil {
		t.Fatal("followed detector symlink")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(target, path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := nativeBankAt(ctx, dir, false, nil); err == nil {
		t.Fatal("accepted detector hard link")
	}
}
