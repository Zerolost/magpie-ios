package plugin

import (
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

var iosRuntimeOSRelease = sync.OnceValue(func() string {
	var info unix.Utsname
	if unix.Uname(&info) != nil {
		return ""
	}
	value := string(info.Release[:])
	end := strings.IndexFunc(value, func(r rune) bool { return r != '.' && (r < '0' || r > '9') })
	if end >= 0 {
		value = value[:end]
	}
	return strings.Trim(value, ".")
})
