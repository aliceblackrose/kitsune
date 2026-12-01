package discord

import (
	"context"
	"testing"

	"github.com/aliceblackrose/kitsune/command"
	"github.com/aliceblackrose/kitsune/command/argtypes"
	"github.com/bwmarrin/discordgo"
)

func TestCustomArgumentSchema(t *testing.T) {
	handler := func(context.Context, command.Invocation) (string, error) {
		return "ok", nil
	}
	boolType := command.NewArgumentType(command.Boolean, func(_ context.Context, _ command.Invocation, raw string) (bool, error) {
		return raw == "true", nil
	})
	module, err := command.BuildModule(
		command.Module{ID: "custom"},
		command.Literal("configure").DescribedAs("Configure").Then(
			command.CustomArgument("color", argtypes.Enum("red", "blue")).DescribedAs("Color").Then(
				command.CustomArgument("count", argtypes.IntegerRange(1, 10)).DescribedAs("Count").Then(
					command.CustomArgument("enabled", boolType).DescribedAs("Enabled").Executes(handler),
				),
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
	roots, err := (Adapter{Kernel: kernel}).Definitions()
	if err != nil || len(roots) != 1 || len(roots[0].Options) != 3 {
		t.Fatalf("unexpected schema: %v, %v", roots, err)
	}

	options := roots[0].Options
	if options[0].Type != discordgo.ApplicationCommandOptionString || !options[0].Autocomplete {
		t.Fatalf("enum option: %+v", options[0])
	}
	if options[1].Type != discordgo.ApplicationCommandOptionInteger || options[1].Autocomplete {
		t.Fatalf("integer option: %+v", options[1])
	}
	if options[2].Type != discordgo.ApplicationCommandOptionBoolean || options[2].Autocomplete {
		t.Fatalf("boolean option: %+v", options[2])
	}

	for _, option := range options {
		if !option.Required {
			t.Fatalf("custom option is not required: %+v", option)
		}
	}
}
