package gui

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	lmfpd "github.com/Ikaleio/dubias/sdk/go"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/lazyre"
)

var probePrivate = lazyre.New(`(?i)(sk[-_]|api[-_]?key|secret|cookie|bearer|password|auth[-_]|token|eyJ|[a-z0-9]{24}|//|\.\.|gh[pousr]_|github_pat_|akia|aiza)`)
var probeID = lazyre.New(`^[\pL\pN][\pL\pN_./:+-]{0,127}$`)

func probePublicID(id string) string {
	if !probeID.MatchString(id) || probePrivate.MatchString(id) || (gateway.Token != "" && strings.Contains(id, gateway.Token)) {
		return ""
	}
	return id
}

func (in *deviceProbeRequest) valid() bool {
	if len(in.Targets) == 0 {
		in.Targets = []deviceProbeTarget{{Model: in.Model, Format: in.Format}}
	} else if in.Model != "" {
		return false
	}
	if in.Parallel == 0 {
		in.Parallel = 1
	}
	if in.Samples == 0 {
		in.Samples = 1
	}
	if in.Deadline == 0 {
		in.Deadline = 300
	}
	if len(in.Targets) > 24 || in.Count < 1 || in.Count > 3 || (in.Strict && in.Count != 3) || in.Parallel < 1 || in.Parallel > 3 || in.Samples < 1 || in.Samples > 3 || in.Deadline < 10 || in.Deadline > 900 {
		return false
	}
	if !slices.Contains([]string{"", "default", "none", "minimal", "low", "medium", "high", "xhigh", "max"}, in.Effort) || !slices.Contains([]string{"", "default", "flex", "fast", "ultrafast"}, in.Tier) {
		return false
	}
	if len(in.Account) > 256 || strings.IndexFunc(in.Account, unicode.IsControl) >= 0 || strings.TrimSpace(in.Account) != in.Account {
		return false
	}
	seen := map[string]bool{}
	provider, _, _ := strings.Cut(in.Targets[0].Model, "/")
	for _, target := range in.Targets {
		id := target.Model
		if id == "" || len(id) > 512 || seen[id] || !slices.Contains([]lmfpd.API{lmfpd.APIChatCompletions, lmfpd.APIResponses, lmfpd.APIMessages}, target.Format) {
			return false
		}
		if in.Account != "" && !strings.HasPrefix(id, provider+"/") {
			return false
		}
		seen[id] = true
	}
	headers := map[string]string{}
	for name, value := range in.Headers {
		key := http.CanonicalHeaderKey(name)
		if !slices.Contains([]string{"User-Agent", "Originator", "Http-Referer", "X-Title"}, key) || headers[key] != "" || len(value) == 0 || len(value) > 512 || strings.IndexFunc(value, func(r rune) bool { return r < 32 || r > 126 }) >= 0 || probePrivate.MatchString(strings.TrimPrefix(value, "https://")) {
			return false
		}
		headers[key] = value
	}
	in.Headers = headers
	return true
}

func probeWorkers(count, parallel int, work func(int)) {
	var group sync.WaitGroup
	for lane := 0; lane < min(count, parallel); lane++ {
		group.Add(1)
		go func(start int) {
			defer group.Done()
			for i := start; i < count; i += parallel {
				work(i)
			}
		}(lane)
	}
	group.Wait()
}

func (in deviceProbeRequest) run(parent context.Context, base string, detector *lmfpd.Detector, info nativeBankInfo, send func(any)) {
	challenges, err := lmfpd.GenerateChallenges(in.Count)
	if err != nil {
		send(map[string]string{"error": "detect"})
		return
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(in.Deadline)*time.Second)
	defer cancel()
	if in.Model == "" {
		send(map[string]any{"bank": info, "challenges": challenges})
	}
	var score sync.Mutex
	probeWorkers(len(in.Targets), in.Parallel, func(i int) {
		target := in.Targets[i]
		options := lmfpd.DetectConfig{BaseURL: base, APIKey: gateway.Token, Model: target.Model, API: target.Format, Count: in.Count, NoStream: !in.Stream, Strict: in.Strict, Effort: in.Effort, ServiceTier: in.Tier}
		round, stop := context.WithCancel(ctx)
		defer stop()
		evidence := make([]deviceProbeSample, in.Count)
		outputs := make([]lmfpd.Output, in.Count)
		replies := make([]string, in.Count)
		probeWorkers(in.Count, in.Samples, func(j int) {
			progress := func(s deviceProbeSample) {
				send(map[string]any{"target": i, "sample": j, "state": s.State, "detail": s})
			}
			sample, text, reply := in.request(round, options, challenges[j], progress)
			if sample.Failure == "route" {
				stop()
			}
			evidence[j] = sample
			outputs[j] = lmfpd.Output{Text: text, ExpectedCount: sample.Expected}
			replies[j] = reply
			progress(sample)
		})
		var result deviceProbeAnswer
		if slices.ContainsFunc(evidence, func(s deviceProbeSample) bool { return s.Failure == "route" }) {
			result.Decision = "route_changed"
		} else if ctx.Err() != nil {
			result.Decision = "timeout"
		} else {
			score.Lock()
			analysis, err := detector.Analyze(outputs, in.Strict)
			score.Unlock()
			if err != nil {
				result.Decision = "analysis_error"
			} else {
				result = deviceProbeResult(&lmfpd.DetectResult{Analysis: analysis})
				for j, diagnostic := range analysis.Diagnostics {
					evidence[j].Outliers = diagnostic.RawOutOfRangeCount
				}
			}
		}
		if result.Candidates == nil {
			result.Candidates = []lmfpd.AnalysisResult{}
		}
		result.Samples = evidence
		send(map[string]any{"target": i, "result": result, "bank": info, "replies": replies})
	})
	if in.Model == "" {
		send(map[string]bool{"done": true})
	}
}
