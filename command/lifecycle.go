package command

import (
	"context"
	"fmt"
	"log/slog"
)

// LifecycleOperation identifies a registry transition.
type LifecycleOperation string

const (
	Installing   LifecycleOperation = "install"
	Replacing    LifecycleOperation = "replace"
	Uninstalling LifecycleOperation = "uninstall"
)

// LifecycleRole identifies the module receiving the hook.
type LifecycleRole string

const (
	Incoming LifecycleRole = "incoming"
	Outgoing LifecycleRole = "outgoing"
)

// LifecycleEvent describes a candidate or committed transition. Previous and
// Next are independent copies of module metadata; nil denotes absence.
type LifecycleEvent struct {
	Operation LifecycleOperation
	Role      LifecycleRole
	ModuleID  string
	Previous  *Module
	Next      *Module
}

// LifecycleHooks are optional per-module callbacks. Before can veto a valid
// candidate before publication; After observes a committed transition.
// During replacement, the outgoing module is called before the incoming one
// in each phase. Hooks may inspect the kernel but must not invoke another
// registry mutation on the same kernel. External side effects are not rolled
// back. In-flight invocations may still use outgoing handlers after publication.
type LifecycleHooks struct {
	Before func(context.Context, LifecycleEvent) error
	After  func(context.Context, LifecycleEvent)
}

type lifecycleCall struct {
	hooks LifecycleHooks
	role  LifecycleRole
}

func lifecycleCalls(previous, next *Module) []lifecycleCall {
	var calls []lifecycleCall
	if previous != nil {
		calls = append(calls, lifecycleCall{hooks: previous.Hooks, role: Outgoing})
	}
	if next != nil {
		calls = append(calls, lifecycleCall{hooks: next.Hooks, role: Incoming})
	}
	return calls
}

func lifecycleEvent(operation LifecycleOperation, role LifecycleRole, id string, previous, next *Module) LifecycleEvent {
	event := LifecycleEvent{Operation: operation, Role: role, ModuleID: id}
	if previous != nil {
		copy := cloneModule(*previous)
		event.Previous = &copy
	}
	if next != nil {
		copy := cloneModule(*next)
		event.Next = &copy
	}
	return event
}

func invokeBefore(ctx context.Context, hook func(context.Context, LifecycleEvent) error, event LifecycleEvent) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = fmt.Errorf("lifecycle before hook panicked: %v", value)
		}
	}()
	return hook(ctx, event)
}

func invokeAfter(ctx context.Context, hook func(context.Context, LifecycleEvent), event LifecycleEvent) {
	defer func() {
		if value := recover(); value != nil {
			// The registry is already committed. Report the panic without
			// suggesting that callers should retry the committed operation.
			slog.Error("module lifecycle after hook panicked",
				"module", event.ModuleID, "operation", event.Operation, "panic", value)
		}
	}()
	hook(ctx, event)
}
