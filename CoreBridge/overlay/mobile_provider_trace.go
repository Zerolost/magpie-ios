package plugin

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type MobileFetchDiagnostic struct {
	Stage         string
	Source        string
	Outcome       string
	Status        int
	Attempt       int
	RequestBytes  int64
	ResponseBytes int64
	DurationMS    int64
	TraceID       uint64
	Method        string
	Endpoint      string
	FailurePoint  string
	DurationUS    int64
	SentBytes     int64
}

var mobileFetchDiagnosticHook struct {
	sync.RWMutex
	fn    func(string, string, string, int, int, int64, int64, int64)
	trace func(string, string, string, int, int, int64, int64, int64, uint64, string, string, string, int64, int64)
}

func SetMobileFetchDiagnosticHook(fn func(string, string, string, int, int, int64, int64, int64)) {
	mobileFetchDiagnosticHook.Lock()
	mobileFetchDiagnosticHook.fn = fn
	mobileFetchDiagnosticHook.Unlock()
}

func SetMobileFetchTraceHook(fn func(string, string, string, int, int, int64, int64, int64, uint64, string, string, string, int64, int64)) {
	mobileFetchDiagnosticHook.Lock()
	mobileFetchDiagnosticHook.trace = fn
	mobileFetchDiagnosticHook.Unlock()
}

func reportMobileFetchDiagnostic(e MobileFetchDiagnostic) {
	mobileFetchDiagnosticHook.RLock()
	fn, trace := mobileFetchDiagnosticHook.fn, mobileFetchDiagnosticHook.trace
	mobileFetchDiagnosticHook.RUnlock()
	if trace != nil {
		trace(e.Stage, e.Source, e.Outcome, e.Status, e.Attempt, e.RequestBytes, e.ResponseBytes, e.DurationMS, e.TraceID, e.Method, e.Endpoint, e.FailurePoint, e.DurationUS, e.SentBytes)
	}
	if fn != nil {
		fn(e.Stage, e.Source, e.Outcome, e.Status, e.Attempt, e.RequestBytes, e.ResponseBytes, e.DurationMS)
	}
}

func mobileFetchMethod(method string) string {
	switch m := strings.ToUpper(method); m {
	case "GET", "POST", "PUT", "PATCH", "HEAD", "DELETE", "OPTIONS":
		return m
	}
	return "OTHER"
}

func mobileFetchEndpoint(path string) string {
	switch {
	case strings.HasSuffix(path, "/chat/completions"):
		return "chat_completions"
	case strings.HasSuffix(path, "/responses"):
		return "responses"
	case strings.HasSuffix(path, "/messages"):
		return "messages"
	case strings.HasSuffix(path, "/models"):
		return "models"
	}
	return "other"
}

type mobileFetchTraceKey struct{}

var mobileFetchNextID atomic.Uint64

type mobileFetchAttempt struct {
	MobileFetchDiagnostic
	started time.Time
	sent    atomic.Int64
}

func newMobileFetchAttempt(ctx context.Context, stage, source, method, path string, size int64) *mobileFetchAttempt {
	a := &mobileFetchAttempt{started: time.Now()}
	a.Stage, a.Source, a.Method, a.Endpoint = stage, source, mobileFetchMethod(method), mobileFetchEndpoint(path)
	a.RequestBytes = size
	if parent, _ := ctx.Value(mobileFetchTraceKey{}).(*mobileFetchAttempt); stage == "provider_transport" && parent != nil {
		a.TraceID, a.Attempt = parent.TraceID, parent.Attempt
	} else {
		a.TraceID, a.Attempt = mobileFetchNextID.Add(1), 1
	}
	return a
}

func (a *mobileFetchAttempt) report(outcome, point string, err error) {
	e := a.MobileFetchDiagnostic
	e.Outcome, e.FailurePoint = outcome, point
	if err != nil {
		if errors.Is(err, context.Canceled) {
			e.Outcome, e.FailurePoint = "cancelled", "cancelled"
		} else if errors.Is(err, context.DeadlineExceeded) {
			e.Outcome, e.FailurePoint = "timeout", "timeout"
		}
	}
	e.DurationUS = time.Since(a.started).Microseconds()
	e.DurationMS = e.DurationUS / 1000
	e.SentBytes = -1
	if e.Source == "upstream_transport" {
		e.SentBytes = a.sent.Load()
	}
	reportMobileFetchDiagnostic(e)
}

