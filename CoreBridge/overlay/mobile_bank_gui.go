package gui

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	lmfpd "github.com/Ikaleio/dubias/sdk/go"
	"github.com/klauspost/compress/zstd"
	"github.com/yetone/magpie/internal/settings"
)

const (
	nativeBankPrimary = "https://lm.ikale.io/data/"
	nativeBankMirror  = "https://cdn.jsdmirror.com/npm/lmfpd-data@latest/"
	bankBinary        = "shared_detector.bin"
	bankMetadata      = "unified_bank.json"
)

type nativeBankInfo struct {
	BuiltAt string `json:"builtAt"`
	Models  int    `json:"models"`
	Bytes   int64  `json:"bytes"`
	Source  string `json:"source"`
}

type bankRelease struct {
	slot   string
	repair bool
	raw    []byte
	file   detectorFile
	built  time.Time
	info   nativeBankInfo
}

var bankWriter = make(chan struct{}, 1)
var bankLoader = make(chan struct{}, 1)

func nativeBankDirectory() string {
	return filepath.Join(settings.Dir(), "ios-native-bank")
}

func nativeBank(ctx context.Context, update bool) (*lmfpd.Detector, nativeBankInfo, error) {
	dir := nativeBankDirectory()
	return nativeBankAt(ctx, dir, update, &http.Transport{DisableCompression: true, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 20 * time.Second, MaxResponseHeaderBytes: 64 << 10})
}

func nativeBankAt(ctx context.Context, dir string, update bool, transport http.RoundTripper) (*lmfpd.Detector, nativeBankInfo, error) {
	var empty nativeBankInfo
	gate := bankLoader
	if update {
		gate = bankWriter
	}
	select {
	case gate <- struct{}{}:
		defer func() { <-gate }()
	case <-ctx.Done():
		return nil, empty, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, empty, err
	}
	if !filepath.IsAbs(dir) {
		return nil, empty, os.ErrInvalid
	}
	if update {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, empty, err
		}
	}
	active, err := currentBank(dir)
	if err != nil {
		if !update {
			if errors.Is(err, os.ErrNotExist) {
				return nil, empty, os.ErrNotExist
			}
			return nil, empty, err
		}
		if fi, e := os.Lstat(dir); e != nil || !fi.IsDir() {
			return nil, empty, err
		}
		if fi, e := os.Lstat(filepath.Join(dir, "current")); !errors.Is(e, os.ErrNotExist) && (e != nil || !fi.Mode().IsRegular()) {
			return nil, empty, err
		}
		active = recoverBank(dir)
	}
	if !update {
		d, info, err := active.load(ctx, dir, "cache")
		if errors.Is(err, os.ErrNotExist) {
			return nil, empty, os.ErrNotExist
		}
		return d, info, err
	}
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	var failures error
	for _, source := range []struct{ name, base string }{{"primary", nativeBankPrimary}, {"mirror", nativeBankMirror}} {
		attempt, cancel := context.WithTimeout(ctx, 2*time.Minute)
		d, info, err := active.update(attempt, dir, client, source.name, source.base)
		cancel()
		if err == nil {
			return d, info, nil
		}
		if ctx.Err() != nil {
			return nil, empty, ctx.Err()
		}
		failures = errors.Join(failures, fmt.Errorf("%s: %w", source.name, err))
	}
	return nil, empty, failures
}

