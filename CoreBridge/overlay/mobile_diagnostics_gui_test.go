package gui

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestIOSRuntimeDiagnosticsGenerationAndCapacity(t *testing.T) {
	IOSSetRuntimeDiagnostics(true)
	stale := iosBeginDiagnostic("model_directory")
	IOSSetRuntimeDiagnostics(false)
	IOSSetRuntimeDiagnostics(true)
	defer IOSSetRuntimeDiagnostics(false)
	stale.finish("completed", 200)
	if events := IOSDrainRuntimeDiagnostics(); len(events) != 0 {
		t.Fatalf("late event survived diagnostics restart: %v", events)
	}
	for index := range 3050 {
		span := iosBeginDiagnostic("model_directory")
		span.finish("completed", 100+index%500)
	}
	events := IOSDrainRuntimeDiagnostics()
	if len(events) != 3000 {
		t.Fatalf("retained %d events, want 3000", len(events))
	}
	for index, event := range events {
		if event.Status != 100+(50+index)%500 {
			t.Fatalf("event %d out of ring overwrite order: status=%d want=%d", index, event.Status, 100+(50+index)%500)
		}
	}
	if remaining := IOSDrainRuntimeDiagnostics(); len(remaining) != 0 {
		t.Fatalf("drain retained %d events", len(remaining))
	}
}

func TestMagpiePrivacyDiagnosticClearRejectsOldSpan(t *testing.T) {
	IOSSetRuntimeDiagnostics(true)
	defer IOSSetRuntimeDiagnostics(false)
	beforeClear := iosBeginDiagnostic("model_directory")
	beforeClear.finish("completed", 201)
	stale := iosBeginDiagnostic("reference_download")
	IOSClearRuntimeDiagnostics()
	stale.finish("completed", 202)
	if events := IOSDrainRuntimeDiagnostics(); len(events) != 0 {
		t.Fatalf("cleared or stale events survived clear: %v", events)
	}
	current := iosBeginDiagnostic("reference_download")
	current.finish("completed", 203)
	events := IOSDrainRuntimeDiagnostics()
	if len(events) != 1 || events[0].Stage != "reference_download" || events[0].Status != 203 {
		t.Fatalf("unexpected events after clear: %v", events)
	}
	if remaining := IOSDrainRuntimeDiagnostics(); len(remaining) != 0 {
		t.Fatalf("drain retained %d events", len(remaining))
	}
}

func TestMagpiePrivacyDiagnosticRejectsUnknownValuesAndZerosInvalidStatuses(t *testing.T) {
	IOSSetRuntimeDiagnostics(true)
	defer IOSSetRuntimeDiagnostics(false)
	unknownStage := iosBeginDiagnostic("FICTIONAL_NATIVE_PRIVACY_UNKNOWN_STAGE")
	unknownStage.finish("completed", 201)
	unknownOutcome := iosBeginDiagnostic("model_directory")
	unknownOutcome.finish("FICTIONAL_NATIVE_PRIVACY_UNKNOWN_OUTCOME", 202)
	invalidStatuses := []int{-1, 99, 600}
	for _, status := range invalidStatuses {
		span := iosBeginDiagnostic("reference_storage")
		span.finish("completed", status)
	}
	events := IOSDrainRuntimeDiagnostics()
	if len(events) != len(invalidStatuses) {
		t.Fatalf("retained %d events for invalid enums and statuses, want %d", len(events), len(invalidStatuses))
	}
	for index, event := range events {
		if event.Stage != "reference_storage" || event.Outcome != "completed" || event.Status != 0 {
			t.Fatalf("event %d escaped the diagnostic whitelist: %+v", index, event)
		}
	}
	if remaining := IOSDrainRuntimeDiagnostics(); len(remaining) != 0 {
		t.Fatalf("drain retained %d events", len(remaining))
	}
}

