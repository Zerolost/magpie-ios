package plugin

import (
	"context"
	"sync"
	"time"
)

type iosRuntimeLoad struct {
	done   chan struct{}
	cancel context.CancelFunc
}

type iosRuntimePool struct {
	mu        sync.Mutex
	bySpec    map[string]*mobileProviderRuntime
	loading   map[string]*iosRuntimeLoad
	admission chan struct{}
}

func newIOSRuntimePool() *iosRuntimePool {
	return &iosRuntimePool{bySpec: make(map[string]*mobileProviderRuntime), loading: make(map[string]*iosRuntimeLoad), admission: make(chan struct{}, 1)}
}

func (p *iosRuntimePool) get(ctx context.Context, e Entry, entry string, load func(context.Context, Entry, string) (*mobileProviderRuntime, error)) (*mobileProviderRuntime, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p.mu.Lock()
		if current := p.bySpec[e.Spec]; current != nil && current.entry == entry {
			current.lastUsed = time.Now()
			p.mu.Unlock()
			return current, nil
		}
		if active := p.loading[e.Spec]; active != nil {
			p.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-active.done:
				if active.cancel == nil {
					return nil, context.Canceled
				}
				continue
			}
		}
		mobileClosePageCallbacks(p.bySpec[e.Spec])
		delete(p.bySpec, e.Spec)
		scoped, cancel := context.WithCancel(ctx)
		ticket := &iosRuntimeLoad{done: make(chan struct{}), cancel: cancel}
		p.loading[e.Spec] = ticket
		p.mu.Unlock()
		defer cancel()
		defer func() {
			p.mu.Lock()
			delete(p.loading, e.Spec)
			close(ticket.done)
			p.mu.Unlock()
		}()
		var runtime *mobileProviderRuntime
		var err error
		select {
		case p.admission <- struct{}{}:
			defer func() { <-p.admission }()
			if scoped.Err() == nil {
				runtime, err = load(scoped, e, entry)
			}
		case <-scoped.Done():
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if scoped.Err() != nil {
			return nil, scoped.Err()
		}
		if err != nil {
			return nil, err
		}
		if len(p.bySpec) >= 8 {
			var spec string
			var oldest time.Time
			for key, current := range p.bySpec {
				if oldest.IsZero() || current.lastUsed.Before(oldest) {
					spec, oldest = key, current.lastUsed
				}
			}
			mobileClosePageCallbacks(p.bySpec[spec])
			delete(p.bySpec, spec)
		}
		runtime.lastUsed = time.Now()
		p.bySpec[e.Spec] = runtime
		return runtime, nil
	}
}

func (p *iosRuntimePool) invalidate(name string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for spec := range p.bySpec {
		if spec == name || Name(spec) == name {
			mobileClosePageCallbacks(p.bySpec[spec])
			delete(p.bySpec, spec)
		}
	}
	for spec, active := range p.loading {
		if active.cancel != nil && (spec == name || Name(spec) == name) {
			active.cancel()
			active.cancel = nil
		}
	}
}