func (a *mobileFetchAttempt) fail(err error) {
	outcome := "request_failure"
	switch a.FailurePoint {
	case "loader_init", "loader_call", "loader_response", "loader_missing", "loader_exception", "bridge", "response_decode":
		outcome = "loader_failure"
	case "dns":
		outcome = "dns_failure"
	case "tls":
		outcome = "tls_failure"
	case "transport", "connect", "request_write", "response_headers":
		outcome = "network_failure"
	case "response_read":
		outcome = "response_failure"
	case "invalid_response":
		outcome = "invalid_response"
	case "limit":
		if a.Status != 0 {
			outcome = "response_failure"
		}
	}
	a.report(outcome, a.FailurePoint, err)
}

func (a *mobileFetchAttempt) complete(readErr error) {
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		a.report("response_failure", "response_read", mobileNetworkFailure(readErr))
	} else if a.Status < 200 || a.Status >= 300 {
		a.report("http_status", "response_headers", nil)
	} else {
		a.report("completed", "", nil)
	}
}

type mobileCountedRequestBody struct {
	io.ReadCloser
	sent *atomic.Int64
}

func (b mobileCountedRequestBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.sent.Add(int64(n))
	return n, err
}

func (a *mobileFetchAttempt) send(req *http.Request) (*http.Response, error) {
	return a.sendWithRedirectPolicy(req, false, mobileProviderClient)
}

func (a *mobileFetchAttempt) sendWithRedirectPolicy(req *http.Request, manual bool, client *http.Client) (*http.Response, error) {
	if req.Body != nil && req.Body != http.NoBody {
		req.Body = mobileCountedRequestBody{req.Body, &a.sent}
		if getBody := req.GetBody; getBody != nil {
			req.GetBody = func() (io.ReadCloser, error) {
				body, err := getBody()
				if err != nil {
					return nil, err
				}
				return mobileCountedRequestBody{body, &a.sent}, nil
			}
		}
	}
	var connected, written atomic.Bool
	ctx := httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
		GotConn:      func(httptrace.GotConnInfo) { connected.Store(true); written.Store(false) },
		WroteRequest: func(info httptrace.WroteRequestInfo) { written.Store(info.Err == nil) },
	})
	if manual {
		client = &http.Client{Transport: client.Transport, Timeout: client.Timeout, Jar: client.Jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	res, err := client.Do(req.WithContext(ctx))
	if err != nil {
		var dns *net.DNSError
		var op *net.OpError
		var cert *tls.CertificateVerificationError
		var authority x509.UnknownAuthorityError
		var hostname x509.HostnameError
		var invalid x509.CertificateInvalidError
		var record tls.RecordHeaderError
		switch {
		case errors.As(err, &dns):
			a.FailurePoint = "dns"
		case errors.As(err, &cert), errors.As(err, &authority), errors.As(err, &hostname), errors.As(err, &invalid), errors.As(err, &record):
			a.FailurePoint = "tls"
		case errors.As(err, &op) && op.Op == "dial":
			a.FailurePoint = "connect"
		case written.Load():
			a.FailurePoint = "response_headers"
		case connected.Load():
			a.FailurePoint = "request_write"
		default:
			a.FailurePoint = "transport"
		}
		return nil, mobileNetworkFailure(err)
	}
	return res, nil
}

type mobileDiagnosticBody struct {
	io.ReadCloser
	attempt  *mobileFetchAttempt
	observed atomic.Int64
	once     sync.Once
}

func (b *mobileDiagnosticBody) Read(buffer []byte) (int, error) {
	n, err := b.ReadCloser.Read(buffer)
	b.observed.Add(int64(n))
	if err != nil {
		b.finish(err)
	}
	return n, err
}

func (b *mobileDiagnosticBody) Close() error {
	err := b.ReadCloser.Close()
	b.finish(err)
	return err
}

func (b *mobileDiagnosticBody) finish(err error) {
	b.once.Do(func() {
		b.attempt.ResponseBytes = b.observed.Load()
		b.attempt.complete(err)
	})
}

func (a *mobileFetchAttempt) observe(res *http.Response, probe bool) bool {
	a.Status = res.StatusCode
	if res.Body == nil {
		if probe {
			a.report("empty_response", "empty_response", nil)
		} else {
			a.complete(nil)
		}
		return probe
	}
	body := &mobileDiagnosticBody{ReadCloser: res.Body, attempt: a}
	if !probe {
		res.Body = body
		return false
	}
	first := make([]byte, 1)
	n, err := res.Body.Read(first)
	for n == 0 && err == nil {
		n, err = res.Body.Read(first)
	}
	if n == 0 && err == io.EOF {
		_ = res.Body.Close()
		res.Body = http.NoBody
		a.report("empty_response", "empty_response", nil)
		return true
	}
	body.observed.Store(int64(n))
	if err != nil {
		body.finish(err)
	}
	res.Body = &mobileReplayBody{body: body, prefix: first[:n], pending: err}
	return false
}