func TestIOSRuntimeDiagnosticsProviderFetchBytesAreSafe(t *testing.T) {
	IOSSetRuntimeDiagnostics(true)
	defer IOSSetRuntimeDiagnostics(false)
	IOSRecordRuntimeDiagnostic("provider_fetch", "plugin_loader", "empty_response", 200, 1, 42, 0, 7)
	IOSRecordRuntimeDiagnostic("provider_fetch", "plugin_loader", "completed", 200, 2, 42, 128, 13)
	IOSRecordRuntimeDiagnostic("provider_fetch", "", "FICTIONAL_NATIVE_PRIVACY_UNKNOWN_OUTCOME", 0, 0, 99, 0, 0)
	events := IOSDrainRuntimeDiagnostics()
	if len(events) != 2 || events[0].RequestBytes == nil || events[0].ResponseBytes == nil || *events[0].ResponseBytes != 0 || events[1].Attempt == nil || *events[1].Attempt != 2 || *events[1].ResponseBytes != 128 {
		t.Fatalf("unexpected provider diagnostics: %+v", events)
	}
	data, err := json.Marshal(events)
	if err != nil || strings.Contains(string(data), "url") || strings.Contains(string(data), "body") || strings.Contains(string(data), "token") {
		t.Fatalf("provider diagnostics escaped privacy boundary: %s", data)
	}
}

func TestIOSRuntimeDiagnosticsNotAPIReplyClassificationsAreSafe(t *testing.T) {
	IOSSetRuntimeDiagnostics(true)
	defer IOSSetRuntimeDiagnostics(false)
	for _, outcome := range []string{"empty_response", "html_response", "invalid_json", "compressed_stream"} {
		IOSRecordNotAPIReplyDiagnostic("provider_parser", "gateway_not_api_reply", outcome, 200)
	}
	IOSRecordNotAPIReplyDiagnostic("provider_parser", "gateway_not_api_reply", "FICTIONAL_NATIVE_PRIVACY_UNKNOWN_OUTCOME", 200)
	IOSRecordNotAPIReplyDiagnostic("provider_fetch", "gateway_not_api_reply", "html_response", 200)
	events := IOSDrainRuntimeDiagnostics()
	if len(events) != 4 {
		t.Fatalf("retained %d parser diagnostics, want 4: %+v", len(events), events)
	}
	for index, event := range events {
		if event.Stage != "provider_parser" || event.Source != "gateway_not_api_reply" || event.Status != 200 || event.Outcome != []string{"empty_response", "html_response", "invalid_json", "compressed_stream"}[index] {
			t.Fatalf("unexpected parser diagnostic %d: %+v", index, event)
		}
		if event.Attempt != nil || event.RequestBytes != nil || event.ResponseBytes != nil {
			t.Fatalf("parser diagnostic leaked transport-only fields: %+v", event)
		}
	}
	data, err := json.Marshal(events)
	if err != nil || strings.Contains(string(data), "url") || strings.Contains(string(data), "body") || strings.Contains(string(data), "token") {
		t.Fatalf("parser diagnostics escaped privacy boundary: %s", data)
	}
}

func TestIOSRuntimeDiagnosticsTraceWhitelist(t *testing.T) {
	IOSSetRuntimeDiagnostics(true)
	defer IOSSetRuntimeDiagnostics(false)
	for _, point := range []string{"loader_call", "https://invalid.example", "authorization: FICTIONAL_NATIVE_PRIVACY_"} {
		IOSRecordRuntimeTrace("provider_fetch", "plugin_loader", "loader_failure", 0, 1, 113, 0, 0, 42, "POST", "chat_completions", point, 327, -1)
	}
	IOSRecordRuntimeTrace("provider_transport", "upstream_transport", "completed", 200, 1, 115, 20, 3, 42, "POST", "chat_completions", "", 3701, 115)
	events := IOSDrainRuntimeDiagnostics()
	if len(events) != 2 || events[0].SentBytes != nil || events[1].SentBytes == nil || *events[1].SentBytes != 115 || events[0].TraceID != events[1].TraceID {
		t.Fatalf("inconsistent trace: %+v", events)
	}
	raw, err := json.Marshal(events[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{`"trace_id":42`, `"duration_us":327`, `"response_bytes":0`, `"request_bytes":113`, `"failure_point":"loader_call"`} {
		if !strings.Contains(string(raw), token) {
			t.Fatal(token, string(raw))
		}
	}
}
