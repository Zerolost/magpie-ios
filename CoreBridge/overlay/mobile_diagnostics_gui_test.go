package gui

import "testing"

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
	for range 350 {
		span := iosBeginDiagnostic("model_directory")
		span.finish("completed", 200)
	}
	events := IOSDrainRuntimeDiagnostics()
	if len(events) != 300 {
		t.Fatalf("retained %d events, want 300", len(events))
	}
	if events[0].Status != 200 || events[299].Stage != "model_directory" {
		t.Fatalf("unexpected retained event values: first=%+v last=%+v", events[0], events[299])
	}
	if remaining := IOSDrainRuntimeDiagnostics(); len(remaining) != 0 {
		t.Fatalf("drain retained %d events", len(remaining))
	}
}
