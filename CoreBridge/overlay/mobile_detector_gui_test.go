package gui

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	lmfpd "github.com/Ikaleio/dubias/sdk/go"
)

func TestNativeFingerprintModelSelection(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Method != "GET" || r.Header.Get("Cookie") != "" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, `{"data":[{"id":"model-a","magpie_prefers":"/v1/responses","native_endpoints":["/v1/messages","/v1/responses","/v1/images"]},{"id":"model-a"},{"id":" model-b"},{"id":"model-c","kind":"embedding"},{"id":"model-d"}]}`)
	}))
	defer service.Close()
	models, err := deviceProbeModels(context.Background(), service.URL+"/v1")
	if err != nil || len(models) != 2 || models[0].ID != "model-a" || models[1].ID != "model-d" || !slices.Equal(models[0].Endpoints, []string{"/v1/responses", "/v1/messages"}) {
		t.Fatal(models, err)
	}
}

func TestNativeFingerprintGuards(t *testing.T) {
	for _, c := range []struct {
		host, origin, body string
		status             int
	}{
		{"192.0.2.1:80", "", `{"action":"status"}`, 404},
		{"127.0.0.1:80", "https://example.invalid", `{"action":"status"}`, 403},
		{"127.0.0.1:80", "", `{"action":"detect","model":"test","count":4,"format":"responses"}`, 400},
		{"127.0.0.1:80", "", `{"action":"update","url":"https://example.invalid/"}`, 400},
		{"127.0.0.1:80", "", `{"action":"detect","model":"test","count":1,"format":"other"}`, 400},
	} {
		r := httptest.NewRequest("POST", "http://"+c.host+"/api/device/fingerprint", strings.NewReader(c.body))
		r.RemoteAddr = "127.0.0.1:12345"
		r.Header.Set("Origin", c.origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Magpie-Device", "fingerprint")
		w := httptest.NewRecorder()
		nativeFingerprint(w, r)
		if w.Code != c.status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(c.status, w.Code)
		}
	}
}

func TestNativeFingerprintHistoryPrivacy(t *testing.T) {
	hidden := "private-input"
	round := &lmfpd.DetectResult{Samples: []lmfpd.Sample{{State: "failed", RawText: hidden, Text: hidden, Error: &hidden}}, Analysis: &lmfpd.Analysis{Decision: "partial", UsedOutputs: 1, Results: make([]lmfpd.AnalysisResult, 7)}}
	summary := deviceProbeResult(round)
	data, err := json.Marshal(summary)
	if err != nil || strings.Contains(string(data), hidden) || len(summary.Candidates) != 5 || summary.Used != 1 || len(summary.Samples) != 1 {
		t.Fatal("unexpected persisted fields")
	}
}

func TestNativeFingerprintCachedStatus(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache")
	ctx := context.Background()
	_, saved, err := nativeBankAt(ctx, dir, true, makeBankFixture(t, bankNew, "example"))
	if err != nil {
		t.Fatal(err)
	}
	status, err := nativeBankStatus(ctx, dir)
	if err != nil || status.BuiltAt != bankNew || status.Source != "cache" || status.Bytes != saved.Bytes {
		t.Fatal(status, err)
	}
	b, err := currentBank(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Truncate(filepath.Join(dir, b.slot, bankBinary), 5); err != nil {
		t.Fatal(err)
	}
	if _, err = nativeBankStatus(ctx, dir); err == nil {
		t.Fatal("bad cache accepted")
	}
}
