package command

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestModuleLifecycleOrderingAndVisibility(t *testing.T) {
	k := New()
	var events []string
	hooks := func(label string) LifecycleHooks {
		return LifecycleHooks{
			Before: func(_ context.Context, event LifecycleEvent) error {
				events = append(events, label+":before:"+string(event.Operation)+":"+string(event.Role))
				// Read-only access must be safe during callbacks.
				changes, unsubscribe := k.WatchChanges()
				<-changes
				unsubscribe()
				defs := k.Definitions()
				if event.Operation == Installing && len(defs) != 0 {
					t.Error("before install observed committed snapshot")
				}
				if event.Operation == Replacing && (len(defs) != 1 || defs[0].Description != "Old") {
					t.Error("before replacement observed new snapshot")
				}
				if event.Next != nil {
					event.Next.Commands[0].Description = "Mutated event copy"
				}
				return nil
			},
			After: func(_ context.Context, event LifecycleEvent) {
				events = append(events, label+":after:"+string(event.Operation)+":"+string(event.Role))
				defs := k.Definitions()
				if event.Operation == Uninstalling && len(defs) != 0 {
					t.Error("after removal observed old snapshot")
				}
				if event.Operation == Replacing && (len(defs) != 1 || defs[0].Description != "New") {
					t.Error("after replacement did not observe committed snapshot")
				}
			},
		}
	}
	module := Module{ID: "test", Hooks: hooks("old"), Commands: []Definition{
		{Path: "ping", Description: "Old", Run: builderNoop},
	}}
	if err := k.Install(module); err != nil {
		t.Fatal(err)
	}
	module.Hooks = hooks("new")
	module.Commands[0].Description = "New"
	if err := k.Replace(module); err != nil {
		t.Fatal(err)
	}
	if err := k.Uninstall(module.ID); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"old:before:install:incoming",
		"old:after:install:incoming",
		"old:before:replace:outgoing",
		"new:before:replace:incoming",
		"old:after:replace:outgoing",
		"new:after:replace:incoming",
		"new:before:uninstall:outgoing",
		"new:after:uninstall:outgoing",
	}
	if !slices.Equal(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

func TestModuleLifecycleVetoAndCancellation(t *testing.T) {
	k := New()
	changes, unsubscribe := k.WatchChanges()
	defer unsubscribe()
	<-changes
	veto := errors.New("veto")
	after := 0
	m := Module{
		ID: "test",
		Commands: []Definition{
			{Path: "ping", Description: "Ping", Run: builderNoop},
		},
		Hooks: LifecycleHooks{
			Before: func(context.Context, LifecycleEvent) error { return veto },
			After:  func(context.Context, LifecycleEvent) { after++ },
		},
	}
	if err := k.Install(m); !errors.Is(err, veto) {
		t.Fatalf("expected veto, got %v", err)
	}
	if after != 0 || len(k.Definitions()) != 0 {
		t.Fatal("veto published a snapshot")
	}
	select {
	case <-changes:
		t.Fatal("veto notified subscribers")
	default:
	}

	m.Hooks.Before = func(context.Context, LifecycleEvent) error { return nil }
	if err := k.Install(m); err != nil {
		t.Fatal(err)
	}
	<-changes
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := k.UninstallContext(ctx, m.ID); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	m.Hooks.Before = func(context.Context, LifecycleEvent) error { return veto }
	if err := k.Replace(m); !errors.Is(err, veto) {
		t.Fatalf("expected replacement veto, got %v", err)
	}
	if after != 1 || len(k.Definitions()) != 1 {
		t.Fatal("failed transition changed registry")
	}
	select {
	case <-changes:
		t.Fatal("failed transition notified subscribers")
	default:
	}
}

func TestLifecycleHooksSkipInvalidCandidatesAndRecoverPanics(t *testing.T) {
	k := New()
	before := 0
	m := Module{
		ID: "test",
		Commands: []Definition{
			{Path: "invalid command path depth", Description: "Invalid", Run: builderNoop},
		},
		Hooks: LifecycleHooks{
			Before: func(context.Context, LifecycleEvent) error {
				before++
				return nil
			},
		},
	}
	if err := k.Install(m); err == nil || before != 0 {
		t.Fatal("invalid candidate invoked hooks")
	}
	m.Commands[0].Path = "ping"
	m.Hooks.Before = func(context.Context, LifecycleEvent) error { panic("before") }
	if err := k.Install(m); err == nil || len(k.Definitions()) != 0 {
		t.Fatal("before panic committed a transition")
	}
	m.Hooks.Before = nil
	m.Hooks.After = func(context.Context, LifecycleEvent) { panic("after") }
	if err := k.Install(m); err != nil || len(k.Definitions()) != 1 {
		t.Fatal("after panic invalidated a committed transition")
	}
}
