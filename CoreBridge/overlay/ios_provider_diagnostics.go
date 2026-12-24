package provider

import (
	"net/http"
	"sync"
)

const (
	iOSProviderParserStage = "provider_parser"
	iOSNotAPIReplySource   = "gateway_not_api_reply"
	iOSParserEmptyOutcome  = "empty_response"
	iOSParserHTMLOutcome   = "html_response"
	iOSParserJSONOutcome   = "invalid_json"
	iOSParserStreamOutcome = "compressed_stream"
)

var iosNotAPIReplyDiagnosticHook struct {
	sync.RWMutex
	fn func(string, string, string, int)
}

func SetIOSNotAPIReplyDiagnosticHook(fn func(string, string, string, int)) {
	iosNotAPIReplyDiagnosticHook.Lock()
	iosNotAPIReplyDiagnosticHook.fn = fn
	iosNotAPIReplyDiagnosticHook.Unlock()
}

func iosRecordNotAPIReplyDiagnostic(res *http.Response, outcome string) {
	iosNotAPIReplyDiagnosticHook.RLock()
	fn := iosNotAPIReplyDiagnosticHook.fn
	iosNotAPIReplyDiagnosticHook.RUnlock()
	if fn == nil {
		return
	}
	status := 0
	if res != nil {
		status = res.StatusCode
	}
	fn(iOSProviderParserStage, iOSNotAPIReplySource, outcome, status)
}
