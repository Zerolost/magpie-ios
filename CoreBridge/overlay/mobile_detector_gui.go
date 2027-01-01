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
	"sync"
	"time"
	"unicode"

	lmfpd "github.com/Ikaleio/dubias/sdk/go"
	"github.com/yetone/magpie/internal/gateway"
)

type deviceProbeRequest struct {
	Action   string              `json:"action"`
	Model    string              `json:"model"`
	Format   lmfpd.API           `json:"format"`
	Count    int                 `json:"count"`
	Stream   bool                `json:"stream"`
	Targets  []deviceProbeTarget `json:"targets"`
	Strict   bool                `json:"strict"`
	Effort   string              `json:"effort"`
	Tier     string              `json:"serviceTier"`
	Parallel int                 `json:"targetParallel"`
	Samples  int                 `json:"sampleParallel"`
	Deadline int                 `json:"deadlineSeconds"`
	Account  string              `json:"account"`
	Headers  map[string]string   `json:"headers"`
}

type deviceProbeTarget struct {
	Model  string    `json:"model"`
	Format lmfpd.API `json:"format"`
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
	Elapsed  int64  `json:"elapsed,omitempty"`
	Minimum  int    `json:"minimum,omitempty"`
	Provider string `json:"provider,omitempty"`
	Route    string `json:"route,omitempty"`
	Reported string `json:"reported,omitempty"`
	Failure  string `json:"failure,omitempty"`
	Status   int    `json:"httpStatus,omitempty"`
	Outliers int    `json:"outliers,omitempty"`
}

type deviceProbeAnswer struct {
	Decision          string                 `json:"decision"`
	Used              int                    `json:"used"`
	Candidates        []lmfpd.AnalysisResult `json:"candidates"`
	Samples           []deviceProbeSample    `json:"samples"`
	Sequence          *lmfpd.Sequence        `json:"sequence,omitempty"`
	Method            string                 `json:"method,omitempty"`
	ProbabilityStatus string                 `json:"probabilityStatus,omitempty"`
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
		out.Samples = append(out.Samples, deviceProbeSample{State: s.State, Numbers: s.Count, Expected: s.ExpectedCount, Latency: s.FirstByteMs})
	}
	if a := round.Analysis; a != nil {
		out.Decision = a.Decision
		out.Used = a.UsedOutputs
		out.Sequence, out.Method, out.ProbabilityStatus = a.Sequence, a.Evidence.Method, a.ProbabilityStatus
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
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 48<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || !slices.Contains([]string{"status", "update", "models", "detect"}, in.Action) {
		http.Error(w, "invalid request", 400)
		return
	}
	if in.Action == "detect" && !in.valid() {
		http.Error(w, "invalid detection", 400)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	enc := json.NewEncoder(w)
	timeout := 6 * time.Minute
	if in.Action == "detect" {
		timeout = time.Duration(in.Deadline+60) * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	var write sync.Mutex
	send := func(v any) {
		write.Lock()
		defer write.Unlock()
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
		for _, target := range in.Targets {
			if !slices.ContainsFunc(rows, func(row deviceProbeModel) bool { return row.ID == target.Model }) {
				failProbe("model")
				return
			}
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
	in.run(ctx, base, detector, info, send)
}
