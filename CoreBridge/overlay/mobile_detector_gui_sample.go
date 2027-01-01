package gui

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	lmfpd "github.com/Ikaleio/dubias/sdk/go"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/lazyre"
)

var probeNumeric = lazyre.New(`^[\s0-9,，、;；.\[\]-]+$`)
var probeTail = lazyre.New(`[0-9]+$`)
var probeClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (in deviceProbeRequest) request(ctx context.Context, config lmfpd.DetectConfig, challenge lmfpd.Challenge, progress func(deviceProbeSample)) (s deviceProbeSample, output, reply string) {
	started := time.Now()
	s = deviceProbeSample{State: "failed", Expected: challenge.ExpectedCount, Minimum: max(80, (challenge.ExpectedCount*55+99)/100), Failure: "request"}
	defer func() {
		s.Elapsed = time.Since(started).Milliseconds()
		if ctx.Err() != nil && s.Failure != "route" {
			s.State, s.Failure, output = "cancelled", "cancelled", ""
			if ctx.Err() == context.DeadlineExceeded {
				s.Failure = "timeout"
			}
		}
	}()
	if ctx.Err() != nil {
		return
	}
	built, err := lmfpd.BuildRequest(config, challenge.Prompt)
	if err != nil {
		return
	}
	body, err := json.Marshal(built.Body)
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, built.URL, bytes.NewReader(body))
	if err != nil {
		return
	}
	for name, value := range built.Headers {
		req.Header.Set(name, value)
	}
	for name, value := range in.Headers {
		req.Header.Set(name, value)
	}
	if in.Account != "" {
		account := in.Account
		if strings.IndexFunc(account, func(r rune) bool { return r > 126 }) >= 0 {
			account = url.PathEscape(account)
		}
		req.Header.Set(gateway.AccountHeader, account)
	}
	req.Header.Set("X-Magpie-Session", challenge.ID)
	s.State, s.Failure = "waiting", ""
	progress(s)
	res, err := probeClient.Do(req)
	s.State, s.Failure = "failed", "network"
	if err != nil {
		return
	}
	defer res.Body.Close()
	s.Status = res.StatusCode
	provider, route := res.Header.Get("X-Magpie-Provider"), res.Header.Get("X-Magpie-Model")
	s.Provider, s.Route = probePublicID(provider), probePublicID(route)
	expected, _, _ := strings.Cut(config.Model, "/")
	if route != "" && route != config.Model || provider != "" && provider != expected {
		s.Failure = "route"
		return
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		s.Failure = "http"
		return
	}
	stream := strings.Contains(strings.ToLower(res.Header.Get("Content-Type")), "text/event-stream")
	reader := &io.LimitedReader{R: res.Body, N: 2 << 20}
	decoded := probeReply{api: config.API}
	count := -1
	update := func() {
		if s.Latency == nil {
			ms := time.Since(started).Milliseconds()
			s.Latency = &ms
		}
		if !stream {
			return
		}
		n := len(lmfpd.ParseNumbers(probeTail.ReplaceAllString(decoded.text, "")))
		if count < 0 || n >= count+12 {
			count = n
			s.State, s.Numbers, s.Failure = "streaming", n, ""
			progress(s)
		}
		if !in.Strict && n >= s.Expected {
			decoded.cut = true
		}
	}
	failure := decoded.read(reader, stream, update)
	s.State, s.Failure, s.Reported = "failed", failure, probePublicID(decoded.model)
	if reader.N == 0 {
		s.Failure = "limit"
		return
	}
	numbers := lmfpd.ParseNumbers(decoded.text)
	s.Numbers = len(numbers)
	if failure != "" {
		return
	}
	if s.Numbers < s.Minimum {
		s.Failure = "short"
		return
	}
	s.State = "complete"
	output = decoded.text
	if !in.Strict && (decoded.cut || s.Numbers > s.Expected) {
		s.State = "truncated"
		s.Numbers = s.Expected
		var values []string
		for _, v := range numbers[:s.Expected] {
			values = append(values, strconv.Itoa(v))
		}
		output = strings.Join(values, ",")
	}
	if len(decoded.text) <= 8192 && probeNumeric.MatchString(decoded.text) {
		reply = decoded.text
	}
	return
}

type probeReply struct {
	api                 lmfpd.API
	text, finish, model string
	terminal, cut       bool
}

