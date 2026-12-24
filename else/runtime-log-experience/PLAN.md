# Runtime log experience

## Scope and invariants
- Retain the existing diagnostics toggles, dashboard, floating panel, toolbar and animations; support iOS 16.
- Drain the Core queue every second only while diagnostics are enabled and the application is active; cancel polling on disable/background and drain immediately on return.
- Keep an in-memory 300-entry ring, enum-only structured messages and the existing export key whitelist. Closing diagnostics clears all logs; no disk persistence or raw request/error collection.
- Add a compact diagnostics entry and a full searchable/filterable viewer with newest-first order, pause-display snapshot, counts/overflow feedback, confirmed clear, event details/copy and on-demand full/filtered export.
- Keep pause-display separate from performance sampling and collection.

## Checks
1. Extend model regression tests for lifecycle/polling, classifications, ring overflow, filters and export snapshots; preserve all existing privacy assertions.
2. Typecheck all Native Swift files for arm64-apple-ios16.0 with installed SDK.
3. Run a Linux Swift model harness with only Combine/Core transport replaced by test doubles if native XCTest execution is unavailable.
4. Review the narrow diff, ensure unrelated dirty-tree changes are untouched. Native UI interaction/rendering remains unverified without a simulator/device test runner.

## Files owned
Native/NativeRuntimeLog.swift, Native/NativeRuntimeLogView.swift (new), Native/NativeDiagnosticsView.swift, Tests/Unit/NativeRuntimeLogTests.swift, Tests/UI/NativeDiagnosticsNavigationTests.swift; evidence in else/runtime-log-experience/.
