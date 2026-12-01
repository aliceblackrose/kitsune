package argtypes

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/aliceblackrose/kitsune/command"
)

type color string

func TestBuiltInCustomTypes(t *testing.T) {
	choices := []color{"red", "rose", "blue"}
	enum := Enum(choices...)
	choices[0] = "changed"

	module, err := command.BuildModule(
		command.Module{ID: "types"},
		command.Literal("duration").DescribedAs("Duration").Then(
			command.CustomArgument("value", Duration()).DescribedAs("Value").Executes(
				func(_ context.Context, inv command.Invocation) (string, error) {
					value, ok := command.Value[time.Duration](inv, "value")
					if !ok {
						return "", command.ErrInvalid
					}
					return value.String(), nil
				},
			),
		),
		command.Literal("color").DescribedAs("Color").Then(
			command.CustomArgument("value", enum).DescribedAs("Value").Executes(
				func(_ context.Context, inv command.Invocation) (string, error) {
					value, ok := command.Value[color](inv, "value")
					if !ok {
						return "", command.ErrInvalid
					}
					return string(value), nil
				},
			),
		),
		command.Literal("range").DescribedAs("Range").Then(
			command.CustomArgument("value", IntegerRange(1, 10)).DescribedAs("Value").Executes(
				func(_ context.Context, inv command.Invocation) (string, error) {
					value, ok := command.Value[int64](inv, "value")
					if !ok {
						return "", command.ErrInvalid
					}
					return fmt.Sprint(value), nil
				},
			),
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	kernel := command.New()
	if err := kernel.Install(module); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		input string
		want  string
	}{
		{input: "duration 1h30m", want: "1h30m0s"},
		{input: "color red", want: "red"},
		{input: "range 1", want: "1"},
		{input: "range 10", want: "10"},
	}

	ctx := context.Background()
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := kernel.ExecuteText(ctx, command.Invocation{}, tt.input)
			if err != nil || got != tt.want {
				t.Fatalf("got (%q, %v), want %q", got, err, tt.want)
			}
		})
	}

	for _, input := range []string{"duration invalid", "color changed", "range 0", "range 11"} {
		if _, err := kernel.ExecuteText(ctx, command.Invocation{}, input); !errors.Is(err, command.ErrInvalid) {
			t.Errorf("%s: expected ErrInvalid, got %v", input, err)
		}
	}

	if got := kernel.Suggestions(ctx, command.Invocation{Path: "color"}, "value", "r"); !slices.Equal(got, []string{"red", "rose"}) {
		t.Fatalf("unexpected enum suggestions: %v", got)
	}
}
