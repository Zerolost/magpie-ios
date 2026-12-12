package main

import (
  "os"
  "regexp"
  "strings"
  "sync"

  "github.com/yetone/magpie/internal/redact"
)

type safeLog struct {
  mu sync.Mutex
  file *os.File
}

var sensitiveLog *regexp.Regexp = regexp.MustCompile(`(?i)(https?://[^\s]+|\b(?:bearer|basic)\s+[^\s]+|[A-Za-z0-9_+/=-]{20,})`)
var namedSecretLog *regexp.Regexp = regexp.MustCompile(`(?i)(\b(?:key|token|password|passphrase|secret|authorization|cookie)\b\s*[:=]\s*)[^\s,;]+`)

func (writer *safeLog) Write(data []byte) (int, error) {
  writer.mu.Lock()
  defer writer.mu.Unlock()
  if writer.file == nil {
    return len(data), nil
  }
  var text string = redact.Scrub(string(data))
  text = sensitiveLog.ReplaceAllString(text, "[redacted]")
  text = namedSecretLog.ReplaceAllString(text, "${1}[redacted]")
  if strings.ContainsAny(text, "\x00") {
    text = "core: binary log record omitted\n"
  }
  var err error
  _, err = writer.file.WriteString(text)
  return len(data), err
}

func (writer *safeLog) Close() {
  writer.mu.Lock()
  defer writer.mu.Unlock()
  if writer.file != nil {
    _ = writer.file.Close()
    writer.file = nil
  }
}
