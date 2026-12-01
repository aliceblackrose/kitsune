package command

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"
)

type testPort uint16

func TestCustomArgumentExecution(t *testing.T) {
	calls := 0
	invalidPort := errors.New("invalid port")
	port := NewArgumentType(Integer, func(_ context.Context, inv Invocation, raw string) (testPort, error) {
		calls++
		network, ok := Value[string](inv, "network")
		if !ok || network != "tcp" || inv.UserID != "123" {
			return 0, errors.New("missing parser context")
		}
		// A parser cannot mutate the kernel's argument map.
		inv.Values["network"] = "changed"

		n, err := strconv.ParseUint(raw, 10, 16)
		if err != nil || n == 0 {
			return 0, invalidPort
		}
		return testPort(n), nil
	})

	tree := Literal("connect").
		DescribedAs("Connect").
		Requires(1).
		Then(
			RequiredArgument("network", String).
				DescribedAs("Network").
				Then(
					CustomArgument("port", port).
						DescribedAs("Port").
						Executes(func(_ context.Context, inv Invocation) (string, error) {
							value, ok := Value[testPort](inv, "port")
							network, networkOK := Value[string](inv, "network")
							if !ok || !networkOK || network != "tcp" {
								return "", errors.New("unexpected handler values")
							}
							return fmt.Sprint(value), nil
						}),
				),
		)

	module, err := BuildModule(Module{ID: "network"}, tree)
	if err != nil {
		t.Fatal(err)
	}
	kernel := New()
	if err := kernel.Install(module); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	inv := Invocation{Path: "connect", UserID: "123"}
	raw := map[string]string{"network": "tcp", "port": "443"}

	if _, err := kernel.Execute(ctx, inv, raw); !errors.Is(err, ErrDenied) || calls != 0 {
		t.Fatalf("unauthorized parser invocation: calls=%d, err=%v", calls, err)
	}

	inv.Permissions = 1
	if got, err := kernel.Execute(ctx, inv, raw); err != nil || got != "443" {
		t.Fatalf("named execution: %q, %v", got, err)
	}
	if got, err := kernel.ExecuteText(ctx, inv, "connect tcp 8080"); err != nil || got != "8080" {
		t.Fatalf("text execution: %q, %v", got, err)
	}

	raw["port"] = "not-an-integer"
	if _, err := kernel.Execute(ctx, inv, raw); !errors.Is(err, ErrInvalid) || calls != 2 {
		t.Fatalf("primitive validation: calls=%d, err=%v", calls, err)
	}

	raw["port"] = "65536"
	if _, err := kernel.Execute(ctx, inv, raw); !errors.Is(err, ErrInvalid) || !errors.Is(err, invalidPort) {
		t.Fatalf("custom validation: %v", err)
	}
}

func TestCustomSuggestions(t *testing.T) {
	typ := NewArgumentType(String, func(_ context.Context, _ Invocation, raw string) (string, error) {
		return raw, nil
	}).WithSuggestions(func(context.Context, Invocation, string) []string {
		return []string{"red", "red", "rose", "blue"}
	})

	base := CustomArgument("color", typ).DescribedAs("Color").Executes(builderNoop)
	override := base.Suggests(func(context.Context, Invocation, string) []string {
		return []string{"ruby"}
	})

	module, err := BuildModule(
		Module{ID: "colors"},
		Literal("default").DescribedAs("Default").Requires(2).Then(base),
		Literal("override").DescribedAs("Override").Then(override),
	)
	if err != nil {
		t.Fatal(err)
	}
	kernel := New()
	if err := kernel.Install(module); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	inv := Invocation{Path: "default"}
	if got := kernel.Suggestions(ctx, inv, "color", "r"); len(got) != 0 {
		t.Fatalf("unauthorized suggestions: %v", got)
	}
	inv.Permissions = 2
	if got := kernel.Suggestions(ctx, inv, "color", "R"); !slices.Equal(got, []string{"red", "rose"}) {
		t.Fatalf("default suggestions: %v", got)
	}
	inv.Path = "override"
	if got := kernel.Suggestions(ctx, inv, "color", "r"); !slices.Equal(got, []string{"ruby"}) {
		t.Fatalf("overridden suggestions: %v", got)
	}
}

func TestCustomTypeValidation(t *testing.T) {
	parser := func(_ context.Context, _ Invocation, raw string) (string, error) {
		return raw, nil
	}

	tests := []struct {
		name string
		typ  ArgumentType
	}{
		{name: "zero value"},
		{name: "nil parser", typ: NewArgumentType[string](String, nil)},
		{name: "unknown kind", typ: NewArgumentType(Kind(99), parser)},
		{
			name: "integer autocomplete",
			typ: NewArgumentType(Integer, parser).WithSuggestions(func(context.Context, Invocation, string) []string {
				return []string{"1"}
			}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := Literal("test").DescribedAs("Test").Then(
				CustomArgument("value", tt.typ).DescribedAs("Value").Executes(builderNoop),
			)
			if _, err := root.Build(); !errors.Is(err, ErrInvalid) {
				t.Fatalf("expected ErrInvalid, got %v", err)
			}
		})
	}

	def := Definition{
		Path:        "raw",
		Description: "Raw definition",
		Run:         builderNoop,
		Arguments: []Argument{
			{Name: "value", Description: "Value", Kind: Boolean, Type: NewArgumentType(String, parser)},
		},
	}
	kernel := New()
	if err := kernel.Install(Module{ID: "raw", Commands: []Definition{def}}); err == nil {
		t.Fatal("accepted mismatched primitive kind")
	}

	def.Arguments[0].Kind = 0
	if err := kernel.Install(Module{ID: "raw", Commands: []Definition{def}}); err != nil {
		t.Fatal(err)
	}
	if got, err := kernel.ExecuteText(context.Background(), Invocation{}, "raw hello"); err != nil || got != "ok" {
		t.Fatalf("raw definition execution: %q, %v", got, err)
	}
}

func TestCustomParserCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	typ := NewArgumentType(String, func(context.Context, Invocation, string) (string, error) {
		cancel()
		return "value", nil
	})

	executed := false
	module, err := BuildModule(
		Module{ID: "cancel"},
		Literal("cancel").DescribedAs("Cancel").Then(
			CustomArgument("value", typ).DescribedAs("Value").Executes(
				func(context.Context, Invocation) (string, error) {
					executed = true
					return "", nil
				},
			),
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	kernel := New()
	if err := kernel.Install(module); err != nil {
		t.Fatal(err)
	}

	_, err = kernel.ExecuteText(ctx, Invocation{}, "cancel x")
	if !errors.Is(err, context.Canceled) || executed {
		t.Fatalf("canceled parser: executed=%v, err=%v", executed, err)
	}
}
