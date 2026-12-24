package plugin

import (
	"slices"
	"strings"
)

var iosWorkerNodeModules = [...]string{
	"crypto", "http", "fs", "fs/promises", "os", "path", "path/posix", "path/win32", "url", "buffer", "zlib", "console", "constants", "diagnostics_channel", "perf_hooks",
	"module", "net", "util", "util/types", "events", "querystring", "assert", "assert/strict", "process", "timers", "timers/promises", "string_decoder", "stream", "stream/promises", "stream/web", "stream/consumers", "punycode", "sys",
}

func iosWorkerBuiltin(name string) bool {
	return name == "bun" || slices.Contains(iosWorkerNodeModules[:], strings.TrimPrefix(name, "node:"))
}
