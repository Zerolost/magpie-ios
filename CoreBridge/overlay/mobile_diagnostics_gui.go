package gui

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

type IOSRuntimeDiagnosticEvent struct {
	TraceID       uint64 `json:"trace_id,omitempty"`
	Method        string `json:"method,omitempty"`
	Endpoint      string `json:"endpoint,omitempty"`
	FailurePoint  string `json:"failure_point,omitempty"`
	DurationUS    *int64 `json:"duration_us,omitempty"`
	SentBytes     *int64 `json:"sent_bytes,omitempty"`
	Time          int64  `json:"time"`
	Stage         string `json:"stage"`
	Source        string `json:"source,omitempty"`
	Outcome       string `json:"outcome"`
	Status        int    `json:"status,omitempty"`
	Duration      int64  `json:"duration_ms"`
	Attempt       *int   `json:"attempt,omitempty"`
	RequestBytes  *int64 `json:"request_bytes,omitempty"`
	ResponseBytes *int64 `json:"response_bytes,omitempty"`
}

var iosRuntimeDiagnostics struct {
	sync.Mutex
	generation  atomic.Uint64
	events      [3000]IOSRuntimeDiagnosticEvent
	next, count int
}

func IOSSetRuntimeDiagnostics(enabled bool) {
	d := &iosRuntimeDiagnostics
	d.Lock()
	defer d.Unlock()
	if (d.generation.Load()&1 == 1) == enabled {
		return
	}
	d.generation.Add(1)
	clear(d.events[:])
	d.next, d.count = 0, 0
}

func IOSClearRuntimeDiagnostics() {
	d := &iosRuntimeDiagnostics
	d.Lock()
	defer d.Unlock()
	d.generation.Add(2)
	clear(d.events[:])
	d.next, d.count = 0, 0
}

func IOSDrainRuntimeDiagnostics() []IOSRuntimeDiagnosticEvent {
	d := &iosRuntimeDiagnostics
	d.Lock()
	defer d.Unlock()
	if d.generation.Load()&1 == 0 {
		return nil
	}
	result := make([]IOSRuntimeDiagnosticEvent, d.count)
	for i := range result {
		idx := (d.next - d.count + i + len(d.events)) % len(d.events)
		result[i] = d.events[idx]
		d.events[idx] = IOSRuntimeDiagnosticEvent{}
	}
	if d.count > 0 {
		d.next, d.count = 0, 0
	}
	return result
}

type iosRuntimeSpan struct {
	generation uint64
	started    time.Time
	stage      string
}

func iosBeginDiagnostic(stage string) iosRuntimeSpan {
	g := iosRuntimeDiagnostics.generation.Load()
	if g&1 == 0 {
		return iosRuntimeSpan{}
	}
	switch stage {
	case "model_directory", "reference_download", "reference_storage", "plugin_storage", "provider_fetch", "provider_transport", "provider_parser":
		return iosRuntimeSpan{g, time.Now(), stage}
	}
	return iosRuntimeSpan{}
}

func (s iosRuntimeSpan) finish(outcome string, status int) {
	if s.generation == 0 {
		return
	}
	switch outcome {
	case "completed", "http_status", "empty_response", "empty_rejected", "timeout", "cancelled", "dns_failure", "tls_failure", "network_failure", "invalid_response", "storage_failure", "response_failure", "write_rejected", "cache_miss", "rejected", "html_response", "invalid_json", "compressed_stream":
	default:
		return
	}
	d := &iosRuntimeDiagnostics
	d.Lock()
	defer d.Unlock()
	if d.generation.Load() != s.generation {
		return
	}
	if status < 100 || status > 599 {
		status = 0
	}
	now := time.Now()
	d.events[d.next] = IOSRuntimeDiagnosticEvent{Time: now.UnixMilli(), Stage: s.stage, Outcome: outcome, Status: status, Duration: now.Sub(s.started).Milliseconds()}
	d.next = (d.next + 1) % len(d.events)
	d.count = min(d.count+1, len(d.events))
}

func IOSRecordRuntimeDiagnostic(stage, source, outcome string, status, attempt int, requestBytes, responseBytes, durationMS int64) {
	IOSRecordRuntimeTrace(stage, source, outcome, status, attempt, requestBytes, responseBytes, durationMS, 0, "", "", "", -1, -1)
}