func (p *probeReply) read(body io.Reader, stream bool, update func()) string {
	if !stream {
		data, err := io.ReadAll(io.LimitReader(body, (256<<10)+1))
		if err != nil || len(data) > 256<<10 {
			return "limit"
		}
		update()
		if failure := p.decode(data, false); failure != "" {
			return failure
		}
		p.terminal = true
	} else {
		scanner := bufio.NewScanner(body)
		scanner.Buffer(make([]byte, 4096), 256<<10)
		var frame []byte
		started := false
		for !p.terminal && !p.cut {
			more := scanner.Scan()
			if more && !started {
				started = true
				update()
			}
			if more && len(scanner.Bytes()) > 0 {
				if line, ok := strings.CutPrefix(scanner.Text(), "data:"); ok {
					if len(frame) > 0 {
						frame = append(frame, '\n')
					}
					frame = append(frame, strings.TrimPrefix(line, " ")...)
					if len(frame) > 256<<10 {
						return "limit"
					}
				}
				continue
			}
			if len(frame) > 0 {
				if strings.TrimSpace(string(frame)) == "[DONE]" {
					p.terminal = true
					break
				}
				old := len(p.text)
				if failure := p.decode(frame, true); failure != "" {
					return failure
				}
				if len(p.text) != old {
					update()
				}
				frame = frame[:0]
			}
			if !more {
				break
			}
		}
		if scanner.Err() != nil {
			return "incomplete"
		}
	}
	if p.cut {
		return ""
	}
	if (!p.terminal && !(p.api == lmfpd.APIChatCompletions && p.finish == "stop")) || (p.finish != "stop" && p.finish != "end_turn" && p.finish != "completed") {
		return "incomplete"
	}
	return ""
}

type probeObject = map[string]any

func probeMap(value any) probeObject { obj, _ := value.(probeObject); return obj }
func probeText(value any) string     { s, _ := value.(string); return s }
func probeList(value any) []any      { list, _ := value.([]any); return list }

func probeContent(parts any, kind string) string {
	var text strings.Builder
	for _, part := range probeList(parts) {
		item := probeMap(part)
		if item["type"] == kind {
			text.WriteString(probeText(item["text"]))
		}
	}
	return text.String()
}

func (p *probeReply) decode(data []byte, stream bool) string {
	var event probeObject
	if json.Unmarshal(data, &event) != nil || event == nil {
		return "invalid"
	}
	if event["error"] != nil || event["type"] == "error" {
		return "upstream"
	}
	meta := event
	kind := probeText(event["type"])
	switch p.api {
	case lmfpd.APIChatCompletions:
		choices := probeList(event["choices"])
		if len(choices) == 0 {
			break
		}
		choice := probeMap(choices[0])
		for _, item := range choices {
			if probeMap(item)["index"] == float64(0) {
				choice = probeMap(item)
				break
			}
		}
		message := probeMap(choice["message"])
		if stream {
			message = probeMap(choice["delta"])
		}
		if probeText(message["refusal"]) != "" {
			return "refused"
		}
		p.text += probeText(message["content"])
		if finish := probeText(choice["finish_reason"]); finish != "" {
			p.finish = finish
		}
	case lmfpd.APIMessages:
		if !stream {
			p.text = probeContent(event["content"], "text")
			p.finish = probeText(event["stop_reason"])
			break
		}
		delta := probeMap(event["delta"])
		switch kind {
		case "message_start":
			meta = probeMap(event["message"])
		case "content_block_start":
			block := probeMap(event["content_block"])
			if block["type"] == "text" {
				p.text += probeText(block["text"])
			}
		case "content_block_delta":
			if delta["type"] == "text_delta" {
				p.text += probeText(delta["text"])
			}
		case "message_delta":
			p.finish = probeText(delta["stop_reason"])
		case "message_stop":
			p.terminal = true
		}
	case lmfpd.APIResponses:
		if stream {
			meta = probeMap(event["response"])
		}
		switch kind {
		case "response.output_text.delta":
			p.text += probeText(event["delta"])
		case "response.output_text.done":
			if p.text == "" {
				p.text = probeText(event["text"])
			}
		case "response.output_item.done":
			if p.text == "" {
				p.text = probeContent(probeMap(event["item"])["content"], "output_text")
			}
		case "response.refusal.delta", "response.refusal.done":
			return "refused"
		case "response.failed", "response.incomplete":
			return "incomplete"
		}
		if !stream || kind == "response.completed" {
			var full strings.Builder
			for _, part := range probeList(meta["output"]) {
				item := probeMap(part)
				if item["type"] == "message" {
					full.WriteString(probeContent(item["content"], "output_text"))
				}
			}
			if full.Len() > 0 {
				p.text = full.String()
			}
			p.terminal = true
			p.finish = probeText(meta["status"])
			if stream && p.finish == "" {
				p.finish = "completed"
			}
			if p.finish != "completed" {
				return "incomplete"
			}
		}
	}
	if model := probeText(meta["model"]); model != "" {
		p.model = model
	}
	if p.finish == "refusal" || p.finish == "content_filter" {
		return "refused"
	}
	if len(p.text) > 16<<10 {
		return "limit"
	}
	return ""
}
