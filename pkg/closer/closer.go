package closer

import (
	"context"
	"fmt"
	"sync"
)

type closeFn func(ctx context.Context) error

type entry struct {
	name string
	fn   closeFn
}

// Closer runs registered shutdown functions in LIFO order.
// Use New for an isolated instance (tests); the package-level AddNamed/CloseAll
// operate on a shared global for application lifecycle use.
type Closer struct {
	mu      sync.Mutex
	entries []entry
}

// New returns a fresh Closer. Useful in tests to avoid global state.
func New() *Closer {
	return &Closer{}
}

func (c *Closer) AddNamed(name string, fn closeFn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = append(c.entries, entry{name: name, fn: fn})
}

func (c *Closer) CloseAll(ctx context.Context) error {
	c.mu.Lock()
	snapshot := make([]entry, len(c.entries))
	copy(snapshot, c.entries)
	c.mu.Unlock()

	var errs []error
	for i := len(snapshot) - 1; i >= 0; i-- {
		e := snapshot[i]
		if err := e.fn(ctx); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", e.name, err))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("shutdown errors: %v", errs)
	}
	return nil
}

var global = New()

// AddNamed registers a named shutdown function on the global Closer.
func AddNamed(name string, fn closeFn) {
	global.AddNamed(name, fn)
}

// CloseAll runs all global shutdown functions in LIFO order.
func CloseAll(ctx context.Context) error {
	return global.CloseAll(ctx)
}
