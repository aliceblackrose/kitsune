package command

import (
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
)

// Kernel owns the module registry and publishes immutable command snapshots.
// Construct it with New; it must not be copied after first use.
type Kernel struct {
	mu       sync.Mutex
	modules  map[string]Module
	active   atomic.Pointer[snapshot]
	watchers map[chan struct{}]struct{}
}

// New constructs an empty command kernel.
func New() *Kernel {
	k := &Kernel{
		modules:  make(map[string]Module),
		watchers: make(map[chan struct{}]struct{}),
	}
	k.active.Store(newSnapshot())
	return k
}

// Install adds a module atomically. Failed compilation leaves the active snapshot intact.
func (k *Kernel) Install(m Module) error {
	k.mu.Lock()
	defer k.mu.Unlock()

	if _, exists := k.modules[m.ID]; exists {
		return fmt.Errorf("module %q already installed", m.ID)
	}

	next := maps.Clone(k.modules)
	next[m.ID] = cloneModule(m)
	return k.publish(next)
}

// Replace updates an installed module without disturbing in-flight invocations.
func (k *Kernel) Replace(m Module) error {
	k.mu.Lock()
	defer k.mu.Unlock()

	if _, exists := k.modules[m.ID]; !exists {
		return fmt.Errorf("module %q not installed", m.ID)
	}

	next := maps.Clone(k.modules)
	next[m.ID] = cloneModule(m)
	return k.publish(next)
}

// Uninstall removes a module unless an installed dependent still requires it.
func (k *Kernel) Uninstall(id string) error {
	k.mu.Lock()
	defer k.mu.Unlock()

	if _, exists := k.modules[id]; !exists {
		return fmt.Errorf("module %q not installed", id)
	}

	next := maps.Clone(k.modules)
	delete(next, id)
	return k.publish(next)
}

func (k *Kernel) publish(next map[string]Module) error {
	s, err := compile(next)
	if err != nil {
		return err
	}

	k.modules = next
	k.active.Store(s)
	k.notifyChanges()
	return nil
}

// Definitions returns an independent copy of the current command metadata.
func (k *Kernel) Definitions() []Definition {
	s := k.active.Load()
	defs := make([]Definition, len(s.definitions))
	for i, d := range s.definitions {
		defs[i] = cloneDefinition(d)
	}
	return defs
}

func cloneDefinition(d Definition) Definition {
	d.Arguments = slices.Clone(d.Arguments)
	d.Aliases = slices.Clone(d.Aliases)
	d.Middleware = slices.Clone(d.Middleware)
	return d
}

func cloneModule(m Module) Module {
	m.Dependencies = slices.Clone(m.Dependencies)
	m.Middleware = slices.Clone(m.Middleware)
	m.Commands = slices.Clone(m.Commands)
	for i := range m.Commands {
		m.Commands[i] = cloneDefinition(m.Commands[i])
	}
	return m
}
