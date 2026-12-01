package command

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
)

// Kernel owns the module registry and publishes immutable command snapshots.
// Construct it with New; it must not be copied after first use.
type Kernel struct {
	writeMu    sync.Mutex
	mu         sync.Mutex
	modules    map[string]Module
	active     atomic.Pointer[snapshot]
	watchers   map[chan struct{}]struct{}
	authorizer Authorizer
}

// New constructs an empty command kernel.
func New() *Kernel {
	return NewWithAuthorizer(nil)
}

// NewWithAuthorizer constructs a kernel with a fixed node authorization backend.
// A nil authorizer denies commands that require permission nodes.
func NewWithAuthorizer(authorizer Authorizer) *Kernel {
	k := &Kernel{
		modules:    make(map[string]Module),
		watchers:   make(map[chan struct{}]struct{}),
		authorizer: authorizer,
	}
	k.active.Store(newSnapshot())
	return k
}

// Install adds a module atomically using a background context.
func (k *Kernel) Install(m Module) error {
	return k.InstallContext(context.Background(), m)
}

// InstallContext installs a module after validation and its before hook.
func (k *Kernel) InstallContext(ctx context.Context, m Module) error {
	k.writeMu.Lock()
	defer k.writeMu.Unlock()

	if _, exists := k.modules[m.ID]; exists {
		return fmt.Errorf("module %q already installed", m.ID)
	}

	next := maps.Clone(k.modules)
	incoming := cloneModule(m)
	next[m.ID] = incoming
	return k.transition(ctx, next, Installing, m.ID, nil, &incoming)
}

// Replace updates an installed module without disturbing in-flight invocations.
func (k *Kernel) Replace(m Module) error {
	return k.ReplaceContext(context.Background(), m)
}

// ReplaceContext validates and replaces a module, invoking both versions' hooks.
func (k *Kernel) ReplaceContext(ctx context.Context, m Module) error {
	k.writeMu.Lock()
	defer k.writeMu.Unlock()

	previous, exists := k.modules[m.ID]
	if !exists {
		return fmt.Errorf("module %q not installed", m.ID)
	}

	next := maps.Clone(k.modules)
	incoming := cloneModule(m)
	next[m.ID] = incoming
	return k.transition(ctx, next, Replacing, m.ID, &previous, &incoming)
}

// Uninstall removes a module unless an installed dependent still requires it.
func (k *Kernel) Uninstall(id string) error {
	return k.UninstallContext(context.Background(), id)
}

// UninstallContext removes a module after validation and its before hook.
func (k *Kernel) UninstallContext(ctx context.Context, id string) error {
	k.writeMu.Lock()
	defer k.writeMu.Unlock()

	previous, exists := k.modules[id]
	if !exists {
		return fmt.Errorf("module %q not installed", id)
	}

	next := maps.Clone(k.modules)
	delete(next, id)
	return k.transition(ctx, next, Uninstalling, id, &previous, nil)
}

func (k *Kernel) transition(ctx context.Context, next map[string]Module, operation LifecycleOperation, id string, previous, incoming *Module) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := compile(next)
	if err != nil {
		return err
	}

	calls := lifecycleCalls(previous, incoming)
	for _, call := range calls {
		if err := ctx.Err(); err != nil {
			return err
		}
		if hook := call.hooks.Before; hook != nil {
			event := lifecycleEvent(operation, call.role, id, previous, incoming)
			if err := invokeBefore(ctx, hook, event); err != nil {
				return fmt.Errorf("module %q %s %s before hook: %w", id, operation, call.role, err)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	k.mu.Lock()
	k.modules = next
	k.active.Store(s)
	k.notifyChanges()
	k.mu.Unlock()

	for _, call := range calls {
		if hook := call.hooks.After; hook != nil {
			event := lifecycleEvent(operation, call.role, id, previous, incoming)
			invokeAfter(ctx, hook, event)
		}
	}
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
	d.RequiredPermissionNodes = slices.Clone(d.RequiredPermissionNodes)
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
