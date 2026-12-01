// Package basic contains Kitsune's example commands.
package basic

import (
	"context"
	"fmt"
	"time"

	"github.com/aliceblackrose/kitsune/command"
	"github.com/aliceblackrose/kitsune/command/argtypes"
)

// Module returns the built-in demonstration commands.
func Module() (command.Module, error) {
	return command.BuildModule(
		command.Module{ID: "basic"},
		command.Literal("ping").
			DescribedAs("Check whether Kitsune is responding").
			Alias("pong").
			Executes(ping),
		command.Literal("status").Redirect("ping"),
		command.Literal("kitsune").
			Then(
				command.Literal("echo").
					DescribedAs("Repeat a message").
					Then(
						command.RequiredArgument("message", command.String).
							DescribedAs("Message to repeat").
							Executes(echo),
					),
				command.Literal("duration").
					DescribedAs("Parse a duration").
					Then(
						command.CustomArgument("value", argtypes.Duration()).
							DescribedAs("Duration such as 5m or 1h30m").
							Executes(duration),
					),
				command.Literal("greet").
					DescribedAs("Greet a Discord user").
					Then(
						command.OptionalArgument("user", command.User).
							DescribedAs("User to greet; defaults to yourself").
							DefaultFrom(func(_ context.Context, inv command.Invocation) (string, error) {
								return inv.UserID, nil
							}).
							Then(
								command.OptionalArgument("message", command.String).
									DescribedAs("Optional greeting").
									Default("Hello").
									Constrain((command.Constraints{}).LengthBetween(1, 100)).
									Executes(greet),
							),
					),
				command.Literal("color").
					DescribedAs("Choose a color").
					Then(
						command.RequiredArgument("name", command.String).
							DescribedAs("Color name").
							Suggests(colors).
							Executes(color),
					),
			),
	)
}

func ping(context.Context, command.Invocation) (string, error) {
	return "Pong!", nil
}

func echo(_ context.Context, inv command.Invocation) (string, error) {
	message, ok := command.Value[string](inv, "message")
	if !ok {
		return "", command.ErrInvalid
	}
	return message, nil
}

func color(_ context.Context, inv command.Invocation) (string, error) {
	name, ok := command.Value[string](inv, "name")
	if !ok {
		return "", command.ErrInvalid
	}
	return fmt.Sprintf("Color: %s", name), nil
}

func colors(context.Context, command.Invocation, string) []string {
	return []string{"red", "green", "blue", "purple"}
}

func duration(_ context.Context, inv command.Invocation) (string, error) {
	value, ok := command.Value[time.Duration](inv, "value")
	if !ok {
		return "", command.ErrInvalid
	}
	return fmt.Sprintf("Duration: %s", value), nil
}

func greet(_ context.Context, inv command.Invocation) (string, error) {
	user, userOK := command.Value[command.UserID](inv, "user")
	message, messageOK := command.Value[string](inv, "message")
	if !userOK || !messageOK {
		return "", command.ErrInvalid
	}
	return fmt.Sprintf("%s, <@%s>!", message, user), nil
}
