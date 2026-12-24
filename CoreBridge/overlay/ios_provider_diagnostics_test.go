package provider

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestIOSNotAPIReplyDiagnosticsClassifyResponseBoundaries(t *testing.T) {
	var events []struct {
		stage, source, outcome string
		status                 int
	}
	SetIOSNotAnAPIReplyDiagnosticHook(func(stage, source, outcome string, status int) {
		events = append(events, struct {
			stage, source, outcome string
			status                 int
		}{stage, source, outcome, status})
	})
	t.Cleanup(func() { SetIOSNotAnAPIReplyDiagnosticHook(nil) })
	cases := []struct {
		name, contentType, encoding, body, want string
		status                                  int
		nilBody                                 bool
	}{
		{name: "empty", contentType: "application/json", body: "", want: iOSParserEmptyOutcome, status: 200},
		{name: "nil body", contentType: "application/json", nilBody: true, want: iOSParserEmptyOutcome, status: 200},
		{name: "html content type", contentType: "text/html; charset=utf-8", body: "<html><title>blocked</title></html>", want: iOSParserHTMLOutcome, status: 200},
		{name: "html body", contentType: "application/json", body: "<!doctype html><html><body>blocked</body></html>", want: iOSParserHTMLOutcome, status: 200},
		{name: "invalid json", contentType: "application/json", body: "upstream connect error", want: iOSParserJSONOutcome, status: 200},
		{name: "compressed", contentType: "application/json", encoding: "gzip", body: "\x1f\x8b\x08", want: iOSParserStreamOutcome, status: 200},
		{name: "valid json", contentType: "application/json", body: `{"ok":true}`, status: 200},
		{name: "sse", contentType: "text/event-stream", body: "data: {}\n\n", status: 200},
		{name: "no content", contentType: "application/json", status: http.StatusNoContent},
		{name: "non success", contentType: "text/html", body: "<html></html>", status: http.StatusNotFound},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			res := &http.Response{StatusCode: testCase.status, Status: http.StatusText(testCase.status), Header: http.Header{}}
			res.Header.Set("Content-Type", testCase.contentType)
			if testCase.encoding != "" {
				res.Header.Set("Content-Encoding", testCase.encoding)
			}
			if !testCase.nilBody {
				res.Body = io.NopCloser(strings.NewReader(testCase.body))
			}
			got := NotAnAPIReply(res, "")
			if testCase.want == "" {
				return
			}
			if got.StatusCode == 0 {
				t.Fatal("NotAnAPIReply returned an invalid response")
			}
		})
	}
	if len(events) != 6 {
		t.Fatalf("recorded %d parser events, want 6: %+v", len(events), events)
	}
	want := []string{
		iOSParserEmptyOutcome,
		iOSParserEmptyOutcome,
		iOSParserHTMLOutcome,
		iOSParserHTMLOutcome,
		iOSParserJSONOutcome,
		iOSParserStreamOutcome,
	}
	for index, event := range events {
		if event.stage != iOSProviderParserStage || event.source != iOSNotAPIReplySource || event.outcome != want[index] || event.status != 200 {
			t.Fatalf("unexpected event %d: %+v", index, event)
		}
	}
}