func parseBank(raw []byte) (bankRelease, error) {
	release, err := parseReferenceManifest(raw)
	if err != nil {
		return bankRelease{}, err
	}
	var m struct {
		BuiltAt string `json:"built_at"`
		Models  []struct {
			ID    string `json:"id"`
			Count int    `json:"response_count"`
		} `json:"models"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return bankRelease{}, err
	}
	built, err := time.Parse(time.RFC3339Nano, m.BuiltAt)
	if err != nil || built.IsZero() {
		return bankRelease{}, errors.New("invalid bank date")
	}
	seen := make(map[string]bool, len(m.Models))
	for _, model := range m.Models {
		if model.ID == "" || seen[model.ID] || model.Count <= 0 {
			return bankRelease{}, errors.New("invalid bank model")
		}
		seen[model.ID] = true
	}
	file := release.file
	prefix := strings.TrimSuffix(file.Parts[0], ".0.zst")
	for i, part := range file.Parts {
		if part != fmt.Sprintf("%s.%d.zst", prefix, i) {
			return bankRelease{}, errors.New("invalid bank chunk sequence")
		}
	}
	return bankRelease{raw: raw, file: file, built: built, info: nativeBankInfo{BuiltAt: m.BuiltAt, Models: len(m.Models)}}, nil
}

func bankOpen(path string, limit int64) (*os.File, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !fi.Mode().IsRegular() || !ok || st.Nlink != 1 || fi.Size() < 1 || fi.Size() > limit {
		return nil, errors.New("invalid bank file")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(fi, actual) {
		f.Close()
		return nil, os.ErrPermission
	}
	return f, nil
}

func bankRead(path string, limit int64) ([]byte, error) {
	f, err := bankOpen(path, limit)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || int64(len(data)) > limit {
		return nil, errors.New("invalid bank metadata size")
	}
	return data, nil
}

func currentBank(dir string) (bankRelease, error) {
	fi, err := os.Lstat(dir)
	if err != nil {
		return bankRelease{}, err
	}
	if !fi.IsDir() {
		return bankRelease{}, os.ErrPermission
	}
	raw, err := bankRead(filepath.Join(dir, "current"), manifestLimit+1+sha256.Size)
	if err != nil {
		return bankRelease{}, err
	}
	if len(raw) <= sha256.Size+1 || (raw[0] != 'a' && raw[0] != 'b') {
		return bankRelease{}, errors.New("invalid bank slot")
	}
	payload := raw[:len(raw)-sha256.Size]
	sum := sha256.Sum256(payload)
	if !bytes.Equal(sum[:], raw[len(payload):]) {
		return bankRelease{}, errors.New("invalid current bank checksum")
	}
	b, err := parseBank(payload[1:])
	b.slot = string(raw[:1])
	return b, err
}

func recoverBank(dir string) bankRelease {
	var best bankRelease
	for _, slot := range []string{"a", "b"} {
		folder := filepath.Join(dir, slot)
		if fi, err := os.Lstat(folder); err != nil || !fi.IsDir() {
			continue
		}
		raw, err := bankRead(filepath.Join(folder, bankMetadata), manifestLimit)
		if err != nil {
			continue
		}
		candidate, err := parseBank(raw)
		if err == nil && candidate.built.After(best.built) {
			candidate.slot = slot
			candidate.repair = true
			best = candidate
		}
	}
	return best
}

func (b bankRelease) publish(ctx context.Context, dir string) error {
	tmp := filepath.Join(dir, "current.tmp")
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	defer os.Remove(tmp)
	payload := append([]byte(b.slot), b.raw...)
	sum := sha256.Sum256(payload)
	if err := bankWriteBytes(tmp, append(payload, sum[:]...)); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "current"))
}

type bankReader struct {
	ctx context.Context
	r   io.Reader
}

func (r bankReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func bankCopy(ctx context.Context, w io.Writer, r io.Reader, limit int64) (int64, error) {
	n, err := io.Copy(w, io.LimitReader(bankReader{ctx, r}, limit+1))
	if err != nil {
		return n, err
	}
	if n == 0 || n > limit {
		return n, errors.New("empty or oversized bank data")
	}
	return n, ctx.Err()
}

func bankFetch(ctx context.Context, client *http.Client, base, path string, w io.Writer, limit int64) (int64, error) {
	part, isPart := strings.CutPrefix(path, "chunks/")
	if (base != nativeBankPrimary && base != nativeBankMirror) || limit <= 0 || (path != "bundle.json" && (!isPart || !referencePart.MatchString(part))) {
		return 0, os.ErrInvalid
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, errors.New(referenceNetworkError(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("bank HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > limit {
		return 0, errors.New("oversized bank response")
	}
	return bankCopy(ctx, w, resp.Body, limit)
}

func bankWrite(path string, write func(io.Writer) error) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	err = write(f)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

func (b bankRelease) download(ctx context.Context, client *http.Client, base, stage string) error {
	packed, err := os.CreateTemp(stage, "*.zst")
	if err != nil {
		return err
	}
	defer os.Remove(packed.Name())
	defer packed.Close()
	digest := sha256.New()
	remaining := b.file.Bytes
	for _, part := range b.file.Parts {
		n, err := bankFetch(ctx, client, base, "chunks/"+part, io.MultiWriter(packed, digest), min(remaining, 8<<20))
		if err != nil {
			return err
		}
		remaining -= n
	}
	if remaining != 0 || b.file.Parts[0] != fmt.Sprintf("%s.%x.0.zst", bankBinary, digest.Sum(nil)[:8]) {
		return errors.New("invalid compressed bank size or checksum")
	}
	if _, err = packed.Seek(0, io.SeekStart); err != nil {
		return err
	}
	decoder, err := zstd.NewReader(packed, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true), zstd.WithDecoderMaxMemory(referenceLimit), zstd.WithDecoderMaxWindow(16<<20))
	if err != nil {
		return err
	}
	defer decoder.Close()
	return bankWrite(filepath.Join(stage, bankBinary), func(w io.Writer) error {
		_, err := bankCopy(ctx, w, decoder, referenceLimit)
		return err
	})
}

func bankWriteBytes(path string, data []byte) error {
	return bankWrite(path, func(w io.Writer) error { _, err := w.Write(data); return err })
}

func (active bankRelease) update(ctx context.Context, dir string, client *http.Client, source, base string) (*lmfpd.Detector, nativeBankInfo, error) {
	var empty nativeBankInfo
	var buf bytes.Buffer
	if _, err := bankFetch(ctx, client, base, "bundle.json", &buf, manifestLimit); err != nil {
		return nil, empty, err
	}
	next, err := parseBank(buf.Bytes())
	if err != nil {
		return nil, empty, err
	}
	if next.built.Before(active.built) || (next.built.Equal(active.built) && next.file.SHA256 != active.file.SHA256) {
		return nil, empty, errors.New("older or conflicting bank release")
	}
	if next.built.Equal(active.built) {
		select {
		case bankLoader <- struct{}{}:
		case <-ctx.Done():
			return nil, empty, ctx.Err()
		}
		d, info, loadErr := active.load(ctx, dir, "cache")
		<-bankLoader
		if loadErr == nil {
			if active.repair {
				if err := active.publish(ctx, dir); err != nil {
					return nil, empty, err
				}
			}
			return d, info, nil
		}
		if ctx.Err() != nil {
			return nil, empty, ctx.Err()
		}
	}
	next.slot = "a"
	if active.slot == "a" {
		next.slot = "b"
	}
	stage := filepath.Join(dir, next.slot)
	if err := os.RemoveAll(stage); err != nil {
		return nil, empty, err
	}
	if err := os.Mkdir(stage, 0700); err != nil {
		return nil, empty, err
	}
	committed := false
	defer func() {
		if !committed {
			os.RemoveAll(stage)
		}
	}()
	if err := next.download(ctx, client, base, stage); err != nil {
		return nil, empty, err
	}
	if err := bankWriteBytes(filepath.Join(stage, bankMetadata), next.raw); err != nil {
		return nil, empty, err
	}
	select {
	case bankLoader <- struct{}{}:
		defer func() { <-bankLoader }()
	case <-ctx.Done():
		return nil, empty, ctx.Err()
	}
	d, info, err := next.load(ctx, dir, source)
	if err != nil {
		return nil, empty, err
	}
	if err := next.publish(ctx, dir); err != nil {
		return nil, empty, err
	}
	committed = true
	if active.slot != "" {
		os.RemoveAll(filepath.Join(dir, active.slot))
	}
	return d, info, nil
}

func (b bankRelease) load(ctx context.Context, dir, source string) (*lmfpd.Detector, nativeBankInfo, error) {
	var empty nativeBankInfo
	folder := filepath.Join(dir, b.slot)
	fi, err := os.Lstat(folder)
	if err != nil {
		return nil, empty, err
	}
	if !fi.IsDir() {
		return nil, empty, os.ErrPermission
	}
	raw, err := bankRead(filepath.Join(folder, bankMetadata), manifestLimit)
	if err != nil {
		return nil, empty, err
	}
	if !bytes.Equal(raw, b.raw) {
		return nil, empty, errors.New("bank metadata changed")
	}
	f, err := bankOpen(filepath.Join(folder, bankBinary), referenceLimit)
	if err != nil {
		return nil, empty, err
	}
	defer f.Close()
	digest := sha256.New()
	var header [4]byte
	if _, err := io.ReadFull(io.TeeReader(f, digest), header[:]); err != nil {
		return nil, empty, err
	}
	length := binary.LittleEndian.Uint32(header[:])
	if length == 0 || length > 1<<20 {
		return nil, empty, errors.New("invalid bank header size")
	}
	n, err := bankCopy(ctx, digest, f, referenceLimit-4)
	if err != nil {
		return nil, empty, err
	}
	if n < int64(length) || hex.EncodeToString(digest.Sum(nil)) != b.file.SHA256 {
		return nil, empty, errors.New("bank checksum mismatch")
	}
	b.info.Bytes = n + 4
	if source == "status" {
		b.info.Source = "cache"
		return nil, b.info, ctx.Err()
	}
	d, err := bankSDK(ctx, folder)
	if err != nil {
		return nil, empty, err
	}
	if err := ctx.Err(); err != nil {
		return nil, empty, err
	}
	b.info.Source = source
	return d, b.info, nil
}

func nativeBankStatus(ctx context.Context, dir string) (nativeBankInfo, error) {
	select {
	case bankLoader <- struct{}{}:
		defer func() { <-bankLoader }()
	case <-ctx.Done():
		return nativeBankInfo{}, ctx.Err()
	}
	active, err := currentBank(dir)
	if err != nil {
		return nativeBankInfo{}, err
	}
	_, info, err := active.load(ctx, dir, "status")
	return info, err
}

func bankSDK(ctx context.Context, folder string) (d *lmfpd.Detector, err error) {
	defer func() {
		if recover() != nil {
			d = nil
			err = errors.New("invalid bank detector")
		}
	}()
	return lmfpd.Load(ctx, lmfpd.LoadOptions{Sources: []string{folder}})
}
