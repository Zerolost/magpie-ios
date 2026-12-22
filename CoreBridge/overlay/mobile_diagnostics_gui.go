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
	Time     int64  `json:"time"`
	Stage    string `json:"stage"`
	Outcome  string `json:"outcome"`
	Status   int    `json:"status,omitempty"`
	Duration int64  `json:"duration_ms"`
}

var iosRuntimeDiagnostics struct {
	sync.Mutex
	generation  atomic.Uint64
	events      [300]IOSRuntimeDiagnosticEvent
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
		result[i] = d.events[(d.next-d.count+i+len(d.events))%len(d.events)]
	}
	if d.count > 0 {
		clear(d.events[:])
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
	case "model_directory", "reference_download", "reference_storage", "plugin_storage":
		return iosRuntimeSpan{g, time.Now(), stage}
	}
	return iosRuntimeSpan{}
}

func (s iosRuntimeSpan) finish(outcome string, status int) {
	if s.generation == 0 {
		return
	}
	switch outcome {
	case "completed", "http_status", "empty_response", "empty_rejected", "timeout", "cancelled", "dns_failure", "tls_failure", "network_failure", "invalid_response", "storage_failure", "response_failure", "write_rejected", "cache_miss", "rejected":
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
	d.events[d.next] = IOSRuntimeDiagnosticEvent{now.UnixMilli(), s.stage, outcome, status, now.Sub(s.started).Milliseconds()}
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
