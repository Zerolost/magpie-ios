package plugin

import "golang.org/x/sys/unix"

func init() {
	iosCatalogNoFollowAny = unix.O_NOFOLLOW_ANY
}
