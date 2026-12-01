package command

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func def(path string) Definition {
	return Definition{
		Path:        path,
		Description: "test",
		Run: func(_ context.Context, i Invocation) (string, error) {
			return fmt.Sprint(i.Values["x"]), nil
		},
	}
}

func TestCompositionAndRollback(t *testing.T) {
	k := New()
	a := def("server ping")
	b := def("server echo")
	b.Arguments = []Argument{{Name: "x", Description: "text", Kind: String}}

	if err := k.Install(Module{ID: "a", Commands: []Definition{a}}); err != nil {
		t.Fatal(err)
	}
	if err := k.Install(Module{ID: "b", Dependencies: []string{"a"}, Commands: []Definition{b}}); err != nil {
		t.Fatal(err)
	}
	if err := k.Install(Module{ID: "collision", Commands: []Definition{b}}); err == nil {
		t.Fatal("accepted duplicate path")
	}
	if err := k.Uninstall("a"); err == nil {
		t.Fatal("removed dependency")
	}

	got, err := k.ExecuteText(context.Background(), Invocation{}, `server echo "hello world"`)
	if err != nil || got != "hello world" {
		t.Fatalf("got (%q, %v), want hello world", got, err)
	}

	if err := k.Uninstall("b"); err != nil {
		t.Fatal(err)
	}
	if _, err := k.ExecuteText(context.Background(), Invocation{}, "server echo x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestAuthorizationAndTypedArguments(t *testing.T) {
	k := New()
	d := def("number")
	d.RequiredPermissions = 4
	d.Arguments = []Argument{{Name: "x", Description: "integer", Kind: Integer}}

	if err := k.Install(Module{ID: "number", Commands: []Definition{d}}); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	inv := Invocation{Path: "number"}

	if _, err := k.Execute(ctx, inv, map[string]string{"x": "1"}); !errors.Is(err, ErrDenied) {
		t.Fatalf("want ErrDenied, got %v", err)
	}

	inv.Permissions = 4

	if _, err := k.Execute(ctx, inv, map[string]string{"x": "bad"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
	if got, err := k.Execute(ctx, inv, map[string]string{"x": "12"}); err != nil || got != "12" {
		t.Fatalf("got (%q, %v), want 12", got, err)
	}
}

func TestMiddlewareAndReplace(t *testing.T) {
	k := New()
	wrap := func(next Handler) Handler {
		return func(ctx context.Context, inv Invocation) (string, error) {
			value, err := next(ctx, inv)
			return "[" + value + "]", err
		}
	}
	d := def("ping")
	if err := k.Install(Module{ID: "base", Commands: []Definition{d}, Middleware: []Middleware{wrap}}); err != nil {
		t.Fatal(err)
	}

	d.Run = func(context.Context, Invocation) (string, error) {
		return "new", nil
	}
	if err := k.Replace(Module{ID: "base", Commands: []Definition{d}, Middleware: []Middleware{wrap}}); err != nil {
		t.Fatal(err)
	}
	if got, err := k.ExecuteText(context.Background(), Invocation{}, "ping"); err != nil || got != "[new]" {
		t.Fatalf("got (%q, %v), want [new]", got, err)
	}
}

func TestSuggestionsAndCycle(t *testing.T) {
	k := New()
	d := def("color")
	d.RequiredPermissions = 2
	d.Arguments = []Argument{
		{
			Name:        "x",
			Description: "color",
			Kind:        String,
			Suggest: func(context.Context, Invocation, string) []string {
				return []string{"red", "red", "blue"}
			},
		},
	}
	if err := k.Install(Module{ID: "a", Commands: []Definition{d}}); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	inv := Invocation{Path: "color"}
	if len(k.Suggestions(ctx, inv, "x", "r")) != 0 {
		t.Fatal("leaked suggestions")
	}

	inv.Permissions = 2
	if got := k.Suggestions(ctx, inv, "x", "r"); len(got) != 1 || got[0] != "red" {
		t.Fatalf("unexpected suggestions: %v", got)
	}

	if err := k.Install(Module{ID: "b", Dependencies: []string{"a"}}); err != nil {
		t.Fatal(err)
	}
	if err := k.Replace(Module{ID: "a", Dependencies: []string{"b"}}); err == nil {
		t.Fatal("accepted cycle")
	}
}

func TestMetadataIsolation(t *testing.T) {
	k := New()
	d := def("echo")
	d.Arguments = []Argument{{Name: "x", Description: "text", Kind: String}}
	m := Module{ID: "echo", Commands: []Definition{d}}

	if err := k.Install(m); err != nil {
		t.Fatal(err)
	}

	m.Commands[0].Arguments[0].Name = "modified"
	k.Definitions()[0].Arguments[0].Name = "also-modified"

	got, err := k.ExecuteText(context.Background(), Invocation{}, "echo original")
	if err != nil || got != "original" {
		t.Fatalf("snapshot mutated: (%q, %v)", got, err)
	}
}

func TestCanceledExecution(t *testing.T) {
	k := New()
	if err := k.Install(Module{ID: "ping", Commands: []Definition{def("ping")}}); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := k.Execute(ctx, Invocation{Path: "ping"}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

func TestInFlightSnapshot(t *testing.T) {
	k := New()
	entered := make(chan struct{})
	release := make(chan struct{})
	result := make(chan string, 1)

	d := def("ping")
	d.Run = func(context.Context, Invocation) (string, error) {
		close(entered)
		<-release
		return "old", nil
	}

	if err := k.Install(Module{ID: "ping", Commands: []Definition{d}}); err != nil {
		t.Fatal(err)
	}

	go func() {
		value, err := k.ExecuteText(context.Background(), Invocation{}, "ping")
		if err != nil {
			result <- err.Error()
			return
		}
		result <- value
	}()

	<-entered
	d.Run = func(context.Context, Invocation) (string, error) {
		return "new", nil
	}
	err := k.Replace(Module{ID: "ping", Commands: []Definition{d}})
	close(release)
	if err != nil {
		t.Fatal(err)
	}
	if got := <-result; got != "old" {
		t.Fatalf("in-flight invocation got %q, want old", got)
	}
	if got, err := k.ExecuteText(context.Background(), Invocation{}, "ping"); err != nil || got != "new" {
		t.Fatalf("new invocation got (%q, %v)", got, err)
	}
}
