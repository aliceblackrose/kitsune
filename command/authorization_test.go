package command

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestNodeAuthorization(t *testing.T) {
	ctx := context.Background()
	calls := 0
	allowed := false
	backend := AuthorizerFunc(func(_ context.Context, inv Invocation, nodes []string) (bool, error) {
		calls++
		if inv.Path != "admin echo" || !slices.Contains(nodes, "admin.use") || !slices.Contains(nodes, "admin.echo") {
			t.Fatalf("wrong authorization request: %+v, %v", inv, nodes)
		}
		if inv.InvokedPath == "repeat" && !slices.Contains(nodes, "admin.redirect") {
			t.Fatal("redirect requirement missing")
		}
		nodes[0] = "mutated"
		return allowed, nil
	})
	k := NewWithAuthorizer(backend)
	ran := 0
	suggested := 0
	m, err := BuildModule(Module{ID: "admin"},
		Literal("admin").RequiresNodes("admin.use").Then(
			Literal("echo").DescribedAs("Echo").Requires(1).RequiresNodes("admin.echo").Alias("again").Then(
				RequiredArgument("value", String).DescribedAs("Value").Suggests(func(context.Context, Invocation, string) []string {
					suggested++
					return []string{"value"}
				}).Executes(func(context.Context, Invocation) (string, error) {
					ran++
					return "ok", nil
				}),
			),
		),
		Literal("repeat").RequiresNodes("admin.redirect").Redirect("admin echo"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Install(m); err != nil {
		t.Fatal(err)
	}
	inv := Invocation{Path: "again", Permissions: 1}
	if _, err := k.Execute(ctx, inv, map[string]string{"value": "a"}); !errors.Is(err, ErrDenied) {
		t.Fatalf("denied alias = %v", err)
	}
	if got := k.Suggestions(ctx, inv, "value", ""); len(got) != 0 || suggested != 0 {
		t.Fatal("unauthorized autocomplete ran")
	}
	allowed = true
	before := calls
	if _, err := k.ExecuteText(ctx, inv, "repeat value"); err != nil || calls != before+1 || ran != 1 {
		t.Fatalf("text authorization = %v, calls %d, ran %d", err, calls-before, ran)
	}
	if got := k.Suggestions(ctx, inv, "value", ""); len(got) != 1 || suggested != 1 {
		t.Fatal("authorized autocomplete failed")
	}
	inv.Permissions = 0
	before = calls
	if _, err := k.Execute(ctx, inv, nil); !errors.Is(err, ErrDenied) || calls != before {
		t.Fatal("legacy mask requirement bypassed")
	}
	defs := k.Definitions()
	for _, d := range defs {
		if slices.Contains(d.RequiredPermissionNodes, "mutated") {
			t.Fatal("authorizer mutated snapshot")
		}
	}
}

func TestNodeAuthorizationFailClosed(t *testing.T) {
	ctx := context.Background()
	m, err := BuildModule(Module{ID: "app"}, Literal("read").DescribedAs("Read").RequiresNodes("app.read").Executes(func(context.Context, Invocation) (string, error) {
		t.Fatal("handler must not run")
		return "", nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("backend offline")
	for _, k := range []*Kernel{New(), NewWithAuthorizer(AuthorizerFunc(func(context.Context, Invocation, []string) (bool, error) {
		return true, failure
	}))} {
		if err := k.Install(m); err != nil {
			t.Fatal(err)
		}
		if _, err := k.Execute(ctx, Invocation{Path: "read"}, nil); !errors.Is(err, ErrDenied) {
			t.Fatalf("fail closed = %v", err)
		}
	}
	if _, err := Literal("bad").DescribedAs("Bad").RequiresNodes("app.*").Executes(func(context.Context, Invocation) (string, error) {
		return "", nil
	}).Build(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("wildcard requirement = %v", err)
	}
}
