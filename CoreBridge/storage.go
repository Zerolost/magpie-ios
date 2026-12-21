package main

import "C"

import (
	"encoding/json"
	"path/filepath"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/settings"
)

func iosStorageReply(kind, id string) (result *C.char) {
	defer func() {
		if recover() != nil {
			result = C.CString(`{"version":1,"cache":{"bytes":0,"files":0},"plugins":[],"error":"本机存储暂不可用。"}`)
		}
	}()
	runtimeLock.Lock()
	live := runtimeWeb != nil && runtimeRoot != "" && settings.Dir() == filepath.Join(runtimeRoot, "config", "magpie") && appdir.Cache() == filepath.Join(runtimeRoot, "cache", "magpie")
	runtimeLock.Unlock()
	if !live {
		return C.CString(`{"version":1,"cache":{"bytes":0,"files":0},"plugins":[],"error":"请先启动本机核心。"}`)
	}
	report := plugin.IOSStorage(kind, id)
	data, err := json.Marshal(report)
	if err != nil {
		return nil
	}
	return C.CString(string(data))
}

//export MagpieStorageUsage
func MagpieStorageUsage() *C.char { return iosStorageReply("", "") }

//export MagpieClearStorage
func MagpieClearStorage(kind, id *C.char) *C.char {
	category, err := boundedIOSCString(kind, 8, "类别")
	value, idErr := boundedIOSCString(id, 64, "标识")
	if err != nil || idErr != nil || category == "" {
		return iosStorageReply("invalid", "")
	}
	return iosStorageReply(category, value)
}
