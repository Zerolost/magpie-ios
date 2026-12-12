package main

import "C"

import (
  "encoding/json"
  "errors"
  "log"
  "net"
  "os"
  "path/filepath"
  "sync"
  "time"

  "github.com/yetone/magpie/internal/appdir"
  "github.com/yetone/magpie/internal/gui"
  "github.com/yetone/magpie/internal/plugin"
  "github.com/yetone/magpie/internal/settings"
  _ "github.com/yetone/magpie/plugins/all"
)

var runtimeLock sync.Mutex
var runtimeWeb *gui.Web
var runtimeRoot string
var runtimeError string
var runtimeStarted bool
var runtimeLog *safeLog

type startReply struct {
  URL string `json:"url,omitempty"`
  Error string `json:"error,omitempty"`
}

func reply(address string, message string) *C.char {
  var data []byte
  var err error
  data, err = json.Marshal(startReply{URL: address, Error: message})
  if err != nil {
    return C.CString(`{"error":"Magpie core could not encode its status"}`)
  }
  return C.CString(string(data))
}

func configure(root string) error {
  if !filepath.IsAbs(root) || root == "/" {
    return errors.New("invalid data directory")
  }
  var home string = filepath.Join(root, "home")
  var env map[string]string = map[string]string{
    "HOME": home,
    "XDG_CONFIG_HOME": filepath.Join(root, "config"),
    "XDG_CACHE_HOME": filepath.Join(root, "cache"),
    "XDG_DATA_HOME": filepath.Join(root, "data"),
    "XDG_STATE_HOME": filepath.Join(root, "state"),
    "TMPDIR": filepath.Join(root, "tmp"),
    "DO_NOT_TRACK": "1",
  }
  var name string
  var value string
  for name, value = range env {
    if filepath.IsAbs(value) {
      if err := os.MkdirAll(value, 0700); err != nil {
        return errors.New("cannot prepare data directory")
      }
    }
    if err := os.Setenv(name, value); err != nil {
      return errors.New("cannot configure data directory")
    }
  }
  var unset string
  for _, unset = range []string{"MAGPIE_WEB_KEY", "MAGPIE_WEB_RUNKEY", "MAGPIE_WEB_SIGN_IN", "MAGPIE_PUBLIC_URL", "MAGPIE_TLS_CERT", "MAGPIE_TLS_KEY", "MAGPIE_EXECUTABLE", "MAGPIE_HANDOVER"} {
    _ = os.Unsetenv(unset)
  }
  var logDirectory string = filepath.Join(root, "logs")
  if err := os.MkdirAll(logDirectory, 0700); err != nil {
    return errors.New("cannot prepare core diagnostics")
  }
  var file *os.File
  var logError error
  file, logError = os.OpenFile(filepath.Join(logDirectory, "core.log"), os.O_CREATE | os.O_WRONLY | os.O_TRUNC, 0600)
  if logError != nil {
    return errors.New("cannot open core diagnostics")
  }
  runtimeLog = &safeLog{file: file}
  log.SetOutput(runtimeLog)
  log.Println("core: isolated data directory ready")
  appdir.UseExecutable("")
  var current settings.Settings = settings.Load()
  current.NoAutoUpdate = true
  current.NoAutoDownload = true
  current.AutoRestart = false
  current.LAN = false
  if err := settings.Save(current); err != nil {
    return errors.New("cannot save mobile settings")
  }
  var listener net.Listener
  var err error
  listener, err = net.Listen("tcp", "127.0.0.1:0")
  if err != nil {
    return errors.New("cannot reserve local gateway")
  }
  var address string = listener.Addr().String()
  _ = listener.Close()
  if err = os.Setenv("MAGPIE_ADDR", address); err != nil {
    return errors.New("cannot configure local gateway")
  }
  return nil
}

//export MagpieStart
func MagpieStart(rootPath *C.char) (result *C.char) {
  runtimeLock.Lock()
  defer runtimeLock.Unlock()
  defer func() {
    if recover() != nil {
      runtimeError = "Magpie core could not start"
      result = reply("", runtimeError)
    }
  }()
  runtimeError = ""
  if rootPath == nil {
    runtimeError = "A data directory is required"
    return reply("", runtimeError)
  }
  var root string = filepath.Clean(C.GoString(rootPath))
  if runtimeWeb != nil {
    if root != runtimeRoot {
      runtimeError = "Magpie core is already using another directory"
      return reply("", runtimeError)
    }
    return reply(runtimeWeb.Link, "")
  }
  if runtimeStarted {
    runtimeError = "Restart the app before starting Magpie core again"
    return reply("", runtimeError)
  }
  log.Printf("core: starting pinned web and gateway")
  if err := configure(root); err != nil {
    runtimeError = err.Error()
    return reply("", runtimeError)
  }
  runtimeStarted = true
  if err := initializeCore(); err != nil {
    runtimeError = err.Error()
    return reply("", runtimeError)
  }
  var web *gui.Web
  var err error
  web, err = gui.StartWeb("127.0.0.1:0", "ios-47b14ccb35d2")
  if err != nil {
    log.Printf("core: web startup failed (%T)", err)
    runtimeError = "Magpie local web server could not start; see logs/core.log"
    return reply("", runtimeError)
  }
  var deadline time.Time = time.Now().Add(10 * time.Second)
  for !web.ServesGateway() && time.Now().Before(deadline) {
    time.Sleep(25 * time.Millisecond)
  }
  if !web.ServesGateway() {
    web.Close()
    runtimeError = "Magpie local gateway could not start"
    return reply("", runtimeError)
  }
  runtimeWeb = web
  runtimeRoot = root
  return reply(web.Link, "")
}

//export MagpieStop
func MagpieStop() {
  runtimeLock.Lock()
  defer runtimeLock.Unlock()
  defer func() {
    if recover() != nil {
      runtimeError = "Magpie core could not stop cleanly"
    }
  }()
  if runtimeWeb != nil {
    runtimeWeb.Close()
    runtimeWeb = nil
    plugin.EndHosts()
  }
}

//export MagpieLastError
func MagpieLastError() *C.char {
  runtimeLock.Lock()
  defer runtimeLock.Unlock()
  return C.CString(runtimeError)
}

func main() {}

//export MagpieImportURL
func MagpieImportURL(link *C.char) (result *C.char) {
  runtimeLock.Lock()
  defer runtimeLock.Unlock()
  defer func() {
    if recover() != nil {
      result = reply("", "Magpie import could not be prepared")
    }
  }()
  if runtimeWeb == nil {
    return reply("", "Start Magpie core before importing a link")
  }
  if link == nil {
    return reply("", "A Magpie import link is required")
  }
  var path string
  var err error
  path, err = gui.IOSImportView(C.GoString(link))
  if err != nil {
    return reply("", "This import link could not be opened; check its format or try again")
  }
  return reply(path, "")
}
