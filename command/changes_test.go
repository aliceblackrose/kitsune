package command

import (
	"context"
	"testing"
	"time"
)

func TestWatchChanges(t *testing.T) {
	k := New()
	changes, cancel := k.WatchChanges()
	defer cancel()
	expectChange := func() {
		t.Helper()
		select {
		case <-changes:
		default:
			t.Fatal("expected registry change")
		}
	}
	expectQuiet := func() {
		t.Helper()
		select {
		case <-changes:
			t.Fatal("unexpected registry change")
		default:
		}
	}

	expectChange()
	module, err := BuildModule(Module{ID: "test"}, Literal("ping").DescribedAs("Ping").Executes(builderNoop))
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Install(module); err != nil {
		t.Fatal(err)
	}
	expectChange()
	if err := k.Install(module); err == nil {
		t.Fatal("duplicate module accepted")
	}
	expectQuiet()
	if err := k.Replace(module); err != nil {
		t.Fatal(err)
	}
	if err := k.Uninstall("test"); err != nil {
		t.Fatal(err)
	}
	expectChange()
	expectQuiet()

	cancel()
	cancel()
	if _, open := <-changes; open {
		t.Fatal("subscription not closed")
	}
}

func TestWatchChangesDoesNotBlockPublication(t *testing.T) {
	k := New()
	_, cancel := k.WatchChanges()
	defer cancel()

	done := make(chan error, 1)
	go func() {
		module := Module{
			ID: "test",
			Commands: []Definition{{
				Path:        "ping",
				Description: "Ping",
				Run: func(context.Context, Invocation) (string, error) {
					return "ok", nil
				},
			}},
		}
		if err := k.Install(module); err != nil {
			done <- err
			return
		}
		done <- k.Uninstall(module.ID)
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("slow subscriber blocked publication")
	}
}
