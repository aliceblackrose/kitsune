package discord

import (
	"context"
	"testing"

	"github.com/aliceblackrose/kitsune/command"
)

func TestAliasRedirectAndConstraintSchema(t *testing.T) {
	handler := func(context.Context, command.Invocation) (string, error) {
		return "ok", nil
	}
	module, err := command.BuildModule(
		command.Module{ID: "test"},
		command.Literal("number").DescribedAs("Number").Alias("n").Then(
			command.OptionalArgument("value", command.Integer).DescribedAs("Value").
				Default(2).
				Constrain((command.Constraints{}).IntegerBetween(1, 10)).
				Executes(handler),
		),
		command.Literal("forward").Redirect("n"),
	)
	if err != nil {
		t.Fatal(err)
	}
	k := command.New()
	if err := k.Install(module); err != nil {
		t.Fatal(err)
	}
	defs, err := (Adapter{Kernel: k}).Definitions()
	if err != nil || len(defs) != 3 {
		t.Fatalf("unexpected schema: %v %v", defs, err)
	}
	for _, d := range defs {
		if len(d.Options) != 1 {
			t.Fatalf("missing argument schema: %s", d.Name)
		}
		option := d.Options[0]
		if option.Required || option.MinValue == nil || *option.MinValue != 1 || option.MaxValue != 10 {
			t.Fatalf("unexpected constraint schema: %+v", option)
		}
	}
}
