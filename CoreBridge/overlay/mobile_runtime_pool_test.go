package plugin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func iosRuntimeFixture(_ context.Context, e Entry, entry string) (*mobileProviderRuntime, error) {
	return &mobileProviderRuntime{spec: e.Spec, entry: entry}, nil
}

func TestIOSNPMCatalogHotRuntime(t *testing.T) {
	p := newIOSRuntimePool()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	hot := Entry{Spec: "hot"}
	cached, err := p.get(ctx, hot, "ready", iosRuntimeFixture)
	if err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	result := make(chan error, 1)
	go func() {
		_, err := p.get(ctx, Entry{Spec: "cold"}, "slow", func(ctx context.Context, e Entry, path string) (*mobileProviderRuntime, error) {
			close(started)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-release:
				return iosRuntimeFixture(ctx, e, path)
			}
		})
		result <- err
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	got, err := p.get(ctx, hot, "ready", iosRuntimeFixture)
	if err != nil || got != cached || ctx.Err() != nil {
		t.Fatal("hot runtime blocked")
	}
	p.invalidate("cold")
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("obsolete load published")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	fresh, err := p.get(ctx, Entry{Spec: "cold"}, "slow", iosRuntimeFixture)
	if err != nil || fresh == nil {
		t.Fatal("reload failed", err)
	}
}

func TestIOSNPMCatalogRuntimeReuse(t *testing.T) {
	p := newIOSRuntimePool()
	ctx := context.Background()
	var starts atomic.Int32
	load := func(ctx context.Context, e Entry, path string) (*mobileProviderRuntime, error) {
		starts.Add(1)
		return iosRuntimeFixture(ctx, e, path)
	}
	e := Entry{Spec: "one"}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := p.get(ctx, e, "bundle", load); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if starts.Load() != 1 {
		t.Fatal(starts.Load())
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, err := p.get(cancelled, e, "bundle", load); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		if _, err := p.get(ctx, Entry{Spec: fmt.Sprint(i)}, "bundle", load); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.bySpec) != 8 || p.bySpec[e.Spec] != nil || len(p.loading) != 0 {
		t.Fatal("runtime retention")
	}
	if next, err := p.get(ctx, Entry{Spec: "9"}, "changed", load); err != nil || next.entry != "changed" {
		t.Fatal("old entry")
	}
}

func TestIOSNPMCatalogRegistryRefresh(t *testing.T) {
	var registry iosRegistryReader
	path := filepath.Join(t.TempDir(), "packages.json")
	for _, value := range []string{"a", "a", "b"} {
		if err := os.WriteFile(path, []byte(`{"packages":{"pkg":"`+value+`"}}`), 0600); err != nil {
			t.Fatal(err)
		}
		m, err := registry.read(path)
		if err != nil || m.Packages["pkg"] != value {
			t.Fatal(m, err)
		}
	}
	if err := os.WriteFile(path, []byte(`{`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.read(path); err == nil {
		t.Fatal("corrupt registry accepted")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got, err := registry.read(path); err != nil || len(got.Packages) != 0 {
		t.Fatal(got, err)
	}
}

func TestIOSNPMCatalogRuntimeInterrupted(t *testing.T) {
	p := newIOSRuntimePool()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	e := Entry{Spec: "interrupted"}
	func() {
		defer func() {
			if recover() != "interrupted" {
				t.Fatal("expected loader interruption")
			}
		}()
		_, _ = p.get(ctx, e, "first", func(context.Context, Entry, string) (*mobileProviderRuntime, error) {
			panic("interrupted")
		})
	}()
	if len(p.loading) != 0 || len(p.admission) != 0 || len(p.bySpec) != 0 {
		t.Fatal("interrupted load held resources")
	}
	if _, err := p.get(ctx, e, "retry", iosRuntimeFixture); err != nil {
		t.Fatal(err)
	}
}
