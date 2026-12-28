package plugin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestIOSNPMRegistryAt(t *testing.T) {
	base := t.TempDir()
	fd, err := unix.Open(base, iosCatalogDirectoryFlags, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	path := filepath.Join(base, "npm-packages.json")
	ctx := context.Background()
	var reader iosRegistryReader
	if value, err := reader.readAt(ctx, base, fd); err != nil || value.Packages != nil {
		t.Fatal("missing registry")
	}
	for _, name := range []string{"a", "b", "c"} {
		body := `{"packages":{"pkg":"` + name + `"}}`
		if name == "c" {
			body += strings.Repeat(" ", 70000)
		}
		if err := os.WriteFile(path+".new", []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".new", path); err != nil {
			t.Fatal(err)
		}
		value, err := reader.readAt(ctx, base, fd)
		if err != nil || value.Packages["pkg"] != name {
			t.Fatalf("registry refresh: %v", err)
		}
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := reader.readAt(stopped, base, fd); !errors.Is(err, context.Canceled) {
		t.Fatal("cancel ignored")
	}
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".saved", path); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.readAt(ctx, base, fd); err == nil {
		t.Fatal("followed symlink")
	}
}
