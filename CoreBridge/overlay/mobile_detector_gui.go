package gui

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	lmfpd "github.com/Ikaleio/dubias/sdk/go"
	"github.com/yetone/magpie/internal/gateway"
)

type deviceProbeRequest struct {
	Action string    `json:"action"`
	Model  string    `json:"model"`
	Format lmfpd.API `json:"format"`
	Count  int       `json:"count"`
	Stream bool      `json:"stream"`
}

type deviceProbeModel struct {
	ID        string   `json:"id"`
	Endpoints []string `json:"native_endpoints"`
	Preferred string   `json:"magpie_prefers,omitempty"`
	Kind      string   `json:"kind,omitempty"`
}

type deviceProbeSample struct {
	State    string `json:"state"`
	Numbers  int    `json:"numbers"`
	Expected int    `json:"expected"`
	Latency  *int64 `json:"latency"`
}

type deviceProbeAnswer struct {
	Decision   string                 `json:"decision"`
	Used       int                    `json:"used"`
	Candidates []lmfpd.AnalysisResult `json:"candidates"`
	Samples    []deviceProbeSample    `json:"samples"`
}

var deviceProbeLock = make(chan struct{}, 1)

func deviceProbeModels(ctx context.Context, base string) ([]deviceProbeModel, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", base+"/models", nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var list struct {
		Data []deviceProbeModel `json:"data"`
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20+1))
	if res.StatusCode != 200 || err != nil || len(raw) > 8<<20 || json.Unmarshal(raw, &list) != nil || list.Data == nil {
		return nil, errors.New("model list unavailable")
	}
	models := []deviceProbeModel{}
	seen := map[string]bool{}
	for _, row := range list.Data {
		if row.ID == "" || len(row.ID) > 512 || strings.TrimSpace(row.ID) != row.ID || strings.IndexFunc(row.ID, unicode.IsControl) >= 0 || seen[row.ID] {
			continue
		}
		if row.Kind != "" && row.Kind != "chat" {
			continue
		}
		seen[row.ID] = true
		endpoints := []string{}
		for _, path := range append([]string{row.Preferred}, row.Endpoints...) {
			if (path == "/v1/messages" || path == "/v1/responses" || path == "/v1/chat/completions") && !slices.Contains(endpoints, path) {
				endpoints = append(endpoints, path)
			}
		}
		row.Preferred, row.Kind, row.Endpoints = "", "", endpoints
		models = append(models, row)
	}
	return models, nil
}

func deviceProbeResult(round *lmfpd.DetectResult) deviceProbeAnswer {
	out := deviceProbeAnswer{Decision: "unscorable", Candidates: []lmfpd.AnalysisResult{}, Samples: []deviceProbeSample{}}
	for _, s := range round.Samples {
		out.Samples = append(out.Samples, deviceProbeSample{s.State, s.Count, s.ExpectedCount, s.FirstByteMs})
	}
	if a := round.Analysis; a != nil {
		out.Decision = a.Decision
		out.Used = a.UsedOutputs
		out.Candidates = append(out.Candidates, a.Results[:min(5, len(a.Results))]...)
	}
	return out
}

func nativeFingerprint(w http.ResponseWriter, r *http.Request) {
	if !mobileLibraryLocal(w, r) {
		return
	}
	if r.Method != "POST" || r.Header.Get("X-Magpie-Device") != "fingerprint" || r.Header.Get("Origin") != "" || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "unsupported request", http.StatusForbidden)
		return
	}
	var in deviceProbeRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || !slices.Contains([]string{"status", "update", "models", "detect"}, in.Action) {
		http.Error(w, "invalid request", 400)
		return
	}
	if in.Action == "detect" && (in.Model == "" || in.Count < 1 || in.Count > 3 || !slices.Contains([]lmfpd.API{lmfpd.APIChatCompletions, lmfpd.APIResponses, lmfpd.APIMessages}, in.Format)) {
		http.Error(w, "invalid detection", 400)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	enc := json.NewEncoder(w)
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Minute)
	defer cancel()
	send := func(v any) {
		if ctx.Err() != nil {
			return
		}
		if enc.Encode(v) != nil {
			cancel()
			return
		}
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
	failProbe := func(code string) { send(map[string]string{"error": code}) }
	select {
	case deviceProbeLock <- struct{}{}:
		defer func() { <-deviceProbeLock }()
	default:
		failProbe("busy")
		return
	}
	base := "http://127.0.0.1:" + gateway.Port() + "/v1"
	if in.Action == "models" || in.Action == "detect" {
		rows, err := deviceProbeModels(ctx, base)
		if err != nil {
			failProbe("gateway")
			return
		}
		if in.Action == "models" {
			send(map[string]any{"models": rows})
			return
		}
		if !slices.ContainsFunc(rows, func(row deviceProbeModel) bool { return row.ID == in.Model }) {
			failProbe("model")
			return
		}
	}
	if in.Action == "status" {
		info, err := nativeBankStatus(ctx, nativeBankDirectory())
		switch {
		case errors.Is(err, os.ErrNotExist):
			send(map[string]bool{"missing": true})
		case err != nil:
			failProbe("data")
		default:
			send(map[string]any{"bank": info})
		}
		return
	}
	detector, info, err := nativeBank(ctx, in.Action == "update")
	if err != nil {
		if in.Action == "update" {
			failProbe("download")
		} else {
			failProbe("data")
		}
		return
	}
	if in.Action != "detect" {
		send(map[string]any{"bank": info})
		return
	}
	config := lmfpd.DetectConfig{BaseURL: base, APIKey: gateway.Token, Model: in.Model, API: in.Format, Count: in.Count, Parallel: 1, NoStream: !in.Stream, Timeout: 90 * time.Second}
	var last [3]string
	result, err := detector.Detect(ctx, config, lmfpd.OnSample(func(index int, sample lmfpd.Sample) {
		if index < 0 || index >= in.Count || last[index] == sample.State {
			return
		}
		last[index] = sample.State
		send(map[string]any{"sample": index, "state": sample.State})
	}))
	if err != nil || result == nil {
		failProbe("detect")
		return
	}
	send(map[string]any{"result": deviceProbeResult(result), "bank": info})
}
