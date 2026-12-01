package command

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func builderHandler(_ context.Context, inv Invocation) (string, error) {
	value, ok := Value[string](inv, "name")
	if !ok {
		return "", ErrInvalid
	}
	return value, nil
}

func builderNoop(context.Context, Invocation) (string, error) {
	return "ok", nil
}

func builderWrap(label string) Middleware {
	return func(next Handler) Handler {
		return func(ctx context.Context, inv Invocation) (string, error) {
			value, err := next(ctx, inv)
			return label + "(" + value + ")", err
		}
	}
}

func TestBuilderExecution(t *testing.T) {
	root := Literal("server").
		Requires(1).
		Use(builderWrap("root")).
		Then(
			Literal("greet").
				DescribedAs("Greet a user").
				Requires(2).
				Use(builderWrap("leaf")).
				Then(
					RequiredArgument("name", String).
						DescribedAs("User name").
						Requires(4).
						Use(builderWrap("arg")).
						Suggests(func(context.Context, Invocation, string) []string {
							return []string{"Alice", "Bob"}
						}).
						Executes(builderHandler),
				),
			Literal("ping").
				DescribedAs("Check status").
				Executes(builderNoop),
		)

	module, err := BuildModule(Module{ID: "server"}, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(module.Commands) != 2 {
		t.Fatalf("got %d definitions, want 2", len(module.Commands))
	}

	kernel := New()
	if err := kernel.Install(module); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	inv := Invocation{Path: "server greet", Permissions: 3}
	raw := map[string]string{"name": "Alice"}

	if _, err := kernel.Execute(ctx, inv, raw); !errors.Is(err, ErrDenied) {
		t.Fatalf("got %v, want ErrDenied", err)
	}
	if got := kernel.Suggestions(ctx, inv, "name", "A"); len(got) != 0 {
		t.Fatalf("unauthorized suggestions: %v", got)
	}

	inv.Permissions = 7
	if got, err := kernel.Execute(ctx, inv, raw); err != nil || got != "root(leaf(arg(Alice)))" {
		t.Fatalf("unexpected execution: %q, %v", got, err)
	}
	if got, err := kernel.ExecuteText(ctx, inv, "server greet Alice"); err != nil || got != "root(leaf(arg(Alice)))" {
		t.Fatalf("unexpected text execution: %q, %v", got, err)
	}
	if got := kernel.Suggestions(ctx, inv, "name", "a"); !slices.Equal(got, []string{"Alice"}) {
		t.Fatalf("unexpected suggestions: %v", got)
	}
	if got, err := kernel.ExecuteText(ctx, Invocation{Permissions: 1}, "server ping"); err != nil || got != "root(ok)" {
		t.Fatalf("sibling inherited incorrect policy: %q, %v", got, err)
	}
}

func TestBuilderReuse(t *testing.T) {
	base := Literal("ping").DescribedAs("Ping").Executes(builderNoop)
	secured := base.Requires(1).Use(builderWrap("secure"))

	first, err := base.Build()
	if err != nil {
		t.Fatal(err)
	}
	second, err := secured.Build()
	if err != nil {
		t.Fatal(err)
	}
	if first[0].RequiredPermissions != 0 || len(first[0].Middleware) != 0 {
		t.Fatal("original builder was mutated")
	}
	if second[0].RequiredPermissions != 1 || len(second[0].Middleware) != 1 {
		t.Fatal("derived builder did not retain its changes")
	}
}

func TestBuilderTypedArguments(t *testing.T) {
	root := Literal("configure").
		DescribedAs("Configure a setting").
		Then(
			RequiredArgument("count", Integer).
				DescribedAs("Count").
				Then(
					RequiredArgument("enabled", Boolean).
						DescribedAs("Enabled").
						Executes(func(_ context.Context, inv Invocation) (string, error) {
							count, countOK := Value[int64](inv, "count")
							enabled, enabledOK := Value[bool](inv, "enabled")
							if !countOK || !enabledOK || count != 42 || !enabled {
								return "", ErrInvalid
							}
							return "configured", nil
						}),
				),
		)

	module, err := BuildModule(Module{ID: "config"}, root)
	if err != nil {
		t.Fatal(err)
	}
	kernel := New()
	if err := kernel.Install(module); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	if got, err := kernel.ExecuteText(ctx, Invocation{}, "configure 42 true"); err != nil || got != "configured" {
		t.Fatalf("unexpected execution: %q, %v", got, err)
	}
	if _, err := kernel.ExecuteText(ctx, Invocation{}, "configure invalid true"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid", err)
	}
}

func TestBuilderRejectsInvalidTrees(t *testing.T) {
	leaf := func(name string) *Builder {
		return Literal(name).DescribedAs("Command").Executes(builderNoop)
	}
	arg := func(name string) *Builder {
		return RequiredArgument(name, String).DescribedAs("Argument").Executes(builderNoop)
	}

	tests := []struct {
		name  string
		roots []*Builder
	}{
		{name: "no roots"},
		{name: "nil root", roots: []*Builder{nil}},
		{name: "argument root", roots: []*Builder{arg("name")}},
		{name: "missing handler", roots: []*Builder{Literal("ping")}},
		{name: "missing description", roots: []*Builder{Literal("ping").Executes(builderNoop)}},
		{name: "invalid name", roots: []*Builder{leaf("bad name")}},
		{name: "nil child", roots: []*Builder{Literal("root").Then(nil)}},
		{name: "nil middleware", roots: []*Builder{leaf("ping").Use(nil)}},
		{name: "duplicate path", roots: []*Builder{leaf("ping"), leaf("ping")}},
		{name: "duplicate child", roots: []*Builder{Literal("root").Then(leaf("ping"), leaf("ping"))}},
		{name: "branch collision", roots: []*Builder{leaf("root"), Literal("root").Then(leaf("child"))}},
		{name: "executable parent", roots: []*Builder{leaf("root").Then(leaf("child"))}},
		{name: "argument siblings", roots: []*Builder{Literal("root").DescribedAs("Root").Then(arg("a"), arg("b"))}},
		{name: "mixed children", roots: []*Builder{Literal("root").Then(arg("a"), leaf("child"))}},
		{name: "literal after argument", roots: []*Builder{
			Literal("root").Then(RequiredArgument("name", String).DescribedAs("Name").Then(leaf("child"))),
		}},
		{name: "duplicate argument", roots: []*Builder{
			Literal("root").DescribedAs("Root").Then(RequiredArgument("name", String).DescribedAs("Name").Then(arg("name"))),
		}},
		{name: "too deep", roots: []*Builder{
			Literal("a").Then(Literal("b").Then(Literal("c").Then(leaf("d")))),
		}},
		{name: "invalid argument kind", roots: []*Builder{
			Literal("root").DescribedAs("Root").Then(RequiredArgument("n", Kind(99)).DescribedAs("Number").Executes(builderNoop)),
		}},
		{name: "numeric suggestions", roots: []*Builder{
			Literal("root").DescribedAs("Root").Then(
				RequiredArgument("n", Integer).DescribedAs("Number").
					Suggests(func(context.Context, Invocation, string) []string { return []string{"1"} }).
					Executes(builderNoop),
			),
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			definitions, err := BuildCommands(tt.roots...)
			if !errors.Is(err, ErrInvalid) || definitions != nil {
				t.Fatalf("got (%v, %v), want no definitions and ErrInvalid", definitions, err)
			}
		})
	}
}

func TestBuildModuleCollision(t *testing.T) {
	existing := Module{
		ID: "existing",
		Commands: []Definition{
			{Path: "ping", Description: "Ping", Run: builderNoop},
		},
	}
	_, err := BuildModule(existing, Literal("ping").DescribedAs("Ping").Executes(builderNoop))
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid", err)
	}
}
