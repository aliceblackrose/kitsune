package command

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
)

func TestAliasesRedirectsAndAuthorization(t *testing.T) {
	var called int
	target := Literal("server").Then(
		Literal("echo").
			DescribedAs("Echo").
			Alias("say", "server repeat").
			Requires(1).
			Use(builderWrap("target")).
			Then(
				RequiredArgument("value", String).DescribedAs("Value").
					Suggests(func(context.Context, Invocation, string) []string {
						return []string{"hello"}
					}).
					Executes(func(_ context.Context, inv Invocation) (string, error) {
						called++
						value, _ := Value[string](inv, "value")
						return fmt.Sprintf("%s:%s:%s", inv.Path, inv.InvokedPath, value), nil
					}),
			),
	)
	module, err := BuildModule(
		Module{ID: "target", Middleware: []Middleware{builderWrap("global")}},
		target,
		Literal("forward").Requires(2).Use(builderWrap("redirect")).Redirect("say"),
	)
	if err != nil {
		t.Fatal(err)
	}
	k := New()
	if err := k.Install(module); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := k.ExecuteText(ctx, Invocation{Permissions: 2}, "forward hello"); !errors.Is(err, ErrDenied) {
		t.Fatalf("target permission bypass: %v", err)
	}
	if _, err := k.ExecuteText(ctx, Invocation{Permissions: 1}, "forward hello"); !errors.Is(err, ErrDenied) {
		t.Fatalf("redirect permission bypass: %v", err)
	}
	if called != 0 {
		t.Fatal("unauthorized handler executed")
	}
	if got, err := k.ExecuteText(ctx, Invocation{Permissions: 3}, "forward hello"); err != nil ||
		got != "global(redirect(target(server echo:forward:hello)))" {
		t.Fatalf("redirect: %q %v", got, err)
	}
	if got, err := k.ExecuteText(ctx, Invocation{Permissions: 1}, "server repeat hello"); err != nil ||
		got != "global(target(server echo:server repeat:hello))" {
		t.Fatalf("alias: %q %v", got, err)
	}
	inv := Invocation{Path: "forward", Permissions: 1}
	if got := k.Suggestions(ctx, inv, "value", "h"); len(got) != 0 {
		t.Fatal("unauthorized suggestions")
	}
	inv.Permissions = 3
	if got := k.Suggestions(ctx, inv, "value", "h"); !slices.Equal(got, []string{"hello"}) {
		t.Fatalf("redirect suggestions: %v", got)
	}
}

func TestRedirectRollback(t *testing.T) {
	k := New()
	target, err := BuildModule(Module{ID: "target"}, Literal("ping").DescribedAs("Ping").Alias("p").Executes(builderNoop))
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Install(target); err != nil {
		t.Fatal(err)
	}
	dependent, err := BuildModule(Module{ID: "dependent"}, Literal("status").Redirect("p"))
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Install(dependent); err != nil {
		t.Fatal(err)
	}
	if err := k.Uninstall("target"); err == nil {
		t.Fatal("removed a redirect target")
	}
	for _, roots := range [][]*Builder{
		{Literal("missing").Redirect("absent")},
		{Literal("loop").Redirect("loop")},
		{Literal("one").Redirect("two"), Literal("two").Redirect("one")},
		{Literal("p").DescribedAs("Duplicate").Executes(builderNoop)},
	} {
		module, err := BuildModule(Module{ID: "bad"}, roots...)
		if err != nil {
			t.Fatal(err)
		}
		if err := k.Install(module); err == nil {
			t.Fatal("accepted invalid redirect or duplicate alias")
		}
	}
	if got, err := k.ExecuteText(context.Background(), Invocation{}, "status"); err != nil || got != "ok" {
		t.Fatalf("snapshot changed: %q %v", got, err)
	}
}

func TestDynamicDefaultAndConstraints(t *testing.T) {
	var calls int
	rules := (Constraints{}).IntegerBetween(1, 10).ValidateWith(
		func(_ context.Context, _ Invocation, value any) error {
			if value.(int64)%2 != 0 {
				return errors.New("must be even")
			}
			return nil
		},
	)
	root := Literal("count").DescribedAs("Count").Requires(1).Then(
		RequiredArgument("base", Integer).DescribedAs("Base").Then(
			OptionalArgument("count", Integer).DescribedAs("Count").
				DefaultFrom(func(_ context.Context, inv Invocation) (string, error) {
					calls++
					base, _ := Value[int64](inv, "base")
					return fmt.Sprint(base * 2), nil
				}).
				Constrain(rules).
				Executes(func(_ context.Context, inv Invocation) (string, error) {
					value, _ := Value[int64](inv, "count")
					return fmt.Sprint(value), nil
				}),
		),
	)
	module, err := BuildModule(Module{ID: "count"}, root)
	if err != nil {
		t.Fatal(err)
	}
	k := New()
	if err := k.Install(module); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := k.ExecuteText(ctx, Invocation{}, "count 3"); !errors.Is(err, ErrDenied) || calls != 0 {
		t.Fatalf("unauthorized default: %v, calls=%d", err, calls)
	}
	inv := Invocation{Permissions: 1}
	if got, err := k.ExecuteText(ctx, inv, "count 3"); err != nil || got != "6" || calls != 1 {
		t.Fatalf("default: %q %v calls=%d", got, err, calls)
	}
	if got, err := k.ExecuteText(ctx, inv, "count 3 4"); err != nil || got != "4" || calls != 1 {
		t.Fatalf("explicit: %q %v calls=%d", got, err, calls)
	}
	for _, input := range []string{"count 6", "count 3 0", "count 3 3", "count 3 12"} {
		if _, err := k.ExecuteText(ctx, inv, input); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v", input, err)
		}
	}
}

func TestConstraintBuildValidation(t *testing.T) {
	for _, node := range []*Builder{
		RequiredArgument("value", Integer).Constrain((Constraints{}).IntegerBetween(5, 1)),
		RequiredArgument("value", String).Constrain((Constraints{}).IntegerBetween(1, 5)),
		RequiredArgument("value", String).Constrain((Constraints{}).Matching("[")),
		OptionalArgument("value", String).Default("abc").Constrain((Constraints{}).LengthBetween(4, 8)),
		OptionalArgument("value", Integer).DefaultFrom(nil),
	} {
		if _, err := Literal("test").DescribedAs("Test").Then(node.DescribedAs("Value").Executes(builderNoop)).Build(); !errors.Is(err, ErrInvalid) {
			t.Errorf("expected ErrInvalid, got %v", err)
		}
	}
}