func IOSRecordRuntimeTrace(stage, source, outcome string, status, attempt int, requestBytes, responseBytes, durationMS int64, traceID uint64, method, endpoint, failurePoint string, durationUS, sentBytes int64) {
	if iosRuntimeDiagnostics.generation.Load()&1 == 0 {
		return
	}
	switch method {
	case "", "POST", "GET", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "OTHER":
	default:
		return
	}
	switch endpoint {
	case "", "chat_completions", "responses", "messages", "models", "other":
	default:
		return
	}
	switch failurePoint {
	case "", "loader_init", "loader_call", "loader_response", "request_build", "transport", "response_read", "decode", "timeout", "cancelled", "limit", "auth", "url", "proxy", "provider", "dns", "tls", "connect", "request_write", "response_headers", "response_decode", "bridge", "loader_missing", "loader_exception", "invalid_response", "empty_response", "other":
	default:
		return
	}
	if stage != "provider_fetch" && stage != "provider_transport" {
		return
	}
	if source != "upstream_transport" && source != "plugin_loader" {
		return
	}
	switch outcome {
	case "completed", "http_status", "empty_response", "empty_rejected", "timeout", "cancelled", "dns_failure", "tls_failure", "network_failure", "invalid_response", "response_failure", "loader_failure", "request_failure":
	default:
		return
	}
	d := &iosRuntimeDiagnostics
	d.Lock()
	defer d.Unlock()
	if d.generation.Load()&1 == 0 {
		return
	}
	if status < 100 || status > 599 {
		status = 0
	}
	attempt = max(attempt, 0)
	requestBytes = max(requestBytes, 0)
	responseBytes = max(responseBytes, 0)
	durationMS = max(durationMS, 0)
	now := time.Now()
	d.events[d.next] = IOSRuntimeDiagnosticEvent{
		Time: now.UnixMilli(), Stage: stage, Source: source, Outcome: outcome, Status: status,
		Duration: durationMS, Attempt: &attempt,
		TraceID: traceID, Method: method, Endpoint: endpoint, FailurePoint: failurePoint,
		RequestBytes: &requestBytes, ResponseBytes: &responseBytes,
	}
	if durationUS >= 0 {
		d.events[d.next].DurationUS = &durationUS
	}
	if sentBytes >= 0 {
		d.events[d.next].SentBytes = &sentBytes
	}
	d.next = (d.next + 1) % len(d.events)
	d.count = min(d.count+1, len(d.events))
}

func IOSRecordNotAPIReplyDiagnostic(stage, source, outcome string, status int) {
	if stage != "provider_parser" || source != "gateway_not_api_reply" {
		return
	}
	switch outcome {
	case "empty_response", "html_response", "invalid_json", "compressed_stream":
	default:
		return
	}
	d := &iosRuntimeDiagnostics
	d.Lock()
	defer d.Unlock()
	if d.generation.Load()&1 == 0 {
		return
	}
	if status < 100 || status > 599 {
		status = 0
	}
	now := time.Now()
	d.events[d.next] = IOSRuntimeDiagnosticEvent{
		Time: now.UnixMilli(), Stage: stage, Source: source, Outcome: outcome, Status: status,
	}
	d.next = (d.next + 1) % len(d.events)
	d.count = min(d.count+1, len(d.events))
}

func iosReferenceFailure(err error) string {
	var dns *net.DNSError
	var certificate *tls.CertificateVerificationError
	var network net.Error
	switch {
	case errors.As(err, &certificate):
		return "tls_failure"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return "timeout"
	case errors.As(err, &dns):
		return "dns_failure"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	default:
		return "network_failure"
	}
}

func iosTrackRuntimeResponse(w http.ResponseWriter, stage string) (http.ResponseWriter, func()) {
	s := iosBeginDiagnostic(stage)
	t := &iosDiagnosticResponseWriter{ResponseWriter: w}
	return t, func() {
		status := t.status
		if status == 0 {
			status = 200
		}
		outcome := "completed"
		if status >= 400 {
			outcome = "storage_failure"
		}
		s.finish(outcome, status)
	}
}

type iosDiagnosticResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *iosDiagnosticResponseWriter) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
func (w *iosDiagnosticResponseWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(b)
}
