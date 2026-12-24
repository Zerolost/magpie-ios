# Gateway response parser diagnostics

## Goal
Record a privacy-safe structured diagnostic when provider.NotAnAPIReply classifies a 2xx model response as empty, HTML, invalid JSON, or compressed/opaque, while preserving the existing response transformation and keeping package dependencies acyclic.

## Boundaries
- provider owns the parser hook; gateway continues delegating to provider.NotAnAPIReply.
- CoreBridge/main registers the provider hook with the GUI recorder; provider and plugin do not import gui.
- Native accepts and displays the new parser stage/source/outcome enum values.
- No URL, body, headers, token, or raw error text is recorded.

## Checks
- focused provider/gateway parser classification tests (baseline, then after edit)
- gofmt and diff-check
- Swift frontend parse for changed Native files
- inspect package imports for no gui -> plugin dependency
